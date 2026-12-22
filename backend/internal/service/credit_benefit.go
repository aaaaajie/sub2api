package service

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

var creditZone = time.FixedZone("UTC+8", 8*3600)

type CreditBenefit struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	DailyUSD  float64    `json:"daily_usd"`
	GroupIDs  []int64    `json:"group_ids"`
	Models    []string   `json:"models"`
	Enabled   bool       `json:"enabled"`
	ExpiresAt *time.Time `json:"expires_at"`
	Members   int        `json:"members,omitempty"`
}

type CreditGrant struct {
	CreditBenefit
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
}

type CreditMember struct {
	UserID int64   `json:"user_id"`
	Email  string  `json:"email"`
	Used   float64 `json:"used"`
}

type CreditService struct{ db *sql.DB }

func NewCreditService(db *sql.DB) *CreditService { return &CreditService{db} }

func (s *CreditService) List(ctx context.Context) ([]CreditBenefit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id,b.name,b.daily_usd,b.group_ids,b.models,b.enabled,b.expires_at,
 (SELECT count(*) FROM credit_grants g JOIN users u ON u.id=g.user_id WHERE g.benefit_id=b.id AND g.active AND u.deleted_at IS NULL)
 FROM credit_benefits b ORDER BY b.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreditBenefit{}
	for rows.Next() {
		var b CreditBenefit
		if err = rows.Scan(&b.ID, &b.Name, &b.DailyUSD, pq.Array(&b.GroupIDs), pq.Array(&b.Models), &b.Enabled, &b.ExpiresAt, &b.Members); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *CreditService) Save(ctx context.Context, id int64, b CreditBenefit) (int64, error) {
	b.Name = strings.TrimSpace(b.Name)
	invalid := infraerrors.BadRequest("INVALID_BENEFIT", "Invalid name, daily credit, billing groups or models.")
	if b.Name == "" || utf8.RuneCountInString(b.Name) > 80 || math.IsNaN(b.DailyUSD) || math.IsInf(b.DailyUSD, 0) || b.DailyUSD <= 0 || b.DailyUSD >= 1e12 || QuantizeUsageBillingAmount(b.DailyUSD) != b.DailyUSD || len(b.GroupIDs) == 0 {
		return 0, invalid
	}
	slices.Sort(b.GroupIDs)
	b.GroupIDs = slices.Compact(b.GroupIDs)
	if b.GroupIDs[0] <= 0 {
		return 0, invalid
	}
	if b.Models == nil {
		b.Models = []string{}
	}
	for i, m := range b.Models {
		m = strings.TrimSpace(m)
		if m == "" || len(m) > 256 || strings.ContainsAny(m, "*\n\r") {
			return 0, invalid
		}
		b.Models[i] = m
	}
	slices.Sort(b.Models)
	b.Models = slices.Compact(b.Models)
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM groups WHERE id=ANY($1) AND deleted_at IS NULL AND subscription_type=$2`, pq.Array(b.GroupIDs), SubscriptionTypeStandard).Scan(&n); err != nil {
		return 0, err
	}
	if n != len(b.GroupIDs) {
		return 0, invalid
	}
	args := []any{b.Name, b.DailyUSD, pq.Array(b.GroupIDs), pq.Array(b.Models), b.Enabled, b.ExpiresAt}
	q := `INSERT INTO credit_benefits(name,daily_usd,group_ids,models,enabled,expires_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`
	if id > 0 {
		q = `UPDATE credit_benefits SET name=$1,daily_usd=$2,group_ids=$3,models=$4,enabled=$5,expires_at=$6 WHERE id=$7 RETURNING id`
		args = append(args, id)
	}
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, infraerrors.NotFound("BENEFIT_NOT_FOUND", "Benefit not found.")
	}
	return id, err
}

func (s *CreditService) SetMembers(ctx context.Context, id int64, ids []int64, active bool) error {
	bad := infraerrors.BadRequest("INVALID_RECIPIENTS", "Select existing users and a valid benefit.")
	if len(ids) == 0 || len(ids) > 1000 {
		return bad
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	// Validate the entire selection in one statement. Reactivation keeps the same daily counter.
	var n int
	err := s.db.QueryRowContext(ctx, `WITH targets AS (
 SELECT u.id FROM users u WHERE u.id=ANY($1) AND u.deleted_at IS NULL
 ), applied AS (
 INSERT INTO credit_grants(user_id,benefit_id,active)
 SELECT t.id,b.id,$3 FROM targets t CROSS JOIN credit_benefits b
 WHERE b.id=$2 AND (SELECT count(*) FROM targets)=$4 ORDER BY t.id
 ON CONFLICT (user_id,benefit_id) DO UPDATE SET active=EXCLUDED.active
 RETURNING user_id) SELECT count(*) FROM applied`, pq.Array(ids), id, active, len(ids)).Scan(&n)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return bad
	}
	return nil
}

func (s *CreditService) Members(ctx context.Context, id int64) ([]CreditMember, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.email,COALESCE(d.used_usd,0)
 FROM credit_grants g JOIN users u ON u.id=g.user_id
 LEFT JOIN credit_usage_daily d ON d.user_id=g.user_id AND d.benefit_id=g.benefit_id AND d.usage_day=$2
 WHERE g.benefit_id=$1 AND g.active AND u.deleted_at IS NULL ORDER BY u.id`, id, creditDay(time.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreditMember{}
	for rows.Next() {
		var m CreditMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.Used); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func creditDay(at time.Time) string { return at.In(creditZone).Format(time.DateOnly) }

// Immutable at admission. Only the daily limit, never the observed remainder,
// authorizes a debit inside the serialized billing transaction.
type CreditSnapshot struct {
	Day             string
	UserID, GroupID int64
	Balance         float64
	Grants          []CreditGrant
	Model           string
}

func (s *CreditService) snapshot(ctx context.Context, userID, groupID int64, at time.Time) (*CreditSnapshot, error) {
	snap := &CreditSnapshot{Day: creditDay(at), UserID: userID, GroupID: groupID, Grants: []CreditGrant{}}
	rows, err := s.db.QueryContext(ctx, `SELECT b.id,b.name,b.daily_usd,b.group_ids,b.models,b.expires_at,
 COALESCE(d.used_usd,0),GREATEST(b.daily_usd-COALESCE(d.used_usd,0),0),u.balance
 FROM credit_grants g JOIN credit_benefits b ON b.id=g.benefit_id JOIN users u ON u.id=g.user_id
 LEFT JOIN credit_usage_daily d ON d.user_id=g.user_id AND d.benefit_id=g.benefit_id AND d.usage_day=$3
 WHERE g.user_id=$1 AND u.deleted_at IS NULL AND g.active AND b.enabled AND (b.expires_at IS NULL OR b.expires_at>$4)
 AND ($2::bigint=0 OR $2=ANY(b.group_ids))
 ORDER BY LEAST(b.expires_at,$5::timestamptz),NULLIF(cardinality(b.models),0) NULLS LAST,cardinality(b.group_ids),b.id`,
		userID, groupID, snap.Day, at, nextCreditDay(at))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g CreditGrant
		g.Enabled = true
		if err := rows.Scan(&g.ID, &g.Name, &g.DailyUSD, pq.Array(&g.GroupIDs), pq.Array(&g.Models), &g.ExpiresAt, &g.Used, &g.Remaining, &snap.Balance); err != nil {
			return nil, err
		}
		snap.Grants = append(snap.Grants, g)
	}
	return snap, rows.Err()
}

func nextCreditDay(at time.Time) time.Time {
	t := at.In(creditZone)
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, creditZone)
}

func (s *CreditSnapshot) forModel(model string) *CreditSnapshot {
	filtered := *s
	filtered.Model = strings.TrimSpace(model)
	filtered.Grants = []CreditGrant{}
	for _, g := range s.Grants {
		if filtered.Model != "" && (len(g.Models) == 0 || slices.Contains(g.Models, filtered.Model)) {
			filtered.Grants = append(filtered.Grants, g)
		}
	}
	return &filtered
}

func (s *CreditSnapshot) remaining() float64 {
	total := decimal.Zero
	for _, g := range s.Grants {
		total = total.Add(decimal.NewFromFloat(g.Remaining))
	}
	return total.InexactFloat64()
}

type CreditOverview struct {
	Balance      float64       `json:"balance"`
	Grants       []CreditGrant `json:"grants"`
	Remaining    float64       `json:"remaining"`
	Available    float64       `json:"available"`
	PausedReason string        `json:"paused_reason,omitempty"`
	ResetAt      time.Time     `json:"reset_at"`
}

func (s *CreditService) Overview(ctx context.Context, userID, groupID int64, model string) (CreditOverview, error) {
	now := time.Now()
	snap, err := s.snapshot(ctx, userID, groupID, now)
	if err != nil {
		return CreditOverview{}, err
	}
	if len(snap.Grants) == 0 {
		if err = s.db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1 AND deleted_at IS NULL", userID).Scan(&snap.Balance); err != nil {
			return CreditOverview{}, err
		}
	}
	if groupID > 0 {
		snap = snap.forModel(model)
	}
	out := CreditOverview{Balance: snap.Balance, Grants: snap.Grants, Remaining: snap.remaining(), ResetAt: nextCreditDay(now)}
	if out.Balance < 0 {
		out.PausedReason = "debt"
	} else {
		out.Available = QuantizeUsageBillingAmount(out.Balance + out.Remaining)
	}
	return out, nil
}

// LoadCredit attaches a request-local copy. The auth cache and other requests
// must never see another request's model, balance or set of eligible grants.
func (s *APIKeyService) LoadCredit(ctx context.Context, key *APIKey) (*APIKey, error) {
	if s == nil || s.credits == nil || key == nil || key.User == nil || key.Group == nil || key.GroupID == nil || key.Group.IsSubscriptionType() || s.cfg != nil && s.cfg.RunMode == config.RunModeSimple {
		return key, nil
	}
	snap, err := s.credits.snapshot(ctx, key.User.ID, *key.GroupID, time.Now())
	if err != nil {
		return nil, err
	}
	if len(snap.Grants) == 0 && key.credit == nil {
		return key, nil
	}
	k := *key
	k.credit = snap
	if len(snap.Grants) == 0 {
		k.credit = nil
	} else {
		u := *key.User
		u.Balance = snap.Balance
		k.User = &u
	}
	return &k, nil
}

// The auth layer can only check the group. The handler must select the public
// model before this snapshot can be spent or used to pass billing preflight.
func (k *APIKey) HasCreditCandidate() bool {
	return k != nil && k.credit != nil && k.credit.Balance >= 0 && k.credit.remaining() > 0
}

func (k *APIKey) ForCreditModel(model string) *APIKey {
	if k == nil || k.credit == nil {
		return k
	}
	clone := *k
	clone.credit = k.credit.forModel(model)
	return &clone
}

func (k *APIKey) ModelCredit() float64 {
	if k == nil || k.credit == nil || k.credit.Model == "" || k.GroupID == nil || *k.GroupID != k.credit.GroupID || k.UserID != k.credit.UserID || k.credit.Balance < 0 {
		return 0
	}
	return k.credit.remaining()
}

// Subsequent WS turns have already consumed the connection's RPM admission.
func (s *BillingCacheService) CheckTurnBalance(ctx context.Context, k *APIKey) error {
	if s.cfg != nil && s.cfg.RunMode == config.RunModeSimple {
		return nil
	}
	return s.checkModelBalance(ctx, k, k.UserID)
}

func (s *BillingCacheService) ReserveModelInflight(ctx context.Context, k *APIKey, sub *UserSubscription, estimate float64) (*InflightReservation, error) {
	return s.reserveInflight(ctx, k.User, k.Group, sub, estimate, true, true, k.ModelCredit())
}
