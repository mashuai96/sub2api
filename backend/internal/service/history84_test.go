//go:build unit

package service

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAI409History84(t *testing.T) {
	s, a, key := ms74Fixture()
	ctx := context.Background()
	t.Setenv("SUBMS_WS_HTTP_BRIDGE_FALLBACK_GROUPS", "14")
	body := []byte(`{"type":"response.create","input":"new task"}`)
	_, ok := s.ACXBridgeFallback(ctx, key, body, ErrNoAvailableAccounts)
	require.False(t, ok)
	t.Setenv("SUBMS_WS_HTTP_BRIDGE_FALLBACK_GROUPS", "75")
	next, ok := s.ACXBridgeFallback(ctx, key, body, ErrNoAvailableAccounts)
	require.True(t, ok)
	require.Equal(t, *key.GroupID, next.Value(acxBridgeGroupKey{}))
	_, ok = s.ACXBridgeFallback(ctx, key, body, context.DeadlineExceeded)
	require.False(t, ok)
	_, ok = s.ACXBridgeFallback(ctx, key, []byte(`{"previous_response_id":"p","input":"next"}`), ErrNoAvailableAccounts)
	require.False(t, ok)
	require.True(t, s.isOpenAIAccountTransportCompatible(a, OpenAIACXBridgeIngress, "text"))
	a.Credentials["base_url"] = "https://other.invalid"
	require.False(t, s.isOpenAIAccountTransportCompatible(a, OpenAIACXBridgeIngress, "text"))

	r := &openAIAgentRecoveryRequest{userID: 1, keyID: 2, groupID: 3, session: "s", model: "test"}
	input := []byte(`{"input":[{"type":"tool_search_call","call_id":"one","arguments":{}},{"type":"tool_search_output","call_id":"one","tools":[]}]}`)
	err := (&OpenAIGatewayService{}).verifyOpenAIToolInputProofs(ctx, r, input, true)
	require.Error(t, err)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	require.False(t, WriteMissingCatalogNotice(c, openAIAgentRecoveryError("owner_conflict"), "m", true))
	require.True(t, WriteMissingCatalogNotice(c, err, "m", true))
	require.Contains(t, w.Body.String(), "clarification_required")
	require.False(t, WriteMissingCatalogNotice(c, err, "m", true))
	require.Empty(t, r.toolProofs)

	marker := strings.NewReplacer("continuation_context_unavailable", "previous_response_not_found", "continuation_nonportable_history", "ambiguous_tool_history", `"task"`, `"tool"`).Replace(clarification83)
	s, a, _ = ms74Fixture()
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"http://172.17.0.1:18083"}
	a.Credentials["base_url"] = "http://172.17.0.1:18083/v1"
	resp := compat409Response(409, marker)
	req := httptest.NewRequest("POST", "http://172.17.0.1:18083/v1/responses", nil)
	resp.Request = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	for _, tc := range []struct{ body, want string }{{marker, "tool"}, {strings.Replace(marker, "ambiguous_tool_history", "missing_required_call_context", 1), ""}, {strings.Replace(marker, "not_started", "possibly_started", 1), ""}} {
		f := s.acxFinalFailure(nil, a, resp, []byte(tc.body), true)
		require.NotNil(t, f)
		require.Equal(t, tc.want, f.HistoryClarification)
		require.False(t, f.ShouldRetryNextAccount())
	}
}
