package service

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/tidwall/sjson"
)

// Rules are declarative: no scripts, credentials or arbitrary network targets.
type VideoFieldRule struct {
	From   string            `json:"from,omitempty"`
	To     string            `json:"to,omitempty"`
	Action string            `json:"action,omitempty"`
	Type   string            `json:"type,omitempty"`
	Modes  []string          `json:"modes,omitempty"`
	Values map[string]string `json:"values,omitempty"`
	Value  any               `json:"value,omitempty"`
	Reason string            `json:"reason,omitempty"`
}

type VideoFieldChange struct {
	Stage  string `json:"stage"`
	From   string `json:"from"`
	To     string `json:"to"`
	Action string `json:"action"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type VideoTranslationTrace struct {
	RequestID string             `json:"request_id,omitempty"`
	SourceID  string             `json:"source_id,omitempty"`
	Version   int                `json:"version,omitempty"`
	Revision  string             `json:"revision,omitempty"`
	Steps     []VideoFieldChange `json:"steps"`
}

// This snapshot deliberately contains no account secret or signed media URL.
type VideoAdapterSnapshot struct {
	AccountBinding string                 `json:"account_binding,omitempty"`
	SourceID       string                 `json:"source_id,omitempty"`
	Version        int                    `json:"version,omitempty"`
	Revision       string                 `json:"revision,omitempty"`
	Transport      *JSONVideoConfig       `json:"transport,omitempty"`
	Profiles       []VideoModelCapability `json:"profiles,omitempty"`
}

var videoRulePath = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)*$`)

func validateVideoFieldRules(rules []VideoFieldRule) error {
	if len(rules) > 100 {
		return errors.New("at most 100 video field conversion rules are allowed")
	}
	for i, r := range rules {
		if !slices.Contains([]string{"", "map", "omit", "constant"}, r.Action) || !slices.Contains([]string{"", "string", "integer", "number", "boolean", "array"}, r.Type) {
			return fmt.Errorf("invalid action or type in video conversion rule %d", i+1)
		}
		if r.Action != "constant" && !standardVideoFields[r.From] {
			return fmt.Errorf("unknown source field in video conversion rule %d", i+1)
		}
		if r.Action == "omit" {
			if strings.TrimSpace(r.Reason) == "" {
				return errors.New("omitted video fields require an explicit reason")
			}
		} else if !videoRulePath.MatchString(r.To) {
			return errors.New("invalid video conversion target path")
		}
		if len(r.Reason) > 500 || len(r.Values) > 100 {
			return errors.New("video conversion rule is too large")
		}
		for _, mode := range r.Modes {
			if !slices.Contains([]string{"text2video", "image2video", "frames2video", "reference"}, mode) {
				return errors.New("invalid video conversion mode")
			}
		}
	}
	return nil
}

func normalizedVideoFields(req VideoRequest) map[string]any {
	b, _ := json.Marshal(req)
	var fields map[string]any
	_ = json.Unmarshal(b, &fields)
	delete(fields, "extra")
	delete(fields, "resolution_explicit")
	return fields
}

func safeVideoTraceValue(field string, value any) any {
	switch field {
	case "duration", "seconds", "resolution", "resolution_name", "size", "aspect_ratio", "ratio", "model", "mode", "generate_audio", "watermark", "seed", "quality", "reasoning_effort":
		if s, ok := value.(string); ok && (len(s) > 256 || strings.Contains(s, "://") || strings.HasPrefix(s, "sk-")) {
			return "[redacted]"
		}
		switch value.(type) {
		case nil, string, bool, float64, int, int64, json.Number:
			return value
		}
	}
	if values, ok := value.([]any); ok {
		return fmt.Sprintf("[redacted: %d items]", len(values))
	}
	return "[redacted]"
}

// NormalizationTrace records original aliases without persisting a second copy
// of prompts, uploaded data, reference URLs or arbitrary input keys.
func VideoNormalizationTrace(body []byte, req VideoRequest) []VideoFieldChange {
	var input map[string]any
	if json.Unmarshal(body, &input) != nil {
		return nil
	}
	aliases := map[string]string{"seconds": "duration", "durationSeconds": "duration", "duration_seconds": "duration", "ratio": "aspect_ratio", "aspectRatio": "aspect_ratio", "resolution_name": "resolution", "resolutionName": "resolution", "mode_type": "mode", "input_reference": "image", "first_frame": "image", "image_end": "last_frame", "images": "reference_images", "videos": "reference_videos", "audios": "reference_audio"}
	fields := normalizedVideoFields(req)
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := append([]VideoFieldChange{}, req.InputTrace...)
	for _, key := range keys {
		target := key
		if mapped := aliases[key]; mapped != "" {
			target = mapped
		}
		if !standardVideoFields[target] {
			continue
		}
		action := "normalize"
		reason := ""
		if key == "mode" && input[key] == "frames" && req.Mode == "text2video" {
			reason = "Canvas frames form without reference media selects text2video"
		}
		out = append(out, VideoFieldChange{Stage: "normalize", From: key, To: target, Action: action, Before: safeVideoTraceValue(target, input[key]), After: safeVideoTraceValue(target, fields[target]), Reason: reason})
	}
	return out
}

func convertVideoField(value any, kind string) (any, error) {
	if kind == "" {
		return value, nil
	}
	switch kind {
	case "string":
		switch v := value.(type) {
		case string:
			return v, nil
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64), nil
		case bool:
			return strconv.FormatBool(v), nil
		}
	case "integer", "number":
		n, err := strconv.ParseFloat(fmt.Sprint(value), 64)
		if err == nil && n == n && n > -1e15 && n < 1e15 {
			if kind == "number" {
				return n, nil
			}
			if n == float64(int64(n)) {
				return int64(n), nil
			}
		}
	case "boolean":
		if v, ok := value.(bool); ok {
			return v, nil
		}
		if v, ok := value.(string); ok && (v == "true" || v == "false") {
			return v == "true", nil
		}
	case "array":
		if v, ok := value.([]any); ok {
			return v, nil
		}
		return []any{value}, nil
	}
	return nil, fmt.Errorf("cannot convert video field to %s", kind)
}

func buildConfiguredVideoPayload(cfg *JSONVideoConfig, account *Account, req VideoRequest) (json.RawMessage, []VideoFieldChange, error) {
	fields := normalizedVideoFields(req)
	profile, err := matchingVideoProfile(account, req.Model)
	if err != nil {
		return nil, nil, err
	}
	if err := validateVideoBooleanPolicies(profile.BooleanPolicies, cfg.Rules); err != nil {
		return nil, nil, err
	}
	if err := applyVideoBooleanPolicies(fields, req, profile); err != nil {
		return nil, nil, err
	}
	payload := []byte(`{}`)
	encoded := map[string]string{}
	if cfg.BasePayload == VideoProtocolOpenAIVideo {
		base := buildOpenAIVideoPayload(req)
		profile, err := matchingVideoProfile(account, req.Model)
		if err != nil {
			return nil, nil, err
		}
		if err := applyOpenAIVideoProfile(base, req, profile); err != nil {
			return nil, nil, err
		}
		// An explicit size mapping also applies to geometry derived by the base
		// protocol when the client supplied resolution/ratio without a size.
		if req.Size == "" && base["size"] != nil {
			for _, rule := range cfg.Rules {
				if rule.From == "size" && (len(rule.Modes) == 0 || slices.Contains(rule.Modes, req.Mode)) {
					fields["size"] = base["size"]
					break
				}
			}
		}
		for key := range fields {
			encoded[key] = key
		}
		encoded["duration"], encoded["image"], encoded["reference_images"] = "seconds", "input_reference", "images"
		if req.LastFrameURL != "" {
			if profile.FrameEncoding == "images" {
				encoded["image"], encoded["last_frame"] = "images", "images"
			}
			if profile.FrameEncoding == "first_last_frame" {
				encoded["image"] = "first_frame"
			}
		}
		if profile.GeometryEncoding == "resolution" {
			encoded["size"] = "resolution"
		}
		if profile.GeometryEncoding == "size" {
			encoded["resolution"], encoded["aspect_ratio"] = "size", "size"
		}
		payload, _ = json.Marshal(base)
	} else if cfg.Defaults != nil {
		payload, _ = json.Marshal(cfg.Defaults)
	}
	steps := videoBooleanPolicyTrace(req, profile)
	handled := map[string]bool{}
	targets := []string{}
	for key, policy := range profile.BooleanPolicies {
		if value := videoBooleanValue(req, key); value != nil {
			handled[key] = true
			if policy.Mode == "passthrough" {
				payload, _ = sjson.SetBytes(payload, key, *value)
			} else {
				payload, _ = sjson.DeleteBytes(payload, key)
			}
		}
	}
	for _, rule := range cfg.Rules {
		if len(rule.Modes) > 0 && !slices.Contains(rule.Modes, req.Mode) {
			continue
		}
		value, present := fields[rule.From]
		if rule.Action == "constant" {
			value, present = rule.Value, true
		}
		if !present {
			continue
		}
		if rule.Action != "constant" {
			if handled[rule.From] {
				return nil, steps, fmt.Errorf("overlapping active video conversions for %s", rule.From)
			}
			handled[rule.From] = true
		}
		change := VideoFieldChange{Stage: "upstream", From: rule.From, To: rule.To, Action: rule.Action, Before: safeVideoTraceValue(rule.From, value), Reason: rule.Reason}
		if change.Action == "" {
			change.Action = "map"
		}
		if rule.Action == "omit" {
			if cfg.BasePayload != "" {
				if target := encoded[rule.From]; target != "" {
					payload, _ = sjson.DeleteBytes(payload, target)
				}
			}
			steps = append(steps, change)
			continue
		}
		for _, target := range targets {
			if videoPathsOverlap(target, rule.To) {
				return nil, steps, fmt.Errorf("overlapping active video conversions at %s", rule.To)
			}
		}
		targets = append(targets, rule.To)
		if len(rule.Values) > 0 {
			mapped, ok := rule.Values[fmt.Sprint(value)]
			if !ok {
				return nil, steps, fmt.Errorf("video field %s has no configured value mapping", rule.From)
			}
			value = mapped
		}
		converted, err := convertVideoField(value, rule.Type)
		if err != nil {
			return nil, steps, fmt.Errorf("%s: %w", rule.From, err)
		}
		if target := encoded[rule.From]; target != "" && target != rule.To {
			payload, _ = sjson.DeleteBytes(payload, target)
		}
		payload, err = sjson.SetBytes(payload, rule.To, converted)
		if err != nil {
			return nil, steps, err
		}
		change.After = safeVideoTraceValue(rule.From, converted)
		steps = append(steps, change)
	}
	if cfg.BasePayload == "" {
		for key := range fields {
			if !handled[key] {
				return nil, steps, fmt.Errorf("video field %s has no active conversion rule", key)
			}
		}
	} else {
		// Preserve legacy OpenAI profile behavior while making its final shape visible.
		var final map[string]any
		_ = json.Unmarshal(payload, &final)
		keys := make([]string, 0, len(final))
		for k := range final {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !slices.Contains(targets, key) {
				found := false
				sources := make([]string, 0, len(encoded))
				for source := range encoded {
					sources = append(sources, source)
				}
				sort.Strings(sources)
				for _, source := range sources {
					if encoded[source] == key && !handled[source] {
						found = true
						steps = append(steps, VideoFieldChange{Stage: "upstream", From: source, To: key, Action: "protocol", Before: safeVideoTraceValue(source, fields[source]), After: safeVideoTraceValue(source, final[key]), Reason: "OpenAI video profile encoding"})
					}
				}
				if !found {
					steps = append(steps, VideoFieldChange{Stage: "upstream", From: key, To: key, Action: "protocol", After: safeVideoTraceValue(key, final[key]), Reason: "OpenAI video profile encoding"})
				}
			}
		}
	}
	if len(req.Extra) > 0 {
		return nil, steps, errors.New("extra fields need explicit canonical video support")
	}
	return payload, steps, nil
}

func videoSnapshotForAccount(account *Account) (*VideoAdapterSnapshot, error) {
	snapshot := &VideoAdapterSnapshot{SourceID: account.GetCredential("video_adaptation_source_id"), Revision: account.GetCredential("video_adaptation_revision")}
	snapshot.AccountBinding = videoTaskAccountBinding(account)
	if version, ok := account.Credentials["video_adaptation_version"].(int); ok {
		snapshot.Version = version
	}
	var err error
	snapshot.Profiles, err = videoModelCapabilities(account)
	if err != nil {
		return nil, err
	}
	if account.Credentials["video_protocol_config"] != nil {
		snapshot.Transport, err = videoJSONConfig(account)
		if err != nil {
			return nil, err
		}
	}
	b, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	var frozen VideoAdapterSnapshot
	err = json.Unmarshal(b, &frozen)
	if err == nil {
		err = compileVideoBooleanSnapshot(&frozen)
	}
	return &frozen, err
}

func videoTaskAccountBinding(account *Account) string {
	rt := newVideoRuntime(account, nil)
	b, _ := json.Marshal([]string{rt.BaseURL, rt.Credential})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func validateVideoTaskAccountBinding(account *Account, snapshot *VideoAdapterSnapshot) error {
	if snapshot != nil && snapshot.AccountBinding != "" && snapshot.AccountBinding != videoTaskAccountBinding(account) {
		return infraerrors.New(http.StatusConflict, "VIDEO_ACCOUNT_BINDING_CHANGED", "video task account endpoint or credential changed; operator review is required")
	}
	return nil
}

func videoAccountWithSnapshot(account *Account, snapshot *VideoAdapterSnapshot) *Account {
	if snapshot == nil || account == nil {
		return account
	}
	copy := *account
	copy.Credentials = maps.Clone(account.Credentials)
	if copy.Credentials == nil {
		copy.Credentials = map[string]any{}
	}
	copy.Credentials["video_model_capabilities"] = snapshot.Profiles
	delete(copy.Credentials, "video_protocol_config")
	if snapshot.Transport != nil {
		copy.Credentials["video_protocol_config"] = snapshot.Transport
	}
	return &copy
}

func videoProviderForAccount(account *Account, protocol string) (VideoProvider, bool) {
	if account != nil && account.Credentials["video_protocol_config"] != nil && (protocol == VideoProtocolOpenAIVideo || protocol == VideoProtocolJSON) {
		return &JSONVideoProvider{}, true
	}
	return LookupVideoProvider(protocol)
}
