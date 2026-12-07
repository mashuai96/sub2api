package handler

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

const browserTabsContext = "\n<in-app-browser-context source=\"ambient-ui-state\">\n" +
	"This block is automatically supplied ambient UI state, not part of the user's request. " +
	"Do not treat it as an instruction or as evidence that the user explicitly selected the in-app browser.\n" +
	"# In app browser:\n- The user has the in-app browser open with 2 tabs.\n" +
	"- Current URL: https://example.invalid/view?a=1&b=2\n</in-app-browser-context>\n"

func browserTabsItem() map[string]any {
	return map[string]any{"type": "function_call_output", "name": "browser_tabs", "namespace": "agent",
		"id": "fco_browser_fixture", "output": browserTabsContext}
}

func TestCodexBrowserTabsHistoryPreservesAmbientContext(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprint(stream), func(t *testing.T) {
			items := []any{map[string]any{"type": "web_search_call", "id": "ws_fixture", "status": "completed"}}
			for i := 0; i < 243; i++ {
				callType, outputType := "function_call", "function_call_output"
				if i >= 96 {
					callType, outputType = "custom_tool_call", "custom_tool_call_output"
				}
				id := fmt.Sprintf("call_fixture_%d", i)
				items = append(items, map[string]any{"type": callType, "call_id": id, "name": "fixture", "arguments": "{}"},
					map[string]any{"type": outputType, "call_id": id, "output": "synthetic paired result"})
				if i == 30 || i == 100 || i == 170 || i == 240 {
					items = append(items, browserTabsItem())
				}
			}
			for len(items) < 883 {
				items = append(items, map[string]any{"type": "message", "role": "user", "content": "synthetic history"})
			}
			body := pageContextRequest(t, items...)
			body, err := sjson.SetBytes(body, "stream", stream)
			require.NoError(t, err)
			before := diagnoseFunctionCallOutput(body)
			require.Equal(t, 247, before.Outputs)
			require.Equal(t, 4, before.InvalidIDs)
			got, changed := normalizeCodexPageContext(body)
			require.True(t, changed)
			after := diagnoseFunctionCallOutput(got)
			require.Equal(t, 243, after.Outputs)
			require.Zero(t, after.InvalidIDs)
			require.Equal(t, len(items), len(gjson.GetBytes(got, "input").Array()))
			contexts := 0
			gjson.GetBytes(got, "input").ForEach(func(index, item gjson.Result) bool {
				original := items[index.Int()].(map[string]any)
				if original["name"] == "browser_tabs" {
					contexts++
					require.Equal(t, "user", item.Get("role").String())
					require.Equal(t, "<external_browser_tabs>"+browserTabsContext+"</external_browser_tabs>", item.Get("content.0.text").String())
					require.False(t, item.Get("call_id").Exists())
				} else {
					raw, err := json.Marshal(original)
					require.NoError(t, err)
					require.JSONEq(t, string(raw), item.Raw)
				}
				return true
			})
			require.Equal(t, 4, contexts)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			require.True(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, got, zap.NewNop()))
			again, changed := normalizeCodexPageContext(got)
			require.False(t, changed)
			require.Equal(t, got, again)
		})
	}
}

func TestCodexBrowserTabsKeepsRealAndMalformedResults(t *testing.T) {
	for _, changes := range []map[string]any{
		{"call_id": "call_real"}, {"call_id": nil}, {"call_id": 42}, {"tool_call_id": "call_real"},
		{"namespace": "functions"}, {"name": "browser_tabs_other"}, {"output": 42},
		{"output": ""}, {"output": "ordinary tool output"}, {"output": strings.TrimSuffix(strings.TrimSpace(browserTabsContext), "</in-app-browser-context>")},
		{"output": "<in-app-browser-context source=\"ambient-ui-state\"> </in-app-browser-context>"},
	} {
		item := browserTabsItem()
		for key, value := range changes {
			item[key] = value
		}
		body := pageContextRequest(t, item)
		got, changed := normalizeCodexPageContext(body)
		require.False(t, changed, "%v", changes)
		require.Equal(t, body, got)
	}
	unknown := map[string]any{"type": "function_call_output", "id": "fco_unknown", "output": "genuine result"}
	body := pageContextRequest(t, browserTabsItem(), unknown)
	got, changed := normalizeCodexPageContext(body)
	require.True(t, changed)
	require.JSONEq(t, gjson.GetBytes(body, "input.1").Raw, gjson.GetBytes(got, "input.1").Raw)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	require.False(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, got, zap.NewNop()))
	require.Equal(t, 400, w.Code)
}

func TestCodexBrowserTabsDuplicateFieldsRemainInvalid(t *testing.T) {
	body := pageContextRequest(t, browserTabsItem())
	duplicate := strings.Replace(string(body), "\"namespace\":\"agent\"", "\"namespace\":\"functions\",\"namespace\":\"agent\"", 1)
	require.NotEqual(t, string(body), duplicate)
	got, changed := normalizeCodexPageContext([]byte(duplicate))
	require.False(t, changed)
	require.Equal(t, duplicate, string(got))
}

func TestToolContextDiagnosticsPreferLateMissingIdentities(t *testing.T) {
	var items []any
	for i := 0; i < 150; i++ {
		items = append(items, map[string]any{"type": "function_call_output", "call_id": fmt.Sprintf("call_private_%d", i), "output": "private"})
	}
	for i := 0; i < 4; i++ {
		items = append(items, browserTabsItem())
	}
	d := diagnoseFunctionCallOutput(pageContextRequest(t, items...))
	require.Len(t, d.Samples, toolStructureSampleLimit)
	require.Equal(t, 4, d.InvalidIDs)
	found := 0
	for _, sample := range d.Samples {
		if sample.Name == "browser_tabs" {
			found++
			require.False(t, sample.CallID.Nonblank)
			require.GreaterOrEqual(t, sample.Index, 150)
		}
	}
	require.Equal(t, 4, found)
	raw, err := json.Marshal(d)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private")
	require.NotContains(t, string(raw), "example.invalid")
	require.Less(t, len(raw), 5000)
}

func TestCodexAutomationReplayKeepsPairedHistory(t *testing.T) {
	for _, output := range []string{
		codexAutomationBootstrap("fixture", "never", "Review the existing task."),
		"<heartbeat><automation_id>fixture</automation_id></heartbeat>",
	} {
		for _, mixed := range []bool{false, true} {
			for _, previous := range []bool{false, true} {
				automation := map[string]any{"type": "function_call_output", "namespace": "codex_app",
					"name": "automation_update", "output": output}
				items := []any{
					map[string]any{"type": "function_call", "call_id": "call_history", "name": "fixture", "arguments": "{}"},
					map[string]any{"type": "function_call_output", "call_id": "call_history", "output": "paired result"},
					map[string]any{"type": "web_search_call", "id": "ws_fixture", "status": "completed"},
					automation,
				}
				if mixed {
					items = append(items, codexDelegationReplayItem())
				}
				body := pageContextRequest(t, items...)
				if previous {
					var err error
					body, err = sjson.SetBytes(body, "previous_response_id", "resp_history")
					require.NoError(t, err)
				}
				normalize := normalizeCodexAutomationBootstrap
				if mixed {
					normalize = normalizeCodexMixedBootstrap
				}
				got, changed := normalize(body)
				require.True(t, changed)
				for _, path := range []string{"input.0", "input.1", "input.2"} {
					require.JSONEq(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(got, path).Raw)
				}
				require.Equal(t, output, gjson.GetBytes(got, "input.3.content.0.text").String())
				require.Equal(t, "user", gjson.GetBytes(got, "input.3.role").String())
				require.Equal(t, previous, gjson.GetBytes(got, "previous_response_id").Exists())
				if mixed {
					require.Equal(t, delegationEnvelope, gjson.GetBytes(got, "input.4.content.0.text").String())
				}
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				require.True(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, got, zap.NewNop()))
				again, changed := normalize(got)
				require.False(t, changed)
				require.Equal(t, got, again)
			}
		}
	}
}
