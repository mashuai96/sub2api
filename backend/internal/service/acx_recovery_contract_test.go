package service

import (
	"context"
	"net/http"
	"testing"
)

func TestACXRecoveryContractStopsLayeredRetry(t *testing.T) {
	for _, test := range []struct {
		name, body string
		status     int
	}{
		{"headers", `{"error":{"code":"acx_upstream_wait_exhausted","details":{"scope":"request","retryable":false,"automatic_retry_exhausted":true}}}`, 504},
		{"stream", `{"type":"response.failed","response":{"error":{"code":"acx_upstream_wait_exhausted","details":{"scope":"request","retryable":false,"automatic_retry_exhausted":true}}}}`, 504},
		{"bound_rpm", `{"error":{"code":"account_rpm_limit_reached","details":{"scope":"account","context_preserved":true,"retry_after_seconds":8}}}`, 429},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newOpenAIUpstreamFailoverError(test.status, http.Header{"Retry-After": {"8"}}, []byte(test.body), "", true)
			if f.RetryableOnSameAccount || f.ShouldRetryNextAccount() || !f.SameAccountRetryOnly() || f.ShouldReportAccountScheduleFailure() || f.ClientStatusCode != test.status {
				t.Fatalf("unsafe retry/penalty: %+v", f)
			}
			if f.ResponseHeaders.Get("Retry-After") != "8" {
				t.Fatal("lost retry hint")
			}
		})
	}
}

func TestACXRecoveryContractDoesNotMatchUnstructuredText(t *testing.T) {
	for _, body := range []string{
		`{"error":{"message":"acx_upstream_wait_exhausted"}}`,
		`{"error":{"code":"acx_upstream_wait_exhausted","details":{"scope":"request"}}}`,
		`{"error":{"code":"acx_upstream_wait_exhausted","details":{"scope":"request","retryable":"false","automatic_retry_exhausted":true}}}`,
		`{"error":{"code":"service_unavailable","message":"Server request memory capacity is temporarily exhausted; retry later"}}`,
	} {
		f := &UpstreamFailoverError{RetryableOnSameAccount: true}
		if applyACXRecoveryContract(f, []byte(body)) || !f.RetryableOnSameAccount {
			t.Fatal("ordinary error reclassified", body)
		}
	}
}

func TestACXRecoveryContractPoolAndMemoryScopes(t *testing.T) {
	pool := newOpenAIUpstreamFailoverError(429, nil, []byte(`{"error":{"code":"pool_rpm_limit_reached","details":{"scope":"pool"}}}`), "", true)
	if pool.RetryableOnSameAccount || !pool.ShouldRetryNextAccount() || pool.ClientStatusCode != 429 {
		t.Fatal("whole pool should select a compatible backup", pool)
	}
	memory := newOpenAIUpstreamFailoverError(503, http.Header{"Retry-After": {"1"}}, []byte(`{"error":{"code":"service_unavailable","details":{"reason":"request_memory_capacity","scope":"gateway"}}}`), "", true)
	if !memory.RetryableOnSameAccount || memory.SameAccountRetryMax != 1 || memory.ShouldRetryNextAccount() || !memory.SameAccountRetryOnly() || memory.ShouldReportAccountScheduleFailure() || memory.ClientStatusCode != 503 {
		t.Fatal("memory failure changed account health or lost its budget", memory)
	}
}

func TestACXRecoveryContractNoWholeChannelSideEffects(t *testing.T) {
	body := []byte(`{"error":{"code":"account_rpm_limit_reached","details":{"scope":"account","context_preserved":true}}}`)
	s := &OpenAIGatewayService{}
	a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	if s.handleOpenAIAccountUpstreamError(context.Background(), a, 429, nil, body) {
		t.Fatal("internal account throttle disabled the channel")
	}
	status, disabled := s.handleOpenAIStreamTerminalAccountSideEffectsWithContext(context.Background(), a, body, "", nil)
	if status != 429 || disabled {
		t.Fatal("SSE scope was lost")
	}
}
