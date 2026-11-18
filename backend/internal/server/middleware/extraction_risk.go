package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Wrap the existing group gate, retaining its position after original model
// permissions and before any composite/serverless/account routing.
func ExtractionRisk(settings *service.SettingService, next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settings == nil || settings.ExtractionRisk == nil || !isAntiDistillationGeneration(c) {
			next(c)
			return
		}
		key, ok := GetAPIKeyFromContext(c)
		if !ok || key == nil || key.Group == nil || key.Group.Platform != service.PlatformOpenAI {
			next(c)
			return
		}
		slot := &extractionrisk.Slot{}
		ctx := extractionrisk.WithSlot(c.Request.Context(), slot)
		ctx = extractionrisk.WithDenialReporter(ctx, func(err error) { service.WriteExtractionDenial(c, err) })
		ctx = service.WithExtractionQueueCheck(ctx)
		c.Request = c.Request.WithContext(ctx)
		c.Set("extraction_risk_manager", settings.ExtractionRisk)
		c.Set("extraction_risk_slot", slot)
		defer slot.Finish()
		if isResponsesWebSocketRoute(c) {
			next(c)
			return
		}
		body, ok := readAdmissionRequestBody(c)
		if !ok {
			return
		}
		bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
		permit, err := settings.ExtractionRisk.Begin(bounded, key.UserID, key.Group.ID, body, key.ID)
		cancel()
		if err != nil {
			service.WriteExtractionDenial(c, err)
			return
		}
		slot.Set(permit)
		if permit != nil && permit.Policy.Mode == "enforce" && key.Group.Platform != service.PlatformOpenAI {
			service.WriteExtractionDenial(c, &extractionrisk.Denial{Code: "extraction_protocol_not_enabled", Message: "Automatic protection for this protocol is not enabled; contact the administrator", Status: 409})
			return
		}
		if permit != nil && permit.TargetGroupID > 0 {
			path := strings.TrimRight(c.Request.URL.Path, "/")
			if key.Group.Platform != service.PlatformOpenAI || !(strings.HasSuffix(path, "/responses") || strings.HasSuffix(path, "/chat/completions")) {
				service.WriteExtractionDenial(c, &extractionrisk.Denial{Code: "extraction_route_unsupported", Message: "This protocol cannot safely migrate to the isolated group", Status: http.StatusConflict})
				return
			}
			if err := settings.ValidateExtractionIsolation(ctx, permit.Policy); err != nil {
				service.WriteExtractionDenial(c, extractionrisk.Unavailable())
				return
			}
		}
		next(c)
	}
}
