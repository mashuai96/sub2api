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
	case st == http.StatusServiceUnavailable && code == "service_unavailable" && reason == "request_memory_capacity" && v.Get("details.scope").Str == "gateway":
		// The companion memory guard runs before the Responses handler, so
		// legacy deployments do not attach v1 metadata to this exact refusal.
		// Any v1 veto still wins. Do not grant retry based on text alone.
		f := openAIClassifiedFailure(a, st, resp.Header, body)
		if f == nil || f.Reason != "acx_request_memory_capacity" {
			return nil
		}
		if c != nil && s.acxRecoveryRequest(a, resp.Request) && a.ProxyID == nil && !a.OpenAIRequestProxyEnabled() &&
			openAIEncryptedJSONUnambiguous(body) && len(resp.Header.Values("Retry-After")) == 1 && resp.Header.Get("Retry-After") == "1" && v.Get("details.retry_after_seconds").Raw == "1" &&
			v.Get("details.phase").Str == "" && legacy == "Server request memory capacity is temporarily exhausted; retry later" {
			c.Set("subms_acx_memory_admission", f)
		} else {
			f.RecoveryReplayDenied = true
			f.RetryableOnSameAccount = false
		}
		if c != nil {
			recordACXRiskUnavailable(c, a, resp.Header, f)
		}
		return f
	case st == http.StatusServiceUnavailable && code == "service_unavailable" && s.acxRecoveryRequest(a, resp.Request) && a.ProxyID == nil && !a.OpenAIRequestProxyEnabled():
		// Do not turn a full scheduler into a broken account. Legacy messages
		// are exact matches and imply neither pre-dispatch nor a retry grant.
		kind := ""
		d := v.Get("details")
		if d.Get("scope").Str == "gateway" && d.Get("phase").Str == "pre_dispatch" {
			kind = d.Get("reason").Str
		} else if !d.Get("reason").Exists() && !d.Get("scope").Exists() && !d.Get("phase").Exists() {
			switch legacy {
			case "Account selection timed out. Retry after 1 second.":
				kind = "account_selection_timeout"
			case "Scheduler wait queue is full. Retry after 1 second.":
				kind = "scheduler_queue_full"
			}
		}
		switch kind {
		case "account_selection_timeout":
			msg = "Upstream account selection timed out. Respect Retry-After; automatic replay stopped."
		case "scheduler_queue_full":
			msg = "Upstream scheduler queue is full. Respect Retry-After; automatic replay stopped."
		default:
			return nil
		}
		code = kind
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
		if !acxOwnerAccessRefusal(v.Get("details")) {
			f.HistoryClarification = acxClarificationKind(f, v)
		}
		if st == http.StatusConflict && code == "continuation_context_unavailable" && f.Recovery != nil && f.Recovery.Version == 1 &&
			f.Recovery.Execution == "not_started" && !f.Recovery.ReplaySafe && v.Get("details.retryable").Type == gjson.False &&
			acxOwnerAccessRefusal(v.Get("details")) && openAIEncryptedJSONUnambiguous(body) {
			f.ClientMessage = "原线路当前无法继续这段会话，本次未执行。请管理员核对线路和分组权限，或在新会话提交已确认的进度与任务摘要。不要重复已完成的操作。"
			if v.Get("details.membership_state").Str == "group_absent" {
				f.ClientMessage = "原线路已不在授权分组，本次未执行。请管理员核对分组权限，或在新会话提交已确认的进度与任务摘要。不要重复已完成的操作。"
			}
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
func acxOwnerAccessRefusal(details gjson.Result) bool {
	owner := details.Get("owner_reason").Str
	return owner == "owner_route_unavailable" || owner == "owner_not_authorized" || details.Get("membership_state").Str == "group_absent"
}

func acxSafeDetail(v string) string {
	switch v {
	case "exec_proof_mismatch", "exec_proof_missing", "custom_proof_mismatch", "custom_proof_missing", "dependent_task", "owner_temporarily_throttled", "owner_not_authorized", "group_absent", "account_selection_timeout", "scheduler_queue_full", "owner_quota_exhausted", "owner_removed", "owner_disabled", "owner_revoked", "owner_route_unavailable", "owner_egress_unavailable", "owner_quality_paused", "owner_excluded", "owner_unavailable", "conflicting_context_tool_call", "unknown_context_tool_call", "continuation_incomplete_tool_context", "continuation_nonportable_task_or_tool", "continuation_nonportable_history", "checkpoint_mismatch", "checkpoint_unavailable", "changed_tool_item", "protected_item_opaque", "missing_tool_call", "history_still_opaque", "encrypted_arguments":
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
		if errCode == "unsupported_parameter" && (v.Get("param").Str == "max_tokens" || strings.HasPrefix(msg, "unsupported parameter: 'max_tokens'")) && !hasDuplicateJSONObjectKeys(v) && !hasDuplicateJSONObjectKeys(gjson.ParseBytes(body)) {
			return 400, "unsupported_parameter", "This route does not support max_tokens. Send only max_completion_tokens."
		}
		if errCode == "invalid_function_parameters" || errCode == "invalid_json_schema" || strings.HasPrefix(msg, "invalid schema for function") || strings.HasPrefix(msg, "invalid schema for response_format") {
			return 400, "invalid_request_error", "Invalid input schema. Check properties and required fields for each tool or response format."
		}
	}
	if st == 404 && isOpenAICompatibleModelNotFoundBody(body) {
		return 404, "model_not_found", "The selected route does not provide the requested model."
	}
	return 500, "api_error", "Upstream gateway error"
}
