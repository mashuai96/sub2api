package service

import (
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"net/http"
	"strings"
)

func videoRuleMatches(r VideoPriceRule, req VideoRequest) bool {
	return (r.Model == "" || r.Model == "*" || strings.EqualFold(r.Model, req.Model)) &&
		(r.Quality == "" || strings.EqualFold(r.Quality, req.Quality)) &&
		(r.Resolution == "" || NormalizeVideoBillingResolutionOrDefault(r.Resolution) == req.Resolution) &&
		req.DurationSec >= r.MinDuration && (r.MaxDuration == 0 || req.DurationSec <= r.MaxDuration) &&
		(r.InputMode == "" || r.InputMode == videoInputMode(req)) &&
		(r.GenerateAudio == nil || (req.GenerateAudio != nil && *r.GenerateAudio == *req.GenerateAudio)) &&
		(r.HasReferenceVideo == nil || *r.HasReferenceVideo == (len(req.ReferenceVideos) > 0))
}

// Only unified tasks use this gate. Absence is not a zero price, and a native
// video default must not silently become a price for an unrelated provider.
func requireExplicitVideoPrice(p *VideoGroupPricing, req VideoRequest) error {
	if p != nil {
		for _, rule := range p.Rules {
			if videoRuleMatches(rule, req) {
				return nil
			}
		}
		var price *float64
		if p.Mode == VideoPricingPerRequest {
			switch req.Resolution {
			case "480p":
				price = p.PerRequestPrice480P
			case "720p":
				price = p.PerRequestPrice720P
			case "1080p":
				price = p.PerRequestPrice1080P
			}
		} else {
			price = LookupVideoModelPrice(p.ModelPrices, req.Model, req.Resolution)
			if price == nil {
				switch req.Resolution {
				case "480p":
					price = p.Price480P
				case "720p":
					price = p.Price720P
				case "1080p":
					price = p.Price1080P
				}
			}
		}
		if price != nil && validVideoMoney(*price) {
			return nil
		}
	}
	return infraerrors.New(http.StatusBadRequest, "VIDEO_PRICE_NOT_CONFIGURED", "no explicit video price matches this model, mode and resolution")
}
