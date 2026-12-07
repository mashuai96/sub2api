package requesttiming

import "context"

type BodyWorkCount struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

// PayloadShape contains aggregate sizes, never item names, contents or digests.
// Categories are disjoint at the input-item level; attachments are a subset.
type PayloadShape struct {
	Bytes           int64 `json:"bytes"`
	InputItems      int64 `json:"input_items"`
	MessageBytes    int64 `json:"message_bytes"`
	ToolResultBytes int64 `json:"tool_result_bytes"`
	ToolCallBytes   int64 `json:"tool_call_bytes"`
	ReasoningBytes  int64 `json:"reasoning_bytes"`
	OpaqueBytes     int64 `json:"opaque_bytes"`
	OtherInputBytes int64 `json:"other_input_bytes"`
	ToolSchemaBytes int64 `json:"tool_schema_bytes"`
	AttachmentCount int64 `json:"attachment_count"`
	AttachmentBytes int64 `json:"attachment_bytes"`
}

func BodyWork(ctx context.Context, operation string, bytes int64) {
	switch operation {
	case "input_digest_hit", "input_digest_compute", "item_digest_hit", "item_digest_compute",
		"json_validate_hit", "json_validate_compute", "wire_body_borrow", "wire_body_copy":
	default:
		return
	}
	c := From(ctx)
	if c == nil || bytes < 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished {
		return
	}
	if c.data.BodyWork == nil {
		c.data.BodyWork = make(map[string]BodyWorkCount)
	}
	value := c.data.BodyWork[operation]
	value.Count++
	value.Bytes += bytes
	c.data.BodyWork[operation] = value
}

func SetPayloadShape(ctx context.Context, shape PayloadShape) {
	c := From(ctx)
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished && c.data.PayloadShape == nil {
		c.data.PayloadShape = &shape
	}
}
