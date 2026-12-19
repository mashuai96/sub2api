package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// A response may repeat a custom tool receipt with the original tool's name
// attached. Only collapse a transparent echo, never a differing second result.
// No successful normalization creates a grant to use another response or tool.
type toolEchoShape struct {
	Duplicates             int  `json:"duplicates"`
	Adjacent               int  `json:"adjacent"`
	Equivalent             int  `json:"equivalent"`
	Different              int  `json:"different_text"`
	NotificationCandidates int  `json:"notification_candidates"`
	MetadataReceipts       int  `json:"metadata_receipts"`
	MultipartReceipts      int  `json:"multipart_receipts"`
	IncompleteReceipts     int  `json:"incomplete_receipts"`
	Unresolved             int  `json:"unresolved"`
	First                  int  `json:"first_index"`
	Second                 int  `json:"second_index"`
	Removed                int  `json:"removed"`
	Unverified             bool `json:"unverified"`
}

type toolEchoContextKey struct{}

func toolEchoReceipt(item gjson.Result, name string) (string, bool) {
	if item.Get("type").Str != "custom_tool_call_output" {
		return "", false
	}
	out := item.Get("output")
	if out.IsArray() && len(out.Array()) == 1 {
		part := out.Get("0")
		if !part.IsObject() || len(part.Map()) != 2 || part.Get("type").Str != "input_text" {
			return "", false
		}
		out = part.Get("text")
	}
	if out.Type != gjson.String || strings.TrimSpace(out.Str) == "" {
		return "", false
	}
	ok := true
	item.ForEach(func(k, v gjson.Result) bool {
		switch k.Str {
		case "type", "call_id", "output":
		case "name":
			ok = v.Type == gjson.String && v.Str == name
		case "status":
			ok = v.Type == gjson.String && v.Str == "completed"
		default:
			ok = false // IDs, additional metadata or numbered fragments matter.
		}
		return ok
	})
	// Compare the decoded Unicode value, never JSON escape spelling. Avoid
	// treating invalid surrogate escapes as equivalent replacement characters.
	if strings.ContainsRune(out.Str, utf8.RuneError) {
		return "", false
	}
	return out.Str, ok
}

func inspectToolEcho(body []byte, repair bool) ([]byte, toolEchoShape) {
	var d toolEchoShape
	if len(body) > 16<<20 {
		d.Unverified = true
		return body, d
	}
	if bytes.Count(body, []byte(`"custom_tool_call_output"`)) < 2 {
		return body, d
	}
	input := parseRawJSONView(body).Get("input")
	if !input.IsArray() {
		return body, d
	}
	type record struct {
		call, first        gjson.Result
		index, count, last int
		ambiguous          bool
	}
	seen := make(map[string]*record)
	var remove []int
	index := -1
	input.ForEach(func(_, item gjson.Result) bool {
		index++
		kind := item.Get("type").Str
		id := item.Get("call_id")
		if id.Type != gjson.String || id.Str == "" || len(id.Str) > 512 || strings.TrimSpace(id.Str) != id.Str {
			return true
		}
		r := seen[id.Str]
		if r == nil {
			if len(seen) >= 2048 {
				d.Unverified = true
				return false
			}
			r = &record{}
			seen[id.Str] = r
		}
		switch kind {
		case "custom_tool_call":
			if r.call.Exists() || r.count != 0 {
				r.ambiguous = true
			}
			r.call = item
		case "custom_tool_call_output":
			if item.Get("internal_chat_message_metadata_passthrough").Exists() {
				d.MetadataReceipts++
			}
			if o := item.Get("output"); o.IsArray() && o.Get("#").Int() > 1 {
				d.MultipartReceipts++
			}
			if s := item.Get("status"); s.Exists() && s.Str != "completed" {
				d.IncompleteReceipts++
			}
			r.count++
			if r.count == 1 {
				r.first, r.index, r.last = item, index, index
				return true
			}
			if d.Duplicates == 0 {
				d.First, d.Second = r.index, index
			}
			d.Duplicates++
			if r.last+1 == index {
				d.Adjacent++
			}
			adjacent := r.last+1 == index
			r.last = index
			name := r.call.Get("name")
			left, lok := toolEchoReceipt(r.first, name.Str)
			right, rok := toolEchoReceipt(item, name.Str)
			if left != "" && right != "" && left != right {
				d.Different++
			}
			// A delivery-shaped notification is diagnostic only. ACX verifies
			// the delivered call and exact ordered values; never infer a winner.
			if !r.ambiguous && lok && rok && name.Str == "exec" && !r.first.Get("name").Exists() &&
				item.Get("name").Str == "exec" && strings.HasPrefix(left, "Script ") &&
				strings.Contains(left, "\nOutput:\n") && !strings.HasPrefix(right, "Script ") {
				d.NotificationCandidates++
				return true
			}
			if !adjacent || r.ambiguous || !lok || !rok || left != right ||
				name.Type != gjson.String || strings.TrimSpace(name.Str) == "" ||
				r.call.Get("input").Type != gjson.String || openAIWSHasOpaqueField(r.call, 0) {
				return true
			}
			if status := r.call.Get("status"); status.Exists() && status.Str != "completed" {
				return true
			}
			d.Equivalent++
			remove = append(remove, index)
		default:
			r.ambiguous = true
		}
		return true
	})
	d.Unresolved = d.Duplicates - d.Equivalent - d.NotificationCandidates
	if !repair || d.Unverified || d.Duplicates == 0 || d.Duplicates != len(remove) || openAI409HasProviderState(body) {
		return body, d
	}
	for _, r := range seen {
		if r.count > 1 && r.ambiguous {
			return body, d
		}
	}
	if !utf8.Valid(body) || !openAIEncryptedJSONUnambiguous(body) || input.Index <= 0 {
		d.Unverified = true
		return body, d
	}
	// Copy original bytes, including control fields and large integer IDs.
	// Only omit the comma and the verified adjacent echo.
	items := input.Array()
	next := make([]byte, 0, len(body))
	start := 0
	for _, i := range remove {
		a := items[i-1].Index + len(items[i-1].Raw)
		b := items[i].Index + len(items[i].Raw)
		if a < start || b <= a || b > len(body) || items[i].Index < a || body[items[i].Index] != '{' ||
			!bytes.Equal(bytes.TrimSpace(body[a:items[i].Index]), []byte(",")) {
			d.Unverified = true
			return body, d
		}
		next = append(next, body[start:a]...)
		start = b
	}
	next = append(next, body[start:]...)
	if !gjson.ValidBytes(next) {
		d.Unverified = true
		return body, d
	}
	d.Removed = len(remove)
	return next, d
}

func NormalizeOpenAIToolEcho(ctx context.Context, body []byte) (context.Context, []byte) {
	next, shape := inspectToolEcho(body, true)
	if shape.Duplicates > 0 || shape.Unverified {
		ctx = context.WithValue(ctx, toolEchoContextKey{}, shape)
	}
	return ctx, next
}

// Only open an independent final-body cursor on a trusted ACX conflict. This
// observation never consumes the live body, requests a retry or stores user data.
func logACXToolConflict(req *http.Request) {
	ingress, _ := req.Context().Value(toolEchoContextKey{}).(toolEchoShape)
	wire := toolEchoShape{Unverified: true}
	if req.ContentLength > 0 && req.ContentLength <= 16<<20 && req.Header.Get("Content-Encoding") == "" && req.GetBody != nil {
		reader, err := req.GetBody()
		if err == nil && reader != nil {
			defer reader.Close()
			if payload, ok := reader.(*openAIReplayReader); ok && int64(len(payload.data)) == req.ContentLength {
				_, wire = inspectToolEcho(payload.data, false)
			} else if raw, err := io.ReadAll(io.LimitReader(reader, req.ContentLength+1)); err == nil && int64(len(raw)) == req.ContentLength {
				_, wire = inspectToolEcho(raw, false)
			}
		}
	}
	logger.FromContext(req.Context()).Warn("openai.acx_continuation_conflict",
		zap.Any("ingress", ingress), zap.Any("egress", wire),
		zap.Bool("history_scoped", req.Header.Get("X-ACX-History-Scope") != ""),
		zap.Bool("history_acknowledged", len(req.Header.Get(acxHistoryAck)) == 66))
}
