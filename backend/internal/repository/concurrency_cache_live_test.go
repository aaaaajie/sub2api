package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestLiveLeaseReplacesRegularSlotsAndCountsTowardLimits(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	regular := NewConcurrencyCache(client, 15, 900)
	live, ok := regular.(service.LiveConcurrencyCache)
	require.True(t, ok)
	ctx := context.Background()

	accountAcquired, err := regular.AcquireAccountSlot(ctx, 10, 1, "regular-account")
	require.NoError(t, err)
	require.True(t, accountAcquired)
	userAcquired, err := regular.AcquireUserSlot(ctx, 20, 1, "regular-user")
	require.NoError(t, err)
	require.True(t, userAcquired)

	acquired, err := live.AcquireLiveLease(ctx, 10, 1, 20, 1, 30, "live-lease", true)
	require.NoError(t, err)
	require.True(t, acquired)
	require.NoError(t, regular.ReleaseAccountSlot(ctx, 10, "regular-account"))
	require.NoError(t, regular.ReleaseUserSlot(ctx, 20, "regular-user"))

	accountCount, err := regular.GetAccountConcurrency(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, accountCount)
	userCount, err := regular.GetUserConcurrency(ctx, 20)
	require.NoError(t, err)
	require.Equal(t, 1, userCount)
	accountAcquired, err = regular.AcquireAccountSlot(ctx, 10, 1, "ordinary-blocked")
	require.NoError(t, err)
	require.False(t, accountAcquired)

	refreshed, err := live.RefreshLiveLease(ctx, 10, 20, 30, "live-lease")
	require.NoError(t, err)
	require.True(t, refreshed)
	require.NoError(t, live.ReleaseLiveLease(ctx, 10, 20, 30, "live-lease"))
	accountAcquired, err = regular.AcquireAccountSlot(ctx, 10, 1, "ordinary-allowed")
	require.NoError(t, err)
	require.True(t, accountAcquired)
}

func TestLiveLeaseExpiresWithoutRefresh(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	regular := NewConcurrencyCache(client, 15, 900)
	live, ok := regular.(service.LiveConcurrencyCache)
	require.True(t, ok)
	ctx := context.Background()

	acquired, err := live.AcquireLiveLease(ctx, 10, 1, 20, 1, 30, "expired-live", false)
	require.NoError(t, err)
	require.True(t, acquired)

	redisServer.FastForward(61 * time.Second)
	acquired, err = regular.AcquireAccountSlot(ctx, 10, 1, "ordinary-after-expiry")
	require.NoError(t, err)
	require.True(t, acquired)
	refreshed, err := live.RefreshLiveLease(ctx, 10, 20, 30, "expired-live")
	require.NoError(t, err)
	require.False(t, refreshed)
}

func TestSubscriptionSlotScopesByUserAndGroup(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	firstInstance := service.NewConcurrencyService(NewConcurrencyCache(client, 15, 900))
	secondInstance := service.NewConcurrencyService(NewConcurrencyCache(client, 15, 900))
	ctx := context.Background()

	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	first, err := firstInstance.AcquireSubscriptionSlot(requestCtx, 10, 20, 1)
	require.NoError(t, err)
	require.True(t, first.Acquired)
	t.Cleanup(first.ReleaseFunc)

	blocked, err := secondInstance.AcquireSubscriptionSlot(ctx, 10, 20, 1)
	require.NoError(t, err)
	require.False(t, blocked.Acquired)

	otherGroup, err := secondInstance.AcquireSubscriptionSlot(ctx, 10, 21, 1)
	require.NoError(t, err)
	require.True(t, otherGroup.Acquired)
	t.Cleanup(otherGroup.ReleaseFunc)

	otherUser, err := secondInstance.AcquireSubscriptionSlot(ctx, 11, 20, 1)
	require.NoError(t, err)
	require.True(t, otherUser.Acquired)
	t.Cleanup(otherUser.ReleaseFunc)

	cancel()
	require.Eventually(t, func() bool {
		return !redisServer.Exists(subscriptionSlotKey(10, 20))
	}, time.Second, time.Millisecond)
	second, err := secondInstance.AcquireSubscriptionSlot(ctx, 10, 20, 1)
	require.NoError(t, err)
	require.True(t, second.Acquired)
	t.Cleanup(second.ReleaseFunc)
	first.ReleaseFunc()
	blocked, err = firstInstance.AcquireSubscriptionSlot(ctx, 10, 20, 1)
	require.NoError(t, err)
	require.False(t, blocked.Acquired, "a repeated release must keep the newer slot occupied")
}

func TestSubscriptionSlotRefreshExtendsLeaseWithoutRecreatingExpiredLease(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := NewConcurrencyCache(client, 15, 900).(service.SubscriptionSlotCache)
	ctx := context.Background()
	const leaseTTL = service.SubscriptionSlotTTLSeconds * time.Second
	start := time.Now()
	redisServer.SetTime(start)

	acquired, err := cache.AcquireSubscriptionSlot(ctx, 10, 20, 1, "first")
	require.NoError(t, err)
	require.True(t, acquired)
	redisServer.SetTime(start.Add(leaseTTL / 2))
	redisServer.FastForward(leaseTTL / 2)
	refreshed, err := cache.RefreshSubscriptionSlot(ctx, 10, 20, "first")
	require.NoError(t, err)
	require.True(t, refreshed)

	redisServer.SetTime(start.Add(leaseTTL + time.Second))
	redisServer.FastForward(leaseTTL/2 + time.Second)
	acquired, err = cache.AcquireSubscriptionSlot(ctx, 10, 20, 1, "second")
	require.NoError(t, err)
	require.False(t, acquired, "the refresh must keep an active request past its original expiry")

	redisServer.FastForward(leaseTTL / 2)
	refreshed, err = cache.RefreshSubscriptionSlot(ctx, 10, 20, "first")
	require.NoError(t, err)
	require.False(t, refreshed)
	acquired, err = cache.AcquireSubscriptionSlot(ctx, 10, 20, 1, "second")
	require.NoError(t, err)
	require.True(t, acquired)
}
