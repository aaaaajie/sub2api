package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GatewayHandler) pinnedOpenAIModels(c *gin.Context, group *service.Group) {
	if c.Request.Context().Err() != nil {
		return
	}
	if h.openAIGatewayService == nil {
		writeOpenAIModelsError(c, http.StatusInternalServerError, "api_error", "OpenAI model discovery is not configured")
		return
	}
	response, account, err := h.openAIGatewayService.FetchPinnedOpenAIModelsList(
		c.Request.Context(), group, h.maxAccountSwitches, "",
	)
	if c.Request.Context().Err() != nil {
		return
	}
	if err != nil {
		if errors.Is(err, service.ErrNoPinnedCodexModelsAccounts) {
			writeOpenAIModelsError(c, http.StatusServiceUnavailable, "upstream_error", "No available OpenAI model discovery accounts")
			return
		}
		writeOpenAIModelsError(c, infraerrors.Code(err), "upstream_error", infraerrors.Message(err))
		return
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	writeCatalog(c, response, "data", "id", nil, nil)
}

func writeOpenAIModelsError(c *gin.Context, status int, errorType, message string) {
	c.JSON(status, gin.H{"error": gin.H{"type": errorType, "message": message}})
}

// Apply public IDs after alias selection. Keep upstream metadata and shared caches intact.
func publicModelNames(body []byte, list, key string) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(envelope[list], &entries); err != nil {
		return nil, err
	}
	changed := false
	for _, entry := range entries {
		var id string
		if err := json.Unmarshal(entry[key], &id); err != nil || id == "" {
			return nil, fmt.Errorf("invalid model %s", key)
		}
		if string(entry["display_name"]) != string(entry[key]) {
			entry["display_name"] = entry[key]
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	envelope[list] = encoded
	return json.Marshal(envelope)
}

func writeCatalog(c *gin.Context, manifest *service.OpenAIModelsResponse, list, key string, gateway *service.OpenAIGatewayService, group *service.Group) {
	body, err := publicModelNames(manifest.Body, list, key)
	if err != nil {
		writeOpenAIModelsError(c, http.StatusBadGateway, "upstream_error", "Invalid model catalogue")
		return
	}
	if c.Param("model") != "" {
		writeRetrievedModel(c, body)
		return
	}
	etag := service.CodexModelsManifestETag(body)
	if gateway != nil && group != nil {
		served := *manifest
		served.Body = body
		served.ETag = etag
		gateway.RecordCodexModelsManifestETag(group.ID, &served)
	}
	c.Header("ETag", etag)
	if service.CodexModelsManifestETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		c.Writer.WriteHeaderNow()
		return
	}
	c.Data(http.StatusOK, "application/json", body)
}

func writeModelsListResponse(c *gin.Context, models any) {
	body, err := json.Marshal(gin.H{"object": "list", "data": models})
	if err != nil {
		writeOpenAIModelsError(c, http.StatusInternalServerError, "api_error", "Failed to encode model catalogue")
		return
	}
	writeCatalog(c, &service.OpenAIModelsResponse{Body: body}, "data", "id", nil, nil)
}

func writeRetrievedModel(c *gin.Context, body []byte) {
	var catalog struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		writeOpenAIModelsError(c, http.StatusBadGateway, "upstream_error", "Invalid model catalogue")
		return
	}
	modelID := c.Param("model")
	for _, raw := range catalog.Data {
		var model map[string]json.RawMessage
		if err := json.Unmarshal(raw, &model); err != nil {
			writeOpenAIModelsError(c, http.StatusBadGateway, "upstream_error", "Invalid model catalogue entry")
			return
		}
		var id string
		if err := json.Unmarshal(model["id"], &id); err != nil {
			writeOpenAIModelsError(c, http.StatusBadGateway, "upstream_error", "Invalid model catalogue ID")
			return
		}
		if id == modelID {
			c.Data(http.StatusOK, "application/json", raw)
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
		"type": "invalid_request_error", "code": "model_not_found", "param": "model",
		"message": fmt.Sprintf("Model %q does not exist or is not available for this group", modelID),
	}})
}
