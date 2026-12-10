package apicompat

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestRefusalContractConversionsPreservePartialContent(t *testing.T) {
	for _, text := range []string{"", "partial answer"} {
		src := &AnthropicResponse{ID: "msg_fixture", Type: "message", Role: "assistant", StopReason: AnthropicStopReasonPtr("refusal"), Content: []AnthropicContentBlock{{Type: "text", Text: text}}}
		responses := AnthropicToResponsesResponse(src)
		require.Equal(t, "incomplete", responses.Status)
		require.Equal(t, "content_filter", responses.IncompleteDetails.Reason)
		require.Equal(t, "refusal", responsesStatusToAnthropicStopReason(responses.Status, responses.IncompleteDetails, src.Content))
		require.Equal(t, "refusal", chatFinishReasonToAnthropicStopReason("content_filter", []AnthropicContentBlock{{Type: "tool_use"}}))
		require.Equal(t, "refusal", ccFinishReasonToAnthropicStopReason("content_filter", true))
		encoded, _ := json.Marshal(responses)
		if text != "" {
			require.Contains(t, string(encoded), text)
		}
	}
}

func TestRefusalContractStreamingTerminalAndStopDetails(t *testing.T) {
	state := NewAnthropicEventToResponsesState()
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_start", Message: &AnthropicResponse{ID: "msg_f", Model: "fixture", Type: "message", Role: "assistant"}}, state)
	var delta AnthropicStreamEvent
	require.NoError(t, json.Unmarshal([]byte(`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber"}},"usage":{"output_tokens":7}}`), &delta))
	require.JSONEq(t, `{"type":"refusal","category":"cyber"}`, string(delta.Delta.StopDetails))
	events := AnthropicEventToResponsesEvents(&delta, state)
	events = append(events, AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_stop"}, state)...)
	terminal := 0
	for _, e := range events {
		require.NotEqual(t, "response.completed", e.Type)
		if e.Type == "response.incomplete" {
			terminal++
			require.Equal(t, "content_filter", e.Response.IncompleteDetails.Reason)
		}
	}
	require.Equal(t, 1, terminal)
}

func TestRefusalContractChatToResponses(t *testing.T) {
	for _, text := range []string{"", "partial answer"} {
		var chat ChatCompletionsResponse
		raw, err := json.Marshal(map[string]any{"id": "chat_fixture", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "content_filter"}}})
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &chat))
		out := ChatCompletionsResponseToResponses(&chat, "fixture", nil, nil, false, nil)
		require.Equal(t, "incomplete", out.Status)
		require.Equal(t, "content_filter", out.IncompleteDetails.Reason)
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": text}}}})
		events := collectStreamEvents(t, []string{string(chunk), `{"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`})
		terminal := terminalEvents(events)
		require.Len(t, terminal, 1)
		require.Equal(t, "response.incomplete", terminal[0].Type)
		require.Equal(t, "content_filter", terminal[0].Response.IncompleteDetails.Reason)
		if text != "" {
			encoded, _ := json.Marshal(terminal[0].Response)
			require.Contains(t, string(encoded), text)
		}
	}
}

func TestRefusalContractReasoningOnlyIsStillRefusal(t *testing.T) {
	var chat ChatCompletionsResponse
	require.NoError(t, json.Unmarshal([]byte(`{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"partial reasoning"},"finish_reason":"content_filter"}]}`), &chat))
	out := ChatCompletionsResponseToResponses(&chat, "fixture", nil, nil, false, nil)
	require.Equal(t, "incomplete", out.Status)
	require.Nil(t, out.Error)
	require.Equal(t, "content_filter", out.IncompleteDetails.Reason)
	events := collectStreamEvents(t, []string{`{"choices":[{"index":0,"delta":{"reasoning_content":"partial reasoning"}}]}`, `{"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`})
	terminal := terminalEvents(events)
	require.Len(t, terminal, 1)
	require.Equal(t, "response.incomplete", terminal[0].Type)
	require.Nil(t, terminal[0].Response.Error)
}
