package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func configuredVideoFixture(t *testing.T) (*VideoTaskService, *Account, VideoAdaptationSource) {
	t.Helper()
	EnsureDefaultVideoProviders(nil)
	source := VideoAdaptationTemplates()[1]
	store := &adaptationMemoryStore{}
	settings := NewSettingService(store, nil)
	_, err := settings.SaveVideoAdaptations(context.Background(), VideoAdaptationCatalog{Revision: videoAdaptationRevision(""), Sources: []VideoAdaptationSource{source}}, nil)
	require.NoError(t, err)
	account := &Account{ID: 7, Credentials: map[string]any{"api_key": "sk-test-secret", "video_adaptation_source_id": source.ID, "video_protocol": source.Protocol, "base_url": source.BaseURL}}
	return &VideoTaskService{adaptations: settings}, account, source
}

func TestVideoConfiguredFuyaoMappingsAndTrace(t *testing.T) {
	s, account, source := configuredVideoFixture(t)
	a, req, _, err := s.prepareVideoRequest(context.Background(), account, VideoRequest{Model: source.Profiles[1].Model, Prompt: "private customer prompt", DurationSec: 5, Resolution: "720p", Size: "1280x720", AspectRatio: "16:9", ImageURL: "https://media.invalid/start?token=secret", LastFrameURL: "https://media.invalid/end", Mode: "frames2video"})
	require.NoError(t, err)
	cfg, err := videoJSONConfig(a)
	require.NoError(t, err)
	payload, steps, err := buildConfiguredVideoPayload(cfg, a, req)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(payload, &fields))
	require.Equal(t, float64(5), fields["duration"])
	require.Equal(t, "frames2video", fields["mode"])
	require.Equal(t, req.LastFrameURL, fields["image_end"])
	require.NotContains(t, fields, "size")
	require.NotContains(t, fields, "aspect_ratio")
	trace, _ := json.Marshal(steps)
	require.NotContains(t, string(trace), "private customer")
	require.NotContains(t, string(trace), "token=secret")
	require.NotContains(t, string(trace), "sk-test-secret")
	require.Contains(t, string(trace), "last_frame")
	require.Contains(t, string(trace), "image_end")
}

func TestVideoConfiguredCapabilityValidationBeforeSubmission(t *testing.T) {
	s, account, source := configuredVideoFixture(t)
	for _, tc := range []struct {
		name string
		req  VideoRequest
	}{
		{"too short", VideoRequest{Model: source.Profiles[2].Model, Prompt: "x", DurationSec: 2, Resolution: "720p"}},
		{"unsupported frames", VideoRequest{Model: source.Profiles[0].Model, Prompt: "x", DurationSec: 5, Resolution: "720p", Mode: "frames2video", ImageURL: "https://x.invalid/a", LastFrameURL: "https://x.invalid/b"}},
		{"audio without visual", VideoRequest{Model: source.Profiles[0].Model, Prompt: "x", DurationSec: 5, Resolution: "720p", ReferenceAudio: []string{"https://x.invalid/a"}}},
		{"unsupported watermark", VideoRequest{Model: source.Profiles[2].Model, Prompt: "x", DurationSec: 5, Resolution: "720p", Watermark: boolPtr(false)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := s.prepareVideoRequest(context.Background(), account, tc.req)
			require.Error(t, err)
		})
	}
	_, _, _, err := s.prepareVideoRequest(context.Background(), account, VideoRequest{Model: source.Profiles[2].Model, Prompt: "x", DurationSec: 4, Resolution: "720p", ReferenceAudio: []string{"https://x.invalid/a"}})
	require.NoError(t, err)
}

func TestVideoConfiguredSnapshotSurvivesRuleUpdate(t *testing.T) {
	s, account, source := configuredVideoFixture(t)
	a, req, _, err := s.prepareVideoRequest(context.Background(), account, VideoRequest{Model: source.Profiles[0].Model, Prompt: "x", DurationSec: 5, Resolution: "720p"})
	require.NoError(t, err)
	snapshot, err := videoSnapshotForAccount(a)
	require.NoError(t, err)
	catalog, err := s.adaptations.GetVideoAdaptations(context.Background())
	require.NoError(t, err)
	catalog.Sources[0].Transport.QueryPath = "/changed/{id}"
	saved, err := s.adaptations.SaveVideoAdaptations(context.Background(), catalog, nil)
	require.NoError(t, err)
	require.Equal(t, 2, saved.Sources[0].Version)
	unchanged, err := s.adaptations.SaveVideoAdaptations(context.Background(), saved, nil)
	require.NoError(t, err)
	require.Equal(t, 2, unchanged.Sources[0].Version)
	bound := videoAccountWithSnapshot(account, snapshot)
	cfg, err := videoJSONConfig(bound)
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/{id}", cfg.QueryPath)
	require.Equal(t, 1, snapshot.Version)
	b, _ := json.Marshal(snapshot)
	require.NotContains(t, string(b), "sk-test-secret")
	_, _, err = buildConfiguredVideoPayload(cfg, bound, req)
	require.NoError(t, err)
}

func TestVideoConfiguredAuthenticatedContentFallback(t *testing.T) {
	s, a, source := configuredVideoFixture(t)
	a, _, _, err := s.prepareVideoRequest(context.Background(), a, VideoRequest{Model: source.Profiles[0].Model, Prompt: "x", DurationSec: 5, Resolution: "720p"})
	require.NoError(t, err)
	provider, _ := videoProviderForAccount(a, source.Protocol)
	rt := newVideoRuntime(a, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/v1/videos/task_123", r.URL.Path)
		require.Equal(t, "Bearer sk-test-secret", r.Header.Get("Authorization"))
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"status":"completed","seconds":5}`))}, nil
	}))
	progress, err := provider.Query(context.Background(), rt, "task_123")
	require.NoError(t, err)
	require.Equal(t, VideoTaskSucceeded, progress.Status)
	require.Equal(t, source.BaseURL+"/v1/videos/task_123/content", progress.Result.UpstreamURL)
	require.Equal(t, "Bearer sk-test-secret", progress.Result.UpstreamHeaders["Authorization"])
	b, _ := json.Marshal(progress.Result)
	require.NotContains(t, string(b), "sk-test-secret")
	require.NotContains(t, string(b), source.BaseURL)
}

func TestVideoConfiguredTaskAccountBinding(t *testing.T) {
	s, account, source := configuredVideoFixture(t)
	a, _, _, err := s.prepareVideoRequest(context.Background(), account, VideoRequest{Model: source.Profiles[0].Model, Prompt: "x", DurationSec: 5, Resolution: "720p"})
	require.NoError(t, err)
	snapshot, err := videoSnapshotForAccount(a)
	require.NoError(t, err)
	require.NoError(t, validateVideoTaskAccountBinding(account, snapshot))
	account.Priority = 2000
	require.NoError(t, validateVideoTaskAccountBinding(account, snapshot))
	account.Credentials["api_key"] = "changed-key"
	require.ErrorContains(t, validateVideoTaskAccountBinding(account, snapshot), "VIDEO_ACCOUNT_BINDING_CHANGED")
	account.Credentials["api_key"] = "sk-test-secret"
	account.Credentials["base_url"] = "https://another.invalid"
	require.ErrorContains(t, validateVideoTaskAccountBinding(account, snapshot), "VIDEO_ACCOUNT_BINDING_CHANGED")
	require.NoError(t, validateVideoTaskAccountBinding(account, nil))
}

func TestVideoConfiguredRulesRejectLossyAndConflictingConversions(t *testing.T) {
	cfg := &JSONVideoConfig{Rules: []VideoFieldRule{{From: "duration", To: "duration", Type: "integer"}}}
	_, _, err := buildConfiguredVideoPayload(cfg, &Account{}, VideoRequest{Model: "x", Prompt: "x", DurationSec: 5, Resolution: "720p"})
	require.ErrorContains(t, err, "no active conversion")
	_, err = convertVideoField(1.5, "integer")
	require.Error(t, err)
	require.Error(t, validateVideoFieldRules([]VideoFieldRule{{From: "prompt", Action: "omit"}}))
	require.Error(t, validateVideoFieldRules([]VideoFieldRule{{From: "prompt", To: "__proto__[x]"}}))
	cfg.BasePayload = VideoProtocolOpenAIVideo
	cfg.Rules = append(cfg.Rules, VideoFieldRule{From: "model", To: "duration"})
	_, _, err = buildConfiguredVideoPayload(cfg, &Account{}, VideoRequest{Model: "x", Prompt: "x", DurationSec: 5, Resolution: "720p"})
	require.ErrorContains(t, err, "overlapping")
}

func TestVideoConfiguredTaskPersistsSnapshotAndSafeTrace(t *testing.T) {
	s, _, _, account := auditVideoFixture(t)
	templateService, templateAccount, source := configuredVideoFixture(t)
	s.adaptations = templateService.adaptations
	account.Credentials = templateAccount.Credentials
	s.upstream = videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/v1/videos", r.URL.Path)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"task_123"}`))}, nil
	})
	group := int64(1)
	task, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &group, Account: account, Protocol: source.Protocol, RequestID: "request_123", Request: VideoRequest{Model: source.Profiles[0].Model, Prompt: "private", DurationSec: 5, Resolution: "720p"}})
	require.NoError(t, err)
	require.NotNil(t, task.AdapterSnapshot)
	require.NotNil(t, task.TranslationTrace)
	require.Equal(t, "request_123", task.TranslationTrace.RequestID)
	require.Equal(t, source.ID, task.AdapterSnapshot.SourceID)
	b, _ := json.Marshal(task.TranslationTrace)
	require.NotContains(t, string(b), "private")
	require.NotContains(t, string(b), "sk-test-secret")
}
