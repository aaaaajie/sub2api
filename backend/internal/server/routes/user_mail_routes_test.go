//go:build unit

package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUserMailQueueRoutesDenyRestrictedAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{UserMail: adminhandler.NewUserMailHandler(nil)}}
	registerUserMailRoutes(router.Group("/api/v1/admin"), handlers)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/queue-status"},
		{http.MethodPost, "/resume"},
		{http.MethodPost, "/12cd11db-200e-4b35-9cec-189bb27a2e55/retry-failed"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			path := "/api/v1/admin/user-mail" + tc.path
			req := httptest.NewRequest(tc.method, path, nil)
			req = req.WithContext(adminaccess.WithPrincipal(req.Context(), &adminaccess.Principal{}))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, http.StatusForbidden, res.Code)
		})
	}
}
