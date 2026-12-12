package requesttiming

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/tidwall/gjson"
	"strings"
)

// StreamTail contains counters, never tool names, arguments, output or IDs.
// All times are monotonic offsets on the same Sub request clock.
type StreamTail struct {
	Events        int    `json:"events"`
	PayloadBytes  int64  `json:"payload_bytes"`
	TerminalBytes int    `json:"terminal_bytes,omitempty"`
	ToolsBytes    int64  `json:"tools_bytes,omitempty"`
	OutputBytes   int64  `json:"output_bytes,omitempty"`
	UsageBytes    int64  `json:"usage_bytes,omitempty"`
	CatalogCopies int    `json:"catalog_copies,omitempty"`
	Unmeasured    int    `json:"unmeasured,omitempty"`
	Encoding      string `json:"encoding,omitempty"`
	WireBytes     int64  `json:"wire_bytes,omitempty"`
	PublicIDHash  string `json:"public_id_sha256_16,omitempty"`
	GatewayIDHash string `json:"gateway_id_sha256_16,omitempty"`
}

func (c *Collector) tail() *StreamTail {
	if c.data.StreamTail == nil {
		c.data.StreamTail = &StreamTail{}
	}
	return c.data.StreamTail
}
func (c *Collector) EncodedBytes(encoding string, n int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished {
		t := c.tail()
		t.Encoding = encoding
		t.WireBytes = n
	}
}
func IDHash(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 256 {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}
func Correlate(ctx context.Context, public, gateway string) {
	c := From(ctx)
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished {
		t := c.tail()
		t.PublicIDHash = IDHash(public)
		t.GatewayIDHash = IDHash(gateway)
	}
}
func ObserveFrame(ctx context.Context, data []byte, kind string) {
	c := From(ctx)
	if c == nil || len(data) == 0 {
		return
	}
	now := c.now()
	var toolBytes, outputBytes, usageBytes int64
	var h [32]byte
	terminal := kind == "response.completed" || kind == "response.done" || kind == "response.failed" || kind == "response.incomplete"
	envelope := terminal || kind == "response.created" || kind == "response.in_progress"
	// GJSON scans the existing validated event without materializing a history tree.
	if envelope && len(data) <= 2<<20 {
		r := gjson.GetBytes(data, "response")
		if r.IsObject() {
			r.ForEach(func(k, v gjson.Result) bool {
				switch k.Str {
				case "tools":
					toolBytes = int64(len(v.Raw))
					h = sha256.Sum256([]byte(v.Raw))
				case "usage":
					usageBytes = int64(len(v.Raw))
				case "output":
					outputBytes = int64(len(v.Raw))
				}
				return true
			})
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished {
		return
	}
	t := c.tail()
	t.Events++
	t.PayloadBytes += int64(len(data))
	if envelope && len(data) > 2<<20 {
		t.Unmeasured++
	}
	if toolBytes > 0 {
		if c.toolCatalog == h {
			t.CatalogCopies++
		}
		c.toolCatalog = h
		t.ToolsBytes += toolBytes
	}
	t.OutputBytes += outputBytes
	t.UsageBytes += usageBytes
	if terminal {
		t.TerminalBytes = len(data)
		c.data.Events["terminal_frame_read"] = c.offset(now)
	}
	switch kind {
	case "response.output_text.delta", "response.output_text.done":
		c.data.Events["last_text"] = c.offset(now)
	case "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done", "response.function_call_arguments.delta", "response.function_call_arguments.done":
		c.data.Events["last_tool"] = c.offset(now)
	case "response.output_item.done":
		c.data.Events["last_item_done"] = c.offset(now)
	}
}

// DeliveryState is a live, read-only view for the operations recorder. Empty
// means this path has no HTTP delivery evidence; it is not a failed request.
func DeliveryState(ctx context.Context) (string, bool) {
	c := From(ctx)
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d := deriveDelivery(c.data)
	if c.data.DownstreamError || c.data.Outcome == "failed" || c.data.ClientDisconnect || (d.IngressCanceled && !d.TerminalFlushOK) {
		return d.State, true
	}
	return d.State, false
}
