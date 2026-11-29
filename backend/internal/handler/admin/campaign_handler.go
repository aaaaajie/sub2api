package admin

import (
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type CampaignHandler struct {
	campaigns *service.CampaignService
}

func NewCampaignHandler(campaigns *service.CampaignService) *CampaignHandler {
	return &CampaignHandler{campaigns: campaigns}
}

func (h *CampaignHandler) RequireAdminSession(c *gin.Context) {
	role, _ := middleware.GetUserRoleFromContext(c)
	if c.GetString("auth_method") != service.AuditAuthMethodJWT || role != service.RoleAdmin {
		response.Forbidden(c, "Campaign management requires an administrator session.")
		c.Abort()
		return
	}
	c.Next()
}

func (h *CampaignHandler) List(c *gin.Context) {
	items, err := h.campaigns.List(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, items)
}

func (h *CampaignHandler) Create(c *gin.Context) {
	draft, ok := bindCampaignDraft(c)
	if !ok {
		return
	}
	item, err := h.campaigns.Create(c.Request.Context(), draft)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"campaign_id": item.ID})
	response.Created(c, item)
}

func (h *CampaignHandler) UpdateDraft(c *gin.Context) {
	id, ok := campaignID(c)
	if !ok {
		return
	}
	draft, ok := bindCampaignDraft(c)
	if !ok {
		return
	}
	item, err := h.campaigns.UpdateDraft(c.Request.Context(), id, draft)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"campaign_id": id})
	response.Success(c, item)
}

func (h *CampaignHandler) Publish(c *gin.Context) {
	id, ok := campaignID(c)
	if !ok {
		return
	}
	item, err := h.campaigns.Publish(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"campaign_id": id})
	response.Success(c, item)
}

func (h *CampaignHandler) End(c *gin.Context) {
	id, ok := campaignID(c)
	if !ok {
		return
	}
	item, err := h.campaigns.End(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	middleware.SetAuditExtra(c, map[string]any{"campaign_id": id})
	response.Success(c, item)
}

func (h *CampaignHandler) ListRewards(c *gin.Context) {
	id, ok := campaignID(c)
	if !ok {
		return
	}
	var orderID int64
	if raw, exists := c.GetQuery("order_id"); exists {
		var err error
		orderID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || orderID <= 0 {
			response.BadRequest(c, "Invalid order ID.")
			return
		}
	}
	page, pageSize := response.ParsePagination(c)
	pageSize = min(pageSize, 100)
	items, total, err := h.campaigns.ListRewards(c.Request.Context(), id, orderID, page, pageSize)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func campaignID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid campaign ID.")
		return 0, false
	}
	return id, true
}

func bindCampaignDraft(c *gin.Context) (service.CampaignDraft, bool) {
	var draft service.CampaignDraft
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&draft); err != nil {
		response.BadRequest(c, "Invalid campaign parameters.")
		return draft, false
	}
	return draft, true
}
