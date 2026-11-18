package service

import (
	"context"
	"strings"
)

// VideoGroupPricing 是分组级的视频计费配置快照。
//
// 之所以不复用 VideoPriceConfig：那个结构只承载"每秒价"，
// 而视频需要两种口径（按秒 / 按次）并存，且按次还要分三档分辨率。
// 这里把两种口径放在同一个结构里，由 Mode 决定取哪一组。
type VideoGroupPricing struct {
	Strict bool
	Rules  []VideoPriceRule
	Mode   VideoPricingMode

	// 按秒价（USD/秒）
	Price480P  *float64
	Price720P  *float64
	Price1080P *float64

	// 按次价（USD/次）
	PerRequestPrice480P  *float64
	PerRequestPrice720P  *float64
	PerRequestPrice1080P *float64

	// Native model overrides always remain USD/second, independent of Mode.
	ModelPrices map[string]map[string]float64

	// 视频独立倍率
	RateIndependent bool
	RateMultiplier  float64

	// 每用户在途任务上限，0 表示不限制
	MaxInflightPerUser int
}

// VideoGroupPricingRepository 读取分组视频计费配置。
type VideoGroupPricingRepository interface {
	GetVideoGroupPricing(ctx context.Context, groupID int64) (*VideoGroupPricing, error)
}

// effectiveVideoRateMultiplier 解析本次请求实际生效的视频倍率：
// Independent video rates override the effective user/group rate; peak token
// multipliers are not applied to video pricing.
func effectiveVideoRateMultiplier(pricing *VideoGroupPricing, fallbackGroupMultiplier float64) float64 {
	if pricing == nil {
		return fallbackGroupMultiplier
	}
	if pricing.RateIndependent {
		if pricing.RateMultiplier < 0 {
			return 0
		}
		return pricing.RateMultiplier
	}
	return fallbackGroupMultiplier
}

// videoPerSecondUnitPrice 返回按秒模式的每秒单价。
// 优先级：按模型族覆盖 → 分组平铺三档 → 代码默认价。
func (s *BillingService) videoPerSecondUnitPrice(model, resolution string, pricing *VideoGroupPricing) float64 {
	normalized := NormalizeVideoBillingResolutionOrDefault(resolution)
	if pricing != nil {
		if price := LookupVideoModelPrice(pricing.ModelPrices, model, normalized); price != nil {
			return *price
		}
		switch normalized {
		case VideoBillingResolution480P:
			if pricing.Price480P != nil {
				return *pricing.Price480P
			}
		case VideoBillingResolution720P:
			if pricing.Price720P != nil {
				return *pricing.Price720P
			}
		case VideoBillingResolution1080P:
			if pricing.Price1080P != nil {
				return *pricing.Price1080P
			}
		}
	}
	return s.getDefaultVideoPrice(model, normalized)
}

// Per-request overrides use explicit fields/rules. Existing model prices remain
// USD/second for native video routes; never reinterpret them as USD/request.
func (s *BillingService) videoPerRequestUnitPrice(model, resolution string, pricing *VideoGroupPricing) float64 {
	normalized := NormalizeVideoBillingResolutionOrDefault(resolution)
	if pricing != nil {
		switch normalized {
		case VideoBillingResolution480P:
			if pricing.PerRequestPrice480P != nil {
				return *pricing.PerRequestPrice480P
			}
		case VideoBillingResolution720P:
			if pricing.PerRequestPrice720P != nil {
				return *pricing.PerRequestPrice720P
			}
		case VideoBillingResolution1080P:
			if pricing.PerRequestPrice1080P != nil {
				return *pricing.PerRequestPrice1080P
			}
		}
	}
	// 兜底：按秒价 × 默认时长，避免按次模式下漏配价格导致免费。
	perSecond := s.videoPerSecondUnitPrice(model, normalized, pricing)
	return perSecond * float64(VideoBillingDefaultDurationSeconds)
}

// CalculateVideoCostByMode 是视频计费的统一入口，按模式分发。
//
// 按秒：每秒单价 × 实际时长 × 数量 × 倍率
// 按次：每次单价 × 数量 × 倍率（时长不参与价格）
func (s *BillingService) CalculateVideoCostByMode(
	mode VideoPricingMode,
	model, resolution string,
	videoCount, durationSeconds int,
	pricing *VideoGroupPricing,
	rateMultiplier float64,
) *CostBreakdown {
	if videoCount <= 0 {
		return &CostBreakdown{}
	}
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	normalized := NormalizeVideoBillingResolutionOrDefault(resolution)

	if NormalizeVideoPricingMode(string(mode)) == VideoPricingPerRequest {
		unit := s.videoPerRequestUnitPrice(model, normalized, pricing)
		total := unit * float64(videoCount)
		return &CostBreakdown{
			TotalCost:   total,
			ActualCost:  total * rateMultiplier,
			BillingMode: string(BillingModeVideo),
		}
	}

	seconds := durationSeconds
	if seconds <= 0 {
		seconds = VideoBillingDefaultDurationSeconds
	}
	unit := s.videoPerSecondUnitPrice(model, normalized, pricing)
	total := unit * float64(seconds) * float64(videoCount)
	return &CostBreakdown{
		TotalCost:   total,
		ActualCost:  total * rateMultiplier,
		BillingMode: string(BillingModeVideo),
	}
}

// EstimateVideoHold 计算提交时的预扣金额。
//
// 按秒模式按 provider 允许的最大时长预扣（防止余额模式下透支后跑长视频），
// 按次模式预扣即终价。
func (s *BillingService) EstimateVideoHold(
	mode VideoPricingMode,
	model, resolution string,
	durationSeconds int,
	cap VideoCapability,
	pricing *VideoGroupPricing,
	rateMultiplier float64,
) float64 {
	if NormalizeVideoPricingMode(string(mode)) == VideoPricingPerRequest {
		return s.CalculateVideoCostByMode(mode, model, resolution, 1, durationSeconds, pricing, rateMultiplier).ActualCost
	}
	maxSeconds := cap.MaxDurationSec
	if maxSeconds <= 0 {
		maxSeconds = VideoBillingMaxDurationSeconds
	}
	if durationSeconds > maxSeconds {
		maxSeconds = durationSeconds
	}
	return s.CalculateVideoCostByMode(mode, model, resolution, 1, maxSeconds, pricing, rateMultiplier).ActualCost
}

// NormalizeVideoPricingModeOrDefault 供 repository 层把数据库字符串转成枚举。
func NormalizeVideoPricingModeOrDefault(mode string) VideoPricingMode {
	return NormalizeVideoPricingMode(strings.TrimSpace(mode))
}

// billingTierLabel 决定 usage_logs.billing_tier：
// 视频任务优先落计费口径标签（per_second / per_request），
// 图片沿用画质档位标签，其余为空。
func billingTierLabel(result *OpenAIForwardResult) *string {
	if result != nil {
		if tier := strings.TrimSpace(result.BillingTierOverride); tier != "" {
			return &tier
		}
	}
	return nil
}
