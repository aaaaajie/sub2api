package handler

import (
	"context"
	"errors"

	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var (
	errSubscriptionConcurrency = errors.New("subscription concurrency limit reached; please retry after an active request finishes")
	errSubscriptionInactive    = errors.New("an active subscription is required for this group")
)

func (h *ConcurrencyHelper) acquireSubscriptionRequestSlot(ctx context.Context, key *service.APIKey, sub *service.UserSubscription) (*service.AcquireResult, error) {
	if key == nil || key.Group == nil || !key.Group.IsSubscriptionType() || key.Group.SubscriptionConcurrency <= 0 {
		return nil, nil
	}
	if sub == nil || sub.UserID != key.UserID || sub.GroupID != key.Group.ID || !sub.IsActive() {
		return nil, errSubscriptionInactive
	}
	if h == nil || h.concurrencyService == nil {
		return nil, errors.New("subscription concurrency service is unavailable")
	}
	result, err := h.concurrencyService.AcquireSubscriptionSlot(ctx, sub.UserID, sub.GroupID, key.Group.SubscriptionConcurrency)
	if err != nil {
		return nil, err
	}
	if !result.Acquired {
		return nil, errSubscriptionConcurrency
	}
	return result, nil
}

func (h *ConcurrencyHelper) holdSubscriptionRequestSlot(c *gin.Context) (func(), error) {
	key, _ := middleware.GetAPIKeyFromContext(c)
	sub, _ := middleware.GetSubscriptionFromContext(c)
	slot, err := h.acquireSubscriptionRequestSlot(c.Request.Context(), key, sub)
	if err != nil || slot == nil {
		return nil, err
	}
	c.Request = c.Request.WithContext(slot.Context)
	return slot.ReleaseFunc, nil
}

func (h *ConcurrencyHelper) tryAcquireSubscriptionTurnSlot(
	ctx context.Context, cancelConnection context.CancelCauseFunc, key *service.APIKey, sub *service.UserSubscription,
	userID int64, userConcurrency int,
) (func(), bool, error) {
	subscriptionSlot, err := h.acquireSubscriptionRequestSlot(ctx, key, sub)
	if err != nil {
		return nil, false, err
	}
	userRelease, acquired, err := h.TryAcquireUserSlotForAPIKey(ctx, userID, userConcurrency, key.ID)
	if subscriptionSlot == nil {
		return userRelease, acquired, err
	}
	if err != nil || !acquired {
		subscriptionSlot.ReleaseFunc()
		return nil, acquired, err
	}
	stop := context.AfterFunc(subscriptionSlot.Context, func() {
		if errors.Is(context.Cause(subscriptionSlot.Context), service.ErrSubscriptionSlotLost) {
			cancelConnection(service.ErrSubscriptionSlotLost)
		}
	})
	return func() {
		stop()
		subscriptionSlot.ReleaseFunc()
		userRelease()
	}, true, nil
}
