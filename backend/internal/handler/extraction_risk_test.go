package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestExtractionExhaustionKeepsOrdinaryErrorsAndReportsIsolatedOutage(t *testing.T) {
	require.False(t, writeExtractionExhausted(nil, 502))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	require.False(t, writeExtractionExhausted(c, 502))
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	require.False(t, writeExtractionExhausted(c, 502))
	slot := &extractionrisk.Slot{}
	slot.Set(&extractionrisk.Permit{TargetGroupID: 2})
	c.Request = c.Request.WithContext(extractionrisk.WithSlot(c.Request.Context(), slot))
	require.False(t, writeExtractionExhausted(c, 400))
	require.True(t, writeExtractionExhausted(c, 502))
	require.Equal(t, 503, w.Code)
	require.Equal(t, "30", w.Header().Get("Retry-After"))
	require.Contains(t, w.Body.String(), "extraction_target_unavailable")
}
