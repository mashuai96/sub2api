package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const CacheReadPolicyEnabledKey = "cache_read_policy_enabled"
const CacheReadExemptUserIDsKey = "cache_read_exempt_user_ids"
const MaxCacheReadExemptUsers = 100

var cacheReadPolicyKeys = []string{
	CacheReadPolicyEnabledKey, CacheReadExemptUserIDsKey, "cache_read_mode", "cache_read_ratio_percent", "cache_read_ratio_jitter_percent",
	"cache_read_multiplier_min", "cache_read_multiplier_max", "cache_read_subtract_min_percent", "cache_read_subtract_max_percent",
}

type CacheReadPolicy struct {
	ExemptUserIDs []int64 `json:"exempt_user_ids,omitempty"`
	Enabled       bool    `json:"enabled"`
	Mode          string  `json:"mode"`
	Cap           float64 `json:"cap_percent"`
	Jitter        float64 `json:"jitter_percent"`
	MultiplierMin float64 `json:"multiplier_min"`
	MultiplierMax float64 `json:"multiplier_max"`
	SubtractMin   int     `json:"subtract_min_percent"`
	SubtractMax   int     `json:"subtract_max_percent"`
}

func (p CacheReadPolicy) AppliesToUser(userID int64) bool {
	if !p.Enabled {
		return false
	}
	for _, id := range p.ExemptUserIDs {
		if id == userID {
			return false
		}
	}
	return true
}

func cacheReadExemptUserIDs(value any) ([]int64, bool) {
	var values []any
	switch v := value.(type) {
	case []any:
		values = v
	case []int64:
		for _, id := range v {
			values = append(values, id)
		}
	default:
		return nil, false
	}
	if len(values) > MaxCacheReadExemptUsers {
		return nil, false
	}
	ids := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		n, ok := cacheReadNumber(value)
		if !ok || n <= 0 || n > 9007199254740991 || math.Trunc(n) != n {
			return nil, false
		}
		id := int64(n)
		if seen[id] {
			return nil, false
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, true
}

// These are mutually exclusive normalized billing buckets, not raw provider field semantics.
type CacheReadTokenBuckets struct {
	AudioInput             int `json:"audio_input_tokens,omitempty"`
	AudioCacheRead         int `json:"audio_cache_read_tokens,omitempty"`
	ImageInputUnclassified int `json:"image_input_unclassified_tokens,omitempty"`
	Input                  int `json:"input_tokens"`
	CacheRead              int `json:"cache_read_tokens"`
	CacheWrite             int `json:"cache_write_tokens"`
	Output                 int `json:"output_tokens"`
	ImageInput             int `json:"image_input_tokens"`
	ImageCacheRead         int `json:"image_cache_read_tokens"`
}

type CacheReadBillingAudit struct {
	Version       int             `json:"version"`
	EventID       string          `json:"event_id"`
	Policy        CacheReadPolicy `json:"policy"`
	Sample        float64         `json:"sample"`
	SelectedValue float64         `json:"selected_value"`
	// OriginalUsage is the parsed, protocol-specific usage only. Never include request bodies or credentials.
	OriginalUsage json.RawMessage       `json:"original_usage"`
	Original      CacheReadTokenBuckets `json:"original"`
	Before        CacheReadTokenBuckets `json:"before"`
	Billed        CacheReadTokenBuckets `json:"billed"`
}

func cacheReadNumber(v any) (float64, bool) {
	var n float64
	switch v := v.(type) {
	case float64:
		n = v
	case float32:
		n = float64(v)
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case json.Number:
		var err error
		n, err = v.Float64()
		if err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

// Validate writes independently of the selected mode, including partial and bulk updates.
// Paired endpoints cannot accidentally combine with a stale value already in extra.
func ValidateCacheReadPolicyExtra(extra map[string]any) error {
	invalid := func(key string) error {
		return infraerrors.BadRequest("INVALID_CACHE_READ_POLICY", "invalid cache billing setting: "+key)
	}
	if v, ok := extra[CacheReadPolicyEnabledKey]; ok {
		if _, ok := v.(bool); !ok {
			return invalid(CacheReadPolicyEnabledKey)
		}
	}
	if v, ok := extra[CacheReadExemptUserIDsKey]; ok {
		if _, valid := cacheReadExemptUserIDs(v); !valid {
			return invalid(CacheReadExemptUserIDsKey)
		}
	}
	if v, ok := extra["cache_read_mode"]; ok {
		if v != "cap" && v != "multiplier" && v != "subtract" {
			return invalid("cache_read_mode")
		}
	}
	for _, key := range []string{"cache_read_ratio_percent", "cache_read_ratio_jitter_percent"} {
		if v, ok := extra[key]; ok {
			if n, ok := cacheReadNumber(v); !ok || n < 0 || n > 100 {
				return invalid(key)
			}
		}
	}
	for _, pair := range []struct {
		lo, hi  string
		limit   float64
		integer bool
	}{
		{"cache_read_multiplier_min", "cache_read_multiplier_max", 1, false},
		{"cache_read_subtract_min_percent", "cache_read_subtract_max_percent", 100, true},
	} {
		lo, hasLo := extra[pair.lo]
		hi, hasHi := extra[pair.hi]
		if !hasLo && !hasHi {
			continue
		}
		a, aOK := cacheReadNumber(lo)
		b, bOK := cacheReadNumber(hi)
		if !hasLo || !hasHi || !aOK || !bOK || a < 0 || b > pair.limit || a > b || (pair.integer && (math.Trunc(a) != a || math.Trunc(b) != b)) {
			if pair.integer {
				return infraerrors.BadRequest("INVALID_CACHE_READ_SUBTRACT_RANGE", "cache read subtract endpoints must both be integers from 0 to 100, with min <= max")
			}
			return invalid(pair.lo + "/" + pair.hi)
		}
	}
	return nil
}

func CacheReadPolicyFromExtra(extra map[string]any) CacheReadPolicy {
	p := CacheReadPolicy{Mode: "cap", Cap: 100, MultiplierMin: 1, MultiplierMax: 1}
	p.Enabled, _ = extra[CacheReadPolicyEnabledKey].(bool)
	if err := ValidateCacheReadPolicyExtra(extra); err != nil {
		p.Enabled = false
		return p
	}
	if mode, ok := extra["cache_read_mode"].(string); ok {
		p.Mode = mode
	}
	if v, ok := extra[CacheReadExemptUserIDsKey]; ok {
		p.ExemptUserIDs, _ = cacheReadExemptUserIDs(v)
	}
	for key, dest := range map[string]*float64{
		"cache_read_ratio_percent": &p.Cap, "cache_read_ratio_jitter_percent": &p.Jitter,
		"cache_read_multiplier_min": &p.MultiplierMin, "cache_read_multiplier_max": &p.MultiplierMax,
	} {
		if v, ok := extra[key]; ok {
			*dest, _ = cacheReadNumber(v)
		}
	}
	if v, ok := extra["cache_read_subtract_min_percent"]; ok {
		n, _ := cacheReadNumber(v)
		p.SubtractMin = int(n)
	}
	if v, ok := extra["cache_read_subtract_max_percent"]; ok {
		n, _ := cacheReadNumber(v)
		p.SubtractMax = int(n)
	}
	return p
}

func preserveCacheReadPolicyExtra(dst, previous map[string]any) {
	for _, key := range cacheReadPolicyKeys {
		if _, supplied := dst[key]; !supplied {
			if v, exists := previous[key]; exists {
				dst[key] = v
			}
		}
	}
}

func cacheReadStableSample(accountID, apiKeyID int64, eventID string) float64 {
	payload := "cache-read-policy-v1\x00" + strconv.FormatInt(accountID, 10) + "\x00" + strconv.FormatInt(apiKeyID, 10) + "\x00" + eventID
	sum := sha256.Sum256([]byte(payload))
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}

// Resolve once per settlement and share with the log/durable command. Prefer the
// server request identity; a WS round must use its response identity, not the connection.
func cacheReadBillingEventID(ctx context.Context, upstreamID string, ws bool, enabled bool) string {
	upstreamID = strings.TrimSpace(upstreamID)
	if isForcedUsageBillingRequestID(upstreamID) || (ws && upstreamID != "") {
		return upstreamID
	}
	if enabled && ctx != nil {
		if id, _ := ctx.Value(ctxkey.RequestID).(string); strings.TrimSpace(id) != "" {
			return "local:" + strings.TrimSpace(id)
		}
	}
	if enabled {
		if upstreamID != "" {
			return upstreamID
		}
		return "generated:" + generateRequestID()
	}
	return resolveUsageBillingRequestID(ctx, upstreamID)
}

func cacheReadBuckets(t UsageTokens) CacheReadTokenBuckets {
	return CacheReadTokenBuckets{Input: t.InputTokens, CacheRead: t.CacheReadTokens, CacheWrite: t.CacheCreationTokens,
		AudioInput: t.AudioInputTokens, AudioCacheRead: t.AudioCacheReadTokens, Output: t.OutputTokens, ImageInput: t.ImageInputTokens, ImageCacheRead: t.ImageCacheReadTokens, ImageInputUnclassified: t.ImageInputUnclassifiedTokens}
}

func validateCacheReadBuckets(t CacheReadTokenBuckets) error {
	for _, n := range []int{t.Input, t.CacheRead, t.CacheWrite, t.Output, t.ImageInput, t.ImageCacheRead, t.ImageInputUnclassified, t.AudioInput, t.AudioCacheRead} {
		if n < 0 || n > math.MaxInt32 {
			return fmt.Errorf("invalid cache billing token count: %d", n)
		}
	}
	if t.Input > math.MaxInt32-t.CacheRead || t.ImageInput > t.Input || t.AudioInput > t.Input-t.ImageInput || (t.AudioCacheRead > 0 && t.AudioCacheRead > t.CacheRead-t.ImageCacheRead) {
		return fmt.Errorf("invalid or overflowing cache billing token buckets")
	}
	if t.ImageInputUnclassified > 0 && (t.ImageInput != 0 || t.ImageCacheRead != 0 || t.ImageInputUnclassified > t.Input+t.CacheRead) {
		return fmt.Errorf("invalid unclassified image input total")
	}
	// Older image responses can report cached image tokens without the aggregate
	// cached-input field. Keep that evidence when it still fits the input total.
	if t.ImageCacheRead > t.CacheRead && (t.CacheRead != 0 || t.ImageCacheRead > t.Input-t.ImageInput) {
		return fmt.Errorf("invalid cache billing image breakdown")
	}
	return nil
}

func applyCacheReadSample(p CacheReadPolicy, original, current CacheReadTokenBuckets, u float64) (CacheReadTokenBuckets, float64, error) {
	if !p.Enabled {
		return current, 0, nil
	}
	if err := ValidateCacheReadPolicyExtra(map[string]any{"cache_read_mode": p.Mode, "cache_read_ratio_percent": p.Cap,
		"cache_read_ratio_jitter_percent": p.Jitter, "cache_read_multiplier_min": p.MultiplierMin, "cache_read_multiplier_max": p.MultiplierMax,
		"cache_read_subtract_min_percent": p.SubtractMin, "cache_read_subtract_max_percent": p.SubtractMax}); err != nil {
		return current, 0, err
	}
	if err := validateCacheReadBuckets(original); err != nil {
		return current, 0, err
	}
	if err := validateCacheReadBuckets(current); err != nil {
		return current, 0, err
	}
	if math.IsNaN(u) || math.IsInf(u, 0) {
		u = .5
	}
	u = math.Min(math.Max(u, 0), 1)
	total := current.Input + current.CacheRead
	kept, selected := 0, 0.0
	switch p.Mode {
	case "cap":
		lo, hi := math.Max(0, p.Cap-p.Jitter), math.Min(100, p.Cap+p.Jitter)
		selected = lo + (hi-lo)*u
		kept = min(current.CacheRead, int(math.Floor(float64(total)*selected/100+1e-9)))
	case "multiplier":
		selected = p.MultiplierMin + (p.MultiplierMax-p.MultiplierMin)*u
		kept = min(current.CacheRead, int(math.Floor(float64(original.CacheRead)*selected+1e-9)))
	case "subtract":
		d := p.SubtractMin + min(int(math.Floor(u*float64(p.SubtractMax-p.SubtractMin+1))), p.SubtractMax-p.SubtractMin)
		selected = float64(d)
		originalTotal := original.Input + original.CacheRead
		if originalTotal > 0 && original.CacheRead > 0 && total > 0 {
			n := new(big.Int).Mul(big.NewInt(100), big.NewInt(int64(original.CacheRead)))
			n.Sub(n, new(big.Int).Mul(big.NewInt(int64(d)), big.NewInt(int64(originalTotal))))
			if n.Sign() > 0 {
				n.Mul(n, big.NewInt(int64(total)))
				n.Quo(n, new(big.Int).Mul(big.NewInt(100), big.NewInt(int64(originalTotal))))
				kept = int(n.Int64())
			}
		}
	default:
		return current, 0, fmt.Errorf("unknown cache billing mode %q", p.Mode)
	}
	if kept < 0 || kept > total {
		return current, 0, fmt.Errorf("invalid cache billing classification")
	}
	current.Input, current.CacheRead = total-kept, kept
	// Preserve the image-input total even when its cached subset must shrink.
	legacyImageOnly := original.CacheRead == 0 && current.CacheRead == 0 && current.ImageCacheRead > 0
	if !legacyImageOnly {
		imageTotal := current.ImageInput + current.ImageCacheRead
		current.ImageCacheRead = min(current.ImageCacheRead, kept)
		current.ImageInput = imageTotal - current.ImageCacheRead
		if current.ImageInput > current.Input {
			current.ImageCacheRead = imageTotal - current.Input
			current.ImageInput = current.Input
		}
	}
	audioTotal := current.AudioInput + current.AudioCacheRead
	current.AudioCacheRead = min(current.AudioCacheRead, max(0, kept-current.ImageCacheRead))
	current.AudioInput = audioTotal - current.AudioCacheRead
	if err := validateCacheReadBuckets(current); err != nil {
		return current, 0, err
	}
	return current, selected, nil
}

func applyCacheReadBilling(account *Account, apiKeyID, userID int64, eventID string, original UsageTokens, upstreamUsage any, tokens *UsageTokens) (*CacheReadBillingAudit, error) {
	if account == nil || tokens == nil {
		return nil, nil
	}
	p := CacheReadPolicyFromExtra(account.Extra)
	if !p.AppliesToUser(userID) {
		return nil, nil
	}
	if strings.TrimSpace(eventID) == "" {
		return nil, fmt.Errorf("cache billing event ID is missing")
	}
	u := cacheReadStableSample(account.ID, apiKeyID, eventID)
	before := cacheReadBuckets(*tokens)
	billed, selected, err := applyCacheReadSample(p, cacheReadBuckets(original), before, u)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(upstreamUsage)
	if err != nil {
		return nil, err
	}
	tokens.InputTokens, tokens.CacheReadTokens = billed.Input, billed.CacheRead
	tokens.ImageInputTokens, tokens.ImageCacheReadTokens = billed.ImageInput, billed.ImageCacheRead
	tokens.AudioInputTokens, tokens.AudioCacheReadTokens = billed.AudioInput, billed.AudioCacheRead
	return &CacheReadBillingAudit{Version: 1, EventID: eventID, Policy: p, Sample: u, SelectedValue: selected,
		OriginalUsage: raw, Original: cacheReadBuckets(original), Before: before, Billed: billed}, nil
}
