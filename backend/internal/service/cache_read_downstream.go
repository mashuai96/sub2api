package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// A projection belongs to one selected-account attempt. It contains no prompt,
// credential, or shared authorization state. Both wire usage and settlement use
// this frozen policy and the existing deterministic billing-event sample.
type cacheReadDownstreamProjection struct {
	mu                       sync.Mutex
	ctx                      context.Context
	accountID, keyID, userID int64
	policy                   CacheReadPolicy
	upstreamID               string
	ws                       bool
	sampleReady              bool
	eventID                  string
	sample                   float64
	last                     CacheReadTokenBuckets
	haveLast                 bool
	err                      error
	originalOverride         *CacheReadTokenBuckets
	beforeBilling            func(CacheReadTokenBuckets) CacheReadTokenBuckets
	claudeUsage              ClaudeUsage
	openaiUsage              OpenAIUsage
	eligible                 func([]byte) bool
}

type cacheReadDownstreamContextKey struct{}

func cacheReadResultNeedsCopy(account *Account, user *User, projection *cacheReadDownstreamProjection) bool {
	if projection != nil {
		return projection.policy.Enabled
	}
	return account != nil && user != nil && CacheReadPolicyFromExtra(account.Extra).AppliesToUser(user.ID)
}

func newCacheReadDownstreamProjection(ctx context.Context, c *gin.Context, account *Account) *cacheReadDownstreamProjection {
	if ctx == nil || c == nil || account == nil {
		return nil
	}
	key := getAPIKeyFromContext(c)
	if key == nil || key.User == nil {
		return nil
	}
	policy := CacheReadPolicyFromExtra(account.Extra)
	policy.Enabled = policy.AppliesToUser(key.User.ID)
	policy.ExemptUserIDs = append([]int64(nil), policy.ExemptUserIDs...)
	return &cacheReadDownstreamProjection{ctx: ctx, accountID: account.ID, keyID: key.ID,
		userID: key.User.ID, policy: policy}
}

func cacheReadProjectionFromContext(ctx context.Context) *cacheReadDownstreamProjection {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(cacheReadDownstreamContextKey{}).(*cacheReadDownstreamProjection)
	return p
}

func (p *cacheReadDownstreamProjection) identity(upstreamID string) {
	if p.sampleReady {
		return
	}
	if upstreamID != "" {
		p.upstreamID = upstreamID
	}
	p.eventID = cacheReadBillingEventID(p.ctx, p.upstreamID, p.ws, true)
	p.sample = cacheReadStableSample(p.accountID, p.keyID, p.eventID)
	p.sampleReady = true
}

func (p *cacheReadDownstreamProjection) billingIdentity(ctx context.Context, upstreamID string, ws bool, enabled bool) string {
	if p == nil {
		return cacheReadBillingEventID(ctx, upstreamID, ws, enabled)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.policy.Enabled {
		return cacheReadBillingEventID(ctx, upstreamID, ws, false)
	}
	p.ws = ws
	p.identity(upstreamID)
	return p.eventID
}

func (p *cacheReadDownstreamProjection) settle(account *Account, keyID, userID int64, eventID string,
	original UsageTokens, raw any, tokens *UsageTokens) (*CacheReadBillingAudit, error) {
	if p == nil {
		return applyCacheReadBilling(account, keyID, userID, eventID, original, raw, tokens)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.policy.Enabled {
		return nil, nil
	}
	// A disconnected downstream does not cancel settlement of consumed usage.
	if account == nil || p.accountID != account.ID || p.keyID != keyID || p.userID != userID {
		return nil, errors.New("cache usage projection settlement identity mismatch")
	}
	p.identity(eventID)
	before := cacheReadBuckets(*tokens)
	billed, selected, err := applyCacheReadSample(p.policy, cacheReadBuckets(original), before, p.sample)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	tokens.InputTokens, tokens.CacheReadTokens = billed.Input, billed.CacheRead
	tokens.ImageInputTokens, tokens.ImageCacheReadTokens = billed.ImageInput, billed.ImageCacheRead
	tokens.AudioInputTokens, tokens.AudioCacheReadTokens = billed.AudioInput, billed.AudioCacheRead
	return &CacheReadBillingAudit{Version: 1, EventID: eventID, Policy: p.policy, Sample: p.sample,
		SelectedValue: selected, OriginalUsage: encoded, Original: cacheReadBuckets(original), Before: before, Billed: billed}, nil
}

// Rewrite only protocol usage fields. OpenAI input/prompt totals include cached
// input; Anthropic's input_tokens is the exclusive, non-cached bucket.
func (p *cacheReadDownstreamProjection) rewrite(payload []byte, anthropic bool) ([]byte, error) {
	if p == nil || !p.policy.Enabled {
		return payload, nil
	}
	if p.eligible != nil && !p.eligible(payload) {
		return payload, nil
	}
	if !bytes.Contains(payload, []byte(`"usage"`)) && !bytes.Contains(payload, []byte(`"usageMetadata"`)) {
		return payload, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !gjson.ValidBytes(payload) {
		return nil, errors.New("invalid JSON in cache usage projection")
	}
	if path, usage := cacheReadNativeUsagePath(payload); path != "" {
		return p.rewriteGeminiUsage(payload, path, usage)
	}
	responseID := extractOpenAIResponseIDFromJSONBytes(payload)
	eventType := gjson.GetBytes(payload, "type").String()
	anthropicEvent := anthropic && (eventType == "message_start" || eventType == "message_delta")
	if anthropicEvent {
		parseSSEUsagePassthrough(string(payload), &p.claudeUsage)
	}
	if !anthropic {
		(*OpenAIGatewayService)(nil).parseSSEUsageBytesWithType(payload, eventType, &p.openaiUsage)
	}
	for _, path := range []string{"usage", "response.usage", "message.usage", "data.usage", "data.response.usage"} {
		u := gjson.GetBytes(payload, path)
		if !u.IsObject() {
			continue
		}
		if !anthropicEvent && !u.Get("input_tokens").Exists() && !u.Get("prompt_tokens").Exists() {
			// Anthropic message_delta usually contains only the final output count.
			if anthropic && p.haveLast && u.Get("output_tokens").Exists() {
				p.last.Output = int(u.Get("output_tokens").Int())
				var err error
				payload, err = writeCacheReadWireBuckets(payload, path, u, p.last, true)
				if err != nil {
					return nil, err
				}
			}
			continue
		}
		original := CacheReadTokenBuckets{}
		if anthropic {
			parsed := parseClaudeUsageFromResponseBody([]byte(`{"usage":` + u.Raw + `}`))
			if anthropicEvent {
				parsed = &p.claudeUsage
			}
			parsed.useCompactionBillingTop()
			original = CacheReadTokenBuckets{Input: parsed.InputTokens, Output: parsed.OutputTokens,
				CacheRead: parsed.CacheReadInputTokens, CacheWrite: parsed.CacheCreationInputTokens}
		} else {
			parsed, ok := openAIUsageFromGJSON(u)
			if !ok {
				continue
			}
			if openAIUsageHasTokens(&p.openaiUsage) {
				parsed = p.openaiUsage
			}
			if parsed.CacheReadInputTokens+parsed.CacheCreationInputTokens > parsed.InputTokens {
				return nil, errors.New("invalid upstream cache usage breakdown")
			}
			original = cacheReadBuckets(parsed.billingUsageTokens())
		}
		before := original
		if p.originalOverride != nil {
			original = *p.originalOverride
		}
		if p.beforeBilling != nil {
			before = p.beforeBilling(original)
		}
		p.identity(responseID)
		billed, _, err := applyCacheReadSample(p.policy, original, before, p.sample)
		if err != nil {
			return nil, err
		}
		payload, err = writeCacheReadWireBuckets(payload, path, u, billed, anthropic)
		if err != nil {
			return nil, err
		}
		if anthropic {
			payload, err = rewriteCacheReadIterations(payload, path, u, billed, p.policy, p.sample)
			if err != nil {
				return nil, err
			}
		}
		p.last, p.haveLast = billed, true
	}
	return payload, nil
}

func writeCacheReadWireBuckets(payload []byte, path string, u gjson.Result, billed CacheReadTokenBuckets, anthropic bool) ([]byte, error) {
	if err := validateCacheReadBuckets(billed); err != nil {
		return nil, err
	}
	input := billed.Input + billed.CacheRead + billed.CacheWrite
	output := billed.Output
	values := map[string]int{"total_tokens": input + output}
	if anthropic {
		values["input_tokens"] = billed.Input
		values["cache_read_input_tokens"] = billed.CacheRead
		values["cache_creation_input_tokens"] = billed.CacheWrite
		values["output_tokens"] = output
		if u.Get("prompt_tokens").Exists() {
			values["prompt_tokens"] = input
		}
		if u.Get("completion_tokens").Exists() {
			values["completion_tokens"] = output
		}
		if u.Get("prompt_cache_miss_tokens").Exists() {
			values["prompt_cache_miss_tokens"] = billed.Input
		}
		for _, field := range []string{"cached_tokens", "prompt_tokens_details.cached_tokens", "prompt_cache_hit_tokens"} {
			if u.Get(field).Exists() {
				values[field] = billed.CacheRead
			}
		}
	} else {
		if u.Get("input_tokens").Exists() {
			values["input_tokens"] = input
			values["input_tokens_details.cached_tokens"] = billed.CacheRead
		}
		if u.Get("prompt_tokens").Exists() {
			values["prompt_tokens"] = input
			values["prompt_tokens_details.cached_tokens"] = billed.CacheRead
		}
		if u.Get("output_tokens").Exists() {
			values["output_tokens"] = output
		}
		if u.Get("completion_tokens").Exists() {
			values["completion_tokens"] = output
		}
		for _, field := range []string{"cached_tokens", "cache_read_input_tokens", "cache_read_tokens", "prompt_cache_hit_tokens", "input_tokens_details.cached_tokens", "prompt_tokens_details.cached_tokens", "input_token_details.cached_tokens"} {
			if u.Get(field).Exists() {
				values[field] = billed.CacheRead
			}
		}
		if u.Get("prompt_cache_miss_tokens").Exists() {
			values["prompt_cache_miss_tokens"] = input - billed.CacheRead
		}
		for _, field := range []string{"input_tokens_details.cached_image_tokens", "prompt_tokens_details.cached_image_tokens", "input_tokens_details.cached_tokens_details.image_tokens", "prompt_tokens_details.cached_tokens_details.image_tokens", "input_token_details.cached_tokens_details.image_tokens"} {
			if u.Get(field).Exists() {
				values[field] = billed.ImageCacheRead
			}
		}
		for _, prefix := range []string{"input_tokens_details", "prompt_tokens_details", "input_token_details"} {
			if u.Get(prefix + ".cached_tokens_details.audio_tokens").Exists() {
				values[prefix+".cached_tokens_details.audio_tokens"] = billed.AudioCacheRead
			}
		}
		// Keep explicitly reported cached text/image components consistent with
		// the aggregate after applying the existing cache policy. Never add an
		// image/text split when the upstream did not supply it.
		for _, prefix := range []string{"input_tokens_details", "prompt_tokens_details", "input_token_details"} {
			if u.Get(prefix+".cached_tokens_details.text_tokens").Exists() && (u.Get(prefix+".cached_tokens_details.image_tokens").Exists() || u.Get(prefix+".cached_tokens_details.audio_tokens").Exists()) {
				values[prefix+".cached_tokens_details.text_tokens"] = billed.CacheRead - billed.ImageCacheRead - billed.AudioCacheRead
			}
		}
	}
	updated := []byte(u.Raw)
	for key, value := range values {
		if billed.ImageInputUnclassified > 0 && (strings.Contains(key, "cached_tokens_details.") || strings.HasSuffix(key, ".cached_image_tokens")) {
			continue
		}
		var err error
		updated, err = sjson.SetBytes(updated, key, value)
		if err != nil {
			return nil, err
		}
	}
	if !anthropic && billed.ImageInputUnclassified > 0 {
		// A contradictory zero is not a measured image/text split. Keep the
		// aggregate counters and total images; raw provider details stay in audit.
		for _, prefix := range []string{"input_tokens_details", "prompt_tokens_details", "input_token_details"} {
			for _, field := range []string{"cached_image_tokens", "cached_tokens_details.image_tokens", "cached_tokens_details.text_tokens"} {
				var err error
				updated, err = sjson.DeleteBytes(updated, prefix+"."+field)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return sjson.SetRawBytes(payload, path, updated)
}

type cacheReadUsageWriter struct {
	gin.ResponseWriter
	projection *cacheReadDownstreamProjection
	anthropic  bool
	pending    []byte
	err        error
}

func beginCacheReadUsageProjection(ctx context.Context, c *gin.Context, account *Account) (context.Context, *cacheReadDownstreamProjection, func() error) {
	if cacheReadProjectionFromContext(ctx) != nil {
		return ctx, nil, func() error { return nil }
	}
	p := newCacheReadDownstreamProjection(ctx, c, account)
	if p == nil {
		return ctx, nil, func() error { return nil }
	}
	ctx = context.WithValue(ctx, cacheReadDownstreamContextKey{}, p)
	if !p.policy.Enabled {
		return ctx, p, func() error { return nil }
	}
	previous := c.Writer
	w := &cacheReadUsageWriter{ResponseWriter: previous, projection: p,
		anthropic: strings.Contains(c.Request.URL.Path, "/messages")}
	c.Writer = w
	return ctx, p, func() error {
		defer func() { c.Writer = previous }()
		if len(w.pending) > 0 && w.err == nil {
			w.err = w.emit(w.pending)
			w.pending = nil
		}
		p.err = w.err
		p.beforeBilling = nil
		p.eligible = nil
		return w.err
	}
}

func rememberCacheReadOriginal(ctx context.Context, original CacheReadTokenBuckets) {
	if p := cacheReadProjectionFromContext(ctx); p != nil {
		p.mu.Lock()
		p.originalOverride = &original
		p.mu.Unlock()
	}
}

func configureClaudeCacheReadProjection(p *cacheReadDownstreamProjection, ctx context.Context, c *gin.Context, account *Account) {
	if p == nil {
		return
	}
	p.beforeBilling = func(original CacheReadTokenBuckets) CacheReadTokenBuckets {
		result := &ForwardResult{Usage: ClaudeUsage{InputTokens: original.Input, OutputTokens: original.Output,
			CacheReadInputTokens: original.CacheRead, CacheCreationInputTokens: original.CacheWrite}}
		attachClaudeCodeMimicInjection(c, account, result)
		deductClaudeCodeMimicUsage(result)
		current := original
		current.Input, current.Output = result.Usage.InputTokens, result.Usage.OutputTokens
		current.CacheRead, current.CacheWrite = result.Usage.CacheReadInputTokens, result.Usage.CacheCreationInputTokens
		if IsForceCacheBilling(ctx) {
			current.CacheRead += current.Input
			current.Input = 0
			current.ImageCacheRead += current.ImageInput
			current.ImageInput = 0
			current.AudioCacheRead += current.AudioInput
			current.AudioInput = 0
		}
		return current
	}
}

func configureCacheReadBillingMode(p *cacheReadDownstreamProjection, pricing *ResolvedPricing) {
	if p == nil || pricing == nil {
		return
	}
	if pricing.Mode != "" && pricing.Mode != BillingModeToken {
		p.policy.Enabled = false
	}
}

func (s *OpenAIGatewayService) configureCacheReadProjection(p *cacheReadDownstreamProjection, ctx context.Context, c *gin.Context, account *Account, body []byte) {
	if p == nil || !p.policy.Enabled || s == nil {
		return
	}
	model := gjson.GetBytes(body, "model").String()
	key := getAPIKeyFromContext(c)
	pricing := s.resolveOpenAIChannelPricing(ctx, model, key)
	configureCacheReadBillingMode(p, pricing)
	if regionalMeterAttemptFrom(ctx) != nil {
		p.policy.Enabled = false
		return
	}
	excluded := false
	p.eligible = func(payload []byte) bool {
		if excluded {
			return false
		}
		if countGrokNativeSearchCallsFromJSONBytes(payload) > 0 || gjson.GetBytes(payload, "usage.server_tool_use.web_search_requests").Int() > 0 {
			excluded = true
			return false
		}
		if countOpenAIResponseImageOutputsFromJSONBytes(payload) > 0 && (pricing == nil || pricing.Mode != BillingModeToken) {
			excluded = true
			return false
		}
		return true
	}
}

func (w *cacheReadUsageWriter) WriteHeader(code int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(code)
}

func (w *cacheReadUsageWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }

func (w *cacheReadUsageWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.Status() >= http.StatusBadRequest {
		return w.ResponseWriter.Write(data)
	}
	contentType := strings.ToLower(w.Header().Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "json") && !strings.Contains(contentType, "text/event-stream") {
		return w.ResponseWriter.Write(data)
	}
	w.Header().Del("Content-Length")
	if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		if len(w.pending)+len(data) > 256<<20 {
			w.err = errors.New("cache usage event exceeds bounded buffer")
			return 0, w.err
		}
		w.pending = append(w.pending, data...)
		for {
			index := bytes.IndexByte(w.pending, '\n')
			if index < 0 {
				break
			}
			if err := w.emit(w.pending[:index+1]); err != nil {
				w.err = err
				return 0, err
			}
			w.pending = w.pending[index+1:]
		}
		if len(w.pending) == 0 {
			w.pending = nil
		}
	} else {
		if len(w.pending)+len(data) > 256<<20 {
			w.err = errors.New("cache usage response exceeds bounded buffer")
			return 0, w.err
		}
		w.pending = append(w.pending, data...)
		if json.Valid(w.pending) {
			w.err = w.emit(w.pending)
			w.pending = nil
			if w.err != nil {
				return 0, w.err
			}
		}
	}
	return len(data), nil
}

func (w *cacheReadUsageWriter) emit(data []byte) error {
	payload := data
	prefix, suffix := []byte(nil), []byte(nil)
	if bytes.HasPrefix(data, []byte("data:")) {
		start := 5
		for start < len(data) && (data[start] == ' ' || data[start] == '\t') {
			start++
		}
		end := len(bytes.TrimRight(data, "\r\n"))
		prefix, payload, suffix = data[:start], data[start:end], data[end:]
	} else if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		_, err := w.ResponseWriter.Write(data)
		return err
	}
	updated, err := w.projection.rewrite(payload, w.anthropic)
	if err != nil {
		return fmt.Errorf("downstream usage: %w", err)
	}
	if bytes.Equal(updated, payload) {
		_, err = w.ResponseWriter.Write(data)
		return err
	}
	encoded := make([]byte, 0, len(prefix)+len(updated)+len(suffix))
	encoded = append(encoded, prefix...)
	encoded = append(encoded, updated...)
	encoded = append(encoded, suffix...)
	n, err := w.ResponseWriter.Write(encoded)
	if err == nil && n != len(encoded) {
		err = io.ErrShortWrite
	}
	return err
}

func (w *cacheReadUsageWriter) Flush() { w.ResponseWriter.Flush() }

func (w *cacheReadUsageWriter) FlushError() error {
	if w.err != nil {
		return w.err
	}
	return FlushGatewayResponse(w.ResponseWriter)
}

func (w *cacheReadUsageWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *cacheReadUsageWriter) WriteHeaderNow() {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeaderNow()
}
