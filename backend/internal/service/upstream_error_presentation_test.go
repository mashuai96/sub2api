package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func contractTestAccount() *Account {
	return &Account{ID: 1373, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(100)}}}
}

func TestUpstreamClassifiedHTTPAndCompatIgnoreHealthCodeList(t *testing.T) {
	for _, test := range []struct {
		code             string
		upstream, client int
	}{
		{"invalid_parameter", 400, 400}, {"missing_field", 422, 422}, {"request_too_large", 400, 400},
		{"request_too_large", 413, 413}, {"unsupported_model", 400, 400}, {"model_not_found", 404, 404},
		{"insufficient_scope", 401, 403}, {"model_access_denied", 403, 403}, {"insufficient_quota", 429, 429},
		{"rate_limit_reached", 429, 429}, {"server_is_overloaded", 500, 503}, {"upstream_timeout", 500, 504},
		{"upstream_400", 400, 400}, {"upstream_403", 403, 403}, {"upstream_413", 413, 413},
		{"upstream_429", 429, 429}, {"upstream_500", 500, 500}, {"upstream_504", 504, 504},
		{"upstream_bad_request", 400, 400}, {"upstream_409", 409, 409},
		{"continuation_context_unavailable", 409, 409},
		{"fingerprint_replay_cooldown", 400, 400}, {"conversation_cyber_locked", 400, 400}, {"user_cyber_cooldown", 400, 400},
	} {
		for _, path := range []string{"http", "compat", "passthrough"} {
			t.Run(test.code+fmt.Sprint(test.upstream)+"/"+path, func(t *testing.T) {
				account := contractTestAccount()
				body := fmt.Sprintf(`{"error":{"code":%q,"type":"server_error","message":"PRIVATE_PROMPT sk-secret https://private.invalid","details":{"value":"PRIVATE"}}}`, test.code)
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
				resp := &http.Response{StatusCode: test.upstream, Header: http.Header{"X-Request-Id": {"fixture-request"}, "Retry-After": {"3"}}, Body: io.NopCloser(strings.NewReader(body))}
				s := &OpenAIGatewayService{}
				var err error
				switch path {
				case "http":
					_, err = s.handleErrorResponse(t.Context(), resp, c, account, nil)
				case "compat":
					_, err = s.handleCompatErrorResponse(resp, c, account, writeChatCompletionsError)
				case "passthrough":
					err = s.handleErrorResponsePassthrough(t.Context(), resp, c, account, nil, []byte(body))
				}
				var failure *UpstreamFailoverError
				if !errors.As(err, &failure) {
					t.Fatalf("classification lost: %v, %s", err, w.Body)
				}
				status, code, message, ok := failure.ACXRecoveryClientResponse()
				if !ok || status != test.client || code != test.code || strings.Contains(message, "PRIVATE") || strings.Contains(message, "sk-") {
					t.Fatalf("unsafe presentation: %+v", failure)
				}
				capacity := test.code == "server_is_overloaded"
				modelFallback := test.code == "model_not_found" || test.code == "unsupported_model"
				if failure.ShouldRetryNextAccount() != (capacity || modelFallback) || failure.RetryableOnSameAccount != capacity || failure.ShouldReportAccountScheduleFailure() || c.Writer.Written() || IsResponseCommitted(c) {
					t.Fatal("classification mutated health, replay or delivery state")
				}
				if s.handleOpenAIAccountUpstreamError(context.Background(), account, test.upstream, resp.Header, []byte(body)) {
					t.Fatal("channel health changed")
				}
				if account.ShouldHandleErrorCode(test.upstream) {
					t.Fatal("test requires custom [100]")
				}
			})
		}
	}
}

func TestUpstreamClassifiedNegativeAndPolicyBoundaries(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
	}{
		{400, `{"error":{"message":"request_too_large invalid_parameter PRIVATE"}}`},
		{400, `{"error":{"code":{"value":"invalid_parameter"}}}`},
		{403, `{"error":{"code":"server_is_overloaded"}}`},
		{403, `{"error":{"code":"risk_policy_blocked"}}`},
		{400, `{"error":{"code":"cyber_policy","message":"PRIVATE"}}`},
		{403, `{"error":{"code":"risk_review_unavailable"}}`},
		{400, `{"error":{"code":"unknown_provider_code"}}`},
		{400, `{"input":{"error":{"code":"invalid_parameter"}}}`},
		{400, `{"error":{"code":"upstream_413","message":"request_too_large"}}`},
		{403, `{"error":{"code":"continuation_context_unavailable"}}`},
		{500, `{"error":{"code":"continuation_context_unavailable"}}`},
		{413, `{"error":{"code":"upstream_bad_request"}}`},
		{0, `{"type":"response.failed","response":{"error":{"code":"risk_control_unavailable","status_code":403}}}`},
		{0, `{"type":"error","error":{"code":"server_is_overloaded","status_code":403}}`},
	} {
		if failure := openAIClassifiedFailure(contractTestAccount(), test.status, nil, []byte(test.body)); failure != nil {
			t.Fatalf("unproven classification: %+v", failure)
		}
	}
	account := contractTestAccount()
	account.Credentials = nil
	if openAIClassifiedFailure(account, 400, nil, []byte(`{"error":{"code":"invalid_parameter"}}`)) != nil {
		t.Fatal("changed existing non-custom behavior")
	}
	f := &UpstreamFailoverError{Reason: "existing", RetryableOnSameAccount: true}
	if applyACXRecoveryContract(f, []byte(`{"error":{"code":"unknown","details":{"automatic_retry_exhausted":true}}}`)) || !f.RetryableOnSameAccount || f.SuppressAccountHealth {
		t.Fatal("unknown contract mutated existing state")
	}
}

func TestACXContractExhaustedAndProviderHealth(t *testing.T) {
	for _, body := range []string{
		`{"error":{"code":"pool_rpm_limit_reached","details":{"scope":"pool","automatic_retry_exhausted":true}}}`,
		`{"error":{"code":"service_unavailable","details":{"scope":"gateway","reason":"request_memory_capacity","automatic_retry_exhausted":true}}}`,
		`{"error":{"code":"server_error","details":{"scope":"request","automatic_retry_exhausted":true}}}`,
	} {
		f := openAIClassifiedFailure(nil, 0, nil, []byte(body))
		if f == nil || f.ShouldRetryNextAccount() || f.RetryableOnSameAccount || f.ShouldReportAccountScheduleFailure() {
			t.Fatalf("exhausted contract replayed: %+v", f)
		}
	}
	body := []byte(`{"error":{"code":"pool_rpm_limit_reached","details":{"scope":"pool","retry_after_seconds":7}}}`)
	f := openAIClassifiedFailure(nil, 429, nil, body)
	if f == nil || !f.ShouldRetryNextAccount() || f.ShouldReportAccountScheduleFailure() || f.ResponseHeaders.Get("Retry-After") != "7" {
		t.Fatal("pool scope or retry hint lost", f)
	}
	if (&OpenAIGatewayService{}).handleOpenAIAccountUpstreamError(t.Context(), contractTestAccount(), 429, nil, body) {
		t.Fatal("pool RPM disabled entire channel")
	}
}

func TestACXIncompleteErrorCannotGrantReplay(t *testing.T) {
	for _, body := range []string{
		`{"error":{"code":"service_unavailable","details":{"scope":"gateway","reason":"request_memory_capacity"}}}`,
		`{"error":{"code":"pool_rpm_limit_reached","details":{"scope":"pool"}}}`,
	} {
		f := openAIClassifiedFailure(nil, 0, nil, []byte(body))
		if f == nil {
			t.Fatal("missing contract")
		}
		restrictIncompleteErrorReplay(f, false)
		if f.ShouldRetryNextAccount() || f.RetryableOnSameAccount || !f.SameAccountRetryOnly() {
			t.Fatal("incomplete response granted replay")
		}
	}
}

func TestUpstreamCapacityKeepsBoundedRetryButHonorsExhaustion(t *testing.T) {
	account := contractTestAccount()
	for _, exhausted := range []bool{false, true} {
		body := []byte(fmt.Sprintf(`{"error":{"code":"server_is_overloaded","details":{"automatic_retry_exhausted":%v}}}`, exhausted))
		f := openAIClassifiedFailure(account, 503, nil, body)
		if f == nil || f.RetryableOnSameAccount == exhausted || !f.SameAccountRetryOnly() || f.ShouldReportAccountScheduleFailure() {
			t.Fatal("capacity retry or health regression", f)
		}
	}
}

func TestUpstreamClassifiedPreservesRejectedFieldRecovery(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, exhausted := range []bool{false, true} {
			body := []byte(`{"model":"gpt-5.5","stream":false,"truncation":"auto","input":"keep"}`)
			rejection := fmt.Sprintf(`{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: 'truncation'.","param":"truncation","details":{"automatic_retry_exhausted":%v}}}`, exhausted)
			upstream := &httpUpstreamRecorder{responses: []*http.Response{
				newOpenAIRejectedFieldTestResponse(400, rejection),
				newOpenAIRejectedFieldTestResponse(200, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
			}}
			account := newOpenAIRejectedFieldTestAccount()
			account.Credentials["custom_error_codes_enabled"] = true
			account.Credentials["custom_error_codes"] = []any{float64(100)}
			if passthrough {
				account.Extra["openai_passthrough"] = true
			}
			if account.IsOpenAIPassthroughEnabled() != passthrough {
				t.Fatal("fixture did not select requested path")
			}
			result, err := newOpenAIRejectedFieldTestService(upstream).Forward(t.Context(), newOpenAIRejectedFieldTestContext(body), account, body)
			if exhausted {
				var failure *UpstreamFailoverError
				if !errors.As(err, &failure) || failure.ShouldRetryNextAccount() || len(upstream.bodies) != 1 {
					t.Fatal("exhausted request was normalized/replayed", err, len(upstream.bodies))
				}
			} else if err != nil || result == nil || len(upstream.bodies) != 2 || gjson.GetBytes(upstream.bodies[1], "truncation").Exists() || gjson.GetBytes(upstream.bodies[1], "input").String() != "keep" {
				t.Fatal("existing safe field recovery regressed", passthrough, err, len(upstream.bodies))
			}
		}
	}
}

func TestUpstreamClassifiedCommittedStreamAndBufferedSSE(t *testing.T) {
	for _, code := range []string{"invalid_parameter", "rate_limit_reached", "upstream_timeout", "risk_control_unavailable"} {
		for _, kind := range []string{"error", "response.failed"} {
			payload := fmt.Sprintf(`{"type":%q,"error":{"code":%q,"message":"PRIVATE"}}`, kind, code)
			if kind == "response.failed" {
				payload = fmt.Sprintf(`{"type":%q,"response":{"id":"resp_fixture","output":[{"type":"message"}],"usage":{"output_tokens":7},"error":{"code":%q,"message":"PRIVATE"}}}`, kind, code)
			}
			account := contractTestAccount()
			s := &OpenAIGatewayService{}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			resp := &http.Response{StatusCode: 200, Header: http.Header{"X-Request-Id": {"fixture-upstream"}}}
			f := s.nonStreamingTerminalFailureFailover(c, resp, account, false, kind, []byte(payload), "PRIVATE")
			if f == nil || f.RetryableOnSameAccount || f.ShouldRetryNextAccount() || c.Writer.Written() {
				t.Fatal("buffered stream attempted unsafe replay", f)
			}
			for _, anthropic := range []bool{false, true} {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
				c.Header("Content-Type", "text/event-stream")
				c.Writer.WriteHeaderNow()
				writeClassifiedCompatTerminal(c, f, anthropic)
				if w.Code != 200 || !strings.Contains(w.Body.String(), code) || strings.Contains(w.Body.String(), "PRIVATE") || !strings.Contains(w.Body.String(), "status_code") {
					t.Fatal("committed terminal lost semantics", w.Code, w.Body.String())
				}
			}
			safe, changed := sanitizeClassifiedStreamError(account, []byte(payload), kind)
			if !changed || strings.Contains(string(safe), "PRIVATE") {
				t.Fatal("unsafe terminal", string(safe))
			}
			if kind == "response.failed" && (gjson.GetBytes(safe, "response.id").String() != "resp_fixture" || gjson.GetBytes(safe, "response.usage.output_tokens").Int() != 7 || !gjson.GetBytes(safe, "response.output").IsArray()) {
				t.Fatal("classification damaged output/usage")
			}
		}
	}
}

func TestUpstreamClassifiedTerminalCannotBecomeFailoverOrHealthPenalty(t *testing.T) {
	err := openAIStreamTerminalError("PRIVATE", &openAIClassifiedTerminalError{"safe terminal"})
	var failure *UpstreamFailoverError
	if errors.As(err, &failure) || !IsOpenAIClassifiedTerminalError(err) || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("terminal regained replay or leaked text")
	}
	if !IsOpenAIClassifiedTerminalError(fmt.Errorf("forward: %w", err)) || IsOpenAIClassifiedTerminalError(errors.New("safe terminal")) || IsOpenAIClassifiedTerminalError(nil) {
		t.Fatal("terminal marker must survive wrapping without matching plain text")
	}
	if _, _, eligible := classifyOpenAIAPIKeyHealthFailure(err); eligible {
		t.Fatal("terminal penalized API channel")
	}
	if (&OpenAIGatewayService{}).ReportOpenAIAccountScheduleResult(contractTestAccount(), "gpt-5.1", false, nil, err) {
		t.Fatal("terminal mutated scheduler health")
	}
}

func TestUpstreamClassifiedForwardPreservesCommittedUsage(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprint(passthrough), func(t *testing.T) {
			body := []byte(`{"model":"gpt-5.5","stream":true,"input":"fixture"}`)
			payload := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"fixture output\"}\n\n" +
				"data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_fixture\",\"error\":{\"code\":\"risk_control_unavailable\",\"message\":\"PRIVATE\"},\"usage\":{\"input_tokens\":100,\"output_tokens\":20,\"input_tokens_details\":{\"cached_tokens\":40}}}}\n\n"
			response := newOpenAIRejectedFieldTestResponse(200, payload)
			response.Header.Set("Content-Type", "text/event-stream")
			upstream := &httpUpstreamRecorder{responses: []*http.Response{response}}
			account := newOpenAIRejectedFieldTestAccount()
			account.Credentials["custom_error_codes_enabled"] = true
			account.Credentials["custom_error_codes"] = []any{float64(100)}
			account.Extra["openai_passthrough"] = passthrough
			result, err := newOpenAIRejectedFieldTestService(upstream).Forward(t.Context(), newOpenAIRejectedFieldTestContext(body), account, body)
			if !IsOpenAIClassifiedTerminalError(err) || result == nil || len(upstream.bodies) != 1 {
				t.Fatalf("terminal lost usage or replayed: result=%+v error=%v attempts=%d", result, err, len(upstream.bodies))
			}
			if result.Usage.InputTokens != 100 || result.Usage.OutputTokens != 20 || result.Usage.CacheReadInputTokens != 40 {
				t.Fatalf("reported usage lost: %+v", result.Usage)
			}
		})
	}
}
