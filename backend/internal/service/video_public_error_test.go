package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoUpstreamFailurePreservesProviderReason(t *testing.T) {
	const message = "model seedance2.0-933-V does not support 480p in this channel; supported resolutions are 720p"
	for _, provider := range []VideoProvider{NewOpenAIVideoProvider(), NewGrokVideoProvider(nil), NewSeedanceVideoProvider(nil), &JSONVideoProvider{}, &WanVideoProvider{}, &MiniMaxVideoProvider{}} {
		for _, status := range []int{400, 401, 403, 422, 429, 503} {
			t.Run(fmt.Sprintf("%s/%d", provider.Name(), status), func(t *testing.T) {
				account := &Account{ID: 1, Platform: PlatformGrok, Type: AccountTypeAPIKey,
					Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic-secret", "video_protocol_config": JSONVideoConfig{
						SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url"}}}
				calls := 0
				rt := newVideoRuntime(account, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
					calls++
					return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"resolution_unsupported","message":"` + message + `"}}`))}, nil
				}))
				_, _, err := provider.Submit(context.Background(), rt, VideoRequest{Model: "video", Prompt: "test", DurationSec: 5, Resolution: "720p"})
				var rejection *VideoUpstreamFailure
				require.ErrorAs(t, err, &rejection)
				require.Equal(t, message, rejection.Detail.Message)
				require.Equal(t, "resolution_unsupported", rejection.Detail.UpstreamCode)
				require.Equal(t, status, rejection.Detail.UpstreamStatus)
				want := status
				if status == 401 || status == 403 {
					want = 502
				}
				require.Equal(t, want, rejection.ClientStatus())
				require.Equal(t, 1, calls, "explicit rejection must not resubmit the generation")
			})
		}
	}
}

func TestVideoPublicFailureRedactsSecretsButKeepsUsefulReason(t *testing.T) {
	rt := newVideoRuntime(&Account{Credentials: map[string]any{"api_key": "real-secret-value", "base_url": "https://internal.invalid"}}, nil)
	message := "Only 720p is supported; real-secret-value; Bearer opaque-token; api_key=other-secret; https://cdn.invalid/v?signature=signed; sk-sensitive123"
	body, err := json.Marshal(map[string]any{"error": map[string]string{"code": "invalid_resolution", "message": message}})
	require.NoError(t, err)
	rejection := newVideoUpstreamFailure(&videoUpstreamResponse{StatusCode: 400, Body: body}, rt)
	require.Contains(t, rejection.Detail.Message, "Only 720p is supported")
	for _, secret := range []string{"real-secret-value", "opaque-token", "other-secret", "cdn.invalid", "signed", "sk-sensitive123"} {
		require.NotContains(t, rejection.Detail.Message, secret)
	}
	stored := rejection.Detail
	stored.Code = "VIDEO_SUBMIT_FAILED"
	payload, err := json.Marshal(stored)
	require.NoError(t, err)
	view := videoTaskToView(&VideoTask{Status: VideoTaskFailed, Error: payload})
	var result VideoError
	require.NoError(t, json.Unmarshal(view.Error, &result))
	require.Equal(t, stored, result)
}

func TestVideoUpstreamErrorShapesAndBoundaries(t *testing.T) {
	for _, tc := range []struct{ body, contentType, want string }{
		{`{"error":"channel unavailable"}`, "application/json", "channel unavailable"},
		{`{"base_resp":{"status_code":1008,"status_msg":"quota exhausted"}}`, "application/json", "quota exhausted"},
		{`{"output":{"code":"ContentRejected","message":"prompt rejected"}}`, "application/json", "prompt rejected"},
		{`{"data":{"error":{"message":"temporarily unavailable"}}}`, "application/json", "temporarily unavailable"},
		{"temporarily unavailable", "text/plain", "temporarily unavailable"},
		{"<html>private diagnostics</html>", "text/html", "upstream returned status 503"},
		{`{"message":"<html>private diagnostics</html>"}`, "application/json", "upstream returned an HTML error page"},
		{`{"error":{"message":{"token":"private"}}}`, "application/json", "upstream returned status 503"},
	} {
		rejection := newVideoUpstreamFailure(&videoUpstreamResponse{StatusCode: 503, Header: http.Header{"Content-Type": []string{tc.contentType}}, Body: []byte(tc.body)}, nil)
		require.Equal(t, tc.want, rejection.Detail.Message)
	}
	require.LessOrEqual(t, len([]rune(sanitizeVideoErrorMessage(strings.Repeat("x", 10000), nil))), 2051)
	require.NotContains(t, sanitizeVideoErrorMessage("bad\r\nheader\x00", nil), "\n")
	require.NotContains(t, sanitizeVideoErrorMessage("reason; token=private-token; secret=private-secret", nil), "private-")
}

type videoFailureRepo struct{ *auditVideoRepo }

func (r *videoFailureRepo) FailWithError(_ context.Context, id string, failure VideoError, status int) error {
	task := r.tasks[id]
	task.Status, task.HTTPStatus = VideoTaskFailed, status
	task.Error, _ = json.Marshal(failure)
	return nil
}

func TestVideoSubmitFailurePersistsSamePublicDiagnostic(t *testing.T) {
	s, repo, _, account := auditVideoFixture(t)
	s.repo = &videoFailureRepo{repo}
	delete(account.Credentials, "model_mapping")
	account.Credentials["base_url"], account.Credentials["api_key"] = "https://video.invalid", "synthetic-secret"
	account.Credentials["video_model_capabilities"] = []VideoModelCapability{{Model: "public-video", Resolutions: []string{"720p"}, Modes: []string{"text2video"}, Fields: []string{"aspect_ratio"}, MinDuration: 1, MaxDuration: 15}}
	s.upstream = videoJSONHTTP(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"busy","message":"Upstream service temporarily unavailable"}}`))}, nil
	})
	groupID := int64(1)
	task, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &groupID, Account: account, Protocol: VideoProtocolOpenAIVideo,
		Request: VideoRequest{Model: "public-video", Prompt: "test", Mode: "text2video", Resolution: "720p", DurationSec: 5}})
	var rejection *VideoUpstreamFailure
	require.ErrorAs(t, err, &rejection)
	require.NotNil(t, task)
	var stored VideoError
	require.NoError(t, json.Unmarshal(repo.tasks[task.TaskID].Error, &stored))
	require.Equal(t, rejection.Detail.Message, stored.Message)
	require.Equal(t, 503, stored.UpstreamStatus)
	require.Equal(t, "busy", stored.UpstreamCode)
	require.Equal(t, 503, task.HTTPStatus)
	require.Contains(t, string(s.View(task).Error), "Upstream service temporarily unavailable")
}
