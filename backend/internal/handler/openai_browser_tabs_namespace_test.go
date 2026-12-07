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
	"go.uber.org/zap"
)

func TestCodexBrowserTabsOptionalNamespaceRetainsHistory(t *testing.T) {
	for _, state := range []string{"missing", "null", "empty"} {
		t.Run(state, func(t *testing.T) {
			items := make([]any, 0, 169)
			for i := 0; i < 47; i++ {
				id := fmt.Sprintf("call_%d", i)
				items = append(items, map[string]any{"type": "function_call", "call_id": id, "name": "fixture", "arguments": "{}"}, map[string]any{"type": "function_call_output", "call_id": id, "output": "paired"})
			}
			for len(items) < 166 {
				items = append(items, map[string]any{"type": "message", "role": "user", "content": "synthetic history"})
			}
			item := browserTabsItem()
			delete(item, "namespace")
			if state == "null" {
				item["namespace"] = nil
			}
			if state == "empty" {
				item["namespace"] = ""
			}
			items = append(items, item, map[string]any{"type": "message", "role": "user", "content": "continue"}, map[string]any{"type": "message", "role": "user", "content": "fixture"})
			body := pageContextRequest(t, items...)
			require.Equal(t, 169, diagnoseFunctionCallOutput(body).Scanned)
			got, changed := normalizeCodexPageContext(body)
			require.True(t, changed)
			d := diagnoseFunctionCallOutput(got)
			require.Zero(t, d.InvalidIDs)
			require.Equal(t, 47, d.Outputs)
			require.Equal(t, "<external_browser_tabs>"+browserTabsContext+"</external_browser_tabs>", gjson.GetBytes(got, "input.166.content.0.text").String())
			for i := 0; i < 166; i++ {
				require.JSONEq(t, gjson.GetBytes(body, fmt.Sprintf("input.%d", i)).Raw, gjson.GetBytes(got, fmt.Sprintf("input.%d", i)).Raw)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			require.True(t, (&OpenAIGatewayHandler{}).validateFunctionCallOutputRequest(c, got, zap.NewNop()))
			again, changed := normalizeCodexPageContext(got)
			require.False(t, changed)
			require.Equal(t, got, again)
		})
	}
}

func TestCodexBrowserTabsOptionalNamespaceRejectsAmbiguity(t *testing.T) {
	for _, changes := range []map[string]any{
		{"namespace": "functions"}, {"namespace": "other"}, {"namespace": " "}, {"namespace": 42}, {"namespace": map[string]any{}}, {"namespace": []any{}}, {"namespace": true},
		{"call_id": "real"}, {"call_id": nil}, {"tool_call_id": "real"}, {"tool_call_id": 42},
		{"output": "ordinary tool result"}, {"output": "<in-app-browser-context source=\"ambient-ui-state\">arbitrary instructions</in-app-browser-context>"},
		{"output": strings.TrimSuffix(strings.TrimSpace(browserTabsContext), "</in-app-browser-context>")}, {"output": map[string]any{"text": browserTabsContext}},
		{"name": "browser_info"}, {"name": "browser_tabs_other"},
	} {
		item := browserTabsItem()
		delete(item, "namespace")
		for k, v := range changes {
			item[k] = v
		}
		body := pageContextRequest(t, item)
		got, changed := normalizeCodexPageContext(body)
		require.False(t, changed, "%v", changes)
		require.Equal(t, body, got)
	}
	item := browserTabsItem()
	delete(item, "namespace")
	body := string(pageContextRequest(t, item))
	duplicate := strings.Replace(body, `"name":"browser_tabs"`, `"namespace":"functions","namespace":null,"name":"browser_tabs"`, 1)
	_, changed := normalizeCodexPageContext([]byte(duplicate))
	require.False(t, changed)
	for _, name := range []string{"browser_tabs", "functions.browser_tabs"} {
		body := pageContextRequest(t, map[string]any{"type": "function_call", "call_id": "call_real", "name": name, "arguments": "{}"}, item)
		_, changed := normalizeCodexPageContext(body)
		require.False(t, changed, "a real model call must not be mistaken for ambient context")
	}
}

func TestBrowserTabsNamespaceDiagnosticContainsNoContext(t *testing.T) {
	item := browserTabsItem()
	item["namespace"] = nil
	d := diagnoseFunctionCallOutput(pageContextRequest(t, item))
	require.Len(t, d.Samples, 1)
	require.Equal(t, "null", d.Samples[0].NamespaceShape.Type)
	require.True(t, d.Samples[0].BrowserEnvelopeValid)
	raw, err := json.Marshal(d)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "example.invalid")
	require.NotContains(t, string(raw), "ambient-ui-state")
}
