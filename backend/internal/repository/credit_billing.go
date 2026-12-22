package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

// The caller already owns the request dedup key. Lock the payer before reading
// daily usage: simultaneous requests can match overlapping grants in any order.
// Never modify the original command: the batching lane can retry it individually.
func applyCredit(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, result *service.UsageBillingApplyResult) (float64, error) {
	snap := cmd.Credit
	if snap == nil || cmd.BalanceCost <= 0 {
		return cmd.BalanceCost, nil
	}
	if snap.UserID != cmd.UserID || snap.Model == "" || cmd.SubscriptionID != nil {
		return 0, errors.New("invalid credit context")
	}
	var userID int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", cmd.UserID).Scan(&userID); err != nil {
		return 0, err
	}
	cash := usageBillingAmount(cmd.BalanceCost)
	for _, g := range snap.Grants {
		if !cash.IsPositive() {
			break
		}
		var taken decimal.Decimal
		// Daily counter and per-request audit entry move together, or both roll back.
		err := tx.QueryRowContext(ctx, `WITH amount AS (
 SELECT LEAST($4::numeric,GREATEST(0,$5::numeric-COALESCE(
   (SELECT used_usd FROM credit_usage_daily WHERE user_id=$1 AND benefit_id=$2 AND usage_day=$3::date),0))) AS usd
 ), updated AS (
 INSERT INTO credit_usage_daily(user_id,benefit_id,usage_day,used_usd)
 SELECT $1,$2,$3::date,usd FROM amount WHERE usd>0
 ON CONFLICT (user_id,benefit_id,usage_day) DO UPDATE
 SET used_usd=credit_usage_daily.used_usd+EXCLUDED.used_usd
 RETURNING user_id,benefit_id,usage_day
 )
 INSERT INTO credit_deductions(user_id,benefit_id,usage_day,api_key_id,request_id,benefit_name,amount)
 SELECT user_id,benefit_id,usage_day,$6,$7,$8,usd FROM updated CROSS JOIN amount
 RETURNING amount`, cmd.UserID, g.ID, snap.Day, cash, g.DailyUSD, cmd.APIKeyID, cmd.RequestID, g.Name).Scan(&taken)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		cash = cash.Sub(taken)
	}
	result.CreditCost = usageBillingAmount(cmd.BalanceCost).Sub(cash).InexactFloat64()
	return cash.InexactFloat64(), nil
}

func (r *usageLogRepository) loadCreditDeductions(ctx context.Context, logs []service.UsageLog) error {
	if len(logs) == 0 {
		return nil
	}
	type key struct {
		api     int64
		request string
	}
	index := make(map[key]*service.UsageLog, len(logs))
	ids := make([]int64, 0, len(logs))
	requests := make([]string, 0, len(logs))
	for i := range logs {
		l := &logs[i]
		if l.RequestID == "" || l.ActualCost <= 0 || l.SubscriptionID != nil {
			continue
		}
		index[key{l.APIKeyID, l.RequestID}] = l
		ids = append(ids, l.APIKeyID)
		requests = append(requests, l.RequestID)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT api_key_id,request_id,user_id,benefit_name,amount
 FROM credit_deductions JOIN unnest($1::bigint[],$2::text[]) AS keys(api_key_id,request_id)
 USING(api_key_id,request_id) ORDER BY benefit_id`, pq.Array(ids), pq.Array(requests))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k key
		var uid int64
		var item service.CreditDeduction
		if err := rows.Scan(&k.api, &k.request, &uid, &item.Name, &item.Amount); err != nil {
			return err
		}
		if l := index[k]; l != nil && l.UserID == uid {
			l.CreditDeductions = append(l.CreditDeductions, item)
			l.CreditCost = service.QuantizeUsageBillingAmount(l.CreditCost + item.Amount)
		}
	}
	return rows.Err()
}
