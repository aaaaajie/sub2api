//go:build unit

package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCampaignRoutesRequireAdministratorSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name   string
		method string
		path   string
		auth   string
		role   string
		status int
	}{
		{"management key cannot read", "GET", "/campaigns", service.AuditAuthMethodAdminAPIKey, service.RoleAdmin, http.StatusForbidden},
		{"user session cannot publish", "POST", "/campaigns/5/publish", service.AuditAuthMethodJWT, "user", http.StatusForbidden},
		{"administrator session validates draft", "POST", "/campaigns", service.AuditAuthMethodJWT, service.RoleAdmin, http.StatusBadRequest},
		{"invalid campaign id", "PUT", "/campaigns/0", service.AuditAuthMethodJWT, service.RoleAdmin, http.StatusBadRequest},
		{"invalid order filter", "GET", "/campaigns/5/rewards?order_id=0", service.AuditAuthMethodJWT, service.RoleAdmin, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			group := router.Group("/admin", func(c *gin.Context) {
				c.Set("auth_method", tt.auth)
				c.Set(string(middleware.ContextKeyUserRole), tt.role)
			})
			registerCampaignRoutes(group, &handler.Handlers{
				Admin: &handler.AdminHandlers{Campaign: adminhandler.NewCampaignHandler(nil)},
			})
			req := httptest.NewRequest(tt.method, "/admin"+tt.path, strings.NewReader(`{"starts_at":"invalid date"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, tt.status, w.Code, w.Body.String())
		})
	}
}
