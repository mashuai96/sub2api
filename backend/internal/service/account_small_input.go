package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/tidwall/gjson"
)

const (
	SmallInputGuardEnabledKey   = "openai_small_input_guard_enabled"
	SmallInputGuardThresholdKey = "openai_small_input_guard_threshold"
	DefaultSmallInputThreshold  = 500
	MaxSmallInputThreshold      = 1_000_000
	SmallInputGuardCode         = "small_input_account_unavailable"
	SmallInputGuardMessage      = "No eligible account accepts this input size. Please retry later or contact the administrator."
)

var ErrAccountSmallInput = errors.New("account small-input routing policy")

func smallInputThreshold(raw any) (int, bool) {
	var n float64
	switch v := raw.(type) {
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case float64:
		n = v
	case json.Number:
		var err error
		n, err = v.Float64()
		if err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 1 || n > MaxSmallInputThreshold || n != math.Trunc(n) {
		return 0, false
	}
	return int(n), true
}

func ValidateAccountSmallInputExtra(extra map[string]any) error {
	if raw := extra[SmallInputGuardEnabledKey]; raw != nil {
		if _, ok := raw.(bool); !ok {
			return infraerrors.BadRequest("INVALID_SMALL_INPUT_GUARD", SmallInputGuardEnabledKey+" must be a boolean")
		}
	}
	if raw := extra[SmallInputGuardThresholdKey]; raw != nil {
		if _, ok := smallInputThreshold(raw); !ok {
			return infraerrors.BadRequest("INVALID_SMALL_INPUT_THRESHOLD", SmallInputGuardThresholdKey+" must be an integer between 1 and 1000000")
		}
	}
	return nil
}

func (a *Account) smallInputGuardThreshold() (int, bool) {
	if a == nil || a.Platform != PlatformOpenAI || a.Extra[SmallInputGuardEnabledKey] != true {
		return 0, false
	}
	if n, ok := smallInputThreshold(a.Extra[SmallInputGuardThresholdKey]); ok {
		return n, true
	}
	return DefaultSmallInputThreshold, true
}

type accountSmallInputKey struct{}

// The slot follows a WS connection. Frame bodies are borrowed immutable request
// buffers, avoiding an extra full-body copy when the policy is disabled.
// HTTP requests have one frame. No prompt is persisted or logged.
type accountSmallInputSlot struct {
	frame atomic.Pointer[accountSmallInputFrame]
}
type accountSmallInputFrame struct {
	model      string
	body       []byte
	once       sync.Once
	tokens     int
	known      bool
	blocked    atomic.Bool
	dispatched sync.Map
}

func WithAccountSmallInputRequest(ctx context.Context, model string, body []byte) context.Context {
	slot := &accountSmallInputSlot{}
	slot.frame.Store(&accountSmallInputFrame{model: model, body: body})
	return context.WithValue(ctx, accountSmallInputKey{}, slot)
}

// RefreshAccountSmallInputTurn updates all copies of the connection context.
// Call before admitting a new turn, never while an earlier turn is sending.
func RefreshAccountSmallInputTurn(ctx context.Context, model string, body []byte) {
	if slot, _ := ctx.Value(accountSmallInputKey{}).(*accountSmallInputSlot); slot != nil {
		slot.frame.Store(&accountSmallInputFrame{model: model, body: body})
	}
}

func smallInputFrame(ctx context.Context) *accountSmallInputFrame {
	if slot, _ := ctx.Value(accountSmallInputKey{}).(*accountSmallInputSlot); slot != nil {
		return slot.frame.Load()
	}
	return nil
}

func (f *accountSmallInputFrame) estimate(ctx context.Context) (int, bool) {
	f.once.Do(func() {
		defer func() { f.body = nil }()
		if !gjson.ValidBytes(f.body) {
			return
		}
		if IsExplicitImageGenerationIntent("/v1/responses", f.model, f.body) {
			return
		}
		root := gjson.ParseBytes(f.body)
		if !root.IsObject() {
			return
		}
		if response := root.Get("response"); response.IsObject() {
			root = response
		}
		codec, err := openAIInputTokensCodecForModel(f.model)
		if err != nil {
			return
		}
		counter := apiKeyContextCounter{ctx: ctx, codec: codec, limit: MaxSmallInputThreshold}
		seen, opaque := false, false
		var countErr error
		root.ForEach(func(k, v gjson.Result) bool {
			field := strings.ToLower(k.String())
			if isAPIKeyOpaqueContextField(field) && hasAPIKeyContextValue(v) {
				opaque = true
				return false
			}
			switch field {
			case "input", "messages", "instructions", "system", "tools", "functions", "tool_choice", "response_format", "text", "prompt":
				seen = seen || field == "input" || field == "messages" || field == "prompt"
				if field == "prompt" && v.IsObject() && apiKeyJSONHasContextField(v, "id") {
					opaque = true
					return false
				}
				countErr = counter.visit(v, 0, false, field == "input" || field == "messages", field)
			}
			return countErr == nil
		})
		if ctx.Err() != nil || opaque || !seen {
			return
		}
		if countErr != nil {
			var tooLong *APIKeyLongContextError
			if !errors.As(countErr, &tooLong) || tooLong.Code != "context_length_exceeded" {
				return
			}
		}
		f.tokens, f.known = counter.total, true
	})
	return f.tokens, f.known
}

func accountSmallInputRejection(ctx context.Context, account *Account) error {
	threshold, enabled := account.smallInputGuardThreshold()
	if !enabled {
		return nil
	}
	f := smallInputFrame(ctx)
	if f == nil {
		return nil
	} // non-text endpoints and administrative probes
	if _, sent := f.dispatched.Load(account.ID); sent {
		return nil // a setting change cannot interrupt a generation already sent
	}
	if n, known := f.estimate(ctx); known && n <= threshold {
		f.blocked.Store(true)
		return &OpenAITurnAdmissionError{Reason: "small_input_tokens", cause: ErrAccountSmallInput}
	}
	return nil
}

func markAccountSmallInputDispatched(ctx context.Context, account *Account) {
	if f := smallInputFrame(ctx); f != nil && account != nil {
		f.dispatched.Store(account.ID, struct{}{})
	}
}

func smallInputSelectionError(ctx context.Context, err error) error {
	if !errors.Is(err, ErrNoAvailableAccounts) && !errors.Is(err, ErrNoAvailableCompactAccounts) {
		return err
	}
	if f := smallInputFrame(ctx); f != nil && f.blocked.Load() {
		return &OpenAITurnAdmissionError{Reason: "small_input_tokens", cause: ErrAccountSmallInput}
	}
	return err
}
