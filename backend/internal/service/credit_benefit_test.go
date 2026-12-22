//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestCreditBenefitBeijingMidnight(t *testing.T) {
	before := time.Date(2026, 12, 31, 15, 59, 59, 0, time.UTC)
	reset := before.Add(time.Second)
	require.Equal(t, "2026-12-31", creditDay(before))
	require.Equal(t, "2027-01-01", creditDay(reset))
	require.Equal(t, "2027-01-01T00:00:00+08:00", nextCreditDay(before).Format(time.RFC3339))
	require.True(t, nextCreditDay(reset).Equal(reset.Add(24*time.Hour)))
}

func TestCreditBenefitModelAdmissionAndBilling(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{}
	cfg.Billing.MinimumBalanceReserve = .01
	cache := &balanceEligibilityCacheStub{}
	svc := NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	group := int64(6)
	key := &APIKey{
		ID: 3, UserID: 1, GroupID: &group, User: &User{ID: 1},
		credit: &CreditSnapshot{Day: "2026-12-31", UserID: 1, GroupID: group,
			Grants: []CreditGrant{{CreditBenefit: CreditBenefit{ID: 2, DailyUSD: 1, Models: []string{"sol"}}, Remaining: .03}}},
	}
	require.True(t, key.HasCreditCandidate())
	require.Zero(t, key.ModelCredit())
	match := key.ForCreditModel("sol")
	unmatched := key.ForCreditModel("sol-plus")
	require.Equal(t, .03, match.ModelCredit())
	require.Empty(t, key.credit.Model)
	require.NoError(t, svc.CheckTurnBalance(ctx, match))
	require.ErrorIs(t, svc.CheckTurnBalance(ctx, unmatched), ErrInsufficientBalance)
	cache.balance = 1
	require.ErrorIs(t, svc.CheckTurnBalance(ctx, unmatched), ErrInsufficientBalance)
	cache.balance = -.01
	require.ErrorIs(t, svc.CheckTurnBalance(ctx, match), ErrInsufficientBalance)
	cache.balance = 0
	debt := key.ForCreditModel("sol")
	debt.credit.Balance = -.05
	require.False(t, debt.HasCreditCandidate())
	require.ErrorIs(t, svc.CheckTurnBalance(ctx, debt), ErrInsufficientBalance)
	other := *match
	other.GroupID = new(int64)
	require.Zero(t, other.ModelCredit())
	other = *match
	other.UserID++
	require.Zero(t, other.ModelCredit())

	p := &postUsageBillingParams{
		APIKey: match, User: match.User, Account: &Account{ID: 9},
		Cost: &CostBreakdown{TotalCost: .40, ActualCost: .08},
	}
	log := &UsageLog{Model: "upstream-model"}
	cmd := buildUsageBillingCommand("request", log, p)
	require.Equal(t, .08, cmd.BalanceCost)
	require.Same(t, match.credit, cmd.Credit)
	require.Equal(t, "sol", cmd.Credit.Model)
	p.APIKey = unmatched
	require.Nil(t, buildUsageBillingCommand("unmatched", log, p).Credit)
	p.APIKey = match
	p.IsSubscriptionBill = true
	p.Subscription = &UserSubscription{ID: 2}
	sub := buildUsageBillingCommand("sub", log, p)
	require.Nil(t, sub.Credit)
	require.Zero(t, sub.BalanceCost)
	require.Equal(t, .08, sub.SubscriptionCost)
}
