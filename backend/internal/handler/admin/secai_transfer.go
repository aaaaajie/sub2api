package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Only the scoped key authenticated and authorized by AdminAuth may use this
// server-to-server endpoint. An interactive admin login is not a transfer key.
func readSecAIRequest(c *gin.Context, dst any) bool {
	c.Header("Cache-Control", "no-store")
	if adminaccess.RestrictedFromContext(c.Request.Context()) == nil {
		response.Forbidden(c, "scoped transfer key required")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "invalid transfer request")
		return false
	}
	return true
}

func (h *UserHandler) CheckSecAIRecipient(c *gin.Context) {
	var req struct {
		UserID int64  `json:"user_id"`
		Email  string `json:"email"`
	}
	if !readSecAIRequest(c, &req) {
		return
	}
	if req.UserID <= 0 || strings.TrimSpace(req.Email) == "" {
		response.BadRequest(c, "invalid recipient")
		return
	}
	matched, err := h.adminService.MatchSecAIRecipient(c.Request.Context(), req.UserID, req.Email)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"matched": matched})
}

func (h *UserHandler) CreditSecAITransfer(c *gin.Context) {
	var transfer service.SecAITransfer
	if !readSecAIRequest(c, &transfer) {
		return
	}
	if err := h.adminService.CreditSecAITransfer(c.Request.Context(), transfer); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, transfer)
}
