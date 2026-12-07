package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestACXPolicyCooldownContract(t *testing.T) {
	for _, code := range []string{"fingerprint_replay_cooldown", "conversation_cyber_locked", "user_cyber_cooldown"} {
		for _, status := range []int{0, 400} {
			for _, account := range []*Account{nil, contractTestAccount(), {Platform: PlatformOpenAI}} {
				body, _ := json.Marshal(map[string]any{"error": map[string]any{"code": code, "message": "PRIVATE prompt", "details": map[string]any{"retry_after_seconds": 87}}})
				f := openAIClassifiedFailure(account, status, nil, body)
				require.NotNil(t, f)
				s, got, message, ok := f.ACXRecoveryClientResponse()
				require.True(t, ok)
				require.Equal(t, 400, s)
				require.Equal(t, code, got)
				require.NotContains(t, message, "PRIVATE")
				require.Equal(t, "87", f.ResponseHeaders.Get("Retry-After"))
				require.False(t, f.ShouldRetryNextAccount())
				require.False(t, f.RetryableOnSameAccount)
				require.False(t, f.ShouldReportAccountScheduleFailure())
				encoded, _ := json.Marshal(classifiedErrorEnvelope(f))
				require.Contains(t, string(encoded), `"retryable":false`)
			}
		}
	}
}

func TestACXPolicyCooldownBoundaries(t *testing.T) {
	for _, body := range []string{`{"error":{"message":"fingerprint_replay_cooldown"}}`, `{"error":{"code":"unknown_cooldown"}}`, `{"input":{"error":{"code":"fingerprint_replay_cooldown"}}}`} {
		require.Nil(t, openAIClassifiedFailure(contractTestAccount(), 400, nil, []byte(body)))
	}
	for _, status := range []int{401, 403, 429, 500} {
		require.Nil(t, openAIClassifiedFailure(contractTestAccount(), status, nil, []byte(`{"error":{"code":"fingerprint_replay_cooldown"}}`)))
	}
	f := &UpstreamFailoverError{StatusCode: http.StatusBadRequest, RetryableOnSameAccount: true, SameAccountRetryMax: 3}
	require.True(t, applyACXRecoveryContract(f, []byte(`{"error":{"code":"fingerprint_replay_cooldown","details":{"retry_after_seconds":-1}}}`)))
	require.Empty(t, f.ResponseHeaders.Get("Retry-After"))
	require.Zero(t, f.SameAccountRetryMax)
}

func TestOpsPolicyCooldownIsNotFreshCyberOrProviderOutage(t *testing.T) {
	for _, status := range []int{200, 400} {
		upstream := 400
		e := &OpsInsertErrorLogInput{Platform: PlatformOpenAI, StatusCode: status, ErrorPhase: "upstream", ErrorOwner: "provider", ErrorType: "invalid_request_error", UpstreamStatusCode: &upstream, ErrorBody: `{"error":{"code":"fingerprint_replay_cooldown","status_code":400}}`}
		NormalizeOpsClientRejection(e)
		require.Equal(t, "policy_cooldown", e.ErrorType)
		require.Equal(t, "request", e.ErrorPhase)
		require.True(t, e.IsBusinessLimited)
		require.Equal(t, "provider", e.ErrorOwner)
		require.Equal(t, 400, *e.UpstreamStatusCode)
	}
	e := &OpsInsertErrorLogInput{Platform: PlatformOpenAI, StatusCode: 400, ErrorPhase: "upstream", ErrorOwner: "provider", ErrorType: "invalid_request_error", ErrorBody: `{"error":{"message":"fingerprint_replay_cooldown"}}`}
	NormalizeOpsClientRejection(e)
	require.False(t, e.IsBusinessLimited)
	payload := []byte(`{"type":"response.failed","response":{"id":"resp_fixture","usage":{"output_tokens":7},"error":{"code":"fingerprint_replay_cooldown","message":"PRIVATE"}}}`)
	got, ok := sanitizeClassifiedStreamError(contractTestAccount(), payload, "response.failed")
	require.True(t, ok)
	require.False(t, strings.Contains(string(got), "PRIVATE"))
	require.Contains(t, string(got), `"output_tokens":7`)
}
