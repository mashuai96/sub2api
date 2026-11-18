package handler

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
)

type extractionWSTurns struct {
	mu      sync.Mutex
	permits map[int]*extractionrisk.Permit
}

func extractionTurns(c *gin.Context) *extractionWSTurns {
	if v, ok := c.Get("extraction_ws_turns"); ok {
		return v.(*extractionWSTurns)
	}
	state := &extractionWSTurns{permits: make(map[int]*extractionrisk.Permit)}
	c.Set("extraction_ws_turns", state)
	return state
}

func beginExtractionWSTurn(c *gin.Context, key *service.APIKey, body []byte, turn int) error {
	value, ok := c.Get("extraction_risk_manager")
	if !ok {
		return nil
	}
	manager, ok := value.(*extractionrisk.Manager)
	if !ok {
		return nil
	}
	value, _ = c.Get("extraction_risk_slot")
	slot, ok := value.(*extractionrisk.Slot)
	if !ok {
		return extractionrisk.Unavailable()
	}
	state := extractionTurns(c)
	state.mu.Lock()
	defer state.mu.Unlock()
	if existing, ok := state.permits[turn]; ok {
		slot.Set(existing)
		return nil
	}
	if len(state.permits) > 8 {
		return extractionrisk.Unavailable()
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	permit, err := manager.Begin(ctx, key.UserID, key.Group.ID, body, key.ID)
	if err != nil {
		return err
	}
	if permit != nil {
		permit.NativeWS = true
	}
	slot.Set(permit)
	target := int64(0)
	if permit != nil {
		target = permit.TargetGroupID
	}
	if old, exists := c.Get("extraction_ws_route"); exists && old.(int64) != target {
		slot.Finish()
		return &extractionrisk.Denial{Code: "extraction_ws_reconnect_required", Message: "The routing policy changed; reconnect with complete portable history", Status: 409, RetryAfter: 1}
	}
	if target > 0 && key.Group.Platform != service.PlatformOpenAI {
		slot.Finish()
		return extractionrisk.Unavailable()
	}
	c.Set("extraction_ws_route", target)
	state.permits[turn] = permit
	return nil
}

func rejectExtractionWS(ctx context.Context, conn *coderws.Conn, err error) error {
	denial := extractionrisk.Unavailable()
	errors.As(err, &denial)
	payload, _ := json.Marshal(map[string]any{"type": "error", "status": denial.Status, "error": map[string]any{"type": "request_protection_error", "code": denial.Code, "message": denial.Message, "retry_after": denial.RetryAfter}})
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_ = conn.Write(bounded, coderws.MessageText, payload)
	return service.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, denial.Code, err)
}

func finishExtractionWSTurn(c *gin.Context, turn int, result *service.OpenAIForwardResult, turnErr error) {
	value, ok := c.Get("extraction_ws_turns")
	if !ok {
		return
	}
	state := value.(*extractionWSTurns)
	state.mu.Lock()
	p := state.permits[turn]
	var retired []*extractionrisk.Permit
	if turnErr == nil {
		for n, old := range state.permits {
			if n < turn-1 {
				retired = append(retired, old)
				delete(state.permits, n)
			}
		}
	}
	state.mu.Unlock()
	for _, old := range retired {
		old.Finish()
	}
	if p == nil {
		return
	}
	if result != nil {
		p.Usage(result.Usage.OutputTokens, !result.UsageUnavailable, turnErr == nil && !result.UsageUnavailable && !result.ClientDisconnect)
	}
	if turnErr == nil {
		p.Finish()
	}
}

func finishExtractionWS(c *gin.Context) {
	value, ok := c.Get("extraction_ws_turns")
	if !ok {
		return
	}
	state := value.(*extractionWSTurns)
	state.mu.Lock()
	defer state.mu.Unlock()
	for _, p := range state.permits {
		p.Finish()
	}
}

func writeExtractionExhausted(c *gin.Context, status int) bool {
	if status < 500 || c == nil || c.Request == nil {
		return false
	}
	p := extractionrisk.FromContext(c.Request.Context())
	if p == nil || (p.TargetGroupID == 0 && p.PinnedAccountID == 0) || status < 500 {
		return false
	}
	service.WriteExtractionDenial(c, &extractionrisk.Denial{Code: "extraction_target_unavailable", Message: "Isolated route is temporarily unavailable; retry later or contact the administrator", Status: 503, RetryAfter: 30})
	return true
}
