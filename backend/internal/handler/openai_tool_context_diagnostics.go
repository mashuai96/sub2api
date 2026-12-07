package handler

import (
	"strings"

	"github.com/tidwall/gjson"
)

const toolStructureScanLimit = 4096
const toolStructureSampleLimit = 8

type toolIdentityShape struct {
	Present  bool   `json:"present"`
	Type     string `json:"type"`
	Nonblank bool   `json:"nonblank"`
}

type toolOutputShape struct {
	Index                int               `json:"index"`
	Type                 string            `json:"type"`
	Name                 string            `json:"name"`
	Namespace            string            `json:"namespace"`
	NamespaceShape       toolIdentityShape `json:"namespace_shape"`
	BrowserEnvelopeValid bool              `json:"browser_envelope_valid,omitempty"`
	ID                   toolIdentityShape `json:"id"`
	CallID               toolIdentityShape `json:"call_id"`
	ToolCallID           toolIdentityShape `json:"tool_call_id"`
	CallMatches          int               `json:"in_request_call_matches"`
	References           int               `json:"in_request_reference_matches"`
}

type toolContextShape struct {
	PreviousResponse toolIdentityShape `json:"previous_response_id"`
	Scanned          int               `json:"scanned_items"`
	Truncated        bool              `json:"truncated"`
	Outputs          int               `json:"output_count"`
	InvalidIDs       int               `json:"invalid_call_ids"`
	Samples          []toolOutputShape `json:"samples"`
}

func toolFieldShape(value gjson.Result) toolIdentityShape {
	kind := "missing"
	if value.Exists() {
		kind = strings.ToLower(value.Type.String())
		if value.IsArray() {
			kind = "array"
		} else if value.IsObject() {
			kind = "object"
		}
	}
	return toolIdentityShape{Present: value.Exists(), Type: kind, Nonblank: value.Type == gjson.String && strings.TrimSpace(value.String()) != ""}
}

// Only protocol-known symbols are exposed. Arbitrary tool names can themselves
// contain user data; never log their text, arguments, result or identifier value.
func toolDiagnosticSymbol(value gjson.Result) string {
	if value.Type != gjson.String {
		return "<non-string>"
	}
	switch value.String() {
	case "agent", "codex_app", "codex_tui", "functions", "function_call_output",
		"custom_tool_call_output", "tool_search_output", "mcp_tool_call_output",
		"codex_apps_open_page", "browser_info", "browser_tabs", "terminal_info", "goal_objective",
		"untrusted_context", "ide_context", "untrusted_content", "proposed_plan",
		"automation_update", "create_thread", "send_message_to_thread":
		return value.String()
	default:
		return "<other>"
	}
}

func diagnoseFunctionCallOutput(body []byte) toolContextShape {
	result := toolContextShape{PreviousResponse: toolFieldShape(gjson.GetBytes(body, "previous_response_id"))}
	input := gjson.GetBytes(body, "input")
	calls, references := make(map[string]int), make(map[string]int)
	var sampledIDs []string
	input.ForEach(func(_, item gjson.Result) bool {
		if result.Scanned == toolStructureScanLimit {
			result.Truncated = true
			return false
		}
		index := result.Scanned
		result.Scanned++
		kind := item.Get("type").String()
		id := item.Get("call_id")
		if strings.HasSuffix(kind, "_call") || kind == "tool_call" {
			if id.Type == gjson.String && strings.TrimSpace(id.String()) != "" {
				calls[id.String()]++
			}
		}
		if kind == "item_reference" {
			ref := item.Get("id")
			if ref.Type == gjson.String && strings.TrimSpace(ref.String()) != "" {
				references[ref.String()]++
			}
		}
		if !isResponsesCallOutputType(kind) {
			return true
		}
		result.Outputs++
		shape := toolFieldShape(id)
		if !shape.Nonblank {
			result.InvalidIDs++
		}
		slot := len(result.Samples)
		if slot == toolStructureSampleLimit && !shape.Nonblank {
			// A late malformed output is the reason for this diagnostic. Prefer
			// it over a valid early item while retaining the same bounded size.
			for i := len(result.Samples) - 1; i >= 0; i-- {
				if result.Samples[i].CallID.Nonblank {
					slot = i
					break
				}
			}
		}
		if slot < toolStructureSampleLimit {
			sample := toolOutputShape{Index: index, Type: toolDiagnosticSymbol(item.Get("type")), Name: toolDiagnosticSymbol(item.Get("name")), Namespace: toolDiagnosticSymbol(item.Get("namespace")), ID: toolFieldShape(item.Get("id")), CallID: shape, ToolCallID: toolFieldShape(item.Get("tool_call_id"))}
			sample.NamespaceShape = toolFieldShape(item.Get("namespace"))
			if item.Get("name").String() == "browser_tabs" && item.Get("output").Type == gjson.String {
				sample.BrowserEnvelopeValid = validCodexUnnamespacedBrowserTabs(item.Get("output").String())
			}
			sampledID := ""
			if shape.Nonblank {
				sampledID = id.String()
			}
			if slot == len(result.Samples) {
				result.Samples = append(result.Samples, sample)
				sampledIDs = append(sampledIDs, sampledID)
			} else {
				result.Samples[slot] = sample
				sampledIDs[slot] = sampledID
			}
		}
		return true
	})
	for i, id := range sampledIDs {
		if id != "" {
			result.Samples[i].CallMatches = calls[id]
			result.Samples[i].References = references[id]
		}
	}
	return result
}

func diagnoseFunctionCallOutputStages(final []byte, earlier [][]byte) map[string]toolContextShape {
	result := map[string]toolContextShape{"validation": diagnoseFunctionCallOutput(final)}
	for index, label := range []string{"received", "after_context_normalization"} {
		if index < len(earlier) {
			result[label] = diagnoseFunctionCallOutput(earlier[index])
		}
	}
	return result
}
