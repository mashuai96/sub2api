package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
	"time"
)

func TestJointRouteDiagnostic(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	fallback := noAccountErrorClassification{Status: 503, ErrType: "api_error"}
	err := &service.OpenAISelectionDenial{Cause: service.ErrNoAvailableAccounts, Reason: "runtime_blocked", RetryAt: time.Now().Add(4 * time.Second)}
	require.Equal(t, 503, classifyRouteSelection(c, err, fallback, true).Status)
	require.Equal(t, "4", c.Writer.Header().Get("Retry-After"))
	err.Reason = "image_model_not_supported"
	require.Equal(t, 404, classifyRouteSelection(c, err, fallback, true).Status)
	require.Empty(t, c.Writer.Header().Get("Retry-After"))
	require.Equal(t, 503, classifyRouteSelection(c, err, fallback, false).Status)
	err.Reason = "chat_tools_require_responses"
	require.Equal(t, 400, classifyRouteSelection(c, err, fallback, false).Status)
	observePendingQueue(c, gatewayQueueFullCode)
	require.Equal(t, "1", c.Writer.Header().Get("Retry-After"))
}
