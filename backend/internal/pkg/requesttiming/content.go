package requesttiming

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// Content records typed protocol observations without retaining generated text.
// The legacy first_semantic/first_visible meanings remain unchanged.
func Content(ctx context.Context, data []byte, eventTypes ...string) {
	if From(ctx) == nil {
		return
	}
	t, _ := ctx.Value(attemptKey{}).(*Trace)
	kind := gjson.GetBytes(data, "type")
	if kind.Exists() && kind.Type != gjson.String && kind.Type != gjson.Null {
		return
	}
	eventType := kind.String()
	if eventType == "" && len(eventTypes) > 0 {
		eventType = strings.TrimSpace(eventTypes[0])
	}
	ObserveFrame(ctx, data, eventType)
	if t != nil && t.firstReasoningRecorded.Load() && t.firstVisibleTextRecorded.Load() && t.firstToolContentRecorded.Load() {
		return
	}
	// Most frames (notably large terminal history copies) cannot establish a
	// typed first content time. Do not decode/copy their text just for telemetry.
	switch eventType {
	case "response.output_item.added", "response.output_item.done", "response.output_text.delta", "response.output_text.done",
		"response.reasoning_text.delta", "response.reasoning_summary_text.delta", "response.reasoning_text.done", "response.reasoning_summary_text.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done",
		"response.function_call_arguments.delta", "response.function_call_arguments.done", "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done":
	default:
		return
	}
	if !json.Valid(data) {
		return
	}
	event := gjson.ParseBytes(data)
	if !event.IsObject() {
		return
	}
	nonempty := func(path string) bool { value := event.Get(path); return value.Type == gjson.String && value.Str != "" }
	reasoning := false
	switch eventType {
	case "response.output_item.added", "response.output_item.done":
		reasoning = event.Get("item.type").String() == "reasoning"
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		reasoning = nonempty("delta")
	case "response.reasoning_text.done", "response.reasoning_summary_text.done":
		reasoning = nonempty("text")
	case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		reasoning = true
	}
	visibleText := (eventType == "response.output_text.delta" && nonempty("delta")) || (eventType == "response.output_text.done" && nonempty("text"))
	toolContent := false
	switch eventType {
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		toolContent = nonempty("delta")
	case "response.function_call_arguments.done":
		toolContent = nonempty("arguments")
	case "response.custom_tool_call_input.done":
		toolContent = nonempty("input")
	}
	if eventType == "response.output_item.added" || eventType == "response.output_item.done" {
		switch event.Get("item.type").String() {
		case "message":
			parts := event.Get("item.content")
			if parts.IsArray() {
				parts.ForEach(func(_, part gjson.Result) bool {
					text := part.Get("text")
					if part.Get("type").String() == "output_text" && text.Type == gjson.String && text.Str != "" {
						visibleText = true
					}
					return !visibleText
				})
			}
		case "function_call":
			toolContent = nonempty("item.arguments")
		case "custom_tool_call":
			toolContent = nonempty("item.input")
		}
	}
	if reasoning {
		Stage(ctx, "first_reasoning")
		if t != nil {
			t.firstReasoningRecorded.Store(true)
		}
	}
	if visibleText {
		Stage(ctx, "first_visible_text")
		if t != nil {
			t.firstVisibleTextRecorded.Store(true)
		}
	}
	if toolContent {
		Stage(ctx, "first_tool_content")
		if t != nil {
			t.firstToolContentRecorded.Store(true)
		}
	}
}

type SocketEvidence struct {
	MinRTTMS        *float64 `json:"min_rtt_ms"`
	Retransmissions *uint64  `json:"retransmissions"`
	Status          string   `json:"status"`
	Source          string   `json:"source"`
	Scope           string   `json:"scope"`
}
type ContentObservation struct {
	SSEEventFirstMS              *float64       `json:"sse_event_first_ms"`
	SemanticFirstMS              *float64       `json:"semantic_first_ms"`
	ReasoningFirstMS             *float64       `json:"reasoning_first_ms"`
	VisibleTextFirstMS           *float64       `json:"visible_text_first_ms"`
	ToolContentFirstMS           *float64       `json:"tool_content_first_ms"`
	ResponseByteFirstMS          *float64       `json:"response_byte_first_ms"`
	Status                       string         `json:"status"`
	Source                       string         `json:"source"`
	Scope                        string         `json:"scope"`
	ReasoningStreamingCapability string         `json:"reasoning_streaming_capability"`
	CapabilitySource             string         `json:"capability_source"`
	ClientSocket                 SocketEvidence `json:"client_socket"`
	UpstreamSocket               SocketEvidence `json:"upstream_socket"`
}

func UnknownContentObservation() ContentObservation {
	return ContentObservation{Status: "not_collected", Source: "none", Scope: "final_physical_http_attempt_offsets_from_application_entry", ReasoningStreamingCapability: "unknown", CapabilitySource: "none",
		ClientSocket:   SocketEvidence{Status: "not_collected_or_reverse_proxy_obscured", Source: "none", Scope: "client_to_server; application_direct_peer_may_be_reverse_proxy"},
		UpstreamSocket: SocketEvidence{Status: "not_collected", Source: "none", Scope: "server_to_upstream"}}
}
func DeriveContentObservation(s Snapshot) ContentObservation {
	out := UnknownContentObservation()
	if s.Truncated || len(s.Attempts) == 0 {
		return out
	}
	a, ok := finalContentAttempt(s)
	if !ok {
		return out
	}
	plugin := a.Kind == "egress" && a.Route.Mode == "plugin" && a.Route.Upstream == "plugin"
	websocket := a.Kind == "egress" && a.Route.Upstream == "websocket"
	if a.Kind != "http" && !plugin && !websocket {
		return out
	}
	out.Status = "partial"
	out.Source = "httptrace_and_typed_sse"
	if plugin {
		out.Source = "host_plugin_body_parser"
		out.Scope = "final_plugin_egress_attempt_offsets_from_application_entry"
		out.UpstreamSocket.Status = "plugin_transport_not_observed"
	} else if websocket {
		out.Source = "native_websocket_events"
		out.Scope = "final_websocket_egress_attempt_offsets_from_application_entry"
		out.UpstreamSocket.Status = "websocket_transport_not_observed"
	} else if a.ProxyID > 0 {
		out.UpstreamSocket.Status = "proxy_obscured"
		out.UpstreamSocket.Scope = "server_to_configured_proxy; upstream_origin_socket_not_observed"
	}
	read := func(key string) *float64 {
		v, ok := a.Events[key]
		if a.EndMS == nil || !finite(*a.EndMS) {
			return nil
		}
		upper := *a.EndMS
		if !websocket && key != "first_byte" && finite(s.TotalMS) && s.TotalMS > upper {
			upper = s.TotalMS
		}
		if !ok || !finite(v) || !finite(a.StartMS) || a.StartMS < 0 || v < a.StartMS || v > upper {
			return nil
		}
		return &v
	}
	out.ReasoningFirstMS = read("first_reasoning")
	out.VisibleTextFirstMS = read("first_visible_text")
	out.ToolContentFirstMS = read("first_tool_content")
	out.SSEEventFirstMS = read("first_sse_event_flush")
	out.SemanticFirstMS = read("first_semantic")
	if !plugin && !websocket {
		out.ResponseByteFirstMS = read("first_byte")
	}
	if out.ReasoningFirstMS != nil || out.VisibleTextFirstMS != nil || out.ToolContentFirstMS != nil || out.ResponseByteFirstMS != nil || out.SSEEventFirstMS != nil || out.SemanticFirstMS != nil {
		out.Status = "observed"
	}
	return out
}

// New snapshots identify the logical response owner explicitly. Physical HTTP
// retries are children of that owner; a native WS handshake is not the response.
// Historical snapshots keep their original last-attempt projection.
func finalContentAttempt(s Snapshot) (Attempt, bool) {
	if s.FinalResponseAttempt == 0 {
		return s.Attempts[len(s.Attempts)-1], true
	}
	root := s.FinalResponseAttempt - 1
	if root < 0 || root >= len(s.Attempts) || s.Attempts[root].Number != s.FinalResponseAttempt || s.Attempts[root].Parent != 0 {
		return Attempt{}, false
	}
	a := s.Attempts[root]
	if a.Route.Upstream == "websocket" || (a.Route.Upstream == "plugin" && a.Route.Mode == "plugin") {
		return a, true
	}
	for i := len(s.Attempts) - 1; i > root; i-- {
		if s.Attempts[i].Kind != "http" {
			continue
		}
		for parent := s.Attempts[i].Parent; parent > 0; {
			if parent == s.FinalResponseAttempt {
				return s.Attempts[i], true
			}
			index := parent - 1
			// Parents must precede children. Malformed historical JSON cannot
			// create a cycle or borrow a different attempt's content evidence.
			if index < 0 || index >= i || index >= len(s.Attempts) || s.Attempts[index].Parent >= parent {
				break
			}
			parent = s.Attempts[index].Parent
		}
	}
	return a, true
}

func NormalizeObservationEffort(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 32 {
		return ""
	}
	return value
}
