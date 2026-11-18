package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Ignore observational changes (last-used/probes/priority) when guarding an admission.
func VideoAccountFingerprint(account *Account) (string, error) {
	payload, err := json.Marshal(struct {
		Platform, Type string
		ProxyID        *int64
		Credentials    map[string]any
	}{account.Platform, account.Type, account.ProxyID, account.Credentials})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

// VideoProtocol 返回账号声明的视频协议标识（account.credentials.video_protocol）。
//
// 用独立字段而不是复用 api_protocol：后者描述的是文本端点的协议
// （chat_completions / responses / anthropic），与视频协议是两回事，
// 混用会让调度和转发都难以判断。
func (a *Account) VideoProtocol() string {
	if a == nil || a.Credentials == nil {
		return ""
	}
	return strings.TrimSpace(a.GetCredential("video_protocol"))
}

// SupportsVideoGeneration 报告账号是否可承接视频任务。
func (a *Account) SupportsVideoGeneration() bool {
	if a == nil || a.Status != StatusActive || !a.Schedulable {
		return false
	}
	if a.VideoGenerationReady != nil {
		return *a.VideoGenerationReady
	}
	switch a.VideoProtocol() {
	case VideoProtocolGrok, VideoProtocolSeedanceArk, VideoProtocolOpenAIVideo, VideoProtocolJSON, VideoProtocolWan, VideoProtocolMiniMax:
	default:
		return false
	}
	if a.IsGrok() {
		eligible, _ := a.GrokMediaGenerationEligibility()
		return eligible && resolveVideoCredential(a) != ""
	}
	if a.VideoProtocol() == VideoProtocolGrok {
		return false
	}
	return a.Type == AccountTypeAPIKey && a.VideoBaseURL() != "" && resolveVideoCredential(a) != ""
}

// VideoBaseURL 返回视频上游的 base URL。
// Grok 用账号自带的媒体地址；其他协议用通用 base_url。
func (a *Account) VideoBaseURL() string {
	if a == nil {
		return ""
	}
	if a.Platform == PlatformGrok {
		return a.GetGrokMediaBaseURL()
	}
	return strings.TrimRight(strings.TrimSpace(a.GetCredential("base_url")), "/")
}
