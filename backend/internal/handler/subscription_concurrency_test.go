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
