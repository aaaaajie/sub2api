package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type CreditHandler struct {
	credits *service.CreditService
	groups  service.GroupRepository
	users   service.UserRepository
}

func NewCreditHandler(credits *service.CreditService, groups service.GroupRepository, users service.UserRepository) *CreditHandler {
	return &CreditHandler{credits, groups, users}
}

func (h *CreditHandler) Overview(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated.")
		return
	}
	ctx := c.Request.Context()
	var groupID int64
	model := strings.TrimSpace(c.Query("model"))
	if c.Query("group_id") != "" || model != "" {
		id, err := strconv.ParseInt(c.Query("group_id"), 10, 64)
		if err != nil || id <= 0 || model == "" {
			response.BadRequest(c, "Provide group_id and model together.")
			return
		}
		groupID = id
		group, err := h.groups.GetByID(ctx, id)
		if response.ErrorFrom(c, err) {
			return
		}
		user, err := h.users.GetByID(ctx, subject.UserID)
		if response.ErrorFrom(c, err) {
			return
		}
		if group == nil || !group.IsActive() || group.IsSubscriptionType() || !user.CanBindGroup(id, group.IsExclusive) || !group.ModelAllowlist.Allows(model) {
			response.Forbidden(c, "Group or model is unavailable for balance billing.")
			return
		}
	}
	data, err := h.credits.Overview(ctx, subject.UserID, groupID, model)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, data)
}

func (h *CreditHandler) RequireAdminSession(c *gin.Context) {
	role, _ := middleware.GetUserRoleFromContext(c)
	if c.GetString("auth_method") != service.AuditAuthMethodJWT || role != service.RoleAdmin {
		response.Forbidden(c, "An administrator session is required.")
		c.Abort()
		return
	}
	c.Next()
}

func (h *CreditHandler) List(c *gin.Context) {
	out, err := h.credits.List(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, out)
}

func creditID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid benefit ID.")
		return 0, false
	}
	return id, true
}

func (h *CreditHandler) Save(c *gin.Context) {
	var id int64
	if c.Request.Method == http.MethodPut {
		var ok bool
		id, ok = creditID(c)
		if !ok {
			return
		}
	}
	var b service.CreditBenefit
	if err := c.ShouldBindJSON(&b); err != nil {
		response.BadRequest(c, "Invalid benefit.")
		return
	}
	id, err := h.credits.Save(c.Request.Context(), id, b)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"benefit_id": id, "daily_usd": b.DailyUSD, "enabled": b.Enabled})
	response.Success(c, gin.H{"id": id})
}

func (h *CreditHandler) Members(c *gin.Context) {
	id, ok := creditID(c)
	if !ok {
		return
	}
	out, err := h.credits.Members(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, out)
}

func (h *CreditHandler) SetMembers(c *gin.Context) {
	id, ok := creditID(c)
	if !ok {
		return
	}
	var input struct {
		IDs    []int64 `json:"user_ids" binding:"required"`
		Active *bool   `json:"active" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid selection.")
		return
	}
	err := h.credits.SetMembers(c.Request.Context(), id, input.IDs, *input.Active)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"benefit_id": id, "user_ids": input.IDs, "active": *input.Active})
	response.Success(c, gin.H{"id": id})
}
