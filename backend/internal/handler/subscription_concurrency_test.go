package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionConcurrencySharesHTTPAndWebSocketSlots(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: db.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	concurrency := NewConcurrencyHelper(service.NewConcurrencyService(repository.NewConcurrencyCache(redisClient, 15, 0)), SSEPingFormatNone, 0)
	openAI := newOpenAIHandlerForPreviousResponseIDValidation(t, nil)
	openAI.concurrencyHelper = concurrency
	gateway := &GatewayHandler{concurrencyHelper: concurrency}

	group := &service.Group{ID: 20, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeSubscription, SubscriptionConcurrency: 1}
	keys := map[string]*service.APIKey{
		"first":  {ID: 1, UserID: 10, GroupID: &group.ID, Group: group, User: &service.User{ID: 10}},
		"second": {ID: 2, UserID: 10, GroupID: &group.ID, Group: group, User: &service.User{ID: 10}},
		"other":  {ID: 3, UserID: 11, GroupID: &group.ID, Group: group, User: &service.User{ID: 11}},
	}

	active := make(chan struct{})
	router := gin.New()
	router.Use(func(c *gin.Context) {
		key := keys[c.GetHeader("Authorization")]
		expires := time.Now().Add(time.Hour)
		if c.GetHeader("X-Expired") == "true" {
			expires = time.Now().Add(-time.Hour)
		}
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 5})
		c.Set(string(middleware.ContextKeySubscription), &service.UserSubscription{
			UserID: key.UserID, GroupID: group.ID, Status: service.SubscriptionStatusActive, ExpiresAt: expires,
		})
	})
	router.POST("/chat/completions", func(c *gin.Context) {
		subject, _ := middleware.GetAuthSubjectFromContext(c)
		streamStarted := false
		release, err := concurrency.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, false, &streamStarted)
		if err != nil {
			gateway.handleConcurrencyError(c, err, "user", streamStarted)
			return
		}
		defer release()
		if c.GetHeader("X-Stream") != "true" {
			c.Status(http.StatusOK)
			return
		}
		c.SSEvent("delta", "stream started")
		close(active)
		<-c.Request.Context().Done()
	})
	router.GET("/models", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/responses", openAI.ResponsesWebSocket)

	perform := func(method, path, key string, expired bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", key)
		if expired {
			req.Header.Set("X-Expired", "true")
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	streamCtx, stopStream := context.WithCancel(ctx)
	defer stopStream()
	streamRequest := httptest.NewRequestWithContext(streamCtx, http.MethodPost, "/chat/completions", nil)
	streamRequest.Header.Set("Authorization", "first")
	streamRequest.Header.Set("X-Stream", "true")
	streamEnded := make(chan struct{})
	go func() {
		defer close(streamEnded)
		router.ServeHTTP(httptest.NewRecorder(), streamRequest)
	}()
	select {
	case <-active:
	case <-ctx.Done():
		t.Fatal("stream did not start")
	}
	blocked := perform(http.MethodPost, "/chat/completions", "second", false)
	require.Equal(t, http.StatusTooManyRequests, blocked.Code)
	require.Contains(t, blocked.Body.String(), "subscription_concurrency_limit")
	require.Equal(t, http.StatusOK, perform(http.MethodPost, "/chat/completions", "other", false).Code)
	require.Equal(t, http.StatusOK, perform(http.MethodGet, "/models", "second", false).Code)

	server := httptest.NewServer(router)
	defer server.Close()
	conn, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/responses", &coderws.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"second"}},
	})
	require.NoError(t, err)
	defer conn.CloseNow()
	require.NoError(t, conn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.4"}`)))
	_, _, err = conn.Read(ctx)
	require.Equal(t, coderws.StatusTryAgainLater, coderws.CloseStatus(err))
	require.ErrorContains(t, err, "subscription concurrency limit reached")

	stopStream()
	select {
	case <-streamEnded:
	case <-ctx.Done():
		t.Fatal("stream did not release its slot")
	}
	require.Equal(t, http.StatusOK, perform(http.MethodPost, "/chat/completions", "second", false).Code)
	require.Equal(t, http.StatusForbidden, perform(http.MethodPost, "/chat/completions", "second", true).Code)
}

func TestSubscriptionSlotHeldDuringNonStreamDrain(t *testing.T) {
	db := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: db.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	helper := NewConcurrencyHelper(service.NewConcurrencyService(repository.NewConcurrencyCache(client, 15, 0)), SSEPingFormatNone, 0)
	group := &service.Group{ID: 20, SubscriptionType: service.SubscriptionTypeSubscription, SubscriptionConcurrency: 1}
	sub := &service.UserSubscription{UserID: 10, GroupID: group.ID, Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}
	acquire := func(c *gin.Context, keyID int64) (func(), error) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: keyID, UserID: sub.UserID, Group: group})
		c.Set(string(middleware.ContextKeySubscription), sub)
		return helper.AcquireUserSlotWithWait(c, sub.UserID, 5, false, new(bool))
	}

	first, disconnect := newDrainTestContext(t)
	defer disconnect()
	slotCtx, tracker, cleanup := newDrainTestHandler(1800).prepareNonStreamDisconnectDrain(first, nil, false)
	defer cleanup()
	release, err := acquire(first, 1)
	require.NoError(t, err)
	release = wrapReleaseOnDone(slotCtx, release)
	defer release()
	disconnect()
	waitDisconnected(t, tracker)
	require.ErrorIs(t, first.Request.Context().Err(), context.Canceled)

	second, cancel := newDrainTestContext(t)
	defer cancel()
	_, err = acquire(second, 2)
	require.ErrorIs(t, err, errSubscriptionConcurrency)
	release()
	releaseSecond, err := acquire(second, 2)
	require.NoError(t, err)
	releaseSecond()
}

func TestOpenAIWSUserSlotWaitDoesNotReserveSubscriptionCapacity(t *testing.T) {
	db := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: db.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	slots := service.NewConcurrencyService(repository.NewConcurrencyCache(redisClient, 15, 0))
	handler := &OpenAIGatewayHandler{concurrencyHelper: NewConcurrencyHelper(slots, SSEPingFormatNone, 0)}
	subject := middleware.AuthSubject{UserID: 10, Concurrency: 1}
	group := &service.Group{ID: 20, SubscriptionType: service.SubscriptionTypeSubscription, SubscriptionConcurrency: 1}
	key := &service.APIKey{ID: 1, UserID: subject.UserID, GroupID: &group.ID, Group: group}
	subscription := &service.UserSubscription{
		UserID: subject.UserID, GroupID: group.ID, Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour),
	}

	deadline, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)

	activeUserSlot, err := slots.AcquireUserSlot(ctx, subject.UserID, subject.Concurrency)
	require.NoError(t, err)
	require.True(t, activeUserSlot.Acquired)
	releaseUser := wrapReleaseOnDone(ctx, activeUserSlot.ReleaseFunc)
	defer releaseUser()

	turnErr := make(chan error, 1)
	go func() {
		release, _, err := handler.acquireOpenAIWSUserSlot(ctx, subject, key, subscription, cancel)
		if release != nil {
			release()
		}
		turnErr <- err
	}()

	user := service.UserWithConcurrency{ID: subject.UserID, MaxConcurrency: subject.Concurrency}
	require.Eventually(t, func() bool {
		load, err := slots.GetUsersLoadBatch(ctx, []service.UserWithConcurrency{user})
		return err == nil && load[user.ID] != nil && load[user.ID].WaitingCount == 1
	}, time.Second, 10*time.Millisecond, "the WebSocket turn must wait for normal user concurrency")

	activeSubscriptionSlot, err := slots.AcquireSubscriptionSlot(ctx, subject.UserID, group.ID, 1)
	require.NoError(t, err)
	require.True(t, activeSubscriptionSlot.Acquired, "the waiting turn must leave subscription capacity available")
	defer activeSubscriptionSlot.ReleaseFunc()

	releaseUser()
	select {
	case err := <-turnErr:
		require.ErrorIs(t, err, errSubscriptionConcurrency)
	case <-ctx.Done():
		t.Fatal("queued turn did not check subscription concurrency")
	}

	load, err := slots.GetUsersLoadBatch(ctx, []service.UserWithConcurrency{user})
	require.NoError(t, err)
	require.NotNil(t, load[user.ID])
	require.Zero(t, load[user.ID].WaitingCount)
	require.Zero(t, load[user.ID].CurrentConcurrency, "subscription denial must release the ordinary user slot")
}
