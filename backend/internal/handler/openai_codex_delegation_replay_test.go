package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

func codexDelegationReplayItem() map[string]any {
	return map[string]any{
		"type": "function_call_output", "namespace": "codex_app", "name": "send_message_to_thread",
		"id": "fco_delegation_item", "output": delegationEnvelope,
	}
}

func TestCodexDelegationReplayWithCompletedWebSearch(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(map[bool]string{false: "json", true: "sse"}[stream], func(t *testing.T) {
			body := pageContextRequest(t,
				map[string]any{"type": "web_search_call", "id": "ws_fixture", "status": "completed", "action": map[string]string{"type": "open_page", "url": "https://example.invalid/history"}},
				map[string]any{"type": "function_call", "call_id": "call_fixture", "name": "read_file", "arguments": "{}"},
				map[string]any{"type": "function_call_output", "call_id": "call_fixture", "output": "real result"},
				codexDelegationReplayItem(), codexDelegationReplayItem(),
				map[string]any{"type": "message", "role": "user", "content": "continue"},
			)
			body, err := sjson.SetBytes(body, "stream", stream)
			require.NoError(t, err)
			body, err = sjson.SetRawBytes(body, "metadata", []byte(`{"n":9007199254740993}`))
			require.NoError(t, err)
			h := &OpenAIGatewayHandler{}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			require.False(t, h.validateFunctionCallOutputRequest(c, body, zap.NewNop()))
			require.Equal(t, http.StatusBadRequest, w.Code)

			got, changed := normalizeCodexDelegationBootstrap(body)
			require.True(t, changed)
			require.Equal(t, "9007199254740993", gjson.GetBytes(got, "metadata.n").Raw)
			for _, path := range []string{"input.0", "input.1", "input.2", "input.5"} {
				require.Equal(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(got, path).Raw)
			}
			for _, path := range []string{"input.3", "input.4"} {
				item := gjson.GetBytes(got, path)
				require.Equal(t, "message", item.Get("type").String())
				require.Equal(t, "user", item.Get("role").String())
				require.Equal(t, delegationEnvelope, item.Get("content.0.text").String())
				require.False(t, item.Get("call_id").Exists())
			}
			w = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(w)
			require.True(t, h.validateFunctionCallOutputRequest(c, got, zap.NewNop()))
			again, changed := normalizeCodexDelegationBootstrap(got)
			require.False(t, changed)
			require.Equal(t, got, again)
		})
	}
}

func TestCodexDelegationReplayKeepsGenuineMissingIdentityInvalid(t *testing.T) {
	for _, bad := range []map[string]any{
		{"type": "function_call_output", "name": "read_file", "id": "fco_unrelated", "output": "ordinary output"},
		{"type": "function_call_output", "namespace": "codex_app", "name": "send_message_to_thread", "call_id": nil, "output": delegationEnvelope},
		{"type": "function_call_output", "namespace": "codex_app", "name": "send_message_to_thread", "tool_call_id": "call_real", "output": delegationEnvelope},
		{"type": "function_call_output", "namespace": "codex_app", "name": "send_message_to_thread", "output": "ordinary output"},
		{"type": "web_search_call", "status": "completed"},
		{"type": "web_search_call", "id": "ws_fixture", "status": "in_progress"},
		{"type": "web_search_call", "id": "ws_fixture", "status": "completed", "call_id": 42},
	} {
		body := pageContextRequest(t, codexDelegationReplayItem(), bad)
		body, err := sjson.SetBytes(body, "previous_response_id", "resp_pointer")
		require.NoError(t, err)
		got, changed := normalizeCodexDelegationBootstrap(body)
		require.False(t, changed)
		require.Equal(t, body, got)
		require.Equal(t, "resp_pointer", gjson.GetBytes(got, "previous_response_id").String())
		require.Equal(t, gjson.GetBytes(body, "input.1").Raw, gjson.GetBytes(got, "input.1").Raw)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		require.False(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, got, zap.NewNop()))
		require.Equal(t, http.StatusBadRequest, w.Code)
	}
}
