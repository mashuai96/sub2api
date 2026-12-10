//go:build unit

package service

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestUpstreamContractSelectedGroupGuidanceAndSafety(t *testing.T) {
	policy := upstreamcontract.Settings{Enabled: true, Scope: "selected", GroupIDs: []int64{7}, Guidance: true, Monitor: true}
	for _, group := range []int64{7, 8} {
		for _, stream := range []bool{false, true} {
			r := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(r)
			ctx := upstreamcontract.WithScope(context.Background(), policy, group)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil).WithContext(ctx)
			f := upstreamReasonFailure(403, nil, []byte(`{"error":{"type":"permission_error","reason":"content_blocked","message":"original upstream message"}}`))
			require.True(t, WriteUpstreamReasonFailure(c, f, "messages", stream))
			require.False(t, f.ShouldRetryNextAccount())
			require.True(t, f.RecoveryReplayDenied)
			require.True(t, f.SuppressAccountHealth)
			require.Contains(t, r.Body.String(), "original upstream message")
			require.Contains(t, r.Body.String(), "content_blocked")
			if group == 7 {
				require.Contains(t, r.Body.String(), `"action":"revise_input"`)
			} else {
				require.NotContains(t, r.Body.String(), `"handling"`)
			}
			if !stream {
				require.Equal(t, 403, r.Code)
				require.Equal(t, "false", r.Header().Get("X-Should-Retry"))
			}
		}
	}
	ctx := upstreamcontract.WithScope(context.Background(), policy, 7)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil).WithContext(ctx)
	out, changed := sanitizeClassifiedStreamError(nil, []byte(`{"type":"response.failed","response":{"id":"r1","error":{"reason":"audit_unavailable"}}}`), "response.failed", c)
	require.True(t, changed)
	require.Equal(t, "r1", gjson.GetBytes(out, "response.id").String())
	require.Equal(t, "wait_then_retry", gjson.GetBytes(out, "response.error.handling.action").String())
}
