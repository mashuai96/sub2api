package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type brokenNoticeWriter struct {
	gin.ResponseWriter
	stage string
}

func (w brokenNoticeWriter) Write(p []byte) (int, error) {
	if w.stage == "short" {
		return len(p) - 1, nil
	}
	if w.stage == "write" {
		return 0, io.ErrClosedPipe
	}
	return w.ResponseWriter.Write(p)
}
func (w brokenNoticeWriter) FlushError() error { return io.ErrClosedPipe }
func TestJointNoticeDoesNotMaskDeliveryFailure(t *testing.T) {
	for _, stream := range []bool{true, false} {
		for _, stage := range []string{"short", "write", "flush"} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			c.Writer = brokenNoticeWriter{c.Writer, stage}
			require.True(t, writeHistoryNotice(c, "tool", "model", stream, false))
			require.Equal(t, "clarification_write_failed", c.GetString(HistoryNoticeOutcomeKey))
		}
	}
}

const clarification83 = `{"error":{"code":"continuation_context_unavailable","details":{"reason":"continuation_nonportable_history","phase":"pre_dispatch","retryable":false,"clarification_required":"task","recovery":{"version":1,"execution":"not_started","replay_safe":false,"automatic_retry_exhausted":false,"remaining_ms":40000}}}}`

func TestOpenAI409Clarification83(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"http://172.17.0.1:18083"}
	account := compat409Account(42, false)
	account.Credentials["base_url"] = "http://172.17.0.1:18083/v1"
	req, _ := http.NewRequest("POST", "http://172.17.0.1:18083/v1/responses", nil)
	req.Header.Set("X-ACX-History-Scope", "forged")
	req = applyOpenAIRecoveryHeaders(req, account, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	require.Empty(t, req.Header.Get("X-ACX-History-Scope"))
	resp := compat409Response(409, clarification83)
	resp.Request = req
	fail := s.acxFinalFailure(nil, account, resp, []byte(clarification83), true)
	require.NotNil(t, fail)
	require.Equal(t, "task", fail.HistoryClarification)
	s.acxCaps.noteConflict("identity", resp, fail)
	again := s.acxCaps.recentConflict("identity")
	require.NotNil(t, again)
	require.Equal(t, "task", again.HistoryClarification)
	require.Nil(t, s.acxCaps.recentConflict("different"))
	for _, stream := range []bool{false, true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		require.True(t, WriteACXClarification(c, again, "model", stream))
		require.False(t, WriteACXClarification(c, again, "model", stream))
		require.Equal(t, "clarification_required", c.GetString(HistoryNoticeOutcomeKey))
		require.Equal(t, 200, w.Code)
		require.Equal(t, "clarification_required", w.Header().Get("X-Sub-Recovery"))
		require.NotContains(t, w.Body.String(), "continuation_nonportable")
		doc := gjson.Parse(w.Body.String())
		if stream {
			n := 0
			for _, line := range strings.Split(w.Body.String(), "\n") {
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				e := gjson.Parse(line[6:])
				require.Equal(t, n, int(e.Get("sequence_number").Int()))
				if e.Get("type").Str == "response.completed" {
					doc = e.Get("response")
				}
				n++
			}
			require.Equal(t, 8, n)
		}
		require.Equal(t, "clarification_required", doc.Get("metadata.outcome").Str)
		require.Contains(t, doc.Get("output.0.content.0.text").Str, "未计费")
		require.Equal(t, "0", doc.Get("usage.total_tokens").Raw)
	}
	for _, replace := range [][2]string{{"not_started", "possibly_started"}, {"pre_dispatch", "sent"}, {"task", "unknown"}, {`"retryable":false`, `"retryable":true`}, {`"phase":`, `"phase":"sent","phase":`}, {"continuation_nonportable_history", "owner_not_authorized"}} {
		f := s.acxFinalFailure(nil, account, resp, []byte(strings.Replace(clarification83, replace[0], replace[1], 1)), true)
		if f != nil {
			require.Empty(t, f.HistoryClarification)
		}
	}
	resp.Request.Header.Del(acxRecoveryVersionHeader)
	require.Empty(t, s.acxFinalFailure(nil, account, resp, []byte(clarification83), true).HistoryClarification)
	require.False(t, alphaSearchProvenUnsent(io.EOF))
	require.False(t, alphaSearchProvenUnsent(context.DeadlineExceeded))
	require.True(t, alphaSearchProvenUnsent(&net.OpError{Op: "dial", Err: io.EOF}))
	require.False(t, alphaSearchProvenUnsent(&openAIHTTPExecutionUnknown{cause: &net.OpError{Op: "dial", Err: io.EOF}}))
}
