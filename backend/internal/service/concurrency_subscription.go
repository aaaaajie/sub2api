package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

// SubscriptionSlotCache stores request leases shared by all keys a user has in a group.
type SubscriptionSlotCache interface {
	AcquireSubscriptionSlot(ctx context.Context, userID, groupID int64, maxConcurrency int, leaseID string) (bool, error)
	RefreshSubscriptionSlot(ctx context.Context, userID, groupID int64, leaseID string) (bool, error)
	ReleaseSubscriptionSlot(ctx context.Context, userID, groupID int64, leaseID string) error
}

const (
	SubscriptionSlotTTLSeconds      = 60
	subscriptionSlotTTL             = SubscriptionSlotTTLSeconds * time.Second
	subscriptionSlotRefreshInterval = 20 * time.Second
	subscriptionSlotOperationTO     = 2 * time.Second
)

var ErrSubscriptionSlotLost = errors.New("subscription concurrency slot lost")

// AcquireSubscriptionSlot reserves one active request for a user in a subscription group.
// Forward using the returned Context so loss of the lease stops upstream work.
func (s *ConcurrencyService) AcquireSubscriptionSlot(ctx context.Context, userID, groupID int64, maxConcurrency int) (*AcquireResult, error) {
	if maxConcurrency <= 0 {
		return &AcquireResult{Acquired: true, ReleaseFunc: func() {}}, nil
	}
	if s == nil || userID <= 0 || groupID <= 0 {
		return nil, errors.New("subscription concurrency cache is unavailable")
	}
	cache, ok := s.cache.(SubscriptionSlotCache)
	if !ok {
		return nil, errors.New("subscription concurrency cache is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	leaseID := generateRequestID()
	release := func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), subscriptionSlotOperationTO)
		defer cancel()
		if err := cache.ReleaseSubscriptionSlot(releaseCtx, userID, groupID, leaseID); err != nil {
			logger.L().Warn("subscription_slot_release_failed", zap.Int64("user_id", userID), zap.Int64("group_id", groupID), zap.Error(err))
		}
	}
	acquireCtx, stopAcquire := context.WithTimeout(context.WithoutCancel(ctx), subscriptionSlotOperationTO)
	acquiredAt := time.Now()
	acquired, err := cache.AcquireSubscriptionSlot(acquireCtx, userID, groupID, maxConcurrency, leaseID)
	stopAcquire()
	if err != nil {
		// A Redis timeout can occur after admission has been written.
		release()
		return nil, err
	}
	if !acquired {
		return &AcquireResult{}, nil
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}

	leaseCtx, cancel := context.WithCancelCause(ctx)
	refreshDone := make(chan struct{})
	go func() {
		defer close(refreshDone)
		refreshSubscriptionSlot(leaseCtx, cancel, cache, userID, groupID, leaseID, acquiredAt)
	}()
	var releaseOnce sync.Once
	releaseSlot := func() {
		releaseOnce.Do(func() {
			cancel(nil)
			<-refreshDone
			release()
		})
	}
	stopOnCancel := context.AfterFunc(ctx, releaseSlot)
	return &AcquireResult{
		Acquired: true,
		Context:  leaseCtx,
		ReleaseFunc: func() {
			stopOnCancel()
			releaseSlot()
		},
	}, nil
}

func refreshSubscriptionSlot(ctx context.Context, cancel context.CancelCauseFunc, cache SubscriptionSlotCache, userID, groupID int64, leaseID string, lastConfirmedAt time.Time) {
	ticker := time.NewTicker(subscriptionSlotRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refreshCtx, stopRefresh := context.WithTimeout(ctx, subscriptionSlotOperationTO)
			started := time.Now()
			owned, err := cache.RefreshSubscriptionSlot(refreshCtx, userID, groupID, leaseID)
			stopRefresh()
			if err == nil && owned {
				lastConfirmedAt = started
				continue
			}
			// Stop before expiration if there is no time left for another refresh.
			if err == nil || time.Since(lastConfirmedAt)+subscriptionSlotRefreshInterval+subscriptionSlotOperationTO >= subscriptionSlotTTL {
				cancel(ErrSubscriptionSlotLost)
				logger.L().Warn("subscription_slot_lost", zap.Int64("user_id", userID), zap.Int64("group_id", groupID), zap.Error(err))
				return
			}
		}
	}
}
