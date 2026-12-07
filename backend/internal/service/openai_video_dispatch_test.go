//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeVideoDispatchPreservesCustomModels(t *testing.T) {
	native := Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"base_url": "https://fixture.invalid", "api_key": "fixture-only",
			"openai_capabilities": []string{"videos"}, "model_mapping": map[string]any{"native-model": "native-upstream", "overlap": "native-overlap"}}}
	custom := Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"base_url": "https://fixture.invalid", "api_key": "fixture-only", "video_protocol": "openai_video",
			"model_mapping": map[string]any{"custom-model": "custom-upstream", "overlap": "custom-overlap"}}}
	require.True(t, native.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityVideos))
	require.True(t, custom.SupportsVideoGeneration())
	for _, accounts := range [][]Account{{native, custom}, {custom, native}} {
		require.True(t, usesNativeOpenAIVideoModel(accounts, "native-model"))
		for _, model := range []string{"custom-model", "overlap", "unknown", ""} {
			require.False(t, usesNativeOpenAIVideoModel(accounts, model), model)
		}
	}
}
