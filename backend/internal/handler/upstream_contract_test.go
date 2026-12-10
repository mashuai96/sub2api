package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestContractMiddlewareScopesMonitoringToEntranceGroup(t *testing.T) {
	for _, groupID := range []int64{7, 8} {
		for _, monitor := range []bool{true, false} {
			value := `{"enabled":true,"scope":"selected","group_ids":[7],"guidance":true,"monitor":true}`
			if !monitor {
				value = `{"enabled":true,"scope":"selected","group_ids":[7],"guidance":true,"monitor":false}`
			}
			svc := service.NewSettingService(&settingHandlerPublicRepoStub{values: map[string]string{upstreamcontract.SettingKey: value}}, nil)
			svc.ConfigureUpstreamContract(nil)
			r := gin.New()
			r.Use(func(c *gin.Context) {
				ctx := context.WithValue(c.Request.Context(), ctxkey.Group, &service.Group{ID: groupID})
				ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "fixture")
				c.Request = c.Request.WithContext(ctx)
				c.Next()
			}, UpstreamContractMiddleware(svc))
			r.POST("/v1/responses", func(c *gin.Context) {
				require.Equal(t, groupID == 7, upstreamcontract.GuidanceEnabled(c.Request.Context()))
				// Composite dispatch can change the target; policy remains scoped to
				// the authenticated entrance group selected by the user.
				c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.Group, &service.Group{ID: 99}))
				c.JSON(403, gin.H{"error": gin.H{"reason": "content_blocked"}})
			})
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", nil))
			require.Equal(t, 403, rec.Code)
			// A nil fixture DB counts one attempted collection as unavailable.
			expected := uint64(0)
			if groupID == 7 && monitor {
				expected = 1
			}
			require.Equal(t, expected, svc.UpstreamContract.Health().WriteFailures)
		}
	}
}
func TestContractWriterPreservesSSEFlushAndTrailer(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	w := &contractCaptureWriter{ResponseWriter: c.Writer}
	w.Header().Set("Content-Type", "text/event-stream")
	n, err := w.WriteString(": heartbeat\n\n")
	require.NoError(t, err)
	require.Equal(t, 13, n)
	require.NoError(t, w.FlushError())
	require.True(t, rec.Flushed)
	_, err = w.Write([]byte("data: {\"choices\":[{\"finish_reason\":\"content_filter\"}]}\n\n"))
	require.NoError(t, err)
	w.Header().Set(http.TrailerPrefix+"X-Sub2-Probe-Guard", "synthetic")
	require.Equal(t, map[string]string{"probe": "probe_guard"}, w.observer.Finish(w.Header()))
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), "content_filter")
}
