package service

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseGrokVideoStatus(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		wantStatus    VideoTaskStatus
		wantModerated bool
		wantURL       string
		wantDuration  int
	}{
		{
			name:       "pending maps to processing",
			body:       `{"status":"pending","progress":42}`,
			wantStatus: VideoTaskProcessing,
		},
		{
			name:         "done with url maps to succeeded",
			body:         `{"status":"done","video":{"url":"https://x/v.mp4","duration":8,"respect_moderation":true}}`,
			wantStatus:   VideoTaskSucceeded,
			wantURL:      "https://x/v.mp4",
			wantDuration: 8,
		},
		{
			name:          "done without url and moderation false is billable success",
			body:          `{"status":"done","video":{"respect_moderation":false}}`,
			wantStatus:    VideoTaskSucceeded,
			wantModerated: true,
		},
		{
			name:       "failed without cost maps to failed",
			body:       `{"status":"failed","error":{"message":"boom"}}`,
			wantStatus: VideoTaskFailed,
		},
		{
			name:          "failed with cost is billed as moderated success",
			body:          `{"status":"failed","cost_in_usd_ticks":120}`,
			wantStatus:    VideoTaskSucceeded,
			wantModerated: true,
		},
		{
			name:       "expired maps to expired",
			body:       `{"status":"expired"}`,
			wantStatus: VideoTaskExpired,
		},
		{
			name:       "unknown status stays processing to avoid premature failure",
			body:       `{"status":"weird"}`,
			wantStatus: VideoTaskProcessing,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseGrokVideoStatus([]byte(tc.body))
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			if got.Result != nil {
				if got.Result.Moderated != tc.wantModerated {
					t.Errorf("moderated = %v, want %v", got.Result.Moderated, tc.wantModerated)
				}
				if tc.wantURL != "" && got.Result.UpstreamURL != tc.wantURL {
					t.Errorf("url = %q, want %q", got.Result.UpstreamURL, tc.wantURL)
				}
				if tc.wantDuration > 0 && got.Result.DurationSec != tc.wantDuration {
					t.Errorf("duration = %d, want %d", got.Result.DurationSec, tc.wantDuration)
				}
			} else if tc.wantModerated || tc.wantURL != "" {
				t.Fatalf("result is nil but test expects a result")
			}
		})
	}
}

func TestParseOpenAIVideoStatus(t *testing.T) {
	tests := []struct {
		body       string
		wantStatus VideoTaskStatus
		wantURL    string
	}{
		{`{"status":"queued"}`, VideoTaskProcessing, ""},
		{`{"status":"succeeded","video":{"url":"https://cdn/a.mp4"}}`, VideoTaskSucceeded, "https://cdn/a.mp4"},
		{`{"status":"completed","output":{"url":"https://cdn/b.mp4"}}`, VideoTaskSucceeded, "https://cdn/b.mp4"},
		{`{"status":"failed","error":{"message":"nope"}}`, VideoTaskFailed, ""},
		{`{"status":"expired"}`, VideoTaskExpired, ""},
		{`{"status":"cancelled"}`, VideoTaskCanceled, ""},
	}
	for _, tc := range tests {
		got := parseOpenAIVideoStatus([]byte(tc.body))
		if got.Status != tc.wantStatus {
			t.Errorf("body=%s status=%q want %q", tc.body, got.Status, tc.wantStatus)
		}
		if tc.wantURL != "" && (got.Result == nil || got.Result.UpstreamURL != tc.wantURL) {
			t.Errorf("body=%s url mismatch, want %q", tc.body, tc.wantURL)
		}
	}
}

func TestCalculateVideoCostByMode(t *testing.T) {
	billing := &BillingService{cfg: nil, fallbackPrices: map[string]*ModelPricing{}}
	perSecond := 0.07
	perRequest := 0.50
	pricing := &VideoGroupPricing{
		Mode:                VideoPricingPerSecond,
		Price720P:           &perSecond,
		PerRequestPrice720P: &perRequest,
	}

	t.Run("per_second multiplies duration", func(t *testing.T) {
		cost := billing.CalculateVideoCostByMode(VideoPricingPerSecond, "m", "720p", 1, 8, pricing, 1.0)
		want := 0.07 * 8
		if diff := cost.ActualCost - want; diff > 1e-9 || diff < -1e-9 {
			t.Fatalf("actual = %v, want %v", cost.ActualCost, want)
		}
	})

	t.Run("per_request ignores duration", func(t *testing.T) {
		cost := billing.CalculateVideoCostByMode(VideoPricingPerRequest, "m", "720p", 1, 15, pricing, 1.0)
		if diff := cost.ActualCost - 0.50; diff > 1e-9 || diff < -1e-9 {
			t.Fatalf("actual = %v, want 0.5", cost.ActualCost)
		}
	})

	t.Run("rate multiplier applies to both modes", func(t *testing.T) {
		sec := billing.CalculateVideoCostByMode(VideoPricingPerSecond, "m", "720p", 1, 8, pricing, 1.5)
		req := billing.CalculateVideoCostByMode(VideoPricingPerRequest, "m", "720p", 1, 8, pricing, 1.5)
		if diff := sec.ActualCost - 0.07*8*1.5; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("per_second with multiplier = %v", sec.ActualCost)
		}
		if diff := req.ActualCost - 0.50*1.5; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("per_request with multiplier = %v", req.ActualCost)
		}
	})

	t.Run("actual duration is never truncated for per_second", func(t *testing.T) {
		cost := billing.CalculateVideoCostByMode(VideoPricingPerSecond, "m", "720p", 1, 999, pricing, 1.0)
		if diff := cost.ActualCost - 0.07*999; diff > 1e-9 || diff < -1e-9 {
			t.Fatalf("actual = %v, want %v", cost.ActualCost, 0.07*999)
		}
	})

	t.Run("per_request falls back to per-second times default duration", func(t *testing.T) {
		// 未配按次价时不能算出 0 元。
		onlySecond := &VideoGroupPricing{Price720P: &perSecond}
		cost := billing.CalculateVideoCostByMode(VideoPricingPerRequest, "m", "720p", 1, 8, onlySecond, 1.0)
		if cost.ActualCost <= 0 {
			t.Fatalf("actual = %v, want > 0", cost.ActualCost)
		}
	})
}

func TestEstimateVideoHoldUsesMaxDuration(t *testing.T) {
	billing := &BillingService{cfg: nil, fallbackPrices: map[string]*ModelPricing{}}
	perSecond := 0.10
	pricing := &VideoGroupPricing{Price720P: &perSecond}
	capability := VideoCapability{MaxDurationSec: 15}

	// 请求 3 秒，但预扣按最大 15 秒算，避免余额模式下透支后跑长视频。
	hold := billing.EstimateVideoHold(VideoPricingPerSecond, "m", "720p", 3, capability, pricing, 1.0)
	if diff := hold - 0.10*15; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("hold = %v, want %v", hold, 0.10*15)
	}
}

func TestValidateVideoRequest(t *testing.T) {
	capability := VideoCapability{
		Resolutions:    []string{"480p", "720p"},
		MinDurationSec: 1,
		MaxDurationSec: 15,
	}

	if err := ValidateVideoRequest(capability, VideoRequest{Model: "m", Prompt: "p", Resolution: "720p", DurationSec: 8}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := ValidateVideoRequest(capability, VideoRequest{Model: "", Prompt: "p", Resolution: "720p"}); err == nil {
		t.Error("expected error for missing model")
	}
	if err := ValidateVideoRequest(capability, VideoRequest{Model: "m", Resolution: "720p"}); err == nil {
		t.Error("expected error for missing prompt and image")
	}
	if err := ValidateVideoRequest(capability, VideoRequest{Model: "m", Prompt: "p", Resolution: "1080p"}); err == nil {
		t.Error("expected error for unsupported resolution")
	}
	if err := ValidateVideoRequest(capability, VideoRequest{Model: "m", Prompt: "p", Resolution: "720p", DurationSec: 99}); err == nil {
		t.Error("expected error for duration out of range")
	}
}

func TestVideoTaskStatusTerminal(t *testing.T) {
	terminal := []VideoTaskStatus{VideoTaskSucceeded, VideoTaskFailed, VideoTaskExpired, VideoTaskCanceled}
	for _, s := range terminal {
		if !s.IsTerminal() {
			t.Errorf("%q should be terminal", s)
		}
	}
	for _, s := range []VideoTaskStatus{VideoTaskQueued, VideoTaskProcessing} {
		if s.IsTerminal() {
			t.Errorf("%q should not be terminal", s)
		}
	}
}

func TestVideoResultNeverLeaksUpstreamURL(t *testing.T) {
	// UpstreamURL 带 json:"-"，序列化后不得出现。
	res := VideoResult{UpstreamURL: "https://upstream.example/v.mp4", URL: "https://cdn.ours/v.mp4"}
	encoded, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	for key, value := range raw {
		if s, ok := value.(string); ok && s == "https://upstream.example/v.mp4" {
			t.Fatalf("upstream url leaked in field %q", key)
		}
	}
	if raw["url"] != "https://cdn.ours/v.mp4" {
		t.Fatalf("url field = %v", raw["url"])
	}
}

func TestDetectVideoContentTypeAndExtension(t *testing.T) {
	// mp4 的 ftyp box 头部
	mp4Header := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	ct := detectVideoContentType(mp4Header, "")
	if ct != "video/mp4" {
		t.Errorf("content type = %q, want video/mp4", ct)
	}
	if ext := extensionForVideoContentType(ct); ext != ".mp4" {
		t.Errorf("extension = %q, want .mp4", ext)
	}
	// 未知字节也不能兜底成 .png
	if ext := extensionForVideoContentType("application/octet-stream"); ext != ".mp4" {
		t.Errorf("fallback extension = %q, want .mp4", ext)
	}
}

func TestVideoCapabilityNormalizeDuration(t *testing.T) {
	capability := VideoCapability{MinDurationSec: 1, MaxDurationSec: 15, DefaultDurationSec: 8}
	tests := []struct {
		in   int
		want int
	}{
		{0, 8},    // 未指定走默认
		{-5, 8},   // 非法走默认
		{1, 1},    // 下界
		{8, 8},    // 区间内
		{15, 15},  // 上界
		{999, 15}, // 超界收敛，防套利
	}
	for _, tc := range tests {
		if got := capability.NormalizeDuration(tc.in); got != tc.want {
			t.Errorf("NormalizeDuration(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
	// 空能力回退到全局常量
	empty := VideoCapability{}
	if got := empty.NormalizeDuration(0); got != VideoBillingDefaultDurationSeconds {
		t.Errorf("empty capability default = %d, want %d", got, VideoBillingDefaultDurationSeconds)
	}
}

func TestVideoCapabilitySupportsResolution(t *testing.T) {
	capability := VideoCapability{Resolutions: []string{"480p", "720p"}}
	if !capability.SupportsResolution("720p") {
		t.Error("720p should be supported")
	}
	if !capability.SupportsResolution("720") {
		t.Error("720 should normalize to 720p and be supported")
	}
	if capability.SupportsResolution("1080p") {
		t.Error("1080p should not be supported")
	}
	if capability.SupportsResolution("4k") {
		t.Error("4k should not be supported")
	}
}

func TestVideoTaskViewNeverContainsInternalFields(t *testing.T) {
	upstream := "https://upstream.example/v.mp4"
	task := &VideoTask{
		TaskID:           "vidtask_abc",
		Status:           VideoTaskFailed,
		UpstreamVideoURL: &upstream,
		Error:            json.RawMessage(`{"code":"VIDEO_STORAGE_FAILED","message":"boom"}`),
	}
	encoded, err := json.Marshal(videoTaskToView(task))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	forbidden := []string{
		"user_id", "api_key_id", "account_id", "hold_amount", "actual_cost",
		"upstream_video_url", "request_payload", "billing_claimed_at",
	}
	for _, key := range forbidden {
		if _, exists := raw[key]; exists {
			t.Errorf("internal field %q leaked into VideoTaskView", key)
		}
	}
	if raw["id"] != "vidtask_abc" {
		t.Fatalf("id = %v", raw["id"])
	}
	if raw["status"] != string(VideoTaskFailed) {
		t.Fatalf("status = %v", raw["status"])
	}
}

func TestNormalizeVideoPricingMode(t *testing.T) {
	if NormalizeVideoPricingMode("per_request") != VideoPricingPerRequest {
		t.Error("per_request should map to VideoPricingPerRequest")
	}
	// 未知/空值回落按秒（历史行为），保证存量分组不受影响
	for _, v := range []string{"", "unknown", "PER_REQUEST", "per_second"} {
		if NormalizeVideoPricingMode(v) != VideoPricingPerSecond {
			t.Errorf("mode %q should fall back to per_second", v)
		}
	}
}

func TestParseSeedanceStatus(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantStatus   VideoTaskStatus
		wantURL      string
		wantDuration int
	}{
		{
			name:       "running maps to processing",
			body:       `{"status":"running"}`,
			wantStatus: VideoTaskProcessing,
		},
		{
			name:         "succeeded extracts content fields",
			body:         `{"status":"succeeded","content":{"video_url":"https://ark/v.mp4","duration":5,"resolution":"720p"}}`,
			wantStatus:   VideoTaskSucceeded,
			wantURL:      "https://ark/v.mp4",
			wantDuration: 5,
		},
		{
			name:       "succeeded without video url is a failure",
			body:       `{"status":"succeeded","content":{}}`,
			wantStatus: VideoTaskFailed,
		},
		{
			name:       "failed maps to failed",
			body:       `{"status":"failed","message":"bad prompt"}`,
			wantStatus: VideoTaskFailed,
		},
		{
			name:       "cancelled maps to canceled",
			body:       `{"status":"cancelled"}`,
			wantStatus: VideoTaskCanceled,
		},
		{
			name:       "unknown stays processing",
			body:       `{"status":"weird"}`,
			wantStatus: VideoTaskProcessing,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseSeedanceStatus([]byte(tc.body))
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			if tc.wantURL != "" {
				if got.Result == nil || got.Result.UpstreamURL != tc.wantURL {
					t.Fatalf("url = %+v, want %q", got.Result, tc.wantURL)
				}
				if tc.wantDuration > 0 && got.Result.DurationSec != tc.wantDuration {
					t.Errorf("duration = %d, want %d", got.Result.DurationSec, tc.wantDuration)
				}
			}
		})
	}
}

func TestVideoTaskViewNeverContainsStorageDeleteMarkers(t *testing.T) {
	now := time.Now().UTC()
	task := &VideoTask{
		TaskID:           "vidtask_del",
		Status:           VideoTaskSucceeded,
		StorageKey:       strPtr("video/vidtask_del.mp4"),
		StoredAt:         &now,
		StorageDeletedAt: &now,
	}
	encoded, err := json.Marshal(videoTaskToView(task))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"storage_key", "stored_at", "storage_deleted_at", "upstream_video_url"} {
		if _, exists := raw[key]; exists {
			t.Errorf("internal field %q leaked into VideoTaskView", key)
		}
	}
}
