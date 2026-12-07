package securityaudit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOriginalAuditHasNoExternalRiskDependency(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	// Old deployment variables must have no effect on the original audit.
	t.Setenv("VM2_RISK_URL", server.URL)
	t.Setenv("VM2_RISK_SECRET", "synthetic-unused-retired-risk-secret")
	for _, protocol := range []string{"openai_responses", "openai_chat", "anthropic_messages", "openai_completions"} {
		for _, blocked := range []bool{false, true} {
			t.Run(protocol+"/"+map[bool]string{false: "allow", true: "block"}[blocked], func(t *testing.T) {
				legacy := &fakeLegacyEngine{decision: &LegacyDecision{
					Allowed: !blocked, Blocked: blocked, StatusCode: http.StatusForbidden,
					ErrorCode: "original_policy_block", Message: "original audit decision",
				}}
				decision := NewCoordinator(legacy, nil).Check(context.Background(), Request{
					Protocol: protocol, Provider: "openai", Body: []byte(`{"input":"synthetic"}`),
				})
				require.Equal(t, !blocked, decision.AllowNextStage)
				require.EqualValues(t, 1, legacy.calls.Load())
				if blocked {
					require.Equal(t, "original_policy_block", decision.ErrorCode)
					require.Equal(t, http.StatusForbidden, decision.HTTPStatus)
				}
			})
		}
	}
	require.Zero(t, calls.Load())
}

func TestOriginalAuditLargeRequestDoesNotEnterRetiredBridge(t *testing.T) {
	legacy := &fakeLegacyEngine{decision: &LegacyDecision{Allowed: true}}
	body := []byte(`{"input":"` + strings.Repeat("x", 94<<20) + `"}`)
	decision := NewCoordinator(legacy, nil).Check(context.Background(), Request{
		Protocol: "openai_responses", Provider: "openai", Body: body,
	})
	require.True(t, decision.AllowNextStage)
	require.Empty(t, decision.ErrorCode)
	require.EqualValues(t, 1, legacy.calls.Load())
}
