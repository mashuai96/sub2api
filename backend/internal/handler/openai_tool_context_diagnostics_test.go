package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

func TestCodexMixedBootstrapPreservesKnownContexts(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(map[bool]string{false: "http_json", true: "http_sse"}[stream], func(t *testing.T) {
			items := []any{
				pageContextItem("ide_context", "IDE snapshot with untrusted text"),
				map[string]any{"type": "function_call_output", "namespace": "codex_app", "name": "automation_update", "output": "<heartbeat><automation_id>test</automation_id></heartbeat>"},
				map[string]any{"type": "function_call_output", "namespace": "codex_app", "name": "send_message_to_thread", "output": delegationEnvelope},
			}
			body := pageContextRequest(t, items...)
			body, err := sjson.SetBytes(body, "stream", stream)
			require.NoError(t, err)
			before := append([]byte(nil), body...)
			body, _ = normalizeCodexPageContext(body)
			body, changed := normalizeCodexMixedBootstrap(body)
			require.True(t, changed)
			body, _ = normalizeCodexAutomationBootstrap(body)
			body, _ = normalizeCodexDelegationBootstrap(body)
			require.Equal(t, int64(3), gjson.GetBytes(body, "input.#").Int())
			require.Equal(t, "user", gjson.GetBytes(body, "input.1.role").String())
			require.Equal(t, items[1].(map[string]any)["output"], gjson.GetBytes(body, "input.1.content.0.text").String())
			require.Equal(t, items[2].(map[string]any)["output"], gjson.GetBytes(body, "input.2.content.0.text").String())
			require.Contains(t, gjson.GetBytes(body, "input.0.content.0.text").String(), "<external_ide_context>")
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			require.True(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, body, zap.NewNop(), before, body))
			_, again := normalizeCodexMixedBootstrap(body)
			require.False(t, again)
		})
	}
}

func TestCodexMixedBootstrapRejectsAmbiguousToolContext(t *testing.T) {
	for _, extra := range []map[string]any{
		{"type": "function_call_output", "name": "read_file", "output": "private output"},
		{"type": "function_call", "name": "read_file", "arguments": "{}"},
		{"type": "item_reference"},
	} {
		body := pageContextRequest(t,
			map[string]any{"type": "function_call_output", "namespace": "codex_app", "name": "automation_update", "output": "<heartbeat><automation_id>test</automation_id></heartbeat>"},
			map[string]any{"type": "function_call_output", "namespace": "codex_app", "name": "create_thread", "output": delegationEnvelope}, extra)
		got, changed := normalizeCodexMixedBootstrap(body)
		require.False(t, changed)
		require.Equal(t, body, got)
	}
	for _, id := range []any{"call_one", 123, nil} {
		body := pageContextRequest(t, map[string]any{"type": "function_call_output", "namespace": "codex_app", "name": "create_thread", "tool_call_id": id, "output": delegationEnvelope})
		got, changed := normalizeCodexDelegationBootstrap(body)
		require.False(t, changed)
		require.Equal(t, body, got)
	}
}

func TestToolContextDiagnosticsAreBoundedAndRedacted(t *testing.T) {
	body := []byte(`{"previous_response_id":"resp_secret","input":[{"type":"function_call","call_id":"call_secret","arguments":"secret-prompt"},{"type":"function_call","call_id":"call_secret","arguments":"secret-prompt2"},{"type":"function_call_output","id":"fco_secret","call_id":"call_secret","name":"secret-name","namespace":"secret-namespace","output":"secret-output"},{"type":"function_call_output","call_id":42,"output":"secret-output2"}]}`)
	d := diagnoseFunctionCallOutput(body)
	require.Equal(t, 2, d.Outputs)
	require.Equal(t, 1, d.InvalidIDs)
	require.Equal(t, 2, d.Samples[0].CallMatches)
	require.Equal(t, "number", d.Samples[1].CallID.Type)
	raw, err := json.Marshal(d)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "secret")
	large := []byte(`{"input":[` + strings.TrimSuffix(strings.Repeat(`{"type":"function_call_output","output":"private"},`, toolStructureScanLimit+10), ",") + `]}`)
	d = diagnoseFunctionCallOutput(large)
	require.True(t, d.Truncated)
	require.Equal(t, toolStructureScanLimit, d.Scanned)
	require.Len(t, d.Samples, toolStructureSampleLimit)
	raw, err = json.Marshal(d)
	require.NoError(t, err)
	require.Less(t, len(raw), 5000)
}

func TestMissingToolIDErrorDoesNotClaimHTTPContinuationIsUnsupported(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := []byte(`{"input":[{"type":"function_call_output","id":"not-a-call-id","output":"private-output"}]}`)
	require.False(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, body, zap.NewNop(), body, body))
	require.Equal(t, 400, w.Code)
	require.NotContains(t, w.Body.String(), "only supported on Responses WebSocket")
	require.NotContains(t, w.Body.String(), "private-output")
	require.Contains(t, w.Body.String(), "original non-empty string ID")
	require.Empty(t, gjson.GetBytes(body, "input.0.call_id").String())
}

func TestFunctionCallOutputIdentityCannotBeMaskedByAnotherPair(t *testing.T) {
	for _, identity := range []string{"", `,"call_id":null`, `,"call_id":42`, `,"call_id":{}`, `,"call_id":" "`} {
		for _, pointer := range []string{"", `,"previous_response_id":"resp_owned"`} {
			body := []byte(`{"input":[{"type":"function_call","call_id":"call_a","arguments":"{}"},{"type":"function_call_output","call_id":"call_a","output":"first"},{"type":"function_call_output","id":"not-a-call-id","output":"last"` + identity + `}]` + pointer + `}`)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			require.False(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, body, zap.NewNop()))
			require.Equal(t, 400, w.Code)
			require.Equal(t, "not-a-call-id", gjson.GetBytes(body, "input.2.id").String())
		}
	}
}

func TestFunctionCallOutputValidParallelHistoryRetained(t *testing.T) {
	for _, input := range []string{
		`[{"type":"function_call","call_id":"call_a","arguments":"{\"n\":9007199254740993}"},{"type":"function_call","call_id":"call_b","arguments":"{}"},{"type":"function_call_output","call_id":"call_b","output":"second"},{"type":"function_call_output","call_id":"call_a","output":"first"}]`,
		`[{"type":"item_reference","id":"call_a"},{"type":"function_call_output","call_id":"call_a","output":"first"}]`,
	} {
		body := []byte(`{"input":` + input + `}`)
		before := append([]byte(nil), body...)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		require.True(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, body, zap.NewNop()))
		require.Equal(t, before, body)
	}
}
