package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const modelNotFoundFailoverBody = `{"error":{"type":"invalid_request_error","code":"model_not_found","param":"model","message":"Unsupported model"}}`

func TestOpenAIModelNotFoundFailoverExhausted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body   string
		status, want int
	}{
		{"structured", modelNotFoundFailoverBody, 404, 404},
		{"html", `<html>404 model_not_found</html>`, 404, 502},
		{"message_only", `{"error":{"message":"model_not_found"}}`, 404, 502},
		{"invalid_json", modelNotFoundFailoverBody + " trailing", 404, 502},
		{"wrong_status", modelNotFoundFailoverBody, 502, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, &service.UpstreamFailoverError{
				StatusCode: tc.status, ResponseBody: []byte(tc.body),
			}, false)
			require.Equal(t, tc.want, rec.Code)
			if tc.want == http.StatusNotFound {
				require.Equal(t, "model_not_found", gjson.Get(rec.Body.String(), "error.code").String())
				require.Equal(t, "model", gjson.Get(rec.Body.String(), "error.param").String())
				require.Equal(t, "Unsupported model", gjson.Get(rec.Body.String(), "error.message").String())
			} else {
				require.NotContains(t, rec.Body.String(), "model_not_found")
			}
		})
	}
}

func TestOpenAIModelNotFoundFailoverStartedStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, declaredStarted := range []bool{false, true} {
		t.Run(map[bool]string{false: "committed_writer", true: "declared_stream"}[declaredStarted], func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Header("Content-Type", "text/event-stream")
			c.Writer.WriteHeaderNow()
			(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, &service.UpstreamFailoverError{
				StatusCode: http.StatusNotFound, ResponseBody: []byte(modelNotFoundFailoverBody),
			}, declaredStarted)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, 1, strings.Count(rec.Body.String(), "event: response.failed\n"))
			require.Contains(t, rec.Body.String(), `"code":"model_not_found"`)
			require.Contains(t, rec.Body.String(), `"message":"Unsupported model"`)
			require.NotContains(t, rec.Body.String(), "Upstream request failed")
			streamErr, ok := service.GetOpsStreamError(c)
			require.True(t, ok)
			require.Equal(t, http.StatusNotFound, streamErr.IntendedStatus)
		})
	}
}

func TestOpenAIModelNotFoundFailoverOperatorRuleWins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	rule := newBodyLimitPassthroughRule(http.StatusUnprocessableEntity, "Operator model error")
	rule.ErrorCodes = []int{http.StatusNotFound}
	h := newBodyLimitPassthroughHandler(t, rule)
	h.handleFailoverExhausted(c, &service.UpstreamFailoverError{
		StatusCode: http.StatusNotFound, ResponseBody: []byte(modelNotFoundFailoverBody),
	}, false)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	require.Equal(t, "Operator model error", gjson.Get(rec.Body.String(), "error.message").String())
}
