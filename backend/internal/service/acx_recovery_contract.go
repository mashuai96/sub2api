package service

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const acxRecoveryStopReason GatewayFailureReason = "acx_recovery_stop"

func acxRiskUnavailableFailure(status int, headers http.Header, body []byte) *UpstreamFailoverError {
	if status != http.StatusServiceUnavailable {
		return nil
	}
	failure := &UpstreamFailoverError{StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: body}
	if applyACXRecoveryContract(failure, body) && failure.Reason == "acx_risk_control_unavailable" {
		return failure
	}
	return nil
}

func recordACXRiskUnavailable(c *gin.Context, account *Account, headers http.Header, failure *UpstreamFailoverError) {
	setOpsUpstreamError(c, failure.StatusCode, failure.ClientMessage, "")
	event := OpsUpstreamErrorEvent{Kind: "http_error", UpstreamStatusCode: failure.StatusCode,
		UpstreamRequestID: headers.Get("x-request-id"), Message: failure.ClientMessage}
	if account != nil {
		event.AccountID, event.AccountName, event.Platform = account.ID, account.Name, account.Platform
		event.ProxyID, event.ProxyName = opsUpstreamProxyID(account), opsUpstreamProxyName(account)
		event.UpstreamRequestID = upstreamErrorRequestID(account, headers)
	}
	if failure.RecoveryReplayDenied && failure.Reason == "upstream_classified_response" {
		v := structuredUpstreamError(failure.ResponseBody)
		event.Reason = failure.ClientErrorCode
		event.Scope = "request"
		if failure.Recovery != nil && failure.Recovery.Execution == "not_started" {
			event.Stage = "pre_dispatch"
		}
		for _, path := range []string{"details.reason", "details.message", "details.owner_reason", "details.membership_state", "details.projection_refusal", "details.item.predicate"} {
			if value := acxSafeDetail(v.Get(path).String()); value != "" {
				if event.Detail != "" {
					event.Detail += ", "
				}
				event.Detail += value
			}
		}
	}
	appendOpsUpstreamError(c, event)
}

func (failure *UpstreamFailoverError) ACXRecoveryClientResponse() (int, string, string, bool) {
	if failure == nil {
		return 0, "", "", false
	}
	code := ""
	switch failure.Reason {
	case "upstream_classified_response", upstreamReasonRejection, ACXDuplicateConflict:
		return failure.ClientStatusCode, failure.ClientErrorCode, failure.ClientMessage, true
	case "acx_automatic_retry_exhausted":
		return failure.ClientStatusCode, "upstream_retry_exhausted", failure.ClientMessage, true
	case acxRecoveryStopReason:
		code = "acx_upstream_wait_exhausted"
		if failure.ClientStatusCode == http.StatusTooManyRequests {
			code = "account_rpm_limit_reached"
		}
	case "acx_request_memory_capacity":
		code = "service_unavailable"
	case "acx_pool_rpm_limit":
		code = "pool_rpm_limit_reached"
	case "acx_risk_control_unavailable":
		code = "risk_control_unavailable"
	default:
		return 0, "", "", false
	}
	return failure.ClientStatusCode, code, failure.ClientMessage, true
}

func acxRequestScopedStatus(body []byte) (int, bool) {
	failure := &UpstreamFailoverError{}
	if applyACXRecoveryContract(failure, body) && failure.RequestScopedTransient && failure.Scope == GatewayFailureScopeRequest {
		return failure.ClientStatusCode, true
	}
	return 0, false
}

// Only an explicit structured gateway contract can end a retry sequence.
// Never infer permission, scope, or retryability from arbitrary message text.
func applyACXRecoveryContract(failure *UpstreamFailoverError, body []byte) (matched bool) {
	if failure == nil || !gjson.ValidBytes(body) {
		return false
	}
	value := structuredUpstreamError(body)
	if !value.IsObject() {
		return false
	}
	code, scope := value.Get("code").String(), value.Get("details.scope").String()
	if isUpstreamPolicyCooldownCode(code) && (failure.StatusCode == 0 || failure.StatusCode == http.StatusBadRequest) {
		// A restriction is an existing policy decision, never a fresh violation
		// or an unhealthy aggregate channel. Do not replay it on another account.
		failure.Reason = "upstream_classified_response"
		failure.ClientStatusCode, failure.ClientErrorCode = http.StatusBadRequest, code
		failure.ClientMessage = "This request is restricted by an existing upstream safety cooldown; wait for expiry or contact the administrator."
		failure.Scope, failure.NextAccountAction = GatewayFailureScopeRequest, NextAccountStop
		failure.RequestScopedTransient, failure.SuppressAccountHealth = true, true
		failure.RetryableOnSameAccount, failure.SameAccountRetryMax = false, 0
		failure.SameAccountRetryDeadline, failure.SameAccountRetryDelay = time.Time{}, 0
		applyACXRetryHint(failure, value)
		return true
	}
	defer func() {
		if matched {
			failure.SuppressAccountHealth = true
			applyACXRetryHint(failure, value)
			if value.Get("details.automatic_retry_exhausted").Type == gjson.True || value.Get("details.retryable").Type == gjson.False {
				failure.RetryableOnSameAccount = false
				failure.SameAccountRetryMax = 0
				failure.NextAccountAction = NextAccountStop
				failure.RequestScopedTransient = true
				failure.Scope = GatewayFailureScopeRequest
			}
		}
	}()
	// The companion already waited within one budget. Changing model accounts
	// cannot repair shared risk capacity; do not multiply replays or cool a channel.
	// Accept the exact legacy structured code too, but never keyword-only messages.
	if code == "risk_control_unavailable" && (failure.StatusCode == 0 || failure.StatusCode == http.StatusServiceUnavailable) {
		failure.RequestScopedTransient = true
		failure.RetryableOnSameAccount = false
		failure.SameAccountRetryMax = 0
		failure.SameAccountRetryDelay = 0
		failure.SameAccountRetryDeadline = time.Time{}
		failure.Scope = GatewayFailureScopeRequest
		failure.Reason = "acx_risk_control_unavailable"
		failure.NextAccountAction = NextAccountStop
		failure.ClientStatusCode = http.StatusServiceUnavailable
		failure.ClientMessage = "Risk control is temporarily unavailable; no violation was recorded. Retry later."
		if failure.ResponseHeaders == nil {
			failure.ResponseHeaders = make(http.Header)
		}
		if failure.ResponseHeaders.Get("Retry-After") == "" {
			failure.ResponseHeaders.Set("Retry-After", "1")
		}
		return true
	}
	if (code == "server_error" || code == "upstream_error" || code == "upstream_timeout" || code == "server_is_overloaded") &&
		(scope == "request" || scope == "gateway") && value.Get("details.automatic_retry_exhausted").Type == gjson.True &&
		(failure.StatusCode == 0 || failure.StatusCode >= 500 && failure.StatusCode <= 599) {
		failure.Reason = "acx_automatic_retry_exhausted"
		failure.ClientStatusCode = http.StatusServiceUnavailable
		if failure.StatusCode == 504 || code == "upstream_timeout" {
			failure.ClientStatusCode = http.StatusGatewayTimeout
		}
		failure.ClientMessage = "Upstream automatic retry budget exhausted; automatic replay stopped."
		return true
	}
	if code == "service_unavailable" && scope == "gateway" && value.Get("details.reason").String() == "request_memory_capacity" && (failure.StatusCode == 0 || failure.StatusCode == 503) {
		failure.RequestScopedTransient = true
		failure.RetryableOnSameAccount = true
		failure.SameAccountRetryMax = 1
		failure.SameAccountRetryDeadline = time.Now().Add(8 * time.Second)
		failure.SameAccountRetryDelay = openAIRequestScopedRetryDelay(failure.ResponseHeaders, body)
		if failure.SameAccountRetryDelay <= 0 {
			failure.SameAccountRetryDelay = time.Second
		}
		failure.Scope = GatewayFailureScopeRequest
		failure.Reason = "acx_request_memory_capacity"
		failure.NextAccountAction = NextAccountStop
		failure.ClientStatusCode = http.StatusServiceUnavailable
		failure.ClientMessage = "Request memory capacity is temporarily exhausted; retry later."
		return true
	}
	if code == "pool_rpm_limit_reached" && scope == "pool" && (failure.StatusCode == 0 || failure.StatusCode == 429) {
		failure.RetryableOnSameAccount = false
		failure.RequestScopedTransient = false
		failure.Scope = GatewayFailureScopeProvider
		failure.Reason = "acx_pool_rpm_limit"
		failure.NextAccountAction = NextAccountRetry
		failure.ClientStatusCode = http.StatusTooManyRequests
		failure.ClientMessage = "The upstream account pool reached its RPM limit; retry later."
		return true
	}
	status, message := 0, ""
	switch {
	case code == "acx_upstream_wait_exhausted" && scope == "request" && (failure.StatusCode == 0 || failure.StatusCode == 504) &&
		value.Get("details.retryable").Type == gjson.False &&
		value.Get("details.automatic_retry_exhausted").Type == gjson.True:
		status, message = http.StatusGatewayTimeout, "Upstream response wait budget exhausted; automatic replay stopped."
	case code == "account_rpm_limit_reached" && scope == "account" && (failure.StatusCode == 0 || failure.StatusCode == 429) && value.Get("details.context_preserved").Type == gjson.True:
		status, message = http.StatusTooManyRequests, "The original account reached its RPM limit; retry after its rolling window recovers."
	default:
		return false
	}
	failure.RetryableOnSameAccount = false
	failure.SameAccountRetryDeadline = time.Time{}
	failure.SameAccountRetryDelay = 0
	failure.SameAccountRetryMax = 0
	failure.RequestScopedTransient = true
	failure.Scope = GatewayFailureScopeRequest
	failure.Reason = acxRecoveryStopReason
	failure.NextAccountAction = NextAccountStop
	failure.ClientStatusCode, failure.ClientMessage = status, message
	return true
}
