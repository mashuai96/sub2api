package service

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type chatToolSelection struct{ noReasoning bool }

// Record only the protocol requirement, never a copy of the user's tools.
func WithOpenAIChatToolSelection(ctx context.Context, body []byte) context.Context {
	if ctx == nil || (len(gjson.GetBytes(body, "tools").Array()) == 0 && len(gjson.GetBytes(body, "functions").Array()) == 0) {
		return ctx
	}
	return context.WithValue(ctx, chatToolSelection{}, chatToolSelection{noReasoning: gjson.GetBytes(body, "reasoning_effort").Str == "none"})
}

func chatToolProtocolMismatch(ctx context.Context, a *Account, model string, capability OpenAIEndpointCapability) bool {
	if ctx == nil || capability != OpenAIEndpointCapabilityChatCompletions || a == nil || a.Platform != PlatformOpenAI || a.Type != AccountTypeAPIKey {
		return false
	}
	req, ok := ctx.Value(chatToolSelection{}).(chatToolSelection)
	if !ok || a.HasManagedOpenAIConnections() || a.routesByModel() || a.IsExcelBPSEnabledForModel(model) {
		return false
	}
	m := normalizeOpenAIModelForUpstream(a, resolveOpenAIForwardModel(a, model, ""))
	return (openai.RequiresResponsesForToolCalls(m) || (!req.noReasoning && openai.IsGPT6SolOrLunaModelSpelling(m))) && resolveUpstreamProtocol(a, APIProtocolChatCompletions, m, nil) == APIProtocolChatCompletions
}

// Only explicitly verified raw Chat routes opt in. Match the actual outbound
// model, not the client's alias or User-Agent. Leave other providers intact.
func normalizeChatCompletionLimit(a *Account, model string, body []byte) ([]byte, error) {
	if a == nil || a.ID <= 0 || a.Type != AccountTypeAPIKey || a.Platform != PlatformOpenAI || model == "" || strings.ContainsAny(model, ",:") {
		return body, nil
	}
	n := gjson.GetBytes(body, "max_tokens")
	if !n.Exists() {
		return body, nil
	}
	allowed := false
	for _, entry := range strings.Split(os.Getenv("SUBMS_CHAT_COMPLETION_TOKEN_ROUTES"), ",") {
		if strings.TrimSpace(entry) == strconv.FormatInt(a.ID, 10)+":"+model {
			allowed = true
			break
		}
	}
	if !allowed {
		return body, nil
	}
	if !gjson.ValidBytes(body) || hasDuplicateJSONObjectKeys(gjson.ParseBytes(body)) || gjson.GetBytes(body, "max_completion_tokens").Exists() || n.Type != gjson.Number || n.Int() <= 0 || strconv.FormatInt(n.Int(), 10) != n.Raw {
		return nil, errors.New("send only one positive integer limit: max_completion_tokens or max_tokens")
	}
	out, err := sjson.DeleteBytes(body, "max_tokens")
	if err != nil {
		return nil, err
	}
	out, err = sjson.SetRawBytes(out, "max_completion_tokens", []byte(n.Raw))
	if err == nil {
		CountGatewayEvent("chat_limit_converted")
	}
	return out, err
}
