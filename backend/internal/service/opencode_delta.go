package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// A false handled flag means no inference was submitted. Once a frame is
// written we must not start a second inference on an ambiguous disconnect.
func (s *OpenAIGatewayService) forwardOpenCodeDelta(ctx context.Context, c *gin.Context, a *Account, key openCodeScope, body []byte, original, billing, model string, start time.Time) (*OpenAIForwardResult, bool, error) {
	slot := s.openCodeDelta.take(key)
	if slot == nil {
		return nil, false, nil
	}
	keep := false
	defer func() { s.openCodeDelta.finish(key, slot, keep) }()
	if slot.conn != nil && (!slot.conn.tryAcquire() || slot.conn.readerLoopClosedByPeer()) {
		slot.conn.abort()
		slot.conn = nil
		slot.checkpoint = openCodeCheckpoint{}
	}

	prepared, err := sjson.SetBytes(body, "model", model)
	if err != nil {
		return nil, true, err
	}
	prepared, err = s.applyOpenAIFastPolicyToBody(ctx, a, model, prepared)
	if err != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(err, &blocked) {
			writeOpenAIFastPolicyBlockedResponse(c, blocked)
		}
		return nil, true, err
	}
	prepared, mapping, err := adaptOpenAIResponsesClientTools(prepared)
	if err != nil {
		return nil, false, nil
	}
	if len(prepared) >= openCodeFrameBudget {
		return nil, false, nil
	}
	frame, next, delta, err := slot.checkpoint.frame(prepared)
	if err != nil || len(frame) >= openCodeFrameBudget {
		return nil, false, nil
	}
	if slot.conn == nil {
		slot.conn, err = s.dialOpenCodeDelta(ctx, a, key)
		if err != nil {
			if ctx.Err() != nil {
				return nil, true, ctx.Err()
			}
			slog.Warn("opencode_ws_handshake_failed", "account_id", a.ID)
			return nil, false, nil
		}
		if !slot.conn.tryAcquire() {
			return nil, false, nil
		}
	}
	SetActualOpenAIUpstreamEndpoint(c, openAIResponsesUpstreamEndpoint)
	SetOpsUpstreamModel(c, model)
	started := time.Now()
	err = slot.conn.writeJSONWithTimeout(ctx, json.RawMessage(frame), 60*time.Second)
	var first []byte
	if err == nil {
		first, err = slot.conn.readMessageWithContextTimeout(ctx, 90*time.Second)
	}
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		if ctx.Err() == nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadGateway, "upstream_error", "OpenCode connection interrupted")
		}
		return nil, true, fmt.Errorf("OpenCode turn interrupted: %w", err)
	}
	if gjson.GetBytes(first, "type").String() == "error" {
		status := int(gjson.GetBytes(first, "error.status").Int())
		if status < 400 || status > 599 {
			status = openAIWSErrorHTTPStatus(first)
		}
		resp := &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(first))}
		result, err := s.handleErrorResponse(ctx, resp, c, a, body, billing)
		return result, true, err
	}

	// Use the same stream processor as HTTP Responses (usage, model mapping,
	// first-token accounting, terminal checks and client tool restoration).
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader := &openCodeEventReader{ctx: streamCtx, cancel: cancel, conn: slot.conn, first: first}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: reader}
	if hasOpenAIResponsesClientToolMapping(mapping) {
		limit := s.cfg.Gateway.MaxLineSize
		if limit <= 0 {
			limit = defaultMaxLineSize
		}
		resp.Body = newResponsesClientToolStreamBody(resp.Body, mapping, limit, s.cfg)
	}
	defer resp.Body.Close()
	effort := extractOpenAIReasoningEffortFromBody(prepared, model, billing, original)
	effort = ApplyThinkingEnabledFallback(effort, prepared, model)
	value := ""
	if effort != nil {
		value = *effort
	}
	stream, err := s.handleStreamingResponseWithReasoning(ctx, resp, c, a, start, original, model, value)
	if err != nil {
		// Never let an ambiguous stream reset cause the handler to submit a
		// second inference through another account.
		var retry *UpstreamFailoverError
		if errors.As(err, &retry) {
			if !c.Writer.Written() && ctx.Err() == nil {
				writeOpenAIResponsesFallbackError(c, http.StatusBadGateway, "upstream_error", "OpenCode stream interrupted")
			}
			return nil, true, errors.New("OpenCode stream interrupted after submission")
		}
		return nil, true, err
	}
	if stream == nil || stream.usage == nil {
		return nil, true, errors.New("OpenCode response missing usage")
	}
	if done := reader.completed.Load(); done != nil && ctx.Err() == nil && next.complete(*done) && next.id == stream.responseID {
		slot.checkpoint = next
		slot.conn.release()
		keep = true
	}
	result := &OpenAIForwardResult{
		RequestID: stream.responseID, ResponseID: stream.responseID, Usage: *stream.usage,
		Model: original, BillingModel: billing, UpstreamModel: model,
		UpstreamResponseModel: observedUpstreamResponseModel(c), UpstreamResponseModelConflict: observedUpstreamResponseModelConflict(c),
		UpstreamResponseServiceTier: observedUpstreamResponseServiceTier(c),
		ServiceTier:                 resolvedOpenAIUpstreamServiceTier(c, extractOpenAIServiceTierFromBody(prepared)),
		ReasoningEffort:             effort, Stream: true, OpenAIWSMode: true, Duration: time.Since(start), FirstTokenMs: stream.firstTokenMs,
	}
	stampOpenAIResponsesUpstreamEndpoint(c, result)
	var firstToken any
	if stream.firstTokenMs != nil {
		firstToken = *stream.firstTokenMs
	}
	slog.Info("opencode_ws_turn", "account_id", a.ID, "delta", delta, "checkpoint", keep, "full_bytes", len(prepared), "frame_bytes", len(frame), "first_token_ms", firstToken, "duration_ms", result.Duration.Milliseconds())
	return result, true, nil
}

type openCodeEventReader struct {
	ctx       context.Context
	cancel    context.CancelFunc
	conn      *openAIWSConn
	first     []byte
	pending   bytes.Buffer
	terminal  bool
	completed atomic.Pointer[[]byte]
}

func (r *openCodeEventReader) Close() error { r.cancel(); return nil }
func (r *openCodeEventReader) Read(p []byte) (int, error) {
	for r.pending.Len() == 0 {
		if r.terminal {
			return 0, io.EOF
		}
		event := r.first
		r.first = nil
		if event == nil {
			var err error
			event, err = r.conn.readMessageWithContextTimeout(r.ctx, 90*time.Second)
			if err != nil {
				return 0, err
			}
		}
		kind := gjson.GetBytes(event, "type").String()
		if kind == "keepalive" {
			r.pending.WriteString(": keepalive\n\n")
			break
		}
		r.terminal = isOpenAIWSTerminalEvent(kind) || kind == "error"
		if kind == "response.completed" {
			r.completed.Store(&event)
		}
		r.pending.WriteString("data: ")
		if err := json.Compact(&r.pending, event); err != nil {
			return 0, err
		}
		r.pending.WriteString("\n\n")
	}
	return r.pending.Read(p)
}
