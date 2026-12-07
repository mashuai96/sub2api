package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var codexLegacyContextTagName = regexp.MustCompile("^[A-Za-z0-9_]{1,128}$")

// Codex Desktop injects Companion Page context as agent function_call_output
// items without a corresponding model call. Preserve their text as user context
// before ordinary tool-output validation, including when replaying tool history.
// Unrecognized outputs and items carrying a call identity remain untouched.
// Keep the established handler entry point for pinned recovery callers.
func normalizeCodexPageContext(body []byte) ([]byte, bool) {
	return normalizeCodexContextSubset(body, false)
}

func normalizeCodexUntrustedContext(body []byte) ([]byte, bool) {
	if !mayContainCodexLegacyContext(body) {
		return body, false
	}
	ctx := apicompat.WithCodexLegacyContextSource(context.Background(), body)
	return apicompat.ApplyCodexLegacyContext(ctx, body)
}
func normalizeCodexBrowserTabsOnly(body []byte) ([]byte, bool) {
	return normalizeCodexContextSubset(body, true)
}
func mayContainCodexLegacyContext(body []byte) bool {
	return mayContainCodexCallOutputCandidate(body, "browser_tabs") || service.ResponsesInputHasAgentFunctionCallOutput(body)
}
func normalizeCodexContextSubset(body []byte, browserOnly bool) ([]byte, bool) {
	if !mayContainCodexLegacyContext(body) {
		return body, false
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return body, false
	}
	browserCallPresent := false
	input.ForEach(func(_, item gjson.Result) bool {
		kind, name := item.Get("type").String(), item.Get("name").String()
		if (kind == "function_call" || kind == "custom_tool_call") && (name == "browser_tabs" || strings.HasSuffix(name, ".browser_tabs")) {
			browserCallPresent = true
		}
		return !browserCallPresent
	})
	isContext := func(item gjson.Result) bool {
		if browserOnly && item.Get("name").String() != "browser_tabs" {
			return false
		}
		if browserCallPresent && item.Get("name").String() == "browser_tabs" && item.Get("namespace").String() != "agent" {
			return false
		}
		return isCodexContext(item)
	}
	hasContext := false
	input.ForEach(func(_, item gjson.Result) bool {
		hasContext = isContext(item)
		return !hasContext
	})
	if !hasContext || !hasUniqueJSONMembers(body) {
		return body, false
	}
	var items []json.RawMessage
	changed := false
	input.ForEach(func(_, item gjson.Result) bool {
		if !isContext(item) {
			items = append(items, json.RawMessage(item.Raw))
			return true
		}
		name, output := item.Get("name").String(), item.Get("output").String()
		text := "<external_" + name + ">\n" + output + "\n</external_" + name + ">"
		if codexStandaloneContextName(name) {
			text = "<external_" + name + ">" + output + "</external_" + name + ">"
		} else if name != "codex_apps_open_page" && !strings.HasPrefix(name, "codex_apps_selected_page_part_") {
			tag := "agent_context"
			if codexLegacyContextTagName.MatchString(name) {
				tag = name
			}
			text = "<external_" + tag + ">" + output + "</external_" + tag + ">"
		}
		message, err := json.Marshal(map[string]any{
			"type": "message",
			"role": "user",
			"content": []any{map[string]any{
				"type": "input_text",
				"text": text,
			}},
		})
		if err != nil {
			items = append(items, json.RawMessage(item.Raw))
			return true
		}
		items = append(items, message)
		changed = true
		return true
	})
	if !changed {
		return body, false
	}
	// Raw input items and the untouched request fields keep their exact numbers.
	normalized, err := sjson.SetBytes(body, "input", items)
	if err != nil {
		return body, false
	}
	return normalized, true
}

func isCodexContext(item gjson.Result) bool {
	if item.Get("type").String() != "function_call_output" {
		return false
	}
	namespace := item.Get("namespace")
	legacyBrowserTabs := item.Get("name").String() == "browser_tabs" &&
		(!namespace.Exists() || namespace.Type == gjson.Null || (namespace.Type == gjson.String && namespace.String() == ""))
	if namespace.String() != "agent" && !legacyBrowserTabs {
		return false
	}
	for _, field := range []string{"call_id", "tool_call_id"} {
		id := item.Get(field)
		if id.Exists() && (id.Type != gjson.String || strings.TrimSpace(id.String()) != "") {
			return false
		}
	}
	output := item.Get("output")
	if output.Type != gjson.String {
		return false
	}
	name := item.Get("name").String()
	if name == "browser_tabs" {
		if legacyBrowserTabs {
			return validCodexUnnamespacedBrowserTabs(output.String())
		}
		return validCodexBrowserTabsContext(output.String())
	}
	if codexStandaloneContextName(name) {
		if name == "untrusted_content" {
			return true
		}
		if name == "proposed_plan" {
			return output.String() != ""
		}
		return strings.TrimSpace(output.String()) != ""
	}
	if name == "codex_apps_open_page" {
		return validCodexPageSnapshot(output.String())
	}
	const prefix = "codex_apps_selected_page_part_"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	part, total, ok := strings.Cut(strings.TrimPrefix(name, prefix), "_of_")
	if !ok {
		return false
	}
	partNumber, partErr := strconv.Atoi(part)
	totalNumber, totalErr := strconv.Atoi(total)
	if partErr != nil || totalErr != nil || partNumber < 1 || partNumber > totalNumber ||
		strconv.Itoa(partNumber) != part || strconv.Itoa(totalNumber) != total {
		return false
	}
	// Snapshot parts may split a JSON document, so validate the matching envelope
	// rather than requiring each part to be independently valid JSON.
	header, snapshot, hasNewline := strings.Cut(output.String(), "\n")
	wantHeader := "Companion Page snapshot part " + part + " of " + total + ":"
	return hasNewline && strings.TrimSuffix(header, "\r") == wantHeader && strings.TrimSpace(snapshot) != "" &&
		(totalNumber > 1 || validCodexPageSnapshot(snapshot))
}

// Some clients omit the optional namespace on ambient browser state. This is
// narrower than the existing agent form: require the complete known disclaimer
// and browser section as well as the outer envelope. Never infer model calls.
func validCodexUnnamespacedBrowserTabs(text string) bool {
	if !validCodexBrowserTabsContext(text) {
		return false
	}
	inner := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), `<in-app-browser-context source="ambient-ui-state">`))
	return strings.HasPrefix(inner, "This block is automatically supplied ambient UI state, not part of the user") &&
		strings.Contains(inner, "# In app browser:")
}

func validCodexPageSnapshot(text string) bool {
	if !hasUniqueJSONMembers([]byte(text)) {
		return false
	}
	var snapshot map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &snapshot) != nil {
		return false
	}
	id, exists := snapshot["page_id"]
	if !exists {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(id), []byte("null")) {
		return true
	}
	var value string
	return json.Unmarshal(id, &value) == nil && strings.TrimSpace(value) != ""
}

func codexStandaloneContextName(name string) bool {
	switch name {
	case "browser_info", "browser_tabs", "terminal_info", "goal_objective", "untrusted_context", "ide_context", "untrusted_content", "proposed_plan":
		return true
	}
	return false
}

// Codex emits browser_tabs as ambient UI context without a model call. Preserve
// its original disclaimer and text, including URLs; never interpret that text.
// The outer marker is a text envelope, not XML (a URL can contain a bare '&').
func validCodexBrowserTabsContext(text string) bool {
	const start = "<in-app-browser-context source=\"ambient-ui-state\">"
	const end = "</in-app-browser-context>"
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, start) || !strings.HasSuffix(text, end) {
		return false
	}
	return strings.TrimSpace(text[len(start):len(text)-len(end)]) != ""
}
