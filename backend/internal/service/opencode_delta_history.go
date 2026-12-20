package service

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"

	"github.com/tidwall/gjson"
)

// Retain only digests and the connection-local checkpoint ID. A valid prefix
// contains both the preceding input AND the exact answer the client replayed.
type openCodeCheckpoint struct {
	id                    string
	options               [32]byte
	inputHash, outputHash [32]byte
	inputs, outputs       int
}

func openCodeDigest(items []json.RawMessage, replay bool) [32]byte {
	h := sha256.New()
	for _, item := range items {
		if replay {
			item = openCodeReplayItem(item)
		}
		h.Write(item)
		h.Write([]byte{0})
	}
	return [32]byte(h.Sum(nil))
}

// Codex omits response-only bookkeeping when it serializes output as input.
// Keep all semantic fields including tool call IDs, arguments and image data.
func openCodeReplayItem(item []byte) []byte {
	var v map[string]any
	if decodeOpenAIJSONUseNumber(item, &v) != nil || v == nil {
		return item
	}
	if v["type"] == nil && v["role"] == "assistant" {
		v["type"] = "message"
	}
	switch v["type"] {
	case "message", "function_call", "reasoning":
		delete(v, "id")
		if v["status"] == "completed" {
			delete(v, "status")
		}
	}
	if v["type"] == "message" {
		parts, _ := v["content"].([]any)
		for _, part := range parts {
			obj, _ := part.(map[string]any)
			for _, field := range []string{"annotations", "logprobs"} {
				if x, ok := obj[field].([]any); (ok && len(x) == 0) || obj[field] == nil {
					delete(obj, field)
				}
			}
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return item
	}
	return b
}

func (p *openCodeCheckpoint) complete(event []byte) bool {
	response := gjson.GetBytes(event, "response")
	id := response.Get("id").String()
	output := response.Get("output")
	if id == "" || !output.IsArray() || len(output.Raw) > 8<<20 {
		return false
	}
	var items []json.RawMessage
	if json.Unmarshal([]byte(output.Raw), &items) != nil || len(items) == 0 {
		return false
	}
	p.outputHash = openCodeDigest(items, true)
	p.outputs = len(items)
	p.id = strings.Clone(id)
	return true
}

// Missing, edited, compacted or branched history starts a full turn. Send
// changed instructions/tools in a full frame so removals cannot be inherited.
func (p openCodeCheckpoint) frame(body []byte) ([]byte, openCodeCheckpoint, bool, error) {
	var fields map[string]json.RawMessage
	var next openCodeCheckpoint
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, next, false, err
	}
	input := fields["input"]
	// Hash exactly the array being sent. Reject oversized item counts before
	// building an index (including millions of tiny JSON values).
	array := gjson.Parse(openAIWSPayloadStringView(input))
	if !array.IsArray() {
		return nil, next, false, errors.New("expected array input")
	}
	var items []json.RawMessage
	array.ForEach(func(_, item gjson.Result) bool {
		items = append(items, openAIWSRawMessageFromResult(input, item))
		return len(items) <= 8192
	})
	if len(items) == 0 || len(items) > 8192 {
		return nil, next, false, errors.New("invalid OpenCode input count")
	}
	meta := fields["client_metadata"]
	for _, field := range []string{"input", "client_metadata", "previous_response_id", "stream", "stream_options", "store", "background"} {
		delete(fields, field)
	}
	fields["type"] = json.RawMessage(`"response.create"`)
	options, err := json.Marshal(fields)
	if err != nil {
		return nil, next, false, err
	}
	next.options = sha256.Sum256(options)
	next.inputHash = openCodeDigest(items, false)
	next.inputs = len(items)
	n := p.inputs + p.outputs
	delta := p.id != "" && p.outputs > 0 && next.options == p.options && len(items) > n &&
		openCodeDigest(items[:p.inputs], false) == p.inputHash &&
		openCodeDigest(items[p.inputs:n], true) == p.outputHash
	if delta {
		id, _ := json.Marshal(p.id)
		fields = map[string]json.RawMessage{"type": fields["type"], "previous_response_id": id}
		input, err = json.Marshal(items[n:])
		if err != nil {
			return nil, next, false, err
		}
	}
	fields["input"] = input
	if meta != nil {
		fields["client_metadata"] = meta
	}
	raw, err := json.Marshal(fields)
	return raw, next, delta, err
}
