package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const VideoProtocolJSON = "json_video"

// Declarative JSON adapter. Paths are relative to the account base URL;
// request fields use sjson paths, response fields use gjson selectors.
type JSONVideoConfig struct {
	BasePayload        string                     `json:"base_payload,omitempty"`
	Rules              []VideoFieldRule           `json:"rules,omitempty"`
	ContentPath        string                     `json:"content_path,omitempty"`
	SubmitPath         string                     `json:"submit_path"`
	SubmitFallbackPath string                     `json:"submit_fallback_path,omitempty"`
	QueryPath          string                     `json:"query_path"`
	TaskIDPath         string                     `json:"task_id_path"`
	StatusPath         string                     `json:"status_path"`
	URLPath            string                     `json:"url_path"`
	DurationPath       string                     `json:"duration_path"`
	ResolutionPath     string                     `json:"resolution_path"`
	ProgressPath       string                     `json:"progress_path"`
	ErrorPath          string                     `json:"error_path"`
	Fields             map[string]string          `json:"fields"`
	Defaults           map[string]any             `json:"defaults"`
	Statuses           map[string]VideoTaskStatus `json:"statuses"`
	ExtraFields        []string                   `json:"extra_fields"`
	AuthHeader         string                     `json:"auth_header"`
	AuthPrefix         string                     `json:"auth_prefix"`
	MinDuration        int                        `json:"min_duration"`
	MaxDuration        int                        `json:"max_duration"`
	DefaultDuration    int                        `json:"default_duration"`
}

func videoJSONConfig(account *Account) (*JSONVideoConfig, error) {
	if account == nil {
		return nil, errors.New("missing video account")
	}
	value := account.Credentials["video_protocol_config"]
	b, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if str, ok := value.(string); ok {
		b = []byte(str)
	}
	var cfg JSONVideoConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("invalid video_protocol_config: %w", err)
	}
	if cfg.BasePayload != "" && cfg.BasePayload != VideoProtocolOpenAIVideo {
		return nil, errors.New("unsupported base video payload")
	}
	if err := validateVideoFieldRules(cfg.Rules); err != nil {
		return nil, err
	}
	if cfg.ContentPath != "" {
		u, e := url.Parse(strings.ReplaceAll(cfg.ContentPath, "{id}", "task"))
		if e != nil || !strings.HasPrefix(cfg.ContentPath, "/") || strings.HasPrefix(cfg.ContentPath, "//") || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || !strings.Contains(cfg.ContentPath, "{id}") {
			return nil, errors.New("invalid relative video content path")
		}
	}
	pathsToValidate := []string{cfg.SubmitPath, cfg.QueryPath}
	if cfg.SubmitFallbackPath != "" {
		pathsToValidate = append(pathsToValidate, cfg.SubmitFallbackPath)
	}
	for _, p := range pathsToValidate {
		parsed, err := url.Parse(strings.ReplaceAll(p, "{id}", "task"))
		if err != nil || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" {
			return nil, errors.New("video paths must be relative absolute paths, e.g. /jobs/{id}")
		}
	}
	if !strings.Contains(cfg.QueryPath, "{id}") || cfg.TaskIDPath == "" || cfg.StatusPath == "" || (cfg.URLPath == "" && cfg.ContentPath == "") {
		return nil, errors.New("video query_path needs {id}; task_id_path, status_path and url_path are required")
	}
	if cfg.MinDuration == 0 {
		cfg.MinDuration = 1
	}
	if cfg.MaxDuration == 0 {
		cfg.MaxDuration = 15
	}
	if cfg.DefaultDuration == 0 {
		cfg.DefaultDuration = 8
	}
	if cfg.MinDuration < 1 || cfg.MaxDuration < cfg.MinDuration || cfg.MaxDuration > 3600 || cfg.DefaultDuration < cfg.MinDuration || cfg.DefaultDuration > cfg.MaxDuration {
		return nil, errors.New("invalid video duration bounds (1-3600 seconds)")
	}
	for _, status := range cfg.Statuses {
		if !status.IsValid() {
			return nil, errors.New("invalid video status mapping")
		}
	}
	if strings.ContainsAny(cfg.AuthPrefix, "\r\n") || (cfg.AuthHeader != "" && !validVideoHeaderName(cfg.AuthHeader)) {
		return nil, errors.New("invalid video authentication header")
	}
	paths := []string{}
	for key, path := range cfg.Fields {
		if !standardVideoFields[key] || strings.TrimSpace(path) == "" {
			return nil, errors.New("invalid video field mapping")
		}
		for _, previous := range paths {
			if videoPathsOverlap(path, previous) {
				return nil, errors.New("video field mappings overlap")
			}
		}
		paths = append(paths, path)
	}
	if cfg.Fields != nil {
		for _, key := range []string{"model", "prompt", "duration", "resolution"} {
			if cfg.Fields[key] == "" {
				return nil, fmt.Errorf("video fields must map %s", key)
			}
		}
	}
	if cfg.Fields == nil {
		for key := range standardVideoFields {
			paths = append(paths, key)
		}
	}
	for _, key := range cfg.ExtraFields {
		if strings.TrimSpace(key) == "" || (standardVideoFields[key] && !legacyVideoExtraField(key)) || cfg.Fields[key] != "" {
			return nil, errors.New("extra cannot override standard video fields")
		}
		for _, path := range paths {
			if legacyVideoExtraField(key) && key == path {
				continue
			}
			if videoPathsOverlap(key, path) {
				return nil, errors.New("extra field overlaps a mapped video field")
			}
		}
	}
	return &cfg, nil
}

var standardVideoFields = map[string]bool{"model": true, "prompt": true, "duration": true, "resolution": true, "size": true, "quality": true, "aspect_ratio": true, "image": true, "last_frame": true, "reference_images": true, "reference_videos": true, "reference_audio": true, "generate_audio": true, "negative_prompt": true, "seed": true, "watermark": true, "reasoning_effort": true, "mode": true}

func legacyVideoExtraField(key string) bool {
	return key == "watermark" || key == "reasoning_effort" || key == "mode"
}

func videoPathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}
func validVideoHeaderName(name string) bool {
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)) {
			return false
		}
	}
	return name != ""
}

func (*JSONVideoProvider) ValidateRequestForAccount(account *Account, req VideoRequest) error {
	cfg, err := videoJSONConfig(account)
	if err != nil {
		return err
	}
	if cfg.Rules != nil || cfg.BasePayload != "" {
		_, _, err := buildConfiguredVideoPayload(cfg, account, req)
		return err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	delete(fields, "extra")
	delete(fields, "resolution_explicit")
	if cfg.Fields != nil {
		for key := range fields {
			if cfg.Fields[key] == "" && !(legacyVideoExtraField(key) && slices.Contains(cfg.ExtraFields, key)) {
				return fmt.Errorf("video field %s is not mapped for this upstream", key)
			}
		}
	}
	for key := range req.Extra {
		allowed := false
		for _, v := range cfg.ExtraFields {
			if v == key {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("video extra field %s is not allowed", key)
		}
	}
	return nil
}

type JSONVideoProvider struct{}

func (*JSONVideoProvider) Name() string                { return VideoProtocolJSON }
func (*JSONVideoProvider) Capability() VideoCapability { return NewOpenAIVideoProvider().Capability() }
func (p *JSONVideoProvider) CapabilityForAccount(account *Account) (VideoCapability, error) {
	cfg, err := videoJSONConfig(account)
	if err != nil {
		return VideoCapability{}, err
	}
	cap := p.Capability()
	cap.MinDurationSec, cap.MaxDurationSec, cap.DefaultDurationSec = cfg.MinDuration, cfg.MaxDuration, cfg.DefaultDuration
	return cap, nil
}
func jsonVideoHeaders(cfg *JSONVideoConfig, rt *VideoRuntime) map[string]string {
	if cfg.AuthHeader == "" {
		return nil
	}
	headers := map[string]string{"Authorization": ""}
	headers[http.CanonicalHeaderKey(cfg.AuthHeader)] = cfg.AuthPrefix + rt.Credential
	return headers
}
func (*JSONVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, req VideoRequest) (string, json.RawMessage, error) {
	if rt == nil || rt.Account == nil {
		return "", nil, errors.New("video runtime is not initialized")
	}
	if err := (&JSONVideoProvider{}).ValidateRequestForAccount(rt.Account, req); err != nil {
		return "", nil, err
	}
	cfg, err := videoJSONConfig(rt.Account)
	if err != nil {
		return "", nil, err
	}
	base := strings.TrimRight(rt.BaseURL, "/")
	if base == "" {
		return "", nil, errors.New("json_video requires base_url")
	}
	b, err := json.Marshal(cfg.Defaults)
	if err != nil {
		return "", nil, err
	}
	if string(b) == "null" {
		b = []byte(`{}`)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return "", nil, err
	}
	var fields map[string]any
	_ = json.Unmarshal(raw, &fields)
	delete(fields, "extra")
	delete(fields, "resolution_explicit")
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := fields[key]
		mapped := key
		if cfg.Fields != nil {
			var ok bool
			mapped, ok = cfg.Fields[key]
			if !ok || mapped == "" {
				if legacyVideoExtraField(key) && slices.Contains(cfg.ExtraFields, key) {
					mapped = key
				} else {
					continue
				}
			}
		}
		b, err = sjson.SetBytes(b, mapped, value)
		if err != nil {
			return "", nil, err
		}
	}
	for _, key := range cfg.ExtraFields {
		if v, ok := req.Extra[key]; ok {
			if _, reserved := fields[key]; reserved {
				return "", nil, errors.New("extra cannot override standard video fields")
			}
			b, err = sjson.SetBytes(b, key, v)
			if err != nil {
				return "", nil, err
			}
		}
	}
	if cfg.Rules != nil || cfg.BasePayload != "" {
		b, _, err = buildConfiguredVideoPayload(cfg, rt.Account, req)
		if err != nil {
			return "", nil, err
		}
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, base+cfg.SubmitPath, json.RawMessage(b), jsonVideoHeaders(cfg, rt))
	if err != nil {
		return "", nil, err
	}
	if cfg.SubmitFallbackPath != "" && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed) {
		resp, err = doVideoUpstream(ctx, rt, http.MethodPost, base+cfg.SubmitFallbackPath, json.RawMessage(b), jsonVideoHeaders(cfg, rt))
		if err != nil {
			return "", nil, err
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.Body, newVideoUpstreamFailure(resp, rt)
	}
	id := videoConfiguredValue(resp.Body, cfg.TaskIDPath).String()
	if id == "" {
		return "", resp.Body, fmt.Errorf("%w: upstream returned no task id at configured path", ErrVideoSubmitOutcomeUnknown)
	}
	return id, resp.Body, nil
}
func (*JSONVideoProvider) Query(ctx context.Context, rt *VideoRuntime, id string) (VideoProgress, error) {
	if rt == nil || rt.Account == nil || strings.TrimSpace(rt.BaseURL) == "" || strings.TrimSpace(id) == "" {
		return VideoProgress{}, errors.New("video runtime, base URL and task id are required")
	}
	cfg, err := videoJSONConfig(rt.Account)
	if err != nil {
		return VideoProgress{}, err
	}
	parts := strings.SplitN(cfg.QueryPath, "?", 2)
	target := strings.TrimRight(rt.BaseURL, "/") + strings.ReplaceAll(parts[0], "{id}", url.PathEscape(id))
	if len(parts) == 2 {
		target += "?" + strings.ReplaceAll(parts[1], "{id}", url.QueryEscape(id))
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodGet, target, nil, jsonVideoHeaders(cfg, rt))
	if err != nil {
		return VideoProgress{}, err
	}
	if resp.StatusCode == http.StatusNotFound && cfg.BasePayload == VideoProtocolOpenAIVideo {
		return VideoProgress{Status: VideoTaskExpired, Raw: resp.Body}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VideoProgress{}, newVideoUpstreamFailure(resp, rt)
	}
	rawStatus := videoConfiguredValue(resp.Body, cfg.StatusPath).String()
	status := cfg.Statuses[rawStatus]
	if status == "" {
		status = VideoTaskStatus(rawStatus)
	}
	if !status.IsValid() {
		return VideoProgress{}, fmt.Errorf("unmapped upstream video status %q", rawStatus)
	}
	progress := VideoProgress{Status: status, Raw: resp.Body, Progress: int(videoConfiguredValue(resp.Body, cfg.ProgressPath).Int())}
	if status == VideoTaskSucceeded {
		progress.Result = &VideoResult{UpstreamURL: videoConfiguredValue(resp.Body, cfg.URLPath).String(), DurationSec: int(videoConfiguredValue(resp.Body, cfg.DurationPath).Int()), Resolution: normalizeVideoTaskResolution(videoConfiguredValue(resp.Body, cfg.ResolutionPath).String())}
		if progress.Result.UpstreamURL == "" && cfg.ContentPath != "" {
			progress.Result.UpstreamURL = strings.TrimRight(rt.BaseURL, "/") + strings.ReplaceAll(cfg.ContentPath, "{id}", url.PathEscape(id))
			headers := map[string]string{"Authorization": "Bearer " + rt.Credential}
			for k, v := range jsonVideoHeaders(cfg, rt) {
				headers[k] = v
			}
			progress.Result.UpstreamHeaders = headers
		}
	}
	if status == VideoTaskFailed {
		progress.Error = videoUpstreamError(resp)
		if message := videoConfiguredValue(resp.Body, cfg.ErrorPath); message.Type == gjson.String && strings.TrimSpace(message.Str) != "" {
			progress.Error.Message = message.Str
		}
		if progress.Error.Message == fmt.Sprintf("upstream returned status %d", resp.StatusCode) {
			progress.Error.Message = "video generation failed"
		}
	}
	return videoProgressWithUpstreamStatus(progress, resp.StatusCode), nil
}

func videoConfiguredValue(body []byte, selectors string) gjson.Result {
	for _, selector := range strings.Split(selectors, "||") {
		if selector != "" {
			value := gjson.GetBytes(body, selector)
			if value.Exists() && value.Type != gjson.Null && !(value.Type == gjson.String && strings.TrimSpace(value.Str) == "") {
				return value
			}
		}
	}
	return gjson.Result{}
}

func ValidateVideoAccountConfiguration(account *Account) error {
	if account == nil || account.VideoProtocol() == "" {
		return nil
	}
	if account.getExtraInt("video_concurrency") < 0 {
		return errors.New("video_concurrency must be >= 0")
	}
	if _, err := videoModelCapabilities(account); err != nil {
		return err
	}
	switch account.VideoProtocol() {
	case VideoProtocolGrok:
		if account.Platform != PlatformGrok {
			return errors.New("grok_video requires a Grok platform account")
		}
		return nil
	case VideoProtocolOpenAIVideo, VideoProtocolSeedanceArk, VideoProtocolWan, VideoProtocolMiniMax:
		return nil
	case VideoProtocolJSON:
		if account.GetCredential("video_adaptation_source_id") != "" && account.Credentials["video_protocol_config"] == nil {
			return nil
		}
		_, err := videoJSONConfig(account)
		return err
	default:
		return ErrVideoProviderNotFound
	}
}
