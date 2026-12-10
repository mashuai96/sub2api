package service

import "strings"

// Legacy video metadata is retained for the unchanged 9010 cache/DB projection only.
// No legacy task creation, adapter, polling or pricing execution is registered.
type VideoPricingMode string

const (
	VideoPricingPerSecond  VideoPricingMode = "per_second"
	VideoPricingPerRequest VideoPricingMode = "per_request"
)

// NormalizeVideoPricingMode 归一化计费模式，未知值回落到按秒（历史行为）。
func NormalizeVideoPricingMode(mode string) VideoPricingMode {
	if VideoPricingMode(strings.TrimSpace(mode)) == VideoPricingPerRequest {
		return VideoPricingPerRequest
	}
	return VideoPricingPerSecond
}

type VideoPriceRule struct {
	Model             string           `json:"model,omitempty"`
	Quality           string           `json:"quality,omitempty"`
	Resolution        string           `json:"resolution,omitempty"`
	MinDuration       int              `json:"min_duration,omitempty"`
	MaxDuration       int              `json:"max_duration,omitempty"`
	Mode              VideoPricingMode `json:"mode"`
	UnitPrice         float64          `json:"unit_price"`
	InputMode         string           `json:"input_mode,omitempty"`
	GenerateAudio     *bool            `json:"generate_audio,omitempty"`
	HasReferenceVideo *bool            `json:"has_reference_video,omitempty"`
	PriceMultiplier   *float64         `json:"price_multiplier,omitempty"`
}
