package service

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/tidwall/sjson"
)

// NormalizeCodexBootstrapContext applies the same verified ambient-context
// conversions at HTTP and WebSocket ingress. It never reconstructs call IDs,
// reads another request's history, or grants response-pointer ownership.
func NormalizeCodexBootstrapContext(body []byte) ([]byte, bool) {
	changed := false
	for _, normalize := range []func([]byte) ([]byte, bool){NormalizeCodexMixedBootstrap, NormalizeCodexAutomationBootstrap, NormalizeCodexDelegationBootstrap} {
		if next, ok := normalize(body); ok {
			body, changed = next, true
		}
	}
	return body, changed
}

// NormalizeCodexMixedBootstrap handles coexisting verified delegation and timer envelopes.
func NormalizeCodexMixedBootstrap(body []byte) ([]byte, bool) {
	if !MayContainCodexCallOutputCandidate(body, "automation_update") ||
		!MayContainCodexCallOutputCandidate(body, "create_thread", "send_message_to_thread") {
		return body, false
	}
	// Both envelopes are already recognized bootstrap user context. They may
	// coexist, but real tool history and response pointers retain the old guards.
	return normalizeCodexCallOutputBootstrap(body, func(item map[string]any) bool {
		return isCodexAutomationCandidate(item) || isCodexDelegationCandidate(item)
	}, true)
}

// NormalizeCodexDelegationBootstrap projects verified injected user input.
func NormalizeCodexDelegationBootstrap(body []byte) ([]byte, bool) {
	if !MayContainCodexCallOutputCandidate(body, "create_thread", "send_message_to_thread") {
		return body, false
	}
	// 已有任务通过 send_message_to_thread 唤醒时会携带 previous_response_id；
	// 完整历史回放还会带有已配对的调用项。delegation 仍是客户端注入的用户输入，
	// 不属于这些历史调用的结果，因此允许它与可明确配对的历史上下文共存。
	return normalizeCodexCallOutputBootstrap(body, isCodexDelegationCandidate, true)
}

// NormalizeCodexAutomationBootstrap projects verified timer/heartbeat input.
func NormalizeCodexAutomationBootstrap(body []byte) ([]byte, bool) {
	if !MayContainCodexCallOutputCandidate(body, "automation_update") {
		return body, false
	}
	// Timers and heartbeats can resume a conversation with real tool history.
	// Their verified envelope is ambient user input, not a model-call result.
	// The shared guard preserves call identities and rejects ambiguous outputs;
	// response-pointer ownership remains enforced by the handler.
	return normalizeCodexCallOutputBootstrap(body, isCodexAutomationCandidate, true)
}

func normalizeCodexCallOutputBootstrap(body []byte, isCandidate func(map[string]any) bool, allowHistoricalContext bool) ([]byte, bool) {
	if !apicompat.HasUniqueJSONMembers(body) {
		return body, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return body, false
	}
	if previousResponseID, exists := request["previous_response_id"]; exists {
		value, ok := previousResponseID.(string)
		if !ok || (!allowHistoricalContext && strings.TrimSpace(value) != "") {
			return body, false
		}
	}
	input, ok := request["input"].([]any)
	if !ok {
		return body, false
	}

	// Responses built-ins follow the *_call / *_call_output naming convention,
	// so classify by the wire type shape instead of maintaining an incomplete
	// allowlist. Verified bootstrap input can coexist with historical anchors
	// only when their IDs make them unambiguous.
	for _, raw := range input {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ := stringField(item, "type")
		if isCandidate(item) {
			for _, field := range []string{"call_id", "tool_call_id"} {
				callIDValue, exists := item[field]
				callID, isString := callIDValue.(string)
				if exists && (!isString || strings.TrimSpace(callID) != "") {
					return body, false
				}
			}
			continue
		}
		if allowHistoricalContext && isCodexCoexistingStandaloneOutput(item) {
			continue
		}
		// Server-side tool search has no client result pairing, but an item ID
		// and absence of conflicting call identity are still required.
		if allowHistoricalContext && typ == "tool_search_call" {
			_, hasCallID := item["call_id"]
			_, hasAlias := item["tool_call_id"]
			if !hasCallID && !hasAlias && strings.TrimSpace(stringField(item, "id")) != "" {
				continue
			}
		}
		if typ == "item_reference" {
			if allowHistoricalContext && strings.TrimSpace(stringField(item, "id")) != "" {
				continue
			}
			return body, false
		}
		if strings.HasSuffix(typ, "_call") || isResponsesCallOutputType(typ) {
			if allowHistoricalContext && strings.TrimSpace(stringField(item, "call_id")) != "" {
				continue
			}
			// Completed native results use an item ID, not a client call ID.
			// An image result must not strand an older injected delegation.
			if allowHistoricalContext && isCompletedCodexNativeHistory(item) {
				continue
			}
			return body, false
		}
	}

	replacements := make(map[int][]byte)
	for i, raw := range input {
		item, ok := raw.(map[string]any)
		if !ok || !isCandidate(item) {
			continue
		}
		output, ok := item["output"].(string)
		if !ok {
			continue
		}
		message := map[string]any{
			"type": "message",
			"role": "user",
			"content": []any{map[string]any{
				"type": "input_text",
				"text": output,
			}},
		}
		replacement, err := json.Marshal(message)
		if err != nil {
			return body, false
		}
		replacements[i] = replacement
	}
	if len(replacements) == 0 {
		return body, false
	}
	// Copy untouched item bytes once. Repeatedly patching the whole body for
	// each timer/delegation would multiply copying of large image history.
	rawInput := parseRawJSONView(body).Get("input")
	rawItems := rawInput.Array()
	if len(rawItems) != len(input) {
		return body, false
	}
	normalizedInput := make([]byte, 0, len(rawInput.Raw))
	normalizedInput = append(normalizedInput, '[')
	for i, item := range rawItems {
		if i > 0 {
			normalizedInput = append(normalizedInput, ',')
		}
		if replacement, ok := replacements[i]; ok {
			normalizedInput = append(normalizedInput, replacement...)
		} else {
			normalizedInput = append(normalizedInput, item.Raw...)
		}
	}
	normalizedInput = append(normalizedInput, ']')
	normalized, err := sjson.SetRawBytes(body, "input", normalizedInput)
	if err != nil {
		return body, false
	}
	return normalized, true
}

func isCompletedCodexNativeHistory(item map[string]any) bool {
	if stringField(item, "status") != "completed" || strings.TrimSpace(stringField(item, "id")) == "" {
		return false
	}
	if _, exists := item["call_id"]; exists {
		return false
	}
	if _, exists := item["tool_call_id"]; exists {
		return false
	}
	switch stringField(item, "type") {
	case "web_search_call", "x_search_call", "file_search_call", "code_interpreter_call", "mcp_call":
		return true // existing supported native history
	case "image_generation_call":
		result, ok := item["result"].(string)
		return ok && strings.TrimSpace(result) != ""
	default:
		return false // unknown built-ins do not widen the bootstrap guard
	}
}

func isResponsesCallOutputType(typ string) bool {
	return strings.HasSuffix(typ, "_call_output") || typ == "tool_search_output"
}

func isCodexDelegationCandidate(item map[string]any) bool {
	if stringField(item, "type") != "function_call_output" ||
		!isCodexDelegationTool(stringField(item, "namespace"), stringField(item, "name")) {
		return false
	}
	output, ok := item["output"].(string)
	return ok && validCodexDelegationEnvelope(output)
}

func isCodexAutomationCandidate(item map[string]any) bool {
	if stringField(item, "type") != "function_call_output" ||
		stringField(item, "namespace") != "codex_app" ||
		stringField(item, "name") != "automation_update" {
		return false
	}
	output, ok := item["output"].(string)
	return ok && (validCodexAutomationBootstrap(output) || validCodexAutomationHeartbeat(output))
}

func stringField(item map[string]any, key string) string {
	value, _ := item[key].(string)
	return value
}

func isCodexDelegationTool(namespace, name string) bool {
	return (namespace == "codex_app" || namespace == "codex_tui") &&
		(name == "create_thread" || name == "send_message_to_thread")
}

func validCodexAutomationBootstrap(value string) bool {
	normalized := strings.ReplaceAll(value, "\r\n", "\n")
	if strings.ContainsRune(normalized, '\r') {
		return false
	}
	lines := strings.Split(normalized, "\n")
	if len(lines) < 6 {
		return false
	}
	if _, ok := codexAutomationHeaderValue(lines[0], "Automation: "); !ok {
		return false
	}
	automationID, ok := codexAutomationHeaderValue(lines[1], "Automation ID: ")
	if !ok || !validCodexAutomationID(automationID) {
		return false
	}
	expectedMemory := "Automation memory: $CODEX_HOME/automations/" + automationID + "/memory.md"
	if lines[2] != expectedMemory {
		return false
	}
	lastRun, ok := codexAutomationHeaderValue(lines[3], "Last run: ")
	if !ok || !validCodexAutomationLastRun(lastRun) || lines[4] != "" {
		return false
	}
	return strings.TrimSpace(strings.Join(lines[5:], "\n")) != ""
}

func codexAutomationHeaderValue(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	value := strings.TrimPrefix(line, prefix)
	return value, value != "" && strings.TrimSpace(value) == value
}

func validCodexAutomationID(value string) bool {
	if len(value) == 0 || len(value) > 128 || value == "." || value == ".." {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

func validCodexAutomationLastRun(value string) bool {
	if value == "never" {
		return true
	}
	separator := strings.LastIndex(value, " (")
	if separator <= 0 || !strings.HasSuffix(value, ")") {
		return false
	}
	runAt, err := time.Parse(time.RFC3339Nano, value[:separator])
	if err != nil {
		return false
	}
	epochMillis, err := strconv.ParseInt(value[separator+2:len(value)-1], 10, 64)
	return err == nil && runAt.UnixMilli() == epochMillis
}

func validCodexAutomationHeartbeat(value string) bool {
	rest := strings.TrimSpace(value)
	if !strings.HasPrefix(rest, "<heartbeat>") || !strings.HasSuffix(rest, "</heartbeat>") {
		return false
	}
	inner := rest[len("<heartbeat>") : len(rest)-len("</heartbeat>")]

	fields := make(map[string]string, 3)
	for {
		inner = strings.TrimSpace(inner)
		if inner == "" {
			break
		}
		var tagName, closeTag string
		switch {
		case strings.HasPrefix(inner, "<automation_id>"):
			tagName, closeTag = "automation_id", "</automation_id>"
		case strings.HasPrefix(inner, "<current_time_iso>"):
			tagName, closeTag = "current_time_iso", "</current_time_iso>"
		case strings.HasPrefix(inner, "<instructions>"):
			tagName, closeTag = "instructions", "</instructions>"
		default:
			return false
		}
		if _, duplicate := fields[tagName]; duplicate {
			return false
		}
		inner = inner[len("<")+len(tagName)+len(">"):]
		var end int
		if tagName == "instructions" {
			end = findHeartbeatInstructionsEnd(inner, fields)
		} else {
			end = strings.Index(inner, closeTag)
		}
		if end < 0 {
			return false
		}
		fields[tagName] = inner[:end]
		inner = inner[end+len(closeTag):]
	}

	id, hasID := fields["automation_id"]
	if !hasID || strings.TrimSpace(id) != id || !validCodexAutomationID(id) {
		return false
	}
	timestamp, hasTime := fields["current_time_iso"]
	instructions, hasInstructions := fields["instructions"]
	if hasTime != hasInstructions {
		return false
	}
	if hasTime {
		if strings.TrimSpace(timestamp) != timestamp {
			return false
		}
		if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
			return false
		}
		if strings.TrimSpace(instructions) == "" || strings.Contains(instructions, "</heartbeat>") {
			return false
		}
	}
	return true
}

func findHeartbeatInstructionsEnd(inner string, fields map[string]string) int {
	const closeTag = "</instructions>"
	offset := 0
	for {
		rel := strings.Index(inner[offset:], closeTag)
		if rel < 0 {
			return -1
		}
		end := offset + rel
		after := strings.TrimSpace(inner[end+len(closeTag):])
		if after == "" {
			return end
		}
		if strings.HasPrefix(after, "<instructions>") {
			return -1
		}
		if strings.HasPrefix(after, "<automation_id>") {
			if _, seen := fields["automation_id"]; !seen {
				return end
			}
			return -1
		}
		if strings.HasPrefix(after, "<current_time_iso>") {
			if _, seen := fields["current_time_iso"]; !seen {
				return end
			}
			return -1
		}
		offset = end + len(closeTag)
	}
}

func validCodexDelegationEnvelope(value string) bool {
	decoder := xml.NewDecoder(strings.NewReader(value))
	var rootSeen, sourceSeen, inputSeen bool
	var childName string
	var childText bytes.Buffer
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return rootSeen && depth == 0 && sourceSeen && inputSeen
		}
		if err != nil {
			return false
		}
		switch current := token.(type) {
		case xml.StartElement:
			depth++
			if current.Name.Space != "" || len(current.Attr) != 0 || (depth == 1 && current.Name.Local != "codex_delegation") || depth > 2 {
				return false
			}
			if depth == 1 {
				if rootSeen {
					return false
				}
				rootSeen = true
				continue
			}
			if current.Name.Local != "source_thread_id" && current.Name.Local != "input" {
				return false
			}
			childName = current.Name.Local
			childText.Reset()
		case xml.EndElement:
			if current.Name.Space != "" {
				return false
			}
			if depth == 2 {
				if current.Name.Local != childName || strings.TrimSpace(childText.String()) == "" {
					return false
				}
				if childName == "source_thread_id" {
					if sourceSeen {
						return false
					}
					sourceSeen = true
				} else {
					if inputSeen {
						return false
					}
					inputSeen = true
				}
				childName = ""
			}
			depth--
			if depth < 0 {
				return false
			}
		case xml.CharData:
			if depth == 2 {
				_, _ = childText.Write(current)
			} else if len(bytes.TrimSpace(current)) != 0 {
				return false
			}
		case xml.Comment:
			return false
		case xml.ProcInst, xml.Directive:
			return false
		}
	}
}

// MayContainCodexCallOutputCandidate is a necessary condition for a bootstrap
// candidate, checked before the full uniqueness scan and decode. Its type and
// tool name are JSON strings, which appear literally unless a \u escape spells
// their letters; without either, normalization cannot change the body. Escapes
// that real clients emit (control characters, HTML-safe and non-ASCII runes)
// cannot spell those letters and must not force the full decode.
//
// Tool declarations carry the same names, so a literal hit is confirmed by a
// zero-copy scan for an input item of type function_call_output whose name
// starts with one of toolNames. The full path rejects bodies with duplicate
// members, and without duplicates the scan reads the same values as the
// decoder.
func MayContainCodexCallOutputCandidate(body []byte, toolNames ...string) bool {
	if !JSONMayEscapePlainASCII(body) && !containsCodexCallOutputLiterals(body, toolNames) {
		return false
	}
	return ResponsesInputHasFunctionCallOutputNamed(body, toolNames...)
}

func containsCodexCallOutputLiterals(body []byte, toolNames []string) bool {
	if !bytes.Contains(body, []byte("function_call_output")) {
		return false
	}
	for _, name := range toolNames {
		if bytes.Contains(body, []byte(name)) {
			return true
		}
	}
	return false
}

func hasMissingOrBlankCallID(item map[string]any) bool {
	callIDValue, exists := item["call_id"]
	if !exists {
		return true
	}
	callID, isString := callIDValue.(string)
	return isString && strings.TrimSpace(callID) == ""
}

func isCodexCoexistingStandaloneOutput(item map[string]any) bool {
	if !hasMissingOrBlankCallID(item) {
		return false
	}
	if alias, exists := item["tool_call_id"]; exists {
		value, ok := alias.(string)
		if !ok || strings.TrimSpace(value) != "" {
			return false
		}
	}
	if isCodexAutomationCandidate(item) || isCodexDelegationCandidate(item) {
		return true
	}
	if stringField(item, "type") != "function_call_output" ||
		stringField(item, "namespace") != "agent" ||
		strings.TrimSpace(stringField(item, "name")) == "" {
		return false
	}
	_, ok := item["output"].(string)
	return ok
}
