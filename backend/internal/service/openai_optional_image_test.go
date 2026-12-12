//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOptionalImageBridgeDefaultCatalog(t *testing.T) {
	s, key, _ := optionalImageFixture()
	for _, bridge := range optionalImageBridges {
		data, err := json.Marshal(map[string]any{
			"model": "gpt-6.3-astra", "input": "explain this function", "instructions": "keep this\n\n" + bridge,
			"tools": []any{map[string]any{"type": "image_generation", "model": "gpt-image-2", "size": "1024x1024", "output_format": "png"}},
		})
		require.NoError(t, err)
		projected, ok := s.ProjectOptionalImageTool(context.Background(), key, "gpt-6.3-astra", data)
		require.True(t, ok)
		require.Equal(t, "keep this", gjson.GetBytes(projected, "instructions").Str)
		require.Equal(t, "[]", gjson.GetBytes(projected, "tools").Raw)
	}
}

func optionalImageFixture() (*OpenAIGatewayService, *APIKey, Account) {
	id := int64(75)
	key := &APIKey{ID: 9, GroupID: &id, Group: &Group{ID: id, Platform: PlatformOpenAI, AllowImageGeneration: true}}
	a := imageRoutingAccount(1419, map[string]any{"gpt-6.3-astra": "gpt-6.3-astra", "gpt-5.6-sol": "gpt-5.6-sol"})
	a.GroupIDs = []int64{id}
	s := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{a}}, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
	return s, key, a
}

func TestOptionalImageToolSelectionAndSend(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer resetOpenAIAdvancedSchedulerSettingCacheForTest()
	s, key, account := optionalImageFixture()
	ctx := context.Background()
	const model = "gpt-6.3-astra"
	for _, body := range []string{
		`{"model":"gpt-6.3-astra","input":"hello","tools":[{"type":"image_generation"}]}`,
		`{"model":"gpt-6.3-astra","stream":true,"input":[{"role":"developer","content":"When asked to draw, use image_generation."},{"role":"user","content":"之前画一只猫"},{"role":"user","content":[{"type":"input_text","text":"查这个函数的返回值"}]}],"tools":[{"type":"function","name":"exec","parameters":{"type":"object","x":9007199254740993}},{"type":"image_generation","model":"gpt-image-2","output_format":"png"}],"tool_choice":"auto"}`,
		`{"type":"response.create","tool_choice":"none","input":"write code","tools":[{"type":"image_generation","quality":"auto"},{"type":"web_search"}]}`,
	} {
		raw := []byte(body)
		imageCtx := WithOpenAIImageGenerationRequest(ctx, model, raw)
		require.Equal(t, "image_model_not_supported", openAIImageRequestRejection(imageCtx, &account, model))
		selection, _, err := s.SelectAccountWithSchedulerForCapability(imageCtx, key.GroupID, "", "", model, nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, false, false, false)
		require.Error(t, err)
		require.Nil(t, selection)
		clean, ok := s.ProjectOptionalImageTool(ctx, key, model, raw)
		require.True(t, ok)
		require.Equal(t, body, string(raw))
		require.Equal(t, gjson.Get(body, "input").Raw, gjson.GetBytes(clean, "input").Raw)
		require.False(t, IsExplicitImageGenerationIntent(openAIResponsesEndpoint, model, clean))
		require.Equal(t, gjson.Get(body, "tools.#").Int()-1, gjson.GetBytes(clean, "tools.#").Int())
		for _, tool := range gjson.Get(body, "tools").Array() {
			if tool.Get("type").Str != "image_generation" {
				require.Equal(t, tool.Raw, gjson.GetBytes(clean, "tools.0").Raw)
			}
		}
		selection, _, err = s.SelectAccountWithSchedulerForCapability(ctx, key.GroupID, "", "", model, nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityChatCompletions, false, false, true)
		require.NoError(t, err)
		require.Equal(t, account.ID, selection.Account.ID)
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		_, err = s.admitOpenAITurn(imageCtx, nil, &account, model, clean)
		require.NoError(t, err)
		_, err = s.admitOpenAITurn(ctx, nil, &account, model, raw)
		require.Error(t, err)
	}
}

func TestOptionalImageToolNeverDowngradesExplicitOrAmbiguousRequest(t *testing.T) {
	s, key, _ := optionalImageFixture()
	for _, raw := range []string{
		`{"input":"draw a cat","tools":[{"type":"image_generation"}]}`,
		`{"input":"帮我生成一张风景图片","tools":[{"type":"image_generation"}]}`,
		`{"input":"make a picture of a cat","tools":[{"type":"image_generation"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_image","image_url":"fixture"},{"type":"input_text","text":"edit this"}]}],"tools":[{"type":"image_generation"}]}`,
		`{"input":"hello","tool_choice":"required","tools":[{"type":"image_generation"}]}`,
		`{"input":"hi","tool_choice":{"type":"image_generation"},"tools":[{"type":"image_generation"}]}`,
		`{"input":"hi","tool_choice":{"type":"allowed_tools","mode":"required"},"tools":[{"type":"image_generation"}]}`,
		`{"input":"hi","model":"gpt-image-2","tools":[{"type":"image_generation"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation","action":"edit"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation","model":"gpt-image-1"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation","size":"1024x1024"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation"},{"type":"image_generation"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation"}],"tools":[]}`,
		`{"input":"hi","tools":[{"type":"image_generation"}],"tool_choice":"auto","tool_choice":"required"}`,
		`{"input":[{"type":"function_call_output","call_id":"c1","output":"hi"}],"tools":[{"type":"image_generation"}]}`,
		`{"input":"hi","tools":[{"type":"namespace","name":"image_gen"}]}`,
		`{"input":"hi","tools":[{"type":"image_generation"}],"modalities":["image"]}`,
		`{"input":"hi","tools":[{"type":"image_generation"}]`,
	} {
		body, changed := s.ProjectOptionalImageTool(context.Background(), key, "gpt-5.6-sol", []byte(raw))
		require.False(t, changed, raw)
		require.Equal(t, raw, string(body))
	}
}

type optionalImageUnavailableRepo struct{ AccountRepository }

func (optionalImageUnavailableRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]Account, error) {
	return nil, errors.New("candidate snapshot unavailable")
}

func TestOptionalImageToolPreservesPermissionsAndProviderCapacity(t *testing.T) {
	s, key, text := optionalImageFixture()
	raw := []byte(`{"input":"hi","tools":[{"type":"image_generation"}]}`)
	unchanged := func(ctx context.Context) {
		t.Helper()
		result, changed := s.ProjectOptionalImageTool(ctx, key, "gpt-5.6-sol", raw)
		require.False(t, changed)
		require.Equal(t, raw, result)
	}
	ctx := context.Background()
	unchanged(WithOpenAIImagesEndpoint(ctx))
	key.Group.AllowImageGeneration = false
	unchanged(ctx)
	key.Group.AllowImageGeneration = true
	key.Group.Platform = PlatformGrok
	unchanged(ctx)
	key.Group.Platform = PlatformOpenAI
	capable := imageRoutingAccount(2, map[string]any{"gpt-5.6-sol": "gpt-5.6-sol", "gpt-image-*": "gpt-image-*"})
	capable.GroupIDs = text.GroupIDs
	s.accountRepo = schedulerTestOpenAIAccountRepo{accounts: []Account{text, capable}}
	unchanged(ctx)
	setAccountModelRateLimitSnapshot(&capable, openAIImageGenerationRateLimitKey, time.Now().Add(time.Hour), openAIImageCapabilityLossReason, time.Now())
	s.accountRepo = schedulerTestOpenAIAccountRepo{accounts: []Account{text, capable}}
	unchanged(ctx)
	s.accountRepo = schedulerTestOpenAIAccountRepo{}
	unchanged(ctx)
	s.accountRepo = optionalImageUnavailableRepo{}
	unchanged(ctx)
}
