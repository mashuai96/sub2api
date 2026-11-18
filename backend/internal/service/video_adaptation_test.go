package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type adaptationMemoryStore struct {
	SettingRepository
	raw  string
	fail bool
}

func (r *adaptationMemoryStore) GetValue(context.Context, string) (string, error) {
	if r.fail {
		return "", errors.New("offline")
	}
	if r.raw == "" {
		return "", ErrSettingNotFound
	}
	return r.raw, nil
}
func (r *adaptationMemoryStore) CompareAndSetVideoAdaptations(_ context.Context, next, old string) error {
	if r.raw != old {
		return ErrVideoAdaptationConflict
	}
	r.raw = next
	return nil
}
func adaptationSource() VideoAdaptationSource {
	return VideoAdaptationSource{ID: "source_a", Name: "Source A", BaseURL: "https://video.invalid", Protocol: VideoProtocolOpenAIVideo,
		Profiles: []VideoModelCapability{{Model: "public-video", MinDuration: 4, MaxDuration: 8, DefaultDuration: 4, Resolutions: []string{"720p"}, Fields: []string{"generate_audio"}}}}
}
func adaptationSettings(t *testing.T) (*SettingService, *adaptationMemoryStore) {
	t.Helper()
	r := &adaptationMemoryStore{}
	s := NewSettingService(r, nil)
	_, err := s.SaveVideoAdaptations(context.Background(), VideoAdaptationCatalog{Revision: videoAdaptationRevision(""), Sources: []VideoAdaptationSource{adaptationSource()}}, nil)
	require.NoError(t, err)
	return s, r
}

func TestVideoAdaptationCatalogConcurrencyAndBindings(t *testing.T) {
	s, store := adaptationSettings(t)
	ctx := context.Background()
	a, err := s.GetVideoAdaptations(ctx)
	require.NoError(t, err)
	stale := a
	a.Sources[0].Name = "Renamed"
	current, err := s.SaveVideoAdaptations(ctx, a, nil)
	require.NoError(t, err)
	_, err = s.SaveVideoAdaptations(ctx, stale, nil)
	require.ErrorIs(t, err, ErrVideoAdaptationConflict)
	bound := []VideoAdaptationAccount{{SourceID: "source_a", Protocol: VideoProtocolOpenAIVideo, BaseURL: "https://video.invalid/"}}
	before := store.raw
	_, err = s.SaveVideoAdaptations(ctx, VideoAdaptationCatalog{Revision: current.Revision, Sources: []VideoAdaptationSource{}}, bound)
	require.Error(t, err)
	require.Equal(t, before, store.raw)
	current.Sources[0].BaseURL = "https://different.invalid"
	_, err = s.SaveVideoAdaptations(ctx, current, bound)
	require.Error(t, err)
	require.Equal(t, before, store.raw)
}

func TestVideoAdaptationEmptyCatalogStaysAnArray(t *testing.T) {
	s, _ := adaptationSettings(t)
	ctx := context.Background()
	current, err := s.GetVideoAdaptations(ctx)
	require.NoError(t, err)
	current.Sources = nil
	saved, err := s.SaveVideoAdaptations(ctx, current, nil)
	require.NoError(t, err)
	require.NotNil(t, saved.Sources)
	loaded, err := s.GetVideoAdaptations(ctx)
	require.NoError(t, err)
	require.NotNil(t, loaded.Sources)
}

func TestVideoAdaptationUsesLiveRulesWithoutMutatingAccount(t *testing.T) {
	s, store := adaptationSettings(t)
	a := &Account{Credentials: map[string]any{"video_adaptation_source_id": "source_a", "video_protocol": VideoProtocolOpenAIVideo, "base_url": "https://video.invalid/", "api_key": "synthetic-secret", "video_model_capabilities": []VideoModelCapability{{Model: "legacy"}}}}
	fingerprint, err := VideoAccountFingerprint(a)
	require.NoError(t, err)
	resolved, err := s.ApplyVideoAdaptation(context.Background(), a)
	require.NoError(t, err)
	_, err = resolveVideoCapability(resolved, NewOpenAIVideoProvider(), VideoRequest{Model: "public-video", DurationSec: 4})
	require.NoError(t, err)
	_, err = resolveVideoCapability(resolved, NewOpenAIVideoProvider(), VideoRequest{Model: "legacy", DurationSec: 4})
	require.Error(t, err)
	after, err := VideoAccountFingerprint(a)
	require.NoError(t, err)
	require.Equal(t, fingerprint, after)
	store.fail = true
	_, err = s.ApplyVideoAdaptation(context.Background(), a)
	require.Error(t, err, "must not silently use stale account rules")
	delete(a.Credentials, "video_adaptation_source_id")
	unbound, err := s.ApplyVideoAdaptation(context.Background(), a)
	require.NoError(t, err)
	require.Same(t, a, unbound)
}

func TestVideoAdaptationRejectsWrongSourceAndExplicitEmptyFields(t *testing.T) {
	s, _ := adaptationSettings(t)
	a := &Account{Credentials: map[string]any{"video_adaptation_source_id": "source_a", "video_protocol": VideoProtocolOpenAIVideo, "base_url": "https://wrong.invalid"}}
	_, err := s.ApplyVideoAdaptation(context.Background(), a)
	require.Error(t, err)
	a.Credentials["base_url"] = "https://video.invalid"
	a.Credentials["video_adaptation_source_id"] = "missing"
	_, err = s.ApplyVideoAdaptation(context.Background(), a)
	require.Error(t, err)
	a.Credentials["video_model_capabilities"] = []VideoModelCapability{{Model: "m", Fields: []string{}}}
	_, err = resolveVideoCapability(a, NewOpenAIVideoProvider(), VideoRequest{Model: "m", AspectRatio: "16:9"})
	require.Error(t, err, "empty array must deny optional fields, distinct from inheritance")
	a.Credentials["video_model_capabilities"] = []VideoModelCapability{{Model: "m", Fields: nil}}
	_, err = resolveVideoCapability(a, NewOpenAIVideoProvider(), VideoRequest{Model: "m", AspectRatio: "16:9"})
	require.NoError(t, err)
}

func TestVideoAdaptationValidation(t *testing.T) {
	for _, edit := range []func(*VideoAdaptationSource){
		func(s *VideoAdaptationSource) { s.BaseURL = "https://user:secret@video.invalid" },
		func(s *VideoAdaptationSource) { s.BaseURL += "?api_key=secret" },
		func(s *VideoAdaptationSource) { s.Profiles[0].DefaultDuration = 9 },
		func(s *VideoAdaptationSource) { s.Profiles[0].Durations = []int{3} },
		func(s *VideoAdaptationSource) { s.Profiles[0].Fields = []string{"unknown"} },
		func(s *VideoAdaptationSource) { s.Profiles[0].Modes = []string{"extend"} },
		func(s *VideoAdaptationSource) { s.Profiles[0].AspectRatios = []string{"0:3"} },
		func(s *VideoAdaptationSource) { s.Profiles = append(s.Profiles, s.Profiles[0]) },
	} {
		s := adaptationSource()
		edit(&s)
		require.Error(t, ValidateVideoAdaptationSources([]VideoAdaptationSource{s}))
	}
}

func TestVideoAdaptationPreservesAdaptiveAspectRatio(t *testing.T) {
	source := adaptationSource()
	source.Profiles[0].AspectRatios = []string{"adaptive", "16:9", "9:16"}
	source.Profiles[0].Fields = []string{"aspect_ratio"}
	require.NoError(t, ValidateVideoAdaptationSources([]VideoAdaptationSource{source}))
	account := &Account{Credentials: map[string]any{"video_model_capabilities": source.Profiles}}
	_, err := resolveVideoCapability(account, NewOpenAIVideoProvider(), VideoRequest{Model: "public-video", DurationSec: 4, AspectRatio: "adaptive"})
	require.NoError(t, err)
	_, err = resolveVideoCapability(account, NewOpenAIVideoProvider(), VideoRequest{Model: "public-video", DurationSec: 4, AspectRatio: "unsupported"})
	require.Error(t, err)
}

func TestVideoAdaptationTaskUsesSourceButKeepsOriginalFingerprint(t *testing.T) {
	s, _, _, account := auditVideoFixture(t)
	s.adaptations, _ = adaptationSettings(t)
	account.Credentials["video_adaptation_source_id"] = "source_a"
	account.Credentials["video_protocol"] = VideoProtocolOpenAIVideo
	account.Credentials["base_url"] = "https://video.invalid"
	account.Credentials["video_model_capabilities"] = []VideoModelCapability{{Model: "legacy"}}
	delete(account.Credentials, "model_mapping")
	before, _ := VideoAccountFingerprint(account)
	calls := 0
	s.upstream = videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		calls++
		var payload map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, "public-video", payload["model"])
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"upstream-task"}`))}, nil
	})
	groupID := int64(1)
	task, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &groupID, Account: account, Protocol: VideoProtocolOpenAIVideo,
		Request: VideoRequest{Model: "public-video", Prompt: "test", DurationSec: 4, Resolution: "720p"}})
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, before, task.ExpectedAccountFingerprint)
	after, _ := VideoAccountFingerprint(account)
	require.Equal(t, before, after)
}
