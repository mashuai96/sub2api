package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/tidwall/gjson"
)

type openAIRequestAnalysisKey struct{}

type openAIAnalysisEntry struct {
	kind   uint8
	key    [32]byte
	digest [32]byte
	items  [][32]byte
	valid  bool
}

// Only pure results live here, never bodies, credentials or authorization grants.
// Content hashes also invalidate results when a caller mutates an existing slice.
type openAIRequestAnalysis struct {
	mu      sync.Mutex
	entries []openAIAnalysisEntry
	closed  bool
}

func WithOpenAIRequestAnalysis(ctx context.Context) (context.Context, func()) {
	cache := &openAIRequestAnalysis{}
	return context.WithValue(ctx, openAIRequestAnalysisKey{}, cache), func() {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		cache.closed = true
		cache.entries = nil
	}
}

func openAIAnalysisFrom(ctx context.Context) *openAIRequestAnalysis {
	if ctx == nil {
		return nil
	}
	cache, _ := ctx.Value(openAIRequestAnalysisKey{}).(*openAIRequestAnalysis)
	return cache
}

func (c *openAIRequestAnalysis) get(kind uint8, key [32]byte) (openAIAnalysisEntry, bool) {
	if c == nil {
		return openAIAnalysisEntry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.entries {
		if entry.kind == kind && entry.key == key {
			entry.items = append([][32]byte(nil), entry.items...)
			return entry, true
		}
	}
	return openAIAnalysisEntry{}, false
}

func (c *openAIRequestAnalysis) put(entry openAIAnalysisEntry) {
	if c == nil || len(entry.items) > 4096 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	entry.items = append([][32]byte(nil), entry.items...)
	if len(c.entries) == 12 {
		copy(c.entries, c.entries[1:])
		c.entries = c.entries[:11]
	}
	c.entries = append(c.entries, entry)
}

func openAIAnalysisInputKey(body []byte) [32]byte {
	input := parseRawJSONView(body).Get("input")
	if input.Index >= 0 && input.Index+len(input.Raw) <= len(body) {
		return sha256.Sum256(body[input.Index : input.Index+len(input.Raw)])
	}
	return sha256.Sum256([]byte(input.Raw))
}

func cachedOpenAIAnalysisInputKey(ctx context.Context, body []byte) [32]byte {
	cache := openAIAnalysisFrom(ctx)
	key := sha256.Sum256(body)
	if entry, ok := cache.get(4, key); ok {
		requesttiming.BodyWork(ctx, "input_shape_hit", 0)
		return entry.digest
	}
	inputKey := openAIAnalysisInputKey(body)
	cache.put(openAIAnalysisEntry{kind: 4, key: key, digest: inputKey})
	requesttiming.BodyWork(ctx, "input_shape_compute", int64(len(body)))
	return inputKey
}

func cachedOpenAIInputDigest(ctx context.Context, body []byte) [32]byte {
	defer requesttiming.Observe(ctx, "history_input_digest")()
	cache := openAIAnalysisFrom(ctx)
	if cache == nil || len(body) < 64<<10 {
		return openAIAgentRecoveryInputDigest(body)
	}
	key := cachedOpenAIAnalysisInputKey(ctx, body)
	if entry, ok := cache.get(1, key); ok {
		requesttiming.BodyWork(ctx, "input_digest_hit", 0)
		return entry.digest
	}
	digest := openAIAgentRecoveryInputDigest(body)
	requesttiming.BodyWork(ctx, "input_digest_compute", int64(len(body)))
	cache.put(openAIAnalysisEntry{kind: 1, key: key, digest: digest})
	return digest
}

func cachedOpenAIItemDigests(ctx context.Context, body []byte) [][32]byte {
	defer requesttiming.Observe(ctx, "history_item_digests")()
	if !bytes.Contains(body, []byte("agent_message")) && !bytes.Contains(body, []byte(`\u`)) {
		return nil
	}
	cache := openAIAnalysisFrom(ctx)
	if cache == nil || len(body) < 64<<10 {
		return openAIAgentRecoveryItemDigests(body)
	}
	key := cachedOpenAIAnalysisInputKey(ctx, body)
	if entry, ok := cache.get(2, key); ok {
		requesttiming.BodyWork(ctx, "item_digest_hit", 0)
		return entry.items
	}
	items := openAIAgentRecoveryItemDigests(body)
	requesttiming.BodyWork(ctx, "item_digest_compute", int64(len(body)))
	cache.put(openAIAnalysisEntry{kind: 2, key: key, items: items})
	return items
}

func cachedOpenAIUnambiguous(ctx context.Context, body []byte) bool {
	defer requesttiming.Observe(ctx, "history_json_validate")()
	cache := openAIAnalysisFrom(ctx)
	if cache == nil || len(body) < 64<<10 {
		return openAIEncryptedJSONUnambiguous(body)
	}
	key := sha256.Sum256(body)
	if entry, ok := cache.get(3, key); ok {
		requesttiming.BodyWork(ctx, "json_validate_hit", 0)
		return entry.valid
	}
	valid := openAIUnambiguousJSONView(body)
	requesttiming.BodyWork(ctx, "json_validate_compute", int64(len(body)))
	cache.put(openAIAnalysisEntry{kind: 3, key: key, valid: valid})
	return valid
}

// Validate syntax with encoding/json, then inspect only object keys. Unlike
// Decoder.Token this does not allocate decoded copies of large string values.
func openAIUnambiguousJSONView(body []byte) bool {
	if !json.Valid(body) {
		return false
	}
	var visit func(gjson.Result, int) bool
	visit = func(value gjson.Result, depth int) bool {
		if depth > 128 {
			return false
		}
		if value.IsObject() {
			keys := make(map[string]struct{})
			valid := true
			value.ForEach(func(key, child gjson.Result) bool {
				name := key.String()
				// Match encoding/json's replacement of invalid UTF-8 and surrogates.
				if strings.Contains(key.Raw, `\`) || !utf8.ValidString(key.Raw) {
					if err := json.Unmarshal([]byte(key.Raw), &name); err != nil {
						valid = false
						return false
					}
				}
				if _, duplicate := keys[name]; duplicate {
					valid = false
					return false
				}
				keys[name] = struct{}{}
				valid = visit(child, depth+1)
				return valid
			})
			return valid
		}
		if value.IsArray() {
			valid := true
			value.ForEach(func(_, child gjson.Result) bool {
				valid = visit(child, depth+1)
				return valid
			})
			return valid
		}
		return true
	}
	return visit(parseRawJSONView(body), 0)
}

func cachedOpenAIReasoningMetadata(ctx context.Context, body []byte, oauth bool) ([]byte, error) {
	cache := openAIAnalysisFrom(ctx)
	if cache == nil || len(body) < 64<<10 {
		return normalizeOpenAIReasoningMetadataView(body, oauth)
	}
	kind := uint8(6)
	if oauth {
		kind++
	}
	key := sha256.Sum256(body)
	if _, ok := cache.get(kind, key); ok {
		requesttiming.BodyWork(ctx, "reasoning_noop_hit", 0)
		return body, nil
	}
	projected, err := normalizeOpenAIReasoningMetadataView(body, oauth)
	if err == nil && bytes.Equal(projected, body) {
		cache.put(openAIAnalysisEntry{kind: kind, key: key})
	}
	return projected, err
}

func cachedOpenAIControlsDigest(ctx context.Context, body []byte) [32]byte {
	defer requesttiming.Observe(ctx, "history_controls_digest")()
	cache := openAIAnalysisFrom(ctx)
	if cache == nil || len(body) < 64<<10 {
		return openAI409ControlsDigest(body)
	}
	key := sha256.Sum256(body)
	if entry, ok := cache.get(8, key); ok {
		requesttiming.BodyWork(ctx, "controls_digest_hit", 0)
		return entry.digest
	}
	digest := openAI409ControlsDigest(body)
	cache.put(openAIAnalysisEntry{kind: 8, key: key, digest: digest})
	requesttiming.BodyWork(ctx, "controls_digest_compute", int64(len(body)))
	return digest
}

// Each GetBody call receives its own cursor over the exact constructed payload.
// Replacing GetBody in a later adapter automatically disables the borrowed path.
type openAIReplayReader struct {
	*bytes.Reader
	data []byte
}

func (r *openAIReplayReader) Close() error { return nil }

func bindOpenAIReplayBody(req *http.Request, body []byte) {
	req.GetBody = func() (io.ReadCloser, error) {
		return &openAIReplayReader{Reader: bytes.NewReader(body), data: body}, nil
	}
}

func readOpenAIReplayBody(ctx context.Context, req *http.Request) ([]byte, error) {
	defer requesttiming.Observe(ctx, "history_wire_body_read")()
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if req == nil || req.GetBody == nil {
		return nil, errors.New("request body is not replayable")
	}
	reader, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	if reader == nil {
		return nil, errors.New("request body reader is missing")
	}
	defer func() { _ = reader.Close() }()
	if known, ok := reader.(*openAIReplayReader); ok {
		requesttiming.BodyWork(ctx, "wire_body_borrow", int64(len(known.data)))
		return known.data, nil
	}
	body, err := io.ReadAll(reader)
	requesttiming.BodyWork(ctx, "wire_body_copy", int64(len(body)))
	return body, err
}

func ObserveOpenAIPayloadShape(ctx context.Context, body []byte) {
	if len(body) < 1<<20 || requesttiming.From(ctx) == nil {
		return
	}
	defer requesttiming.Observe(ctx, "payload_shape")()
	shape := requesttiming.PayloadShape{Bytes: int64(len(body))}
	view := parseRawJSONView(body)
	shape.ToolSchemaBytes = int64(len(view.Get("tools").Raw))
	input := view.Get("input")
	if !input.IsArray() {
		shape.OtherInputBytes = int64(len(input.Raw))
	}
	visit := func(_, item gjson.Result) bool {
		shape.InputItems++
		size := int64(len(item.Raw))
		switch item.Get("type").String() {
		case "function_call_output", "custom_tool_call_output":
			shape.ToolResultBytes += size
		case "function_call", "custom_tool_call":
			shape.ToolCallBytes += size
		case "reasoning":
			shape.ReasoningBytes += size
		case "agent_message":
			shape.OpaqueBytes += size
		case "message", "":
			shape.MessageBytes += size
		default:
			shape.OtherInputBytes += size
		}
		content := item.Get("content")
		if content.IsArray() {
			content.ForEach(func(_, part gjson.Result) bool {
				switch part.Get("type").String() {
				case "input_image", "input_file", "input_audio", "image_url", "file", "audio":
					shape.AttachmentCount++
					shape.AttachmentBytes += int64(len(part.Raw))
				}
				return true
			})
		}
		return true
	}
	if input.IsArray() {
		input.ForEach(visit)
	}
	requesttiming.SetPayloadShape(ctx, shape)
}
