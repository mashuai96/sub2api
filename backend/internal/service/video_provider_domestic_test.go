package service

import (
	"context"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWanVideoNativeContract(t *testing.T) {
	calls := 0
	rt := &VideoRuntime{Account: &Account{ID: 1}, BaseURL: "https://dashscope.invalid", Credential: "synthetic"}
	rt.Upstream = videoJSONHTTP(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "Bearer synthetic", req.Header.Get("Authorization"))
		body := `{"output":{"task_id":"wan-test"}}`
		if req.Method == http.MethodPost {
			require.Equal(t, "/api/v1/services/aigc/video-generation/video-synthesis", req.URL.Path)
			require.Equal(t, "enable", req.Header.Get("X-DashScope-Async"))
			var data map[string]any
			require.NoError(t, json.NewDecoder(req.Body).Decode(&data))
			parameters := data["parameters"].(map[string]any)
			require.Equal(t, "720P", parameters["resolution"])
			require.Equal(t, false, parameters["audio"])
		} else {
			require.Equal(t, "/api/v1/tasks/wan-test", req.URL.Path)
			body = `{"output":{"task_status":"SUCCEEDED","video_url":"https://cdn.invalid/v.mp4"},"usage":{"duration":5,"video_resolution":"720P"}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	p := &WanVideoProvider{}
	no := false
	id, _, err := p.Submit(context.Background(), rt, VideoRequest{Model: "wan2.7-t2v", Prompt: "test", DurationSec: 5, Resolution: "720p", GenerateAudio: &no})
	require.NoError(t, err)
	require.Equal(t, "wan-test", id)
	result, err := p.Query(context.Background(), rt, id)
	require.NoError(t, err)
	require.Equal(t, VideoTaskSucceeded, result.Status)
	require.Equal(t, 5, result.Result.DurationSec)
	require.Equal(t, 2, calls)
	require.Error(t, p.ValidateRequestForAccount(&Account{}, VideoRequest{Model: "wan-future"}))
	require.Error(t, validateVideoProtocolFields(VideoProtocolWan, VideoRequest{ImageURL: "https://invalid/image"}))
}

func TestMiniMaxVideoNativeFileFlow(t *testing.T) {
	calls := []string{}
	rt := &VideoRuntime{Account: &Account{ID: 1}, BaseURL: "https://minimax.invalid/v1", Credential: "synthetic"}
	rt.Upstream = videoJSONHTTP(func(req *http.Request) (*http.Response, error) {
		calls = append(calls, req.URL.Path)
		body := `{"base_resp":{"status_code":0},"task_id":"mm-test"}`
		switch req.URL.Path {
		case "/v1/query/video_generation":
			require.Equal(t, "mm-test", req.URL.Query().Get("task_id"))
			body = `{"base_resp":{"status_code":0},"status":"Success","file_id":"file-test"}`
		case "/v1/files/retrieve":
			require.Equal(t, "file-test", req.URL.Query().Get("file_id"))
			body = `{"base_resp":{"status_code":0},"file":{"download_url":"https://cdn.invalid/result.mp4"}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	p := &MiniMaxVideoProvider{}
	id, _, err := p.Submit(context.Background(), rt, VideoRequest{Model: "MiniMax-Hailuo-2.3", Prompt: "test", DurationSec: 6, Resolution: "1080p"})
	require.NoError(t, err)
	result, err := p.Query(context.Background(), rt, id)
	require.NoError(t, err)
	require.Equal(t, VideoTaskSucceeded, result.Status)
	require.Equal(t, "https://cdn.invalid/result.mp4", result.Result.UpstreamURL)
	require.Equal(t, []string{"/v1/video_generation", "/v1/query/video_generation", "/v1/files/retrieve"}, calls)
	require.Error(t, miniMaxVideoResponseError(&videoUpstreamResponse{StatusCode: 200, Body: []byte(`{"base_resp":{"status_code":1008}}`)}, nil))
	require.Error(t, p.ValidateRequestForAccount(&Account{}, VideoRequest{Model: "MiniMax-Hailuo-2.3", Resolution: "720p", DurationSec: 10}))
}
