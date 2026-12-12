package service

import (
	"bytes"
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Only explicit provider-account funding failures qualify. Preserve the body
// and all normal policy/permission processing for every other 403.
func (s *GatewayService) stopUnfundedAttempt(ctx context.Context, c *gin.Context, a *Account, resp *http.Response) bool {
	if a == nil || a.Type != AccountTypeAPIKey || a.Platform != PlatformAnthropic || resp == nil || resp.Body == nil || (resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusPaymentRequired) {
		return false
	}
	original := resp.Body
	prefix, err := io.ReadAll(io.LimitReader(original, 65537))
	resp.Body = &balanceProbeReader{Reader: io.MultiReader(bytes.NewReader(prefix), original), Closer: original}
	if err != nil || len(prefix) > 65536 || !gjson.ValidBytes(prefix) || !isUpstreamBalanceRefusal(prefix) {
		return false
	}
	_ = resp.Body.Close()
	msg := "The upstream provider account has insufficient funds. No automatic retry was made."
	setOpsUpstreamError(c, resp.StatusCode, msg, "")
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{AccountID: a.ID, Platform: a.Platform, ProxyID: opsUpstreamProxyID(a), ProxyName: opsUpstreamProxyName(a), Kind: "http_error", Stage: "upstream", Scope: "account", Reason: "upstream_balance_insufficient", UpstreamStatusCode: resp.StatusCode, UpstreamRequestID: upstreamErrorRequestID(a, resp.Header), Message: msg})
	// A temporary admission hold applies to this credential only. Never
	// overwrite a longer operator-imposed hold; never charge the consumer.
	until := time.Now().Add(5 * time.Minute)
	if s != nil && s.accountRepo != nil && a.ID > 0 && (a.TempUnschedulableUntil == nil || a.TempUnschedulableUntil.Before(until)) {
		holdCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if e := s.accountRepo.SetTempUnschedulable(holdCtx, a.ID, until, "upstream_balance_insufficient"); e != nil {
			slog.WarnContext(ctx, "gateway.balance_hold_failed", "account_id", a.ID)
		}
	}
	if c != nil && !c.Writer.Written() {
		MarkResponseCommitted(c)
		c.JSON(503, gin.H{"type": "error", "error": gin.H{"type": "api_error", "code": "upstream_balance_insufficient", "message": msg}})
	}
	return true
}

type balanceProbeReader struct {
	io.Reader
	io.Closer
}

var errProviderUnfunded = errors.New("upstream provider balance exhausted; automatic retry stopped")

func isUpstreamBalanceRefusal(body []byte) bool {
	root := gjson.ParseBytes(body)
	v := root.Get("error")
	if !v.IsObject() || hasDuplicateJSONObjectKeys(root) || hasDuplicateJSONObjectKeys(v) {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(v.Get("message").String()))
	code := v.Get("code").String()
	return (code == "insufficient_account_balance" || code == "upstream_balance_insufficient" || msg == "insufficient account balance" || msg == "insufficient account balance.") && v.Get("type").String() != "permission_error" && !v.Get("reason").Exists()
}
