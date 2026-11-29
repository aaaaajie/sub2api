package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type CampaignService struct {
	client *dbent.Client
}

func NewCampaignService(client *dbent.Client) *CampaignService {
	return &CampaignService{client: client}
}

type CampaignDraft struct {
	Type     string    `json:"type"`
	Name     string    `json:"name"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

type Campaign struct {
	ID int64 `json:"id"`
	CampaignDraft
	PublishedAt *time.Time `json:"published_at,omitempty"`
	StoppedAt   *time.Time `json:"stopped_at,omitempty"`
	Status      string     `json:"status"`
}

type campaignRule struct {
	registrationGrace time.Duration
	onRecharge        func(context.Context, *dbent.Client, *dbent.PaymentOrder) (*campaignAward, error)
	recoverRecharge   func(order *dbent.PaymentOrder, gatewayRefundAmount float64) bool
}

var campaignRules = map[string]campaignRule{
	CampaignTypeFirstInviteRecharge: {
		registrationGrace: firstInviteRechargeWindow,
		onRecharge:        firstInviteRechargeAward,
		recoverRecharge:   shouldRecoverFirstInviteRecharge,
	},
}

var (
	ErrCampaignNotFound   = infraerrors.NotFound("CAMPAIGN_NOT_FOUND", "campaign not found")
	ErrCampaignNotDraft   = infraerrors.Conflict("CAMPAIGN_NOT_DRAFT", "only draft campaigns can be changed or published")
	ErrCampaignNotOpen    = infraerrors.Conflict("CAMPAIGN_NOT_OPEN", "only scheduled or active campaigns can be ended")
	ErrCampaignWindowBusy = infraerrors.Conflict("CAMPAIGN_WINDOW_OVERLAP", "registration windows for the same campaign type may not overlap")
)

const campaignColumns = "id, type, name, starts_at, ends_at, published_at, stopped_at"

func validateCampaignDraft(draft CampaignDraft) (CampaignDraft, error) {
	if _, ok := campaignRules[draft.Type]; !ok {
		return CampaignDraft{}, infraerrors.BadRequest("CAMPAIGN_TYPE_INVALID", "unsupported campaign type")
	}
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Name == "" || utf8.RuneCountInString(draft.Name) > 100 {
		return CampaignDraft{}, infraerrors.BadRequest("CAMPAIGN_NAME_INVALID", "campaign name must contain 1–100 characters")
	}
	if draft.StartsAt.IsZero() || !draft.StartsAt.Before(draft.EndsAt) {
		return CampaignDraft{}, infraerrors.BadRequest("CAMPAIGN_WINDOW_INVALID", "campaign end must be later than its start")
	}
	draft.StartsAt = draft.StartsAt.UTC()
	draft.EndsAt = draft.EndsAt.UTC()
	return draft, nil
}

func (c Campaign) enrollmentEnd() time.Time {
	if c.StoppedAt != nil && c.StoppedAt.Before(c.EndsAt) {
		return *c.StoppedAt
	}
	return c.EndsAt
}

func (c Campaign) statusAt(now time.Time) string {
	if c.PublishedAt == nil {
		return "draft"
	}
	end := c.enrollmentEnd()
	switch {
	case !end.After(c.StartsAt):
		return "ended"
	case now.Before(c.StartsAt):
		return "scheduled"
	case now.Before(end):
		return "active"
	case now.Before(end.Add(campaignRules[c.Type].registrationGrace)):
		return "settling"
	default:
		return "ended"
	}
}

type campaignRow interface {
	Scan(dest ...any) error
}

func scanCampaign(row campaignRow, now time.Time) (*Campaign, error) {
	var c Campaign
	if err := row.Scan(campaignScanTargets(&c)...); err != nil {
		return nil, err
	}
	c.Status = c.statusAt(now)
	return &c, nil
}

func campaignScanTargets(c *Campaign) []any {
	return []any{&c.ID, &c.Type, &c.Name, &c.StartsAt, &c.EndsAt, &c.PublishedAt, &c.StoppedAt}
}

func queryCampaign(ctx context.Context, client *dbent.Client, now time.Time, query string, args ...any) (*Campaign, error) {
	rows, err := client.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	c, err := scanCampaign(rows, now)
	if err != nil {
		return nil, err
	}
	return c, rows.Close()
}

func (s *CampaignService) List(ctx context.Context) ([]Campaign, error) {
	rows, err := s.client.QueryContext(ctx, "SELECT "+campaignColumns+" FROM secai_campaigns ORDER BY starts_at DESC, id DESC")
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	defer func() { _ = rows.Close() }()
	now := time.Now()
	result := make([]Campaign, 0)
	for rows.Next() {
		c, err := scanCampaign(rows, now)
		if err != nil {
			return nil, err
		}
		result = append(result, *c)
	}
	return result, rows.Err()
}

func (s *CampaignService) Create(ctx context.Context, draft CampaignDraft) (*Campaign, error) {
	draft, err := validateCampaignDraft(draft)
	if err != nil {
		return nil, err
	}
	return queryCampaign(ctx, s.client, time.Now(),
		"INSERT INTO secai_campaigns (type, name, starts_at, ends_at) VALUES ($1, $2, $3, $4) RETURNING "+campaignColumns,
		draft.Type, draft.Name, draft.StartsAt, draft.EndsAt)
}

func (s *CampaignService) UpdateDraft(ctx context.Context, id int64, draft CampaignDraft) (*Campaign, error) {
	draft, err := validateCampaignDraft(draft)
	if err != nil {
		return nil, err
	}
	c, err := queryCampaign(ctx, s.client, time.Now(), "UPDATE secai_campaigns SET type=$2, name=$3, starts_at=$4, ends_at=$5 "+
		"WHERE id=$1 AND published_at IS NULL RETURNING "+campaignColumns, id, draft.Type, draft.Name, draft.StartsAt, draft.EndsAt)
	if err != nil || c != nil {
		return c, err
	}
	return nil, s.campaignStateError(ctx, id, ErrCampaignNotDraft)
}

func (s *CampaignService) campaignStateError(ctx context.Context, id int64, stateError error) error {
	c, err := queryCampaign(ctx, s.client, time.Now(), "SELECT "+campaignColumns+" FROM secai_campaigns WHERE id=$1", id)
	if err != nil {
		return err
	}
	if c == nil {
		return ErrCampaignNotFound
	}
	return stateError
}

func (s *CampaignService) Publish(ctx context.Context, id int64) (*Campaign, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	c, err := queryCampaign(ctx, client, time.Now(), "SELECT "+campaignColumns+" FROM secai_campaigns WHERE id=$1 FOR UPDATE", id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrCampaignNotFound
	}
	if c.PublishedAt != nil {
		return nil, ErrCampaignNotDraft
	}
	if _, err = client.ExecContext(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended('secai-campaign-publish:' || $1, 0))", c.Type); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	startsAt := c.StartsAt
	if startsAt.Before(now) {
		startsAt = now
	}
	if !startsAt.Before(c.EndsAt) {
		return nil, infraerrors.BadRequest("CAMPAIGN_WINDOW_INVALID", "campaign end must be in the future when published")
	}
	overlap, err := queryCampaign(ctx, client, now, "SELECT "+campaignColumns+`
		FROM secai_campaigns
		WHERE type=$1 AND published_at IS NOT NULL
		    AND starts_at < $3
		    AND LEAST(ends_at, COALESCE(stopped_at, ends_at)) > GREATEST(starts_at, $2)
		LIMIT 1`, c.Type, startsAt, c.EndsAt)
	if err != nil {
		return nil, err
	}
	if overlap != nil {
		return nil, ErrCampaignWindowBusy
	}
	published, err := queryCampaign(ctx, client, now,
		"UPDATE secai_campaigns SET published_at=$2, starts_at=$3 WHERE id=$1 RETURNING "+campaignColumns,
		id, now, startsAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return published, nil
}

func (s *CampaignService) End(ctx context.Context, id int64) (*Campaign, error) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	c, err := queryCampaign(ctx, s.client, now, "UPDATE secai_campaigns SET stopped_at=$2 "+
		"WHERE id=$1 AND published_at IS NOT NULL AND stopped_at IS NULL AND ends_at > $2 RETURNING "+campaignColumns, id, now)
	if err != nil || c != nil {
		return c, err
	}
	return nil, s.campaignStateError(ctx, id, ErrCampaignNotOpen)
}
