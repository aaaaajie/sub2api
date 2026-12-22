//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCreditBenefitSettlement(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	db := integrationDB
	svc := service.NewCreditService(db)
	repo := NewUsageBillingRepository(client, db)
	user := mustCreateUser(t, client, &service.User{Balance: 1})
	other := mustCreateUser(t, client, &service.User{})
	group := mustCreateGroup(t, client, &service.Group{Name: uuid.NewString(), RateMultiplier: 1})
	g := group.ID
	b := service.CreditBenefit{Name: "All", GroupIDs: []int64{g}, DailyUSD: .08, Enabled: true}
	general, err := svc.Save(ctx, 0, b)
	require.NoError(t, err)
	b.Models = []string{"sol"}
	b.DailyUSD = .02
	b.Name = "Sol"
	special, err := svc.Save(ctx, 0, b)
	require.NoError(t, err)
	require.Error(t, svc.SetMembers(ctx, special, []int64{user.ID, -1}, true))
	members, err := svc.Members(ctx, special)
	require.NoError(t, err)
	require.Empty(t, members)
	for _, id := range []int64{general, special} {
		require.NoError(t, svc.SetMembers(ctx, id, []int64{user.ID, other.ID}, true))
	}
	read := func(uid int64, model string) service.CreditOverview {
		out, e := svc.Overview(ctx, uid, g, model)
		require.NoError(t, e)
		return out
	}
	info := read(user.ID, "sol")
	require.Len(t, info.Grants, 2)
	require.Equal(t, special, info.Grants[0].ID)
	require.Equal(t, .10, info.Remaining)
	require.Equal(t, .08, read(user.ID, "other").Remaining)
	day := info.ResetAt.Add(-time.Second).Format(time.DateOnly)
	keys := []int64{}
	for range 2 {
		key := mustCreateApiKey(t, client, &service.APIKey{UserID: user.ID, Key: "sk-test-" + uuid.NewString(), Name: "credit", Quota: 1})
		keys = append(keys, key.ID)
	}
	request := func(index int) *service.UsageBillingCommand {
		return &service.UsageBillingCommand{RequestID: uuid.NewString(), APIKeyID: keys[index], UserID: user.ID, Model: "sol", BalanceCost: .08, APIKeyQuotaCost: .08,
			Credit: &service.CreditSnapshot{UserID: user.ID, GroupID: g, Day: day, Grants: info.Grants, Model: "sol"}}
	}
	cmds := []*service.UsageBillingCommand{request(0), request(1)}
	var wg sync.WaitGroup
	var results [2]*service.UsageBillingApplyResult
	var errs [2]error
	for i := range cmds {
		wg.Go(func() { results[i], errs[i] = repo.Apply(ctx, cmds[i]) })
	}
	wg.Wait()
	for _, e := range errs {
		require.NoError(t, e)
	}
	require.InDelta(t, .10, results[0].CreditCost+results[1].CreditCost, 1e-10)
	require.Equal(t, .94, read(user.ID, "sol").Balance)
	require.Zero(t, read(user.ID, "sol").Remaining)
	require.Equal(t, .10, read(other.ID, "sol").Remaining)
	logRepo := &usageLogRepository{sql: db}
	logs := make([]service.UsageLog, 2)
	for i, cmd := range cmds {
		logs[i] = service.UsageLog{RequestID: cmd.RequestID, UserID: user.ID, APIKeyID: cmd.APIKeyID, ActualCost: .08}
		var quota float64
		require.NoError(t, db.QueryRow("SELECT quota_used FROM api_keys WHERE id=$1", cmd.APIKeyID).Scan(&quota))
		require.Equal(t, .08, quota)
	}
	require.NoError(t, logRepo.loadCreditDeductions(ctx, logs))
	require.InDelta(t, .06, logs[0].ChargedBalance()+logs[1].ChargedBalance(), 1e-10)
	require.NoError(t, svc.SetMembers(ctx, general, []int64{user.ID}, false))
	require.NoError(t, svc.SetMembers(ctx, general, []int64{user.ID}, true))
	require.Zero(t, read(user.ID, "sol").Remaining)
	// A delayed settlement belongs to the earlier day. A retry must not apply twice.
	late1, late2 := request(0), request(1)
	late1.Credit.Day = "2020-01-01"
	late2.Credit.Day = late1.Credit.Day
	batch, err := repo.ApplyBatch(ctx, []*service.UsageBillingCommand{cmds[0], late1, late2})
	require.NoError(t, err)
	require.False(t, batch[0].Result.Applied)
	require.Equal(t, .08, batch[1].Result.CreditCost)
	require.Equal(t, .02, batch[2].Result.CreditCost)
	require.Equal(t, .08, late2.BalanceCost)
	require.Equal(t, .88, read(user.ID, "sol").Balance)
	retry, err := repo.Apply(ctx, late1)
	require.NoError(t, err)
	require.False(t, retry.Applied)
	b.DailyUSD = .05
	_, err = svc.Save(ctx, special, b)
	require.NoError(t, err)
	require.Equal(t, .03, read(user.ID, "sol").Remaining)
	_, err = db.Exec("UPDATE users SET balance=0 WHERE id=$1", user.ID)
	require.NoError(t, err)
	debt := request(0)
	debt.Credit.Grants = read(user.ID, "sol").Grants
	_, err = repo.Apply(ctx, debt)
	require.NoError(t, err)
	require.Equal(t, -.05, read(user.ID, "sol").Balance)
	b.DailyUSD = 1
	_, err = svc.Save(ctx, special, b)
	require.NoError(t, err)
	info = read(user.ID, "sol")
	require.Equal(t, "debt", info.PausedReason)
	require.Zero(t, info.Available)
	require.Equal(t, .95, info.Remaining)
	_, err = db.Exec("UPDATE users SET balance=balance+.05 WHERE id=$1", user.ID)
	require.NoError(t, err)
	require.Equal(t, .95, read(user.ID, "sol").Available)

	// An admitted request keeps the original grant and limit. New requests
	// lose access immediately. Re-enabling cannot reset usage for the day.
	admitted := request(0)
	admitted.Credit.Grants = read(user.ID, "sol").Grants
	b.Enabled = false
	_, err = svc.Save(ctx, special, b)
	require.NoError(t, err)
	require.Zero(t, read(user.ID, "sol").Remaining)
	require.NoError(t, svc.SetMembers(ctx, special, []int64{user.ID}, false))
	res, err := repo.Apply(ctx, admitted)
	require.NoError(t, err)
	require.Equal(t, .08, res.CreditCost)
	b.Enabled = true
	expired := time.Now().Add(-time.Hour)
	b.ExpiresAt = &expired
	_, err = svc.Save(ctx, special, b)
	require.NoError(t, err)
	require.NoError(t, svc.SetMembers(ctx, special, []int64{user.ID}, true))
	require.Zero(t, read(user.ID, "sol").Remaining)
	b.ExpiresAt = nil
	_, err = svc.Save(ctx, special, b)
	require.NoError(t, err)
	require.Equal(t, .87, read(user.ID, "sol").Remaining)
}
