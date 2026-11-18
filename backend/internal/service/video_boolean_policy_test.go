package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func booleanPolicyFixture() (*Account, *JSONVideoConfig, VideoRequest) {
	profile := VideoModelCapability{Model: "canvas-video", Fields: []string{"image", "size", "aspect_ratio"}, Modes: []string{"image2video"}, MinDuration: 4, MaxDuration: 15, DefaultDuration: 4, Resolutions: []string{"720p"}, BooleanPolicies: map[string]VideoBooleanPolicy{
		"generate_audio": {Mode: "passthrough"}, "watermark": {Mode: "passthrough"},
	}}
	cfg := &JSONVideoConfig{BasePayload: VideoProtocolOpenAIVideo, SubmitPath: "/v1/videos", QueryPath: "/v1/videos/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "video_url", MinDuration: 4, MaxDuration: 15, DefaultDuration: 4}
	a := &Account{Credentials: map[string]any{"video_protocol": VideoProtocolOpenAIVideo, "video_model_capabilities": []VideoModelCapability{profile}, "video_protocol_config": cfg}}
	req := VideoRequest{Model: "canvas-video", Prompt: "fixture", ImageURL: "data:image/png;base64,private", DurationSec: 6, Size: "720x1280", Resolution: "720p", AspectRatio: "9:16", Mode: "image2video", GenerateAudio: boolPtr(false), Watermark: boolPtr(false)}
	return a, cfg, req
}

func TestVideoBooleanPoliciesPassFalseAndTrueWithoutChangingBilling(t *testing.T) {
	a, cfg, req := booleanPolicyFixture()
	for _, value := range []bool{false, true} {
		req.GenerateAudio = &value
		req.Watermark = &value
		_, err := resolveVideoCapability(a, &JSONVideoProvider{}, req)
		require.NoError(t, err)
		body, trace, err := buildConfiguredVideoPayload(cfg, a, req)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal(body, &got))
		require.Equal(t, value, got["generate_audio"])
		require.Equal(t, value, got["watermark"])
		require.Equal(t, value, *req.GenerateAudio)
		encoded, _ := json.Marshal(trace)
		require.Contains(t, string(encoded), "passthrough")
		require.NotContains(t, string(encoded), "private")
	}
}

func TestVideoBooleanPoliciesStrictFixedAndRollbackSnapshot(t *testing.T) {
	a, cfg, req := booleanPolicyFixture()
	profiles := a.Credentials["video_model_capabilities"].([]VideoModelCapability)
	profiles[0].BooleanPolicies = nil
	_, err := resolveVideoCapability(a, &JSONVideoProvider{}, req)
	require.ErrorContains(t, err, "not enabled")
	profiles[0].BooleanPolicies = map[string]VideoBooleanPolicy{"generate_audio": {Mode: "fixed", Value: boolPtr(false), Reason: "Verified fixture always has no audio"}, "watermark": {Mode: "passthrough"}}
	_, err = resolveVideoCapability(a, &JSONVideoProvider{}, req)
	require.NoError(t, err)
	before, _ := json.Marshal(req)
	body, _, err := buildConfiguredVideoPayload(cfg, a, req)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(body, &got))
	require.NotContains(t, got, "generate_audio")
	require.Equal(t, false, got["watermark"])
	after, _ := json.Marshal(req)
	require.Equal(t, before, after)
	req.GenerateAudio = boolPtr(true)
	_, err = resolveVideoCapability(a, &JSONVideoProvider{}, req)
	require.ErrorContains(t, err, "fixed generate_audio=false")
	req.GenerateAudio = boolPtr(false)
	snapshot, err := videoSnapshotForAccount(a)
	require.NoError(t, err)
	require.Empty(t, snapshot.Profiles[0].BooleanPolicies)
	require.Contains(t, snapshot.Profiles[0].Fields, "generate_audio")
	bound := videoAccountWithSnapshot(a, snapshot)
	// Old workers apply profile rules before building the configured payload.
	oldCfg := *snapshot.Transport
	oldCfg.Rules = snapshot.Profiles[0].Rules
	oldBody, _, err := buildConfiguredVideoPayload(&oldCfg, bound, req)
	require.NoError(t, err)
	require.JSONEq(t, string(body), string(oldBody))
	require.NotEmpty(t, profiles[0].BooleanPolicies, "snapshot must not mutate live policy")
}

func TestVideoBooleanPolicyConfigurationGuards(t *testing.T) {
	for _, policies := range []map[string]VideoBooleanPolicy{
		{"seed": {Mode: "passthrough"}},
		{"watermark": {Mode: "unknown"}},
		{"watermark": {Mode: "fixed", Value: boolPtr(false)}},
		{"watermark": {Mode: "fixed", Reason: "no value"}},
		{"watermark": {Mode: "passthrough", Value: boolPtr(false)}},
	} {
		require.Error(t, validateVideoBooleanPolicies(policies, nil))
	}
	a, cfg, req := booleanPolicyFixture()
	cfg.Rules = []VideoFieldRule{{From: "watermark", Action: "omit", Reason: "conflict"}}
	_, _, err := buildConfiguredVideoPayload(cfg, a, req)
	require.ErrorContains(t, err, "conflicts")
}

func TestVideoBooleanPoliciesRejectPartialLegacyMappingAndDefaultConflicts(t *testing.T) {
	a, cfg, _ := booleanPolicyFixture()
	cfg.BasePayload = ""
	_, err := videoSnapshotForAccount(a)
	require.ErrorContains(t, err, "legacy field mappings")
	cfg.Rules = []VideoFieldRule{{From: "model", To: "model"}}
	cfg.Defaults = map[string]any{"generate_audio": true}
	profiles := a.Credentials["video_model_capabilities"].([]VideoModelCapability)
	profiles[0].BooleanPolicies["generate_audio"] = VideoBooleanPolicy{Mode: "fixed", Value: boolPtr(false), Reason: "Fixture has no audio"}
	_, err = videoSnapshotForAccount(a)
	require.ErrorContains(t, err, "conflicts with transport defaults")
	require.Error(t, validateVideoBooleanPolicies(profiles[0].BooleanPolicies, []VideoFieldRule{{From: "model", To: "watermark.enabled"}}))
}
