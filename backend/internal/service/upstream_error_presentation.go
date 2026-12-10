package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/upstreamcontract"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Account health policy is not a policy for concealing a rejected request.
// Only fixed messages and known codes are exposed; never echo error details.
type upstreamErrorPresentation struct {
	status        int
	code, message string
}

// A delivered terminal must not unwrap to a failover instruction. Keeping it
// on the ordinary failure path preserves known usage and prevents a second frame.
type openAIClassifiedTerminalError struct{ message string }

func (e *openAIClassifiedTerminalError) Error() string { return e.message }

// IsOpenAIClassifiedTerminalError identifies a terminal already emitted by the
// service. Callers must also check that response bytes were actually written.
func IsOpenAIClassifiedTerminalError(err error) bool {
	var terminal *openAIClassifiedTerminalError
	return errors.As(err, &terminal)
}
func openAIStreamTerminalError(message string, terminal *openAIClassifiedTerminalError) error {
	if terminal != nil {
		return terminal
	}
	return fmt.Errorf("upstream response failed: %s", message)
}

func structuredUpstreamError(body []byte) gjson.Result {
	if len(body) > 256<<10 || !gjson.ValidBytes(body) {
		return gjson.Result{}
	}
	v := gjson.GetBytes(body, "error")
	if !v.IsObject() {
		v = gjson.GetBytes(body, "response.error")
	}
	if !v.IsObject() {
		return gjson.Result{}
	}
	return v
}

func classifyUpstreamErrorPresentation(status int, body []byte) (upstreamErrorPresentation, bool) {
	v := structuredUpstreamError(body)
	if !v.IsObject() || v.Get("code").Type != gjson.String {
		return upstreamErrorPresentation{}, false
	}
	code := v.Get("code").String()
	p := upstreamErrorPresentation{code: code}
	switch code {
	case "upstream_400", "upstream_402", "upstream_403", "upstream_404", "upstream_409", "upstream_413", "upstream_422", "upstream_429", "upstream_500", "upstream_502", "upstream_503", "upstream_504":
		// ACX can preserve only the provider status in this wrapper. Do not
		// infer a parameter, size, permission subtype or retry proof from text.
		wrapped, _ := strconv.Atoi(strings.TrimPrefix(code, "upstream_"))
		if status != 0 && status != wrapped {
			return p, false
		}
		p.status, p.message = wrapped, "Upstream rejected the request; contact the administrator with the request ID."
		if wrapped == 413 {
			p.message = "Request payload exceeds the upstream size limit."
		}
		if wrapped == 429 {
			p.message = "Upstream rate or quota limit reached; retry after reset."
		}
		if wrapped >= 500 {
			p.message = "Upstream service failed; automatic replay stopped because execution is uncertain."
		}
	case "upstream_bad_request":
		if status != 0 && status != http.StatusBadRequest {
			return p, false
		}
		p.status, p.message = http.StatusBadRequest, "Upstream rejected the request; check supported fields and conversation history."
	case "continuation_context_unavailable":
		if status != 0 && status != http.StatusConflict {
			return p, false
		}
		p.status, p.message = http.StatusConflict, "The upstream cannot safely continue this history on another account; restore the original account or provide complete readable context."
	case "invalid_request", "invalid_parameter", "missing_field", "invalid_field_type", "invalid_field_format", "unsupported_feature", "invalid_value", "unsupported_parameter", "unknown_parameter":
		p.status, p.message = 400, "Upstream rejected a request parameter; check the request fields."
		if status == 422 {
			p.status = 422
		}
	case "request_too_large", "payload_too_large", "request_body_too_large":
		// Old gateways used request_too_large heuristically for generic 400s.
		// A 400 remains 400; only an actual 413 proves an HTTP size rejection.
		p.status, p.message = status, "Upstream rejected the request; review its size and supported fields."
		if status == 413 {
			p.message = "Request payload exceeds the upstream size limit."
		}
		if status != 400 && status != 413 {
			return p, false
		}
	case "unsupported_model", "model_not_found", "model_not_supported":
		p.status, p.message = 400, "The requested model is not available on this upstream route."
		if status == 404 {
			p.status = 404
		}
	case "insufficient_scope", "permission_denied", "model_access_denied":
		p.status, p.message = 403, "Upstream permission does not allow this request; contact the administrator."
	case "insufficient_quota", "quota_exceeded", "rate_limit_reached", "rate_limit_exceeded", "usage_limit_reached":
		p.status, p.message = 429, "Upstream quota or rate limit reached; wait for reset or contact the administrator."
	case "server_is_overloaded", "overloaded_error":
		p.status, p.message = 503, "Upstream capacity is temporarily unavailable; retry later."
	case "upstream_timeout":
		p.status, p.message = 504, "Upstream response timed out; completion is uncertain and automatic replay stopped."
	default:
		return p, false
	}
	// Do not turn a conflicting permission/policy response into a transient one.
	if (status == 401 || status == 403) && p.status != 403 {
		return p, false
	}
	if status != 0 && (status < 400 || status > 599) {
		return p, false
	}
	return p, true
}

func openAIClassifiedFailure(account *Account, status int, headers http.Header, body []byte) (failure *UpstreamFailoverError) {
	if rejection := upstreamReasonFailure(status, headers, body); rejection != nil {
		return rejection
	}
	defer func() { applyACXRecoveryV1(failure, body) }()
	if status == 0 && structuredUpstreamError(body).IsObject() {
		for _, path := range openAIStreamErrorStatusPaths {
			value := gjson.GetBytes(body, path)
			if value.Type == gjson.Number && value.Int() >= 400 && value.Int() <= 599 && float64(value.Int()) == value.Float() {
				status = int(value.Int())
				break
			}
		}
	}
	f := &UpstreamFailoverError{StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: body}
	if applyACXRecoveryContract(f, body) {
		if status == 0 {
			f.StatusCode = f.ClientStatusCode
		}
		return f
	}
	if account == nil || account.Platform != PlatformOpenAI || !account.IsCustomErrorCodesEnabled() || account.ShouldHandleErrorCode(status) {
		return nil
	}
	if isOpenAIUpstreamRiskRejection(status, body) || isOpenAIUpstreamSessionBlocked(body) {
		return nil
	}
	if hit, _, _ := detectOpenAICyberPolicy(body); hit {
		return nil
	}
	p, ok := classifyUpstreamErrorPresentation(status, body)
	if !ok {
		return nil
	}
	f.Reason = "upstream_classified_response"
	f.ClientStatusCode, f.ClientErrorCode, f.ClientMessage = p.status, p.code, p.message
	if status == 0 {
		f.StatusCode = p.status
	}
	f.Scope, f.NextAccountAction = GatewayFailureScopeRequest, NextAccountStop
	f.RequestScopedTransient, f.SuppressAccountHealth = true, true
	if p.code == "model_not_found" || p.code == "unsupported_model" || p.code == "model_not_supported" {
		f.Scope, f.NextAccountAction = GatewayFailureScopeProvider, NextAccountRetry
		f.RequestScopedTransient = false
	}
	value := structuredUpstreamError(body)
	if (p.code == "server_is_overloaded" || p.code == "overloaded_error") &&
		value.Get("details.automatic_retry_exhausted").Type != gjson.True && value.Get("details.retryable").Type != gjson.False {
		// Preserve ordinary capacity retry eligibility independently of the
		// excluded health-status list. Handler counts/deadlines still apply.
		f.RetryableOnSameAccount = true
		f.NextAccountAction = NextAccountRetry
	}
	if value.Get("details.automatic_retry_exhausted").Type == gjson.True || value.Get("details.retryable").Type == gjson.False {
		f.RetryableOnSameAccount = false
		f.NextAccountAction = NextAccountStop
		f.Scope, f.RequestScopedTransient = GatewayFailureScopeRequest, true
	}
	applyACXRetryHint(f, value)
	return f
}

func classifiedFailureStopsCompatibility(f *UpstreamFailoverError, complete bool) bool {
	if f == nil {
		return false
	}
	if f.RecoveryReplayDenied {
		return true
	}
	if f.RecoveryReplayDenied {
		return true
	}
	if !complete || f.Reason != "upstream_classified_response" {
		return true
	}
	value := structuredUpstreamError(f.ResponseBody)
	return value.Get("details.automatic_retry_exhausted").Type == gjson.True || value.Get("details.retryable").Type == gjson.False
}

func applyACXRetryHint(f *UpstreamFailoverError, value gjson.Result) {
	if f.ResponseHeaders == nil {
		f.ResponseHeaders = make(http.Header)
	}
	// Retry-After is the only downstream retry header. Bound and validate it.
	raw := strings.TrimSpace(f.ResponseHeaders.Get("Retry-After"))
	if raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 86400 {
			return
		}
		if _, err := http.ParseTime(raw); err == nil {
			return
		}
		f.ResponseHeaders.Del("Retry-After")
	}
	n := value.Get("details.retry_after_seconds")
	if n.Type == gjson.Number && n.Int() >= 0 && n.Int() <= 86400 && float64(n.Int()) == n.Float() {
		f.ResponseHeaders.Set("Retry-After", strconv.FormatInt(n.Int(), 10))
	}
}

func classifiedUpstreamErrorType(status int) string {
	if status == 429 {
		return "rate_limit_error"
	}
	if status == 403 {
		return "permission_error"
	}
	if status >= 400 && status < 500 {
		return "invalid_request_error"
	}
	return "server_error"
}

func restrictIncompleteErrorReplay(f *UpstreamFailoverError, complete bool) {
	if f != nil && !complete {
		f.RetryableOnSameAccount = false
		f.NextAccountAction = NextAccountStop
		f.RequestScopedTransient = true
		f.Scope = GatewayFailureScopeRequest
	}
}

func classifiedErrorEnvelope(f *UpstreamFailoverError, contexts ...*gin.Context) gin.H {
	status, code, message, _ := f.ACXRecoveryClientResponse()
	v := gin.H{"type": classifiedUpstreamErrorType(status), "code": code, "message": message, "status_code": status}
	if f.Reason == upstreamReasonRejection {
		errorValue := structuredUpstreamError(f.ResponseBody)
		v["reason"] = errorValue.Get("reason").String()
		if typ := errorValue.Get("type").String(); validUpstreamReason(typ) {
			v["type"] = typ
		}
	}
	if isUpstreamPolicyCooldownCode(code) {
		v["details"] = gin.H{"retryable": false}
	}
	if retry := f.ResponseHeaders.Get("Retry-After"); retry != "" {
		v["retry_after"] = retry
	}
	if f.Reason == upstreamReasonRejection && len(contexts) > 0 && contexts[0] != nil && contexts[0].Request != nil && upstreamcontract.GuidanceEnabled(contexts[0].Request.Context()) {
		v["handling"] = gin.H{"action": upstreamcontract.Action(structuredUpstreamError(f.ResponseBody).Get("reason").String()), "automatic_retry": false}
	}
	return v
}

// Only replace the error object. Keep response ID, output and usage unchanged.
func sanitizeClassifiedStreamError(account *Account, payload []byte, kind string, contexts ...*gin.Context) ([]byte, bool) {
	if kind != "error" && kind != "response.failed" {
		return payload, false
	}
	f := openAIClassifiedFailure(account, 0, nil, payload)
	if f == nil {
		return payload, false
	}
	path := "error"
	if kind == "response.failed" {
		path = "response.error"
	}
	encoded, err := json.Marshal(classifiedErrorEnvelope(f, contexts...))
	if err != nil {
		return payload, false
	}
	result, err := sjson.SetRawBytes(payload, path, encoded)
	return result, err == nil
}

func writeClassifiedCompatTerminal(c *gin.Context, f *UpstreamFailoverError, anthropic bool) error {
	MarkResponseCommitted(c)
	status, code, message, _ := f.ACXRecoveryClientResponse()
	MarkOpsStreamFailure(c, classifiedUpstreamErrorType(status), code, message, status)
	payload := gin.H{"error": classifiedErrorEnvelope(f, c)}
	if anthropic {
		payload["type"] = "error"
		if status >= 500 {
			payload["error"].(gin.H)["type"] = "api_error"
		}
	}
	if !c.Writer.Written() {
		if retry := f.ResponseHeaders.Get("Retry-After"); retry != "" {
			c.Header("Retry-After", retry)
		}
		c.JSON(status, payload)
		return nil
	}
	encoded, _ := json.Marshal(payload)
	var writeErr error
	if anthropic {
		_, writeErr = fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", encoded)
	} else {
		_, writeErr = fmt.Fprintf(c.Writer, "data: %s\n\ndata: [DONE]\n\n", encoded)
	}
	if writeErr == nil {
		c.Writer.Flush()
	}
	return writeErr
}
