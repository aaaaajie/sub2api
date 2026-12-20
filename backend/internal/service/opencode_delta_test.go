package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const deltaUser = `{"role":"user","content":"hello"}`
const deltaMessage = `{"id":"msg_a","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}`

func deltaRequest(items string) []byte {
	return []byte(`{"model":"deepseek-v4.1-flash","stream":true,"input":[` + items + `]}`)
}
func deltaContext(body []byte) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewReader(body))
	c.Request.Header.Set("X-OpenCode-Session", "pilot-test")
	c.Set("api_key", &APIKey{ID: 41, UserID: 19})
	return c
}
func deltaFixture() (*OpenAIGatewayService, *Account) {
	cfg := &config.Config{}
	cfg.Gateway.OpenCodeDeltaAccountID = 71
	cfg.Gateway.OpenCodeDeltaAPIKeyID = 41
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: &httpUpstreamRecorder{}}
	a := &Account{ID: 71, Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test", "base_url": DefaultOpenCodeGoBaseURL, "api_protocol": APIProtocolChatCompletions}}
	return svc, a
}

func TestOpenCodeDeltaHistory(t *testing.T) {
	var cp openCodeCheckpoint
	_, cp, d, err := cp.frame(deltaRequest(deltaUser))
	require.NoError(t, err)
	require.False(t, d)
	require.True(t, cp.complete([]byte(`{"response":{"id":"resp_0","output":[`+deltaMessage+`]}}`)))
	body := deltaRequest(deltaUser + `,{"role":"assistant","content":[{"type":"output_text","text":"hello"}]},` + deltaUser)
	raw, _, d, err := cp.frame(body)
	require.NoError(t, err)
	require.True(t, d)
	require.JSONEq(t, `{"type":"response.create","input":[`+deltaUser+`],"previous_response_id":"resp_0"}`, string(raw))
	for _, b := range []string{strings.Replace(string(body), "hello", "edited", 1), strings.Replace(string(body), `"text":"hello"`, `"text":"changed"`, 1), strings.Replace(string(body), `"stream"`, `"instructions":"changed","stream"`, 1), string(deltaRequest(deltaUser)), string(deltaRequest(deltaUser + "," + deltaMessage))} {
		raw, _, d, err := cp.frame([]byte(b))
		require.NoError(t, err)
		require.False(t, d)
		require.False(t, gjson.GetBytes(raw, "previous_response_id").Exists())
	}
}

func TestOpenCodeDeltaIsolation(t *testing.T) {
	svc, a := deltaFixture()
	defer svc.openCodeDelta.close()
	body := deltaRequest(deltaUser)
	c := deltaContext(body)
	scope := func() (openCodeScope, bool) { return svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body) }
	k, ok := scope()
	require.True(t, ok)
	slot := svc.openCodeDelta.take(k)
	require.NotNil(t, slot)
	require.Nil(t, svc.openCodeDelta.take(k))
	svc.openCodeDelta.finish(k, slot, false)
	c.Request.Header.Set("X-OpenCode-Session", "branch")
	other, ok := scope()
	require.True(t, ok)
	require.NotEqual(t, k, other)
	c.Request.Header.Set("X-OpenCode-Session", "pilot-test")
	getAPIKeyFromContext(c).UserID++
	other, ok = scope()
	require.True(t, ok)
	require.NotEqual(t, k, other)
	getAPIKeyFromContext(c).UserID--
	a.Credentials["api_key"] = "rotated"
	other, ok = scope()
	require.True(t, ok)
	require.NotEqual(t, k, other)
	getAPIKeyFromContext(c).ID++
	_, ok = scope()
	require.False(t, ok)
	getAPIKeyFromContext(c).ID--
	a.ID++
	_, ok = scope()
	require.False(t, ok)
	a.ID--
	c.Request.Header.Del("X-OpenCode-Session")
	_, ok = scope()
	require.False(t, ok)
}

func TestOpenCodeDeltaForward(t *testing.T) {
	svc, a := deltaFixture()
	defer svc.openCodeDelta.close()
	conn := &openAIWSCaptureConn{}
	dialer := &openAIWSCaptureDialer{conn: conn}
	svc.openaiWSPassthroughDialer = dialer
	for _, id := range []string{"resp_1", "resp_2"} {
		conn.events = append(conn.events, []byte(`{"type":"response.created","response":{"id":"`+id+`"}}`), []byte(`{"type":"response.output_text.delta","delta":"hello"}`), []byte(`{"type":"response.completed","response":{"id":"`+id+`","status":"completed","output":[`+deltaMessage+`],"usage":{"input_tokens":151,"input_tokens_details":{"cached_tokens":128},"output_tokens":12}}}`))
	}
	for _, items := range []string{deltaUser, deltaUser + "," + deltaMessage + "," + deltaUser} {
		body := deltaRequest(items)
		c := deltaContext(body)
		result, err := svc.Forward(context.Background(), c, a, body)
		require.NoError(t, err)
		require.True(t, result.OpenAIWSMode)
		require.Equal(t, 128, result.Usage.CacheReadInputTokens)
		require.Equal(t, 12, result.Usage.OutputTokens)
		require.NotNil(t, result.FirstTokenMs)
		require.Equal(t, 200, c.Writer.Status())
	}
	require.Equal(t, 1, dialer.DialCount())
	require.Len(t, conn.writes, 2)
	require.Equal(t, "resp_1", conn.lastWrite["previous_response_id"])
	require.Len(t, conn.lastWrite["input"], 1)
	// EOF after submission invalidates this socket. No second write or HTTP replay.
	body := deltaRequest(deltaUser)
	_, err := svc.Forward(context.Background(), deltaContext(body), a, body)
	require.Error(t, err)
	require.Len(t, conn.writes, 3)
	require.Empty(t, svc.openCodeDelta.sessions)
}

func TestOpenCodeDeltaImage(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 512, 384))
	for y := 0; y < 384; y++ {
		for x := 0; x < 512; x++ {
			im.SetRGBA(x, y, color.RGBA{byte(x), byte(y), byte(x * y), 255})
		}
	}
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, enc.Encode(&b, im))
	u := openCodePNGPrefix + base64.StdEncoding.EncodeToString(b.Bytes())
	img := `{"type":"input_image","image_url":"` + u + `"}`
	raw := deltaRequest(`{"role":"user","content":[` + img + `,{"type":"input_text","text":"` + u + `"}]},{"type":"function_call_output","output":[` + img + `]}`)
	var pool openCodeDeltaPool
	defer pool.close()
	out, ok := pool.optimizeImages(openCodeScope{}, raw)
	require.True(t, ok)
	require.True(t, json.Valid(out))
	require.Equal(t, u, gjson.GetBytes(out, "input.0.content.1.text").Str)
	require.Equal(t, 2, bytes.Count(out, []byte("data:image/webp;base64,")))
	pool.images.Wait()
	again, ok := pool.optimizeImages(openCodeScope{}, raw)
	require.True(t, ok)
	require.True(t, bytes.Equal(out, again))
	require.Nil(t, openCodeLosslessWebP([]byte("bad data")))
}

func TestOpenCodeDeltaToolBoundary(t *testing.T) {
	const tool = `{"type":"function_call","name":"view_image","call_id":"call_1","arguments":"{}"}`
	const result = `{"type":"function_call_output","call_id":"call_1","output":"done"}`
	_, p, _, err := (openCodeCheckpoint{}).frame(deltaRequest(deltaUser))
	require.NoError(t, err)
	require.True(t, p.complete([]byte(`{"response":{"id":"resp_tool","output":[`+tool+`]}}`)))
	for _, test := range []struct {
		call  string
		match bool
	}{
		{tool, true},
		{strings.Replace(tool, "call_1", "call_2", 1), false},
		{strings.Replace(tool, "view_image", "another", 1), false},
	} {
		raw, _, delta, err := p.frame(deltaRequest(strings.Join([]string{deltaUser, test.call, result}, ",")))
		require.NoError(t, err)
		require.Equal(t, test.match, delta)
		if delta {
			require.JSONEq(t, "["+result+"]", gjson.GetBytes(raw, "input").Raw)
		}
	}
}

func TestOpenCodeDeltaOffByDefault(t *testing.T) {
	svc, a := deltaFixture()
	body := deltaRequest(deltaUser)
	c := deltaContext(body)
	svc.cfg.Gateway.OpenCodeDeltaAccountID = 0
	_, ok := svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.False(t, ok)
	svc.cfg.Gateway.OpenCodeDeltaAccountID = a.ID
	svc.cfg.Gateway.OpenCodeDeltaAPIKeyID = 0
	_, ok = svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.False(t, ok)
	svc.cfg.Gateway.OpenCodeDeltaAPIKeyID = 41
	_, ok = svc.openCodeRequestScope(c, a, "other", body)
	require.False(t, ok)
	_, ok = svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", []byte(`{"previous_response_id":"r","input":[]}`))
	require.False(t, ok)
	a.Credentials["base_url"] = "https://other.example/v1"
	_, ok = svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.False(t, ok)
}

func TestOpenCodeDeltaHTTPToolImage(t *testing.T) {
	svc, a := deltaFixture()
	defer svc.openCodeDelta.close()
	a.ID++ // Same model and credential type, outside the WS pilot.
	svc.cfg.Security = rawChatCompletionsTestConfig().Security
	var raw bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, enc.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 480, 300))))
	u := openCodePNGPrefix + base64.StdEncoding.EncodeToString(raw.Bytes())
	body := deltaRequest(deltaUser + `,{"type":"function_call","name":"view_image","call_id":"call_1","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":[{"type":"input_image","image_url":"` + u + `"}]}`)
	c := deltaContext(body)
	upstream := newOKChatCompletionsUpstream("http_image", "data: "+deepSeekChatFallbackOKBody+"\n\ndata: [DONE]\n\n")
	upstream.resp.Header.Set("Content-Type", "text/event-stream")
	svc.httpUpstream = upstream
	dialer := &openAIWSCaptureDialer{conn: &openAIWSCaptureConn{}}
	svc.openaiWSPassthroughDialer = dialer
	result, err := svc.Forward(context.Background(), c, a, body)
	require.NoError(t, err)
	require.False(t, result.OpenAIWSMode)
	require.Zero(t, dialer.DialCount())
	require.Len(t, upstream.requests, 1)
	require.True(t, json.Valid(upstream.lastBody))
	require.Less(t, len(upstream.lastBody), 16<<10)
	require.Contains(t, string(upstream.lastBody), "data:image/webp;base64,")
	require.Equal(t, "call_1", gjson.GetBytes(upstream.lastBody, "messages.2.tool_call_id").Str)

	scope, ok := svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.True(t, ok)
	getAPIKeyFromContext(c).ID++
	other, ok := svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.True(t, ok)
	require.NotEqual(t, scope, other)
	a.Credentials["base_url"] = "https://other.example/v1"
	_, ok = svc.openCodeRequestScope(c, a, "deepseek-v4.1-flash", body)
	require.False(t, ok)
}
