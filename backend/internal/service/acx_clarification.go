package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Only acxFinalFailure calls this, after validating both the configured origin
// and the final wire request. Never infer a local decision from error text.
func acxClarificationKind(f *UpstreamFailoverError, e gjson.Result) string {
	if f.StatusCode != 409 || f.Recovery == nil ||
		f.Recovery.Version != 1 || f.Recovery.Execution != "not_started" || f.Recovery.ReplaySafe ||
		!f.RecoveryReplayDenied || e.Get("details.retryable").Type != gjson.False ||
		e.Get("details.phase").Str != "pre_dispatch" || !openAIEncryptedJSONUnambiguous(f.ResponseBody) {
		return ""
	}
	kind := e.Get("details.clarification_required").Str
	if f.ClientErrorCode == "previous_response_not_found" && e.Get("details.reason").Str == "ambiguous_tool_history" && kind == "tool" {
		return kind
	}
	if f.ClientErrorCode != "continuation_context_unavailable" {
		return ""
	}
	switch e.Get("details.reason").Str {
	case "continuation_nonportable_history", "continuation_nonportable_task_or_tool", "continuation_readable_task_missing",
		"conflicting_context_tool_call", "continuation_incomplete_tool_context", "unknown_context_tool_call":
		if kind == "task" || kind == "tool" {
			return kind
		}
	}
	return ""
}

func clarificationText(kind string) string {
	switch kind {
	case "task":
		return "【会话提示】部分历史上下文已失效。请在这里补充当前要完成的任务和必要约束，即可继续。本次未执行、未计费。"
	case "tool":
		return "【会话提示】无法确认上一步工具的执行结果。请在这里补充已确认的结果和下一步目标，不要重复执行已完成的操作。本次未执行、未计费。"
	}
	return ""
}

// This local notice is not a provider receipt, model turn, billable result or
// continuation parent. The handler returns before any success/usage callback.
func WriteACXClarification(c *gin.Context, f *UpstreamFailoverError, model string, stream bool) bool {
	if c == nil || c.Request == nil || c.Writer == nil || c.Writer.Written() || c.Request.Context().Err() != nil ||
		c.Request.Method != http.MethodPost || f == nil || f.StatusCode != 409 || !f.RecoveryReplayDenied || f.NextAccountAction != NextAccountStop ||
		f.Reason != ACXDuplicateConflict && f.Reason != "upstream_classified_response" {
		return false
	}
	return writeHistoryNotice(c, f.HistoryClarification, model, stream, f.Reason == ACXDuplicateConflict)
}

// Only called at the initial HTTP preselection gate. A missing catalog is
// neither proof of a completed tool nor permission to submit the turn.
func WriteMissingCatalogNotice(c *gin.Context, err error, model string, stream bool) bool {
	e, ok := err.(*OpenAIAgentRecoveryError)
	if !ok || e == nil || e.Reason != "owner_conflict" || e.diagnostic == nil || !e.diagnostic.discoveryMissing ||
		c == nil || c.Request == nil || c.Request.Method != http.MethodPost || c.Writer == nil || c.Writer.Written() || c.Request.Context().Err() != nil {
		return false
	}
	return writeHistoryNotice(c, "tool", model, stream, false)
}

func writeHistoryNotice(c *gin.Context, kind, model string, stream, duplicate bool) bool {
	switch c.Request.URL.Path {
	case "/v1/responses", "/responses", "/openai/v1/responses":
	default:
		return false
	}
	text := clarificationText(kind)
	if text == "" {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Sub-Recovery", "clarification_required")
	c.Set("acx_clarification_required", kind)
	logger.FromContext(c.Request.Context()).Warn("openai.clarification_required", zap.String("kind", kind), zap.Bool("duplicate", duplicate), zap.Bool("stream", stream))
	doc, events := clarificationResponse(model, text)
	if !stream {
		c.JSON(http.StatusOK, doc)
		return true
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("X-Accel-Buffering", "no")
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil || c.Request.Context().Err() != nil {
			return true
		}
		if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event["type"], data); err != nil {
			return true
		}
	}
	c.Writer.Flush()
	return true
}

func clarificationResponse(model, text string) (gin.H, []gin.H) {
	nonce := uuid.NewString()
	id := "resp_local_clarification_" + nonce
	msgID := "msg_local_" + nonce
	created := time.Now().Unix()
	msg := func(status string, content []gin.H) gin.H {
		return gin.H{"type": "message", "role": "assistant", "id": msgID, "status": status, "content": content}
	}
	response := func(status string, output []gin.H) gin.H {
		return gin.H{"object": "response", "id": id, "created_at": created, "status": status, "model": model, "output": output, "store": false, "metadata": gin.H{"source": "sub_gateway", "outcome": "clarification_required"}, "usage": gin.H{"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}}
	}
	part := gin.H{"type": "output_text", "text": text, "annotations": []any{}}
	final := msg("completed", []gin.H{part})
	doc := response("completed", []gin.H{final})
	events := []gin.H{
		{"type": "response.created", "response": response("in_progress", []gin.H{})},
		{"type": "response.output_item.added", "output_index": 0, "item": msg("in_progress", []gin.H{})},
		{"type": "response.content_part.added", "item_id": msgID, "output_index": 0, "content_index": 0, "part": gin.H{"type": "output_text", "text": "", "annotations": []any{}}},
		{"type": "response.output_text.delta", "item_id": msgID, "output_index": 0, "content_index": 0, "delta": text},
		{"type": "response.output_text.done", "item_id": msgID, "output_index": 0, "content_index": 0, "text": text},
		{"type": "response.content_part.done", "item_id": msgID, "output_index": 0, "content_index": 0, "part": part},
		{"type": "response.output_item.done", "output_index": 0, "item": final},
		{"type": "response.completed", "response": doc},
	}
	for i, e := range events {
		e["sequence_number"] = i
	}
	return doc, events
}
