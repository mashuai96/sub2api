package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResponsesCustomHistoryMixedDeclarations(t *testing.T) {
	for _, mode := range []string{"explicit", "inherited", "replaced", "reset"} {
		t.Run(mode, func(t *testing.T) {
			var req map[string]any
			require.NoError(t, json.Unmarshal([]byte(`{"input":[
				{"type":"custom_tool_call","id":"ctc_old","call_id":"call_old","name":"exec","input":"pwd"},
				{"type":"custom_tool_call","id":"ctc_new","call_id":"call_new","name":"patch","input":"diff"},
				{"type":"custom_tool_call_output","id":"ctco_new","call_id":"call_new","output":"ok"},
				{"type":"custom_tool_call_output","id":"ctco_old","call_id":"call_old","output":[{"type":"input_text","text":"one"},{"type":"input_text","text":"two"}]}
			]}`), &req))
			items := req["input"].([]any)
			before, _ := json.Marshal([]any{items[0], items[3]})
			inherited := ResponsesClientToolMapping{CustomTools: map[string]bool{"patch": true}}
			if mode != "inherited" {
				inherited.CustomTools["exec"] = true
				req["tools"] = map[string][]any{
					"explicit": {map[string]any{"type": "custom", "name": "patch"}},
					"replaced": {map[string]any{"type": "function", "name": "exec_command"}},
					"reset":    {},
				}[mode]
			}
			_, changed, err := AdaptResponsesClientToolsWithInheritedMapping(req, inherited)
			require.NoError(t, err)
			after, _ := json.Marshal([]any{items[0], items[3]})
			require.Equal(t, before, after)
			if mode == "reset" || mode == "replaced" {
				require.False(t, changed)
				require.Equal(t, "custom_tool_call_output", items[2].(map[string]any)["type"])
				return
			}
			require.True(t, changed)
			require.Equal(t, "fc_new", items[1].(map[string]any)["id"])
			require.Equal(t, "function_call", items[1].(map[string]any)["type"])
			require.Equal(t, "function_call_output", items[2].(map[string]any)["type"])
			require.Equal(t, "call_new", items[2].(map[string]any)["call_id"])
		})
	}
}

func TestResponsesCustomHistoryDoesNotGuess(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    any
		extra string
	}{
		{"missing", nil, ""}, {"blank", "  ", ""}, {"number", 3, ""},
		{"duplicate", "x", "custom_tool_call"}, {"duplicate output", "x", "custom_tool_call_output"},
		{"conflicting kind", "x", "function_call"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := map[string]any{"type": "custom_tool_call", "name": "exec", "input": "pwd"}
			out := map[string]any{"type": "custom_tool_call_output", "output": "original"}
			if tc.id != nil {
				call["call_id"], out["call_id"] = tc.id, tc.id
			}
			items := []any{call, out}
			if tc.extra != "" {
				items = append(items, map[string]any{"type": tc.extra, "name": "other", "call_id": "x"})
			}
			before, _ := json.Marshal(items)
			_, _, err := AdaptResponsesClientTools(map[string]any{"input": items, "tools": []any{map[string]any{"type": "custom", "name": "exec"}}})
			require.NoError(t, err)
			after, _ := json.Marshal(items)
			require.Equal(t, before, after)
		})
	}
}
