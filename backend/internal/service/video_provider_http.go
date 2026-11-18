package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// A POST may have reached the provider even when the response is lost.
var ErrVideoSubmitOutcomeUnknown = errors.New("video submit outcome unknown")

const (
	// videoUpstreamRequestTimeout 是单次上游调用（提交或查询）的超时。
	// 提交与查询本身都是短请求——真正的生成耗时在上游队列里，
	// 由客户端轮询推进，所以这里不需要长超时。
	videoUpstreamRequestTimeout = 90 * time.Second
	// videoUpstreamMaxResponseBytes 限制上游响应体大小，防止异常上游撑爆内存。
	videoUpstreamMaxResponseBytes = 4 << 20
)

// videoUpstreamResponse 是 provider 拿到的原始上游响应。
type videoUpstreamResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// doVideoUpstream 用网关已有的 HTTPUpstream 发请求（自动复用连接池、代理、
// TLS 指纹与并发限流），并读回有上限的响应体。
//
// 返回的 error 只表示"请求没能完成"；HTTP 非 2xx 不算 error，由调用方
// 根据 StatusCode 决定是否转成业务错误。
func doVideoUpstream(
	ctx context.Context,
	rt *VideoRuntime,
	method, targetURL string,
	payload any,
	extraHeaders map[string]string,
) (*videoUpstreamResponse, error) {
	if rt == nil || rt.Account == nil {
		return nil, fmt.Errorf("video runtime is not initialized")
	}
	if rt.Upstream == nil {
		return nil, fmt.Errorf("video upstream transport is not configured")
	}

	var bodyReader io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode upstream payload: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	reqCtx, cancel := context.WithTimeout(ctx, videoUpstreamRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, targetURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build upstream request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := strings.TrimSpace(rt.Credential); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range extraHeaders {
		if value == "" {
			req.Header.Del(key)
		} else {
			req.Header.Set(key, value)
		}
	}
	// 账号级请求头覆写对视频同样生效（例如某些中继需要额外的鉴权头）。
	if rt.Account != nil {
		rt.Account.ApplyHeaderOverrides(req.Header)
	}

	resp, err := rt.Upstream.Do(req, rt.ProxyURL, rt.Account.ID, rt.Account.Concurrency)
	if err != nil {
		if method == http.MethodPost {
			return nil, fmt.Errorf("%w: %v", ErrVideoSubmitOutcomeUnknown, err)
		}
		return nil, fmt.Errorf("upstream request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, videoUpstreamMaxResponseBytes+1))
	if err != nil {
		if method == http.MethodPost {
			return nil, fmt.Errorf("%w: read response: %v", ErrVideoSubmitOutcomeUnknown, err)
		}
		return nil, fmt.Errorf("read upstream response: %w", err)
	}
	if len(body) > videoUpstreamMaxResponseBytes {
		if method == http.MethodPost {
			return nil, ErrVideoSubmitOutcomeUnknown
		}
		return nil, fmt.Errorf("video upstream response exceeds %d bytes", videoUpstreamMaxResponseBytes)
	}
	return &videoUpstreamResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Body:       body,
	}, nil
}

// videoUpstreamError 把上游非 2xx 响应转成归一化错误。
// 保留上游原始 code/message 便于排查，但对外只暴露脱敏后的文案。
func videoUpstreamError(resp *videoUpstreamResponse) *VideoError {
	if resp == nil {
		return &VideoError{Code: "upstream_error", Message: "upstream returned no response"}
	}
	message := ""
	for _, path := range []string{"error.message", "message", "msg", "output.message", "data.error.message", "base_resp.status_msg", "detail", "error"} {
		if value := gjson.GetBytes(resp.Body, path); value.Type == gjson.String && strings.TrimSpace(value.Str) != "" {
			message = value.Str
			break
		}
	}
	if message == "" && !json.Valid(resp.Body) && strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/plain") {
		message = string(resp.Body)
	}
	if message == "" {
		message = fmt.Sprintf("upstream returned status %d", resp.StatusCode)
	}
	return &VideoError{
		Code:    firstNonEmptyValue(gjsonString(resp.Body, "error.code"), gjsonString(resp.Body, "data.error.code"), gjsonString(resp.Body, "code"), gjsonString(resp.Body, "output.code"), gjsonString(resp.Body, "base_resp.status_code"), "upstream_error"),
		Message: sanitizeUpstreamErrorMessage(message),
	}
}

// resolveVideoCredential 从账号凭证里取本次调用用的 token。
//
// 不同平台凭证字段不同：OAuth 账号用 access_token，API Key 账号用 api_key。
// 返回空串表示账号没有可用凭证，调用方应当拒绝调度。
func resolveVideoCredential(account *Account) string {
	if account == nil {
		return ""
	}
	if account.IsOAuth() {
		if token := strings.TrimSpace(account.GetCredential("access_token")); token != "" {
			return token
		}
	}
	return firstNonEmptyValue(
		account.GetCredential("api_key"),
		account.GetCredential("access_token"),
		account.GetCredential("token"),
	)
}

// newVideoRuntime 组装 provider 运行期上下文。
func newVideoRuntime(account *Account, upstream HTTPUpstream) *VideoRuntime {
	rt := &VideoRuntime{Account: account, Upstream: upstream}
	if account == nil {
		return rt
	}
	rt.Credential = resolveVideoCredential(account)
	rt.BaseURL = strings.TrimRight(strings.TrimSpace(account.GetCredential("base_url")), "/")
	if account.Proxy != nil {
		rt.ProxyURL = account.Proxy.URL()
	}
	return rt
}
