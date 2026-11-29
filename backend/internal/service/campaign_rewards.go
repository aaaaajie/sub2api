package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type campaignAward struct {
	campaignID int64
	subjectID  int64
	recipients []campaignRecipient
}

type campaignRecipient struct {
	userID      int64
	role        string
	amountCents int64
}

type CampaignReward struct {
	ID             int64      `json:"id"`
	CampaignID     int64      `json:"campaign_id"`
	CampaignName   string     `json:"campaign_name"`
	OrderID        int64      `json:"order_id,omitempty"`
	UserID         int64      `json:"user_id"`
	InviteeID      int64      `json:"invitee_id,omitempty"`
	Role           string     `json:"role"`
	AmountUSD      float64    `json:"amount_usd"`
	RecoveredUSD   float64    `json:"recovered_usd"`
	UnrecoveredUSD float64    `json:"unrecovered_usd"`
	Status         string     `json:"status"`
	CreditedAt     time.Time  `json:"credited_at"`
	RecoveredAt    *time.Time `json:"recovered_at,omitempty"`
}

type UserCampaignOverview struct {
	Campaign         *Campaign        `json:"campaign"`
	EligibleCampaign *Campaign        `json:"eligible_campaign,omitempty"`
	EligibleUntil    *time.Time       `json:"eligible_until,omitempty"`
	Rewards          []CampaignReward `json:"rewards"`
}

// ApplyRecharge uses the caller's order completion transaction. The IDs
// returned by this method are safe to invalidate only after that transaction commits.
func (s *CampaignService) ApplyRecharge(ctx context.Context, client *dbent.Client, order *dbent.PaymentOrder) ([]int64, error) {
	if order == nil || order.OrderType != payment.OrderTypeBalance || order.PaidAt == nil {
		return nil, nil
	}
	var changed []int64
	for _, rule := range campaignRules {
		if rule.onRecharge == nil {
			continue
		}
		award, err := rule.onRecharge(ctx, client, order)
		if err != nil {
			return nil, err
		}
		if award == nil {
			continue
		}
		ids, err := recordCampaignAward(ctx, client, order.ID, award)
		if err != nil {
			return nil, err
		}
		changed = append(changed, ids...)
	}
	return changed, nil
}

func recordCampaignAward(ctx context.Context, client *dbent.Client, orderID int64, award *campaignAward) ([]int64, error) {
	rows, err := client.QueryContext(ctx, `
		INSERT INTO secai_campaign_claims (campaign_id, subject_user_id, order_id)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING RETURNING id`, award.campaignID, award.subjectID, orderID)
	if err != nil {
		return nil, fmt.Errorf("claim campaign reward: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var claimID int64
	if err := rows.Scan(&claimID); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	// Withdrawals and credits involving the same participants acquire balance
	// row locks in the same order, including when a user appears in both roles.
	sort.Slice(award.recipients, func(i, j int) bool { return award.recipients[i].userID < award.recipients[j].userID })
	var changed []int64
	for _, recipient := range award.recipients {
		updated, err := client.ExecContext(ctx, `
			UPDATE users SET balance=balance+CAST($2 AS numeric)/100, updated_at=NOW()
			WHERE id=$1 AND deleted_at IS NULL`, recipient.userID, recipient.amountCents)
		if err != nil {
			return nil, fmt.Errorf("credit campaign reward: %w", err)
		}
		n, err := updated.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, fmt.Errorf("campaign reward beneficiary %d is missing", recipient.userID)
		}
		if _, err := client.ExecContext(ctx, `
			INSERT INTO secai_campaign_reward_entries (claim_id, user_id, role, amount_usd)
			VALUES ($1, $2, $3, CAST($4 AS numeric)/100)`,
			claimID, recipient.userID, recipient.role, recipient.amountCents); err != nil {
			return nil, fmt.Errorf("record campaign reward: %w", err)
		}
		changed = append(changed, recipient.userID)
	}
	return changed, nil
}

// QueueRefundRecovery shares the transaction that records refund success. It
// records intent only, leaving settlement independent of the user's refund.
func (s *CampaignService) QueueRefundRecovery(ctx context.Context, client *dbent.Client, order *dbent.PaymentOrder, gatewayRefundAmount float64) error {
	for campaignType, rule := range campaignRules {
		if rule.recoverRecharge == nil || !rule.recoverRecharge(order, gatewayRefundAmount) {
			continue
		}
		if _, err := client.ExecContext(ctx, `
			UPDATE secai_campaign_claims AS a SET recovery_queued_at=NOW()
			FROM secai_campaigns AS c WHERE c.id=a.campaign_id AND c.type=$2
			    AND a.order_id=$1 AND a.recovery_queued_at IS NULL`, order.ID, campaignType); err != nil {
			return fmt.Errorf("queue campaign refund recovery: %w", err)
		}
	}
	return nil
}

// RecoverRefunds settles committed recovery tasks without calling the payment
// provider. It returns changed user IDs even when another claim failed.
func (s *CampaignService) RecoverRefunds(ctx context.Context, orderID int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := s.client.QueryContext(ctx, `
		SELECT id FROM secai_campaign_claims
		WHERE recovery_queued_at IS NOT NULL AND recovered_at IS NULL
		    AND ($1::bigint=0 OR order_id=$1)
		ORDER BY recovery_queued_at, id LIMIT $2`, orderID, limit)
	if err != nil {
		return nil, err
	}
	var claims []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		claims = append(claims, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var changed []int64
	var failures []error
	for _, claimID := range claims {
		ids, err := s.recoverRefundClaim(ctx, claimID)
		if err != nil {
			failures = append(failures, fmt.Errorf("recover campaign claim %d: %w", claimID, err))
			continue
		}
		changed = append(changed, ids...)
	}
	return changed, errors.Join(failures...)
}

func (s *CampaignService) recoverRefundClaim(ctx context.Context, claimID int64) ([]int64, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	// Claim the recovery in this transaction. A failed adjustment rolls this
	// marker and any earlier participant adjustments back together.
	updated, err := client.ExecContext(ctx, `
		UPDATE secai_campaign_claims SET recovered_at=NOW()
		WHERE id=$1 AND recovery_queued_at IS NOT NULL AND recovered_at IS NULL`, claimID)
	if err != nil {
		return nil, err
	}
	n, err := updated.RowsAffected()
	if err != nil || n == 0 {
		return nil, err
	}
	rows, err := client.QueryContext(ctx, `
		SELECT id, user_id FROM secai_campaign_reward_entries WHERE claim_id=$1 ORDER BY user_id`, claimID)
	if err != nil {
		return nil, err
	}
	type recoveryEntry struct{ id, userID int64 }
	var entries []recoveryEntry
	for rows.Next() {
		var entry recoveryEntry
		if err := rows.Scan(&entry.id, &entry.userID); err != nil {
			_ = rows.Close()
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var changed []int64
	for _, entry := range entries {
		adjusted, err := recoverCampaignEntry(ctx, client, entry.id, entry.userID)
		if err != nil {
			return nil, err
		}
		if adjusted {
			changed = append(changed, entry.userID)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return changed, nil
}

func recoverCampaignEntry(ctx context.Context, client *dbent.Client, entryID, userID int64) (bool, error) {
	rows, err := client.QueryContext(ctx, `
		WITH target AS (
		    SELECT id, LEAST(GREATEST(balance,0),
		        (SELECT amount_usd FROM secai_campaign_reward_entries WHERE id=$1)) AS amount
		    FROM users WHERE id=$2 AND deleted_at IS NULL FOR UPDATE
		), debited AS (
		    UPDATE users AS u SET balance=u.balance-target.amount, updated_at=NOW()
		    FROM target WHERE u.id=target.id AND target.amount>0 RETURNING target.amount
		)
		UPDATE secai_campaign_reward_entries SET recovered_usd=COALESCE((SELECT amount FROM debited),0)
		WHERE id=$1 RETURNING recovered_usd>0`, entryID, userID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, err
		}
		return false, sql.ErrNoRows
	}
	var changed bool
	if err := rows.Scan(&changed); err != nil {
		return false, err
	}
	return changed, rows.Close()
}

const campaignRewardSelect = `
	SELECT e.id,c.id,c.name,a.order_id,e.user_id,a.subject_user_id,e.role,e.amount_usd,e.recovered_usd,
	    CASE WHEN a.recovered_at IS NOT NULL THEN e.amount_usd-e.recovered_usd ELSE 0 END,
	    CASE WHEN a.recovered_at IS NOT NULL AND e.recovered_usd<e.amount_usd THEN 'recovery_shortfall'
	         WHEN a.recovered_at IS NOT NULL THEN 'recovered'
	         WHEN a.recovery_queued_at IS NOT NULL THEN 'recovery_pending'
	         ELSE 'issued' END,
	    a.credited_at,a.recovered_at
	FROM secai_campaign_reward_entries e
	JOIN secai_campaign_claims a ON a.id=e.claim_id
	JOIN secai_campaigns c ON c.id=a.campaign_id
`

func (s *CampaignService) queryRewards(ctx context.Context, query string, args ...any) ([]CampaignReward, error) {
	rows, err := s.client.QueryContext(ctx, campaignRewardSelect+query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]CampaignReward, 0)
	for rows.Next() {
		var reward CampaignReward
		err := rows.Scan(&reward.ID, &reward.CampaignID, &reward.CampaignName, &reward.OrderID, &reward.UserID,
			&reward.InviteeID, &reward.Role, &reward.AmountUSD, &reward.RecoveredUSD, &reward.UnrecoveredUSD,
			&reward.Status, &reward.CreditedAt, &reward.RecoveredAt)
		if err != nil {
			return nil, err
		}
		result = append(result, reward)
	}
	return result, rows.Err()
}

func (s *CampaignService) ListRewards(ctx context.Context, campaignID, orderID int64, page, pageSize int) ([]CampaignReward, int64, error) {
	if page < 1 || pageSize < 1 || pageSize > 100 || int64(page-1) > math.MaxInt64/int64(pageSize) {
		return nil, 0, infraerrors.BadRequest("CAMPAIGN_PAGINATION_INVALID", "invalid reward pagination")
	}
	const filter = " WHERE a.campaign_id=$1 AND ($2::bigint=0 OR a.order_id=$2)"
	rows, err := s.client.QueryContext(ctx, `
		SELECT COUNT(*) FROM secai_campaign_reward_entries e
		JOIN secai_campaign_claims a ON a.id=e.claim_id`+filter, campaignID, orderID)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var total int64
	if !rows.Next() {
		return nil, 0, rows.Err()
	}
	if err := rows.Scan(&total); err != nil {
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	rewards, err := s.queryRewards(ctx, filter+" ORDER BY e.id DESC LIMIT $3 OFFSET $4", campaignID, orderID,
		pageSize, int64(page-1)*int64(pageSize))
	return rewards, total, err
}

func (s *CampaignService) UserCampaigns(ctx context.Context, userID int64) (*UserCampaignOverview, error) {
	now := time.Now()
	active, err := queryCampaign(ctx, s.client, now, "SELECT "+campaignColumns+`
		FROM secai_campaigns WHERE type=$1 AND published_at IS NOT NULL AND starts_at <= $2
		    AND LEAST(ends_at, COALESCE(stopped_at, ends_at)) > $2
		ORDER BY starts_at DESC, id DESC LIMIT 1`, CampaignTypeFirstInviteRecharge, now)
	if err != nil {
		return nil, err
	}
	rewards, err := s.queryRewards(ctx, " WHERE e.user_id=$1 ORDER BY e.id DESC LIMIT 100", userID)
	if err != nil {
		return nil, err
	}
	for i := range rewards {
		rewards[i].InviteeID = 0
		if rewards[i].Role == "inviter" {
			rewards[i].OrderID = 0
		}
	}
	result := &UserCampaignOverview{Campaign: active, Rewards: rewards}
	enrollment, err := lookupFirstInviteEnrollment(ctx, s.client, userID)
	if err != nil || enrollment == nil {
		return result, err
	}
	deadline := enrollment.registeredAt.Add(firstInviteRechargeWindow)
	if now.Before(deadline) {
		orderID, err := firstConfirmedRechargeID(ctx, s.client, userID)
		if err != nil {
			return nil, err
		}
		if orderID == 0 {
			enrollment.campaign.Status = enrollment.campaign.statusAt(now)
			result.EligibleCampaign = &enrollment.campaign
			result.EligibleUntil = &deadline
		}
	}
	return result, nil
}
