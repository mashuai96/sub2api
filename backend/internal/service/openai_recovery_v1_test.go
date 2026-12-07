package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRecoveryV1OnlyTightensReplay(t *testing.T) {
	for _, execution := range []string{"not_started", "possibly_started", "started", "completed", "unknown", "invalid"} {
		for _, safe := range []bool{false, true} {
			for _, exhausted := range []bool{false, true} {
				body := []byte(fmt.Sprintf(`{"error":{"code":"pool_rpm_limit_reached","details":{"scope":"pool","recovery":{"version":1,"execution":%q,"replay_safe":%v,"automatic_retry_exhausted":%v,"remaining_ms":1200}}}}`, execution, safe, exhausted))
				f := newOpenAIUpstreamFailoverError(429, nil, body, "", false)
				allowed := execution == "not_started" && safe && !exhausted
				require.Equal(t, allowed, f.ShouldRetryNextAccount())
				require.Equal(t, !allowed, f.RecoveryReplayDenied)
				require.False(t, f.ShouldReportAccountScheduleFailure())
			}
		}
	}
	for _, metadata := range []string{`null`, `{}`, `{"version":2}`, `{"version":1,"execution":"not_started","replay_safe":true,"replay_safe":false,"automatic_retry_exhausted":false,"remaining_ms":5000}`, `{"version":"1"}`, `{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":-1}`, `{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":0}`} {
		f := &UpstreamFailoverError{RetryableOnSameAccount: true}
		applyACXRecoveryV1(f, []byte(`{"error":{"details":{"recovery":`+metadata+`}}}`))
		require.True(t, f.RecoveryReplayDenied, metadata)
	}
	f := &UpstreamFailoverError{NextAccountAction: NextAccountStop}
	applyACXRecoveryV1(f, []byte(`{"error":{"details":{"recovery":{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":5000}}}}`))
	require.False(t, f.ShouldRetryNextAccount(), "metadata alone cannot grant a retry")
	for _, code := range []string{"fingerprint_replay_cooldown", "conversation_cyber_locked", "user_cyber_cooldown"} {
		f := newOpenAIUpstreamFailoverError(400, nil, []byte(fmt.Sprintf(`{"error":{"code":%q,"details":{"recovery":{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":5000}}}}`, code)), "", true)
		require.False(t, f.ShouldRetryNextAccount())
		require.False(t, f.RetryableOnSameAccount)
	}
}

func TestStartupRecoveryBudgetSharedHeadersAndLongStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{ACXRecoveryOrigins: []string{"https://mock.invalid"}}}}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		r1, g1 := s.guardOpenAIHTTPRequest(phaseGuardTestRequest(t, s, c), a)
		deadline := r1.Header.Get(acxRecoveryDeadlineHeader)
		require.NotEmpty(t, deadline)
		require.Equal(t, "1", r1.Header.Get(acxRecoveryVersionHeader))
		time.Sleep(10 * time.Second)
		f := &UpstreamFailoverError{ResponseBody: []byte(`{"error":{"details":{"recovery":{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":15000}}}}`)}
		ConstrainOpenAIRecovery(c, f)
		budget := r1.Context().Value(openAIHTTPBudgetKey{}).(*openAIHTTPBudget)
		require.True(t, budget.startupDeadline.Before(budget.wireDeadline), "the local residual budget can tighten without changing the original wire deadline")
		g1.close()
		r2, g2 := s.guardOpenAIHTTPRequest(phaseGuardTestRequest(t, s, c), a)
		require.Equal(t, deadline, r2.Header.Get(acxRecoveryDeadlineHeader))
		resp, err := g2.finish(&http.Response{Body: io.NopCloser(strings.NewReader("")), Request: r2}, nil)
		require.NoError(t, err)
		defer resp.Body.Close()
		time.Sleep(2 * time.Minute)
		require.NoError(t, r2.Context().Err(), "a started response keeps its existing stream lifetime")
		r3, g3 := s.guardOpenAIHTTPRequest(phaseGuardTestRequest(t, s, c), a)
		defer g3.close()
		var expired *openAIHTTPPhaseTimeout
		require.ErrorAs(t, context.Cause(r3.Context()), &expired)
		require.Equal(t, "recovery_deadline_exhausted", expired.phase)
	})
}

func TestStartupRecoveryIncomingHintsCannotExtendOrLeak(t *testing.T) {
	now := time.Now()
	local := now.Add(time.Minute)
	for _, test := range []struct {
		version string
		values  []string
		want    time.Time
	}{
		{"1", []string{strconv.FormatInt(now.Add(time.Hour).UnixMilli(), 10)}, local},
		{"2", []string{strconv.FormatInt(now.Add(-time.Hour).UnixMilli(), 10)}, local},
		{"1", []string{"1", "2"}, local}, {"1", []string{"+1"}, local},
		{"1", []string{strconv.FormatInt(now.Add(-time.Second).UnixMilli(), 10)}, time.UnixMilli(now.Add(-time.Second).UnixMilli())},
	} {
		h := http.Header{}
		h.Set(acxRecoveryVersionHeader, test.version)
		h[http.CanonicalHeaderKey(acxRecoveryDeadlineHeader)] = test.values
		require.Equal(t, test.want, incomingACXDeadline(h, local))
	}
	for _, url := range []string{"https://api.openai.com/v1/responses", "https://chatgpt.com/backend-api/codex/responses", "https://fixture.invalid/v1/chat/completions", "https://unrelated.invalid/v1/responses"} {
		r := httptest.NewRequest("POST", url, nil)
		r.Header.Set(acxRecoveryVersionHeader, "injected")
		r.Header.Set(acxRecoveryDeadlineHeader, "9999999999999")
		a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		out := applyOpenAIRecoveryHeaders(r, a, local)
		require.Empty(t, out.Header.Get(acxRecoveryDeadlineHeader))
		require.Equal(t, "injected", r.Header.Get(acxRecoveryVersionHeader), "do not mutate an earlier attempt")
	}
	for _, target := range []string{"http://172.17.0.1:29008/v1/responses", "http://172.17.0.1:29007/v1/responses", "http://172.17.0.1.evil.invalid:29008/v1/responses", "https://172.17.0.1:29008/v1/responses"} {
		r, err := http.NewRequest("POST", target, nil)
		require.NoError(t, err)
		r.Header.Set(acxRecoveryVersionHeader, "injected")
		r.Header.Set(acxRecoveryDeadlineHeader, "9999999999999")
		out := applyOpenAIRecoveryHeaders(r, &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, local, "http://172.17.0.1:29008")
		require.Equal(t, target == "http://172.17.0.1:29008/v1/responses", out.Header.Get(acxRecoveryVersionHeader) == "1")
		if out.Header.Get(acxRecoveryVersionHeader) == "1" {
			require.Equal(t, strconv.FormatInt(local.UnixMilli(), 10), out.Header.Get(acxRecoveryDeadlineHeader))
		} else {
			require.Empty(t, out.Header.Get(acxRecoveryDeadlineHeader))
		}
	}
}

func TestRecoveryV1TransportUnknownNeverReplays(t *testing.T) {
	for _, signal := range []string{"unknown", "connection", "partial_headers", "written"} {
		r := httptest.NewRequest("POST", "https://fixture.invalid/v1/responses", nil)
		a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		r, finish := guardOpenAIResponseHeaderTimeout(r, a)
		trace := httptrace.ContextClientTrace(r.Context())
		switch signal {
		case "connection":
			trace.GotConn(httptrace.GotConnInfo{})
		case "partial_headers":
			trace.WroteHeaderField("Content-Type", []string{"application/json"})
		case "written":
			trace.WroteRequest(httptrace.WroteRequestInfo{})
		}
		err := finish(nil, io.ErrUnexpectedEOF)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r
		err = (&OpenAIGatewayService{}).handleOpenAIUpstreamTransportError(context.Background(), c, a, err, false)
		var f *UpstreamFailoverError
		require.True(t, errors.As(err, &f))
		require.False(t, f.ShouldRetryNextAccount())
		require.True(t, f.SameAccountRetryOnly())
		require.False(t, f.RetryableOnSameAccount)
		require.False(t, f.ShouldReportAccountScheduleFailure())
		require.Equal(t, "upstream_execution_unknown", f.ClientErrorCode)
	}
}

func TestRecoveryV1StopsInternalCompatibilityRewrites(t *testing.T) {
	for _, raw := range []string{`null`, `{"version":2}`, `{"version":1,"execution":"not_started","replay_safe":false,"automatic_retry_exhausted":false,"remaining_ms":10000}`} {
		rejection := []byte(`{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: stream_options","details":{"recovery":` + raw + `}}}`)
		require.True(t, acxRecoveryV1DeniesReplay(rejection))
		body := []byte(`{"model":"gpt-5.1","input":"fixture","stream_options":{"include_usage":true}}`)
		got, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(400, body, rejection)
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, body, got)
		_, _, retry := (&OpenAIGatewayService{}).prepareOpenAICompactFallbackRetry(nil, nil, "gpt-5.1", body, 400, "", rejection, false)
		require.False(t, retry)
		f := &UpstreamFailoverError{Reason: "upstream_classified_response", ResponseBody: rejection, RecoveryReplayDenied: true}
		require.True(t, classifiedFailureStopsCompatibility(f, true))
	}
}
