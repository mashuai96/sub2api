package upstreamcontract

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

const MaxFrameBytes = 64 << 10

// Observer observes only structured response fields; user/model text is never
// classified. Writes are forwarded immediately and never buffered for delivery.
// Only bounded JSON/SSE frames are retained in memory, never in the database.
type Observer struct {
	Streaming                   bool
	HTTPStatus                  int
	buffer                      []byte
	frame                       []byte
	lineOverflow, frameOverflow bool
	skipped                     uint64
	events                      map[string]string
	pendingRefusals             map[int64]bool
}

func NewObserver(streaming bool) *Observer {
	return &Observer{Streaming: streaming, HTTPStatus: 200, events: map[string]string{}}
}
func (o *Observer) Feed(p []byte) {
	if !o.Streaming {
		if o.frameOverflow {
			return
		}
		if len(o.buffer)+len(p) > MaxFrameBytes {
			o.buffer = nil
			o.frameOverflow = true
			o.skipped++
			return
		}
		o.buffer = append(o.buffer, p...)
		return
	}
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		part := p
		if i >= 0 {
			part = p[:i]
		}
		if !o.lineOverflow {
			if len(o.buffer)+len(part) > MaxFrameBytes {
				o.buffer = nil
				o.lineOverflow = true
				o.frameOverflow = true
				o.skipped++
			} else {
				o.buffer = append(o.buffer, part...)
			}
		}
		if i < 0 {
			return
		}
		line := bytes.TrimSuffix(o.buffer, []byte{'\r'})
		if !o.lineOverflow && len(line) == 0 {
			if !o.frameOverflow {
				o.observe(o.frame)
			}
			o.frame = nil
			o.frameOverflow = false
		} else if !o.lineOverflow && bytes.HasPrefix(line, []byte("data:")) && !o.frameOverflow {
			data := bytes.TrimPrefix(line[5:], []byte{' '})
			if len(o.frame)+len(data)+1 > MaxFrameBytes {
				o.frame = nil
				o.frameOverflow = true
				o.skipped++
			} else {
				if len(o.frame) > 0 {
					o.frame = append(o.frame, '\n')
				}
				o.frame = append(o.frame, data...)
			}
		}
		o.buffer = o.buffer[:0]
		o.lineOverflow = false
		p = p[i+1:]
	}
}
func (o *Observer) observe(p []byte) {
	if len(p) == 0 || !gjson.ValidBytes(p) {
		return
	}
	v := gjson.ParseBytes(p)
	for _, path := range []string{"error.reason", "response.error.reason"} {
		r := v.Get(path)
		if r.Type == gjson.String && ValidReason(r.String()) && o.isRejectionStatus(v, r.String()) {
			kind := "rejection"
			if r.String() == "probe_blocked" {
				kind = "probe"
			}
			o.events[kind] = r.String()
		}
	}
	// Refusal must be a protocol terminal, never a word inside content.
	if v.Get("stop_reason").String() == "refusal" || v.Get("delta.stop_reason").String() == "refusal" || v.Get("finish_reason").String() == "content_filter" || v.Get("incomplete_details.reason").String() == "content_filter" || v.Get("response.incomplete_details.reason").String() == "content_filter" {
		o.events["refusal"] = "content_filter"
	}
	for _, choice := range v.Get("choices").Array() {
		if choice.Get("finish_reason").String() == "content_filter" {
			o.events["refusal"] = "content_filter"
		}
		if !o.Streaming && choice.Get("message.role").String() == "assistant" && nonEmptyString(choice.Get("message.refusal")) {
			o.events["refusal"] = "refusal"
		}
		if o.Streaming {
			index := choice.Get("index")
			if index.Type != gjson.Number || index.Int() < 0 || float64(index.Int()) != index.Float() {
				continue
			}
			if nonEmptyString(choice.Get("delta.refusal")) {
				if o.pendingRefusals == nil {
					o.pendingRefusals = make(map[int64]bool)
				}
				if len(o.pendingRefusals) < 128 || o.pendingRefusals[index.Int()] {
					o.pendingRefusals[index.Int()] = true
				} else {
					o.skipped++
				}
			}
			if nonEmptyString(choice.Get("finish_reason")) && o.pendingRefusals[index.Int()] {
				o.events["refusal"] = "refusal"
				delete(o.pendingRefusals, index.Int())
			}
		}
	}
	// Native OpenAI refusals can complete normally without content_filter.
	// Only inspect typed protocol fields; never persist or match refusal text.
	if v.Get("type").String() == "response.refusal.done" && nonEmptyString(v.Get("refusal")) {
		o.events["refusal"] = "refusal"
	}
	if !o.Streaming && hasRefusalPart(v.Get("output")) {
		o.events["refusal"] = "refusal"
	}
	switch v.Get("type").String() {
	case "response.completed", "response.incomplete", "response.failed":
		if hasRefusalPart(v.Get("response.output")) {
			o.events["refusal"] = "refusal"
		}
	}
}

func nonEmptyString(v gjson.Result) bool {
	return v.Type == gjson.String && strings.TrimSpace(v.String()) != ""
}

func hasRefusalPart(output gjson.Result) bool {
	for _, item := range output.Array() {
		if item.Get("type").String() != "message" || item.Get("role").String() != "assistant" {
			continue
		}
		for _, part := range item.Get("content").Array() {
			if part.Get("type").String() == "refusal" && nonEmptyString(part.Get("refusal")) {
				return true
			}
		}
	}
	return false
}

func (o *Observer) isRejectionStatus(v gjson.Result, reason string) bool {
	if o.HTTPStatus == 400 || o.HTTPStatus == 403 || o.HTTPStatus == 503 {
		return true
	}
	if o.HTTPStatus != 200 {
		return false
	}
	switch reason {
	case "content_blocked", "content_blacklisted", "probe_blocked", "cc_only_endpoint", "conversation_blocked", "conversation_context_error", "cc_attribution_missing", "cc_request_modified", "cc_not_claude_code", "audit_unavailable":
		return true
	}
	for _, path := range []string{"error.status_code", "error.status", "response.error.status_code", "response.error.status"} {
		s := v.Get(path)
		if s.Type == gjson.Number && (s.Float() == 400 || s.Float() == 403 || s.Float() == 503) {
			return true
		}
	}
	return false
}
func (o *Observer) Finish(h http.Header) map[string]string {
	if !o.Streaming && !o.frameOverflow {
		o.observe(o.buffer)
	}
	// SSE dispatch requires a completed blank-line delimiter. A truncated final
	// frame is not proof of a delivered refusal/rejection terminal.
	if strings.TrimSpace(h.Get("X-Sub2-Probe-Guard")) != "" || strings.TrimSpace(h.Get(http.TrailerPrefix+"X-Sub2-Probe-Guard")) != "" {
		o.events = map[string]string{"probe": "probe_guard"}
	}
	o.buffer = nil
	o.frame = nil
	return o.events
}
func (o *Observer) Skipped() uint64 { return o.skipped }
func (m *Manager) NoteSkipped(n uint64) {
	if m != nil {
		m.oversized.Add(n)
	}
}
