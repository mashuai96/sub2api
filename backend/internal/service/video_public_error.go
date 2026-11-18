package service

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// VideoUpstreamFailure carries an explicitly parsed provider rejection, never a transport error.
type VideoUpstreamFailure struct {
	Detail VideoError
}

func (e *VideoUpstreamFailure) Error() string { return e.Detail.Message }

func (e *VideoUpstreamFailure) ClientStatus() int {
	switch e.Detail.UpstreamStatus {
	case 400, 413, 422, 429, 500, 502, 503, 504:
		return e.Detail.UpstreamStatus
	default:
		// Upstream credentials are not the caller's API key.
		return http.StatusBadGateway
	}
}

func newVideoUpstreamFailure(resp *videoUpstreamResponse, rt *VideoRuntime) *VideoUpstreamFailure {
	detail := videoUpstreamError(resp)
	detail.UpstreamCode = sanitizeVideoErrorCode(detail.Code, rt)
	detail.Code = "VIDEO_UPSTREAM_FAILED"
	detail.Message = sanitizeVideoErrorMessage(detail.Message, rt)
	if resp != nil {
		detail.UpstreamStatus = resp.StatusCode
	}
	return &VideoUpstreamFailure{Detail: *detail}
}

var (
	videoErrorURL         = regexp.MustCompile(`(?i)\b(?:https?|socks5h?|postgres(?:ql)?|redis)://[^\s<>"']+`)
	videoErrorCredential  = regexp.MustCompile(`(?i)\b(?:sk-[a-z0-9_-]+|(?:bearer|basic)\s+[a-z0-9_./+=-]+|eyJ[a-z0-9_-]+\.[a-z0-9_-]+\.[a-z0-9_-]+)`)
	videoErrorSecretField = regexp.MustCompile(`(?i)(["']?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret|password|passwd|authorization|cookie|signature|credential|token|secret|key)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s,;]+)`)
	videoErrorHTML        = regexp.MustCompile(`(?i)<\s*(?:!doctype|html|head|body|script|pre)\b`)
	videoErrorCode        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)
)

func sanitizeVideoErrorMessage(message string, rt *VideoRuntime) string {
	message = strings.ToValidUTF8(message, "")
	if rt != nil {
		secrets := []string{rt.Credential, rt.ProxyURL, rt.BaseURL}
		if rt.Account != nil {
			for _, field := range []string{"api_key", "access_token", "refresh_token", "token", "client_secret", "password"} {
				secrets = append(secrets, rt.Account.GetCredential(field))
			}
			headers := http.Header{}
			rt.Account.ApplyHeaderOverrides(headers)
			for _, field := range []string{"Authorization", "Proxy-Authorization", "Cookie", "X-API-Key", "API-Key"} {
				secrets = append(secrets, headers.Values(field)...)
			}
		}
		for _, secret := range secrets {
			if secret != "" {
				for _, encoded := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
					message = strings.ReplaceAll(message, encoded, "[redacted]")
				}
			}
		}
	}
	if videoErrorHTML.MatchString(message) {
		return "upstream returned an HTML error page"
	}
	message = videoErrorURL.ReplaceAllString(message, "[redacted-url]")
	message = videoErrorSecretField.ReplaceAllString(message, "${1}[redacted]")
	message = videoErrorCredential.ReplaceAllString(message, "[redacted]")
	message = sanitizeUpstreamErrorMessage(message)
	message = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, message)
	message = strings.TrimSpace(message)
	if len([]rune(message)) > 2048 {
		message = string([]rune(message)[:2048]) + "..."
	}
	if message == "" {
		return "video upstream request failed"
	}
	return message
}

func sanitizeVideoErrorCode(code string, rt *VideoRuntime) string {
	code = sanitizeVideoErrorMessage(code, rt)
	if !videoErrorCode.MatchString(code) {
		return "upstream_error"
	}
	return code
}

func videoProgressWithUpstreamStatus(progress VideoProgress, status int) VideoProgress {
	if progress.Error != nil {
		progress.Error.UpstreamStatus = status
	}
	return progress
}
