//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSmallInputHTTPRoutesBeforeUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, route := range []string{"responses", "chat", "messages"} {
		for _, stream := range []bool{false, true} {
			for _, allBlocked := range []bool{false, true} {
				for _, lateChange := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/stream=%t/all=%t/late=%t", route, stream, allBlocked, lateChange), func(t *testing.T) {
						repo := &initialAdmissionRepo{}
						upstream := &excelBPSFailoverUpstream{answer: func(int) *http.Response {
							resp := excelBPSCompleted()
							wire, _ := io.ReadAll(resp.Body)
							_ = resp.Body.Close()
							resp.Body = io.NopCloser(strings.NewReader("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"done\",\"output_index\":0,\"content_index\":0}\n\n" + string(wire)))
							return resp
						}}
						h := newInitialAdmissionHandler(t, repo, upstream)
						enable := func() {
							repo.accounts[0].Extra[service.SmallInputGuardEnabledKey] = true
							if allBlocked {
								repo.accounts[1].Extra[service.SmallInputGuardEnabledKey] = true
							}
						}
						if lateChange {
							repo.onRead = enable
						} else {
							enable()
						}
						c, rec := newExcelBPSFailoverTestContext(context.Background(), stream)
						key, _ := c.Get("api_key")
						key.(*service.APIKey).Group.AllowMessagesDispatch = true
						if route != "responses" {
							body := fmt.Sprintf(`{"model":"gpt-6-astra","stream":%t,"max_tokens":1024,"messages":[{"role":"user","content":"hello"}]}`, stream)
							c.Request.Body = io.NopCloser(strings.NewReader(body))
							c.Request.ContentLength = int64(len(body))
						}
						switch route {
						case "responses":
							h.Responses(c)
						case "chat":
							c.Request.URL.Path = "/v1/chat/completions"
							h.ChatCompletions(c)
						case "messages":
							c.Request.URL.Path = "/v1/messages"
							h.Messages(c)
						}
						if allBlocked {
							require.Equal(t, 503, rec.Code, rec.Body.String())
							require.Contains(t, rec.Body.String(), service.SmallInputGuardCode)
							require.Equal(t, "5", rec.Header().Get("Retry-After"))
							if route == "messages" {
								var envelope struct {
									Type string `json:"type"`
								}
								require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
								require.Equal(t, "error", envelope.Type)
							}
							require.Empty(t, upstream.calls())
						} else {
							require.Equal(t, 200, rec.Code, rec.Body.String())
							require.Equal(t, []int64{2}, upstream.calls())
							require.NotContains(t, rec.Body.String(), service.SmallInputGuardCode)
						}
						_, recorded := c.Get(service.OpsUpstreamErrorsKey)
						require.False(t, recorded)
						if lateChange {
							require.NotEmpty(t, repo.initialReads)
							require.Equal(t, int64(1), repo.initialReads[0])
							repo.slots.mu.Lock()
							acquired, released := repo.slots.accountAcquireCalls, repo.slots.accountReleaseCalls
							repo.slots.mu.Unlock()
							require.Equal(t, acquired, released)
						}
					})
				}
			}
		}
	}
}

func TestSmallInputMessagesErrorAfterHeartbeatUsesSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Header("Content-Type", "text/event-stream")
	c.Writer.WriteHeader(http.StatusOK)
	c.Writer.Flush()
	h := &OpenAIGatewayHandler{}
	h.handleSmallInputAdmissionError(c, true, true)
	require.Equal(t, 200, rec.Code, "committed HTTP status cannot be rewritten")
	require.Contains(t, rec.Body.String(), "event: error\ndata: ")
	var envelope struct {
		Type  string `json:"type"`
		Error struct {
			Type string `json:"type"`
			Code string `json:"code"`
		} `json:"error"`
	}
	payload := strings.TrimSpace(strings.TrimPrefix(rec.Body.String(), "event: error\ndata: "))
	require.NoError(t, json.Unmarshal([]byte(payload), &envelope))
	require.Equal(t, "error", envelope.Type)
	require.Equal(t, "api_error", envelope.Error.Type)
	require.Equal(t, service.SmallInputGuardCode, envelope.Error.Code)
}
