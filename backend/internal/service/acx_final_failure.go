package service

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"net/http"
	"strconv"
	"strings"
)

// Only a configured ACX destination after the final transport rewrite may
// supply companion diagnostics. A stop is never a new permission to retry.
func (s *OpenAIGatewayService) acxFinalFailure(c *gin.Context, a *Account, resp *http.Response, body []byte, complete bool) *UpstreamFailoverError {
	if !complete || resp == nil || !s.trustedACXAccount(a) || resp.Request == nil || !sameACXOrigin(resp.Request, s.cfg.Gateway.ACXRecoveryOrigins) || !gjson.ValidBytes(body) {
		return nil
	}
	st := resp.StatusCode
	v := structuredUpstreamError(body)
	if !v.IsObject() || hasDuplicateJSONObjectKeys(gjson.ParseBytes(body)) || hasDuplicateJSONObjectKeys(v) || hasDuplicateJSONObjectKeys(v.Get("details")) {
		return nil
	}
	code := v.Get("code").String()
	msg := ""
	reason := v.Get("details.reason").String()
	if reason == "" {
		reason = v.Get("details.message").String()
	}
	legacy := strings.TrimSpace(v.Get("message").String())
	switch {
	case st == http.StatusRequestEntityTooLarge && code == "request_too_large" && s.acxRecoveryRequest(a, resp.Request) && a.ProxyID == nil && !a.OpenAIRequestProxyEnabled():
		limit := v.Get("max_body_bytes")
		length := v.Get("declared_content_length")
		if len(resp.Header.Values(acxMaxBodyHeader)) != 1 || limit.Type != gjson.Number || limit.Int() <= 0 || limit.Raw != resp.Header.Get(acxMaxBodyHeader) || limit.Raw != strconv.FormatInt(limit.Int(), 10) ||
			v.Get("size_stage").Str != "content_length" || length.Type != gjson.Number || length.Raw != strconv.FormatInt(resp.Request.ContentLength, 10) || resp.Request.ContentLength <= limit.Int() || resp.Request.Header.Get("Content-Encoding") != "" {
			return nil
		}
		msg = fmt.Sprintf("请求体过大，上限 %d 字节。请至少减少 %d 字节的会话内容或附件后重试。", limit.Int(), resp.Request.ContentLength-limit.Int())
	case st == http.StatusBadRequest && code == "invalid_encrypted_content" &&
		(v.Get("details.retryable").Type == gjson.False || v.Get("retryable").Type == gjson.False ||
			s.acxRecoveryRequest(a, resp.Request) || acxRecoveryV1DeniesReplay(body)):
		msg = "The upstream could not verify encrypted conversation history. Continue from the last confirmed result using readable context or start a new conversation. Do not repeat completed tool actions."
	case st == http.StatusBadRequest && code == "upstream_400":
		// A generic wrapper does not prove which input item, if any, failed.
		msg = "Upstream rejected the request; contact the administrator with the request ID."
	case st == 403 && (code == "model_not_allowed" || strings.HasPrefix(legacy, `Model "`) && strings.HasSuffix(legacy, `" is not allowed for this API key`)):
		invalidateACXModel(a)
		code = "model_not_allowed"
		msg = "This model is not authorized on the selected upstream route. Check the group's supported models."
	case (st == 400 || st == 404) && (code == "unsupported_model" || code == "model_not_found"):
		msg = "The requested model is unavailable on this route. Check the model list for this key."
	case st == 429 && (code == "api_key_quota_exhausted" || code == "account_pool_usage_limit_reached" || code == "insufficient_quota"):
		msg = "Upstream quota exhausted. The current request was not replayed."
	case st == 429 && (code == "rate_limit_reached" || code == "account_rpm_limit_reached" || code == "pool_rpm_limit_reached" || code == "rate_limit_exceeded"):
		msg = "Upstream rate limit reached. Respect the server's retry interval."
	case st == 503 && (code == "no_available_account" || code == "account_pool_concurrency_saturated" || code == "transport_unavailable" || legacy == "无可用账号，请稍后重试" || strings.HasPrefix(legacy, "账号池暂无可用账号（")):
		if code != "account_pool_concurrency_saturated" && code != "transport_unavailable" {
			code = "no_available_account"
		}
		msg = "No eligible upstream account or transport. Check pool availability; duplicate attempts stopped."
	case st == 503 && code == "upstream_balance_insufficient":
		msg = "The selected upstream has insufficient funds. Contact the operator."
	case st == 409 && (code == "continuation_context_unavailable" || code == "previous_response_not_found" || code == "response_context_unavailable"):
		msg = "Cannot verify the previous task on this route. Keep the conversation and continue from the last confirmed progress; do not repeat completed tool actions."
		if reason == "conflicting_context_tool_call" {
			msg = "Two results disagree for the same tool call. Provide the confirmed result or continue from the last verified checkpoint. Do not rerun completed actions."
		}
	case st == 504 && code == "acx_upstream_wait_exhausted":
		msg = "Upstream startup deadline exhausted; execution may have begun. Automatic replay stopped."
	default:
		return nil
	}
	f := &UpstreamFailoverError{StatusCode: st, ResponseHeaders: resp.Header.Clone(), ResponseBody: body, ClientStatusCode: st, ClientErrorCode: code, ClientMessage: msg, NextAccountAction: NextAccountStop, Scope: GatewayFailureScopeRequest, RequestScopedTransient: true, SuppressAccountHealth: true, Reason: "upstream_classified_response", RecoveryReplayDenied: true}
	applyACXRecoveryV1(f, body)
	if s.acxRecoveryRequest(a, resp.Request) && a.ProxyID == nil && !a.OpenAIRequestProxyEnabled() {
		f.HistoryClarification = acxClarificationKind(f, v)
		if st == http.StatusConflict && code == "continuation_context_unavailable" && f.Recovery != nil && f.Recovery.Version == 1 &&
			f.Recovery.Execution == "not_started" && !f.Recovery.ReplaySafe && v.Get("details.retryable").Type == gjson.False &&
			v.Get("details.owner_reason").Str == "owner_route_unavailable" && openAIEncryptedJSONUnambiguous(body) {
			f.ClientMessage = "当前线路无法继续这段会话。请保留原会话，待线路恢复后再继续，无需重做已完成的操作。本次未执行。"
		}
	}
	if st == 429 || st == 503 {
		applyACXRetryHint(f, v)
	} else {
		f.ResponseHeaders.Del("Retry-After")
	}
	if c != nil {
		recordACXRiskUnavailable(c, a, resp.Header, f)
	}
	return f
}
func acxSafeDetail(v string) string {
	switch v {
	case "owner_quota_exhausted", "owner_removed", "owner_disabled", "owner_revoked", "owner_route_unavailable", "owner_egress_unavailable", "owner_quality_paused", "owner_excluded", "owner_unavailable", "conflicting_context_tool_call", "unknown_context_tool_call", "continuation_incomplete_tool_context", "continuation_nonportable_task_or_tool", "continuation_nonportable_history", "checkpoint_mismatch", "checkpoint_unavailable", "changed_tool_item", "protected_item_opaque", "missing_tool_call", "history_still_opaque", "encrypted_arguments":
		return v
	}
	return ""
}

// Never expose provider schema details or bad credentials to the caller.
func rejectedInputStatus(st int, body []byte) (int, string, string) {
	if st == 400 && gjson.ValidBytes(body) {
		v := structuredUpstreamError(body)
		errCode := v.Get("code").String()
		msg := strings.ToLower(v.Get("message").String())
		if errCode == "invalid_function_parameters" || errCode == "invalid_json_schema" || strings.HasPrefix(msg, "invalid schema for function") || strings.HasPrefix(msg, "invalid schema for response_format") {
			return 400, "invalid_request_error", "Invalid input schema. Check properties and required fields for each tool or response format."
		}
	}
	if st == 404 && isOpenAICompatibleModelNotFoundBody(body) {
		return 404, "model_not_found", "The selected route does not provide the requested model."
	}
	return 500, "api_error", "Upstream gateway error"
}
