package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dgraph-io/ristretto"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const (
	openCodeGoWS = "wss://opencode.ai/inference/go/openai/v1/responses"
	// Leave room under the upstream 32 MiB checkpoint limit for its 8 MiB output.
	openCodeFrameBudget = 24 << 20
	openCodeIdleTTL     = 2 * time.Minute
	openCodeMaxSessions = 8
)

type openCodeScope [32]byte

// Lossless image optimization also applies to HTTP. Only the explicit
// account/key pair may open a socket or submit incremental history.
func (s *OpenAIGatewayService) openCodeDeltaPilot(a *Account, key *APIKey) bool {
	return s.cfg != nil && a != nil && key != nil && a.ID > 0 && key.ID > 0 &&
		a.ID == s.cfg.Gateway.OpenCodeDeltaAccountID && key.ID == s.cfg.Gateway.OpenCodeDeltaAPIKeyID
}

func (s *OpenAIGatewayService) openCodeRequestScope(c *gin.Context, a *Account, model string, body []byte) (openCodeScope, bool) {
	var none openCodeScope
	if s.cfg == nil || c == nil || a == nil || !a.IsOpenCodeGoPlan() || a.Type != AccountTypeAPIKey ||
		a.ID <= 0 || model != "deepseek-v4.1-flash" ||
		isOpenAIResponsesCompactPath(c) || a.ProxyID != nil || len(a.GetHeaderOverrides()) != 0 {
		return none, false
	}
	key := getAPIKeyFromContext(c)
	if key == nil || key.UserID <= 0 || key.ID <= 0 {
		return none, false
	}
	if !s.openCodeDeltaPilot(a, key) && !bytes.Contains(body, []byte(openCodePNGPrefix)) {
		return none, false
	}
	base := strings.TrimRight(a.GetOpenAIBaseURL(), "/")
	if base != "https://opencode.ai/zen/go/v1" && base != "https://opencode.ai/inference/go/openai/v1" {
		return none, false
	}
	if a.GetOpenAIProtocolAPIKey() == "" {
		return none, false
	}
	for _, name := range []string{"previous_response_id", "conversation", "background", "type", "generate"} {
		if v := gjson.GetBytes(body, name); v.Exists() && v.Type != gjson.Null {
			return none, false
		}
	}
	session := resolveOpenCodeSessionID(c, nil, false, body)
	if session == "" {
		return none, false
	}
	// Include credential rotation and group reassignment in the connection boundary.
	b, _ := json.Marshal([]any{a.ID, key.UserID, key.ID, key.GroupID, session, model, sha256.Sum256([]byte(a.GetOpenAIProtocolAPIKey()))})
	return sha256.Sum256(b), true
}

// A socket belongs to exactly one history. Never lend a busy connection to
// another turn, even when two branches use the same client session header.
type openCodeDeltaPool struct {
	mu       sync.Mutex
	sessions map[openCodeScope]*openCodeSlot
	closed   bool
	images   *ristretto.Cache
	encoding bool
}
type openCodeSlot struct {
	conn       *openAIWSConn
	checkpoint openCodeCheckpoint
	idle       *time.Timer // nil while owned by a request
}

func (p *openCodeDeltaPool) take(key openCodeScope) *openCodeSlot {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if slot := p.sessions[key]; slot != nil {
		if slot.idle == nil || !slot.idle.Stop() {
			return nil
		}
		slot.idle = nil
		return slot
	}
	if len(p.sessions) >= openCodeMaxSessions {
		return nil
	}
	if p.sessions == nil {
		p.sessions = make(map[openCodeScope]*openCodeSlot)
	}
	slot := &openCodeSlot{}
	p.sessions[key] = slot
	return slot
}

func (p *openCodeDeltaPool) finish(key openCodeScope, slot *openCodeSlot, ok bool) {
	p.mu.Lock()
	if ok && !p.closed {
		slot.idle = time.AfterFunc(openCodeIdleTTL, func() { p.finish(key, slot, false) })
		p.mu.Unlock()
		return
	}
	delete(p.sessions, key)
	p.mu.Unlock()
	slot.conn.abort()
}

func (p *openCodeDeltaPool) close() {
	p.mu.Lock()
	p.closed = true
	var idle []*openAIWSConn
	for key, slot := range p.sessions {
		if slot.idle != nil && slot.idle.Stop() {
			delete(p.sessions, key)
			idle = append(idle, slot.conn)
		}
	}
	cache := p.images
	p.images = nil
	p.mu.Unlock()
	for _, conn := range idle {
		conn.abort()
	}
	if cache != nil {
		cache.Close()
	}
}

func (s *OpenAIGatewayService) dialOpenCodeDelta(ctx context.Context, a *Account, key openCodeScope) (*openAIWSConn, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+a.GetOpenAIProtocolAPIKey())
	headers.Set(openCodeSessionHeader, fmt.Sprintf("%x", key))
	conn, status, _, err := s.getOpenAIWSPassthroughDialer().Dial(ctx, openCodeGoWS, headers, "")
	if err != nil {
		return nil, fmt.Errorf("OpenCode Go WebSocket handshake failed (HTTP %d): %w", status, err)
	}
	return newOpenAIWSConn(uuid.NewString(), a.ID, conn, nil), nil
}
