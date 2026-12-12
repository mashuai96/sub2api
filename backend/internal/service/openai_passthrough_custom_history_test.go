package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIPassthroughCustomHistoryAfterCompaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		for _, declared := range []bool{false, true} {
			t.Run(fmt.Sprintf("stream=%t/declared=%t", stream, declared), func(t *testing.T) {
				tools, kind := `{"type":"function","name":"exec_command"}`, "custom_tool_call"
				if declared {
					tools, kind = `{"type":"custom","name":"exec"}`, "function_call"
				}
				parts := `[{"type":"input_text","text":"first"},{"type":"input_text","text":"second"}]`
				body := []byte(fmt.Sprintf(`{"model":"gpt-6.3-astra","stream":%t,"tools":[%s],"input":[{"type":"custom_tool_call","name":"exec","call_id":"call_probe","id":"ctc_probe","input":"pwd"},{"type":"custom_tool_call_output","call_id":"call_probe","output":%s}]}`, stream, tools, parts))
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
				mime, result := "application/json", `{"id":"resp_probe","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`
				if stream {
					mime, result = "text/event-stream", `data: {"type":"response.completed","response":`+result+"}\n\n"
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(result))}}
				account := &Account{ID: 10, Status: StatusActive, Schedulable: true, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://relay.example"}, Extra: map[string]any{"openai_passthrough": true}}
				_, err := openAIClientToolsTestService(upstream).Forward(context.Background(), c, account, body)
				require.NoError(t, err)
				input := gjson.GetBytes(upstream.lastBody, "input")
				require.Len(t, input.Array(), 2)
				require.Equal(t, kind, input.Get("0.type").String())
				require.Equal(t, kind+"_output", input.Get("1.type").String())
				require.Equal(t, "call_probe", input.Get("0.call_id").String())
				require.Equal(t, "call_probe", input.Get("1.call_id").String())
				require.JSONEq(t, parts, input.Get("1.output").Raw)
			})
		}
	}
}
