package service

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Only acxFinalFailure calls this, after validating both the configured origin
// and the final wire request. Never infer a local decision from error text.
func acxClarificationKind(f *UpstreamFailoverError, e gjson.Result) string {
	if f.StatusCode != 409 || f.Recovery == nil || e.Get("details.owner_reason").Str == "owner_route_unavailable" ||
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

func clarificationText(kind string, evidence ...*UpstreamFailoverError) string {
	if len(evidence) > 0 && evidence[0] != nil && evidence[0].HistoryClarification == kind && kind == "tool" {
		d := structuredUpstreamError(evidence[0].ResponseBody).Get("details")
		prefix := ""
		switch d.Get("owner_reason").Str {
		case "owner_quota_exhausted":
			prefix = "原线路额度已用完。"
		case "owner_temporarily_throttled":
			return "原线路暂时限流，无法核实上一步的工具结果。请稍后在原会话继续，不要重跑已完成的操作。本次未执行、未计费。"
		case "owner_revoked", "owner_disabled":
			prefix = "原线路已停用。"
		}
		switch d.Get("projection_refusal").Str {
		case "exec_proof_mismatch", "custom_proof_mismatch":
			return prefix + "上一步工具结果与已确认的记录不一致。请核对最后一次执行结果，并说明接下来要做什么；不要重跑已完成的操作。本次未执行、未计费。"
		case "exec_proof_missing", "custom_proof_missing":
			return prefix + "缺少可核验的工具回执。请保留原会话，在新会话写明「已完成：…；结果：…；下一步：…」，无需复制全部历史。本次未执行、未计费。"
		case "dependent_task":
			return prefix + "仅凭这条消息无法确定要继续的任务。请写明目标和最后一次已确认的结果，不要重复已完成的操作。本次未执行、未计费。"
		}
		if prefix != "" {
			return prefix + "无法核实上一步的工具结果。请在新会话说明已完成的工作和下一步目标，不要重复执行。本次未执行、未计费。"
		}
	}
	switch kind {
	case "task":
		return "请在这里用一句话告诉我接下来要做什么，并带上必须保留的要求。无需重发整段对话。本次未执行、未计费。"
	case "tool":
		return "无法核实上一步的工具结果。请写明「已完成：…；结果：…；下一步：…」，不要重复执行已完成的操作。本次未执行、未计费。"
	}
	return ""
}

// This local notice is not a provider receipt, model turn, billable result or
// continuation parent. The handler returns before any success/usage callback.
func WriteACXClarification(c *gin.Context, f *UpstreamFailoverError, model string, stream bool) bool {
	if c == nil || c.Request == nil || c.Writer == nil || c.Request.Context().Err() != nil ||
		c.Request.Method != http.MethodPost || f == nil || f.StatusCode != 409 || !f.RecoveryReplayDenied || f.NextAccountAction != NextAccountStop ||
		f.Reason != ACXDuplicateConflict && f.Reason != "upstream_classified_response" {
		return false
	}
	if c.Writer.Written() {
		// Header-wait comments are not a model event. Only a joined writer
		// with an exact accounting of all emitted bytes may finish this SSE.
		value, _ := c.Get(openAIHeaderWaitWriterKey)
		w, _ := value.(*openAIHeaderWaitWriter)
		if !stream || w == nil || c.Writer != w || !w.committed || w.writeErr != nil || w.terminalSent || w.errorStatus != 0 ||
			c.Writer.Status() != http.StatusOK || c.Writer.Size() <= 0 || IsResponseCommitted(c) || openAIStreamClientOutputStarted(c, false) || c.GetString(HistoryNoticeOutcomeKey) != "" {
			return false
		}
	}
	return writeHistoryNotice(c, f.HistoryClarification, model, stream, f.Reason == ACXDuplicateConflict, f)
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

const HistoryNoticeOutcomeKey = "sub_history_notice_outcome"

func writeHistoryNotice(c *gin.Context, kind, model string, stream, duplicate bool, evidence ...*UpstreamFailoverError) bool {
	switch c.Request.URL.Path {
	case "/v1/responses", "/responses", "/openai/v1/responses":
	default:
		return false
	}
	text := clarificationText(kind, evidence...)
	if text == "" {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Sub-Recovery", "clarification_required")
	c.Set("acx_clarification_required", kind)
	// A failed partial write still consumes the response. Never fall through
	// to a second writer or let this advance the provider's progress head.
	ctx := c.Request.Context()
	outcome := "clarification_required"
	err := sendHistoryNotice(c, model, text, stream)
	if err != nil {
		outcome = "clarification_write_failed"
	}
	c.Set(HistoryNoticeOutcomeKey, outcome)
	requesttiming.Outcome(ctx, outcome, ctx.Err() != nil)
	logger.FromContext(ctx).Warn("openai.clarification_required", zap.String("kind", kind), zap.Bool("duplicate", duplicate), zap.Bool("stream", stream),
		zap.String("outcome", outcome), zap.Bool("next_hop_flushed", err == nil))
	return true
}

func sendHistoryNotice(c *gin.Context, model, text string, stream bool) error {
	doc, events := clarificationResponse(model, text)
	write := func(b []byte) error {
		if err := c.Request.Context().Err(); err != nil {
			return err
		}
		n, err := c.Writer.Write(b)
		if err == nil && n != len(b) {
			return io.ErrShortWrite
		}
		return err
	}
	if !stream {
		data, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		c.Header("Content-Type", "application/json; charset=utf-8")
		if err := write(data); err != nil {
			return err
		}
	} else {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("X-Accel-Buffering", "no")
		for _, event := range events {
			data, err := json.Marshal(event)
			if err != nil {
				return err
			}
			frame := append([]byte("event: "+event["type"].(string)+"\ndata: "), data...)
			if err = write(append(frame, '\n', '\n')); err != nil {
				return err
			}
		}
	}
	if err := c.Request.Context().Err(); err != nil {
		return err
	}
	return FlushGatewayResponse(c.Writer)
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
