package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// These relay errors reject this request, not the credential. Do not infer
// policy failures from arbitrary messages, echoed input, or a bare HTTP 403.
func isOpenAIUpstreamRiskRejection(status int, body []byte) bool {
	if status != http.StatusForbidden || !gjson.ValidBytes(body) {
		return false
	}
	if gjson.GetBytes(body, "error.type").String() != "permission_error" {
		return false
	}
	switch gjson.GetBytes(body, "error.code").String() {
	case "policy_blocked", "risk_review_unavailable":
		return true
	default:
		return false
	}
}

// Called before error rules, failover and account penalties. An unavailable
// reviewer is not a new cyber-policy violation and must not create local bans.
func (s *OpenAIGatewayService) handleOpenAIUpstreamRiskRejection(
	resp *http.Response, c *gin.Context, account *Account, body []byte,
) (error, bool) {
	if !isOpenAIUpstreamRiskRejection(resp.StatusCode, body) {
		return nil, false
	}
	code := gjson.GetBytes(body, "error.code").String()
	message := sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(body))
	if strings.TrimSpace(message) == "" {
		message = "Request blocked by upstream risk policy"
		if code == "risk_review_unavailable" {
			message = "Upstream risk review is unavailable; no violation or ban was recorded"
		}
	}
	detail := s.opsUpstreamErrorDetail(body)
	setOpsUpstreamError(c, resp.StatusCode, message, detail)
	event := OpsUpstreamErrorEvent{Kind: "http_error", UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID: resp.Header.Get("x-request-id"), Message: message, Detail: detail}
	if account != nil {
		event.AccountID, event.AccountName, event.Platform = account.ID, account.Name, account.Platform
		event.ProxyID, event.ProxyName = opsUpstreamProxyID(account), opsUpstreamProxyName(account)
	}
	appendOpsUpstreamError(c, event)

	// Only public error fields are returned. Never echo prompts or internal
	// detector details, even if the relay included them alongside the error.
	payload := gin.H{"error": gin.H{"type": "permission_error", "code": code,
		"message": message, "details": gin.H{"retryable": false}}}
	path := strings.TrimRight(c.Request.URL.Path, "/")
	if strings.HasSuffix(path, "/messages") {
		payload["type"] = "error"
	}
	data, _ := json.Marshal(payload)
	StopOpenAICompactSSEKeepaliveCommitted(c)
	MarkResponseCommitted(c)
	if c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
		MarkOpsStreamErrorValue(c, OpsStreamError{ErrType: "permission_error", Code: code,
			Message: message, IntendedStatus: http.StatusForbidden})
		if strings.HasSuffix(path, "/responses") || strings.Contains(path, "/responses/") {
			_, _ = fmt.Fprint(c.Writer, "\n\n"+buildOpenAIResponseFailedSSE("", c.GetString("ops_model"), 0, data, message))
		} else {
			_, _ = fmt.Fprintf(c.Writer, "\n\nevent: error\ndata: %s\n\n", data)
		}
		c.Writer.Flush()
	} else {
		writeOpenAIPassthroughErrorHeaders(c.Writer.Header(), nil)
		c.Data(http.StatusForbidden, "application/json; charset=utf-8", data)
	}
	return fmt.Errorf("upstream request rejected: %s", code), true
}
