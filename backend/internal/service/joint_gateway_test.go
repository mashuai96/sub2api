//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestJointSearchStopsBeforeGenericFailover(t *testing.T) {
	const origin = "http://172.17.0.1:18083"
	cfg := &config.Config{}
	cfg.Gateway.ACXRecoveryOrigins = []string{origin}
	cfg.Security.URLAllowlist.Enabled = false
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	a := compat409Account(42, false)
	a.Credentials["base_url"] = origin + "/v1"
	for _, status := range []int{500, 503, 413} {
		up := &httpUpstreamRecorder{resp: &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"channel does not support /v1/alpha/search"}}`))}}
		s := &OpenAIGatewayService{cfg: cfg, httpUpstream: up}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		body := `{"model":"gpt-6.1-sol","commands":{"search_query":[{"q":"fixture"}]}}`
		if status == 413 {
			body = strings.Replace(body, "fixture", strings.Repeat("x", acxAlphaSearchBodyLimit), 1)
		}
		c.Request = httptest.NewRequest("POST", "/v1/alpha/search", strings.NewReader(body))
		result, err := s.ForwardAlphaSearch(c.Request.Context(), c, a, []byte(body))
		var f *UpstreamFailoverError
		require.ErrorAs(t, err, &f)
		require.Nil(t, result)
		require.Equal(t, status, f.StatusCode)
		require.True(t, f.RecoveryReplayDenied && f.SuppressAccountHealth && f.NextAccountAction == NextAccountStop)
	}
}
func TestJointNoticeAfterHeartbeat(t *testing.T) {
	for _, test := range []string{"heartbeat", "model", "untracked", "disconnected", "terminal"} {
		t.Run(test, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			defer WrapOpenAIResponsesHeaderWait(c, true)()
			c.Header("Content-Type", "text/event-stream")
			n, err := c.Writer.Write([]byte(": keepalive\n\n"))
			require.NoError(t, err)
			if test != "untracked" {
				openAICompactSSEKeepaliveAccountingFor(c).add(n)
			}
			switch test {
			case "model":
				_, _ = c.Writer.Write([]byte("data: {}\n\n"))
			case "disconnected":
				ctx, stop := context.WithCancel(c.Request.Context())
				stop()
				c.Request = c.Request.WithContext(ctx)
			case "terminal":
				MarkResponseCommitted(c)
			}
			f := &UpstreamFailoverError{Reason: ACXDuplicateConflict, StatusCode: 409, NextAccountAction: NextAccountStop, RecoveryReplayDenied: true, HistoryClarification: "tool"}
			require.Equal(t, test == "heartbeat", WriteACXClarification(c, f, "model", true))
			require.False(t, WriteACXClarification(c, f, "model", true))
			require.Equal(t, test == "heartbeat", strings.Count(w.Body.String(), "event: response.completed") == 1)
		})
	}
}

func TestJointSizeAndAdmission(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	origin := "http://172.17.0.1:18083"
	s.cfg.Gateway.ACXRecoveryOrigins = []string{origin}
	a := compat409Account(42, false)
	a.Credentials["base_url"] = origin + "/v1"
	c := compat409Context(6, 7, "branch")
	start := time.Now().Add(-5 * time.Second)
	MarkACXAdmissionStart(c, start)
	MarkACXAdmissionStart(c, time.Now())
	req := httptest.NewRequest(http.MethodPost, origin+"/v1/responses", strings.NewReader("synthetic"))
	req.Header.Set("Authorization", "Bearer fixture-only")
	req.ContentLength = 134217729
	req = req.WithContext(s.withOpenAIHTTPBudget(req.Context(), c))
	req, g := s.guardOpenAIHTTPRequest(req, a)
	defer g.close()
	require.Equal(t, strconv.FormatInt(start.Add(openAIStartupRecoveryLimit).UnixMilli(), 10), req.Header.Get(acxRecoveryDeadlineHeader))
	observe := s.prepareACXProgress(req, a)
	require.Empty(t, req.Header.Get("Expect"))
	hdr := http.Header{}
	hdr.Set(acxMaxBodyHeader, "134217728")
	resp := &http.Response{StatusCode: 413, Header: hdr, Request: req}
	observe(resp, nil)
	b := []byte(`{"error":{"code":"request_too_large","size_stage":"content_length","max_body_bytes":134217728,"declared_content_length":134217729}}`)
	f := s.acxFinalFailure(nil, a, resp, b, true)
	require.NotNil(t, f)
	require.Equal(t, 413, f.ClientStatusCode)
	require.True(t, f.SuppressAccountHealth && f.RecoveryReplayDenied)
	require.Contains(t, f.ClientMessage, "1 字节")
	for _, tc := range []string{"over", "equal", "compressed", "other_origin", "other_key"} {
		r := req.Clone(req.Context())
		switch tc {
		case "equal":
			r.ContentLength--
		case "compressed":
			r.Header.Set("Content-Encoding", "gzip")
		case "other_origin":
			r.URL.Host = "untrusted.invalid"
		case "other_key":
			r.Header.Set("Authorization", "Bearer different")
		}
		s.prepareACXProgress(r, a)(nil, nil)
		require.Equal(t, tc == "over", r.Header.Get("Expect") == "100-continue")
	}
	resp.Header.Add(acxMaxBodyHeader, "134217728")
	require.Nil(t, s.acxFinalFailure(nil, a, resp, b, true))
}
