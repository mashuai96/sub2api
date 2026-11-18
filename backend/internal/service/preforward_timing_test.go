//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptrace"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type preforwardTimingUpstream struct {
	preforwardBenchmarkUpstream
	onSend func(*http.Request)
}

func (u *preforwardTimingUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	if trace := httptrace.ContextClientTrace(req.Context()); trace != nil {
		trace.GetConn("synthetic.invalid")
		trace.GotConn(httptrace.GotConnInfo{Reused: true})
		trace.WroteHeaders()
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		trace.GotFirstResponseByte()
	}
	if u.onSend != nil {
		u.onSend(req)
	}
	return u.preforwardBenchmarkUpstream.Do(req, proxy, id, concurrency)
}

func (u *preforwardTimingUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func TestPreforwardNativeTimingEndsBeforeResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "passthrough"}[passthrough], func(t *testing.T) {
			collector := requesttiming.New(time.Now(), 0)
			ctx := requesttiming.With(context.Background(), collector)
			upstream := &preforwardTimingUpstream{onSend: func(req *http.Request) {
				requesttiming.Mark(req.Context(), "synthetic_send")
				require.Equal(t, "https://relay.synthetic.invalid/v1/responses", req.URL.String())
				copyBody, err := req.GetBody()
				require.NoError(t, err)
				defer copyBody.Close()
				body, err := io.ReadAll(copyBody)
				require.NoError(t, err)
				root := gjson.ParseBytes(body)
				require.Equal(t, "priority", root.Get("service_tier").String())
				require.Equal(t, "high", root.Get("reasoning.effort").String())
				require.Equal(t, "gpt-5.4", root.Get("model").String())
				require.Equal(t, "9007199254740993", root.Get("opaque").Raw)
				require.Equal(t, "synthetic-opaque", root.Get("input.0.encrypted_content").String())
				require.Len(t, root.Get("input.1.content.1.image_url").String(), (1<<20)+len("data:image/png;base64,"))
			}}
			svc := newOpenAIImageGenerationControlTestService(nil)
			svc.httpUpstream = upstream
			account := newOpenAIImageGenerationControlTestAccount()
			account.Credentials["base_url"] = "https://relay.synthetic.invalid"
			account.Extra = map[string]any{"openai_passthrough": passthrough}
			c, recorder := newOpenAIImageGenerationControlTestContext(true, "synthetic-test")
			c.Request = c.Request.WithContext(ctx)
			result, err := svc.Forward(ctx, c, account, preforwardSyntheticBody(1<<20, true, true))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Contains(t, recorder.Body.String(), "response.completed")
			require.Equal(t, 1, upstream.calls)
			var snapshot requesttiming.Snapshot
			collector.WhenFinished(func(s requesttiming.Snapshot) { snapshot = s })
			collector.Finish(http.StatusOK, false)
			byName := make(map[string]requesttiming.Span)
			for _, span := range snapshot.Spans {
				byName[span.Name] = span
				require.GreaterOrEqual(t, span.EndMS, span.StartMS)
			}
			names := []string{"forward_admission", "forward_timezone", "forward_normalize", "forward_reasoning_replay", "upstream_send_guards", "upstream_egress_prepare"}
			if !passthrough {
				names = append(names, "forward_native_policy", "forward_serialize", "forward_lineage_auth", "forward_http_attempt_prepare", "build_upstream_request")
			}
			require.Contains(t, snapshot.Events, "synthetic_send")
			for _, name := range names {
				require.Contains(t, byName, name)
				require.LessOrEqual(t, byName[name].EndMS, snapshot.Events["synthetic_send"], name)
			}
			require.NotEmpty(t, snapshot.Attempts)
			require.Contains(t, snapshot.Attempts[0].Events, "headers_written")
			encoded, err := json.Marshal(snapshot)
			require.NoError(t, err)
			for _, secret := range []string{"synthetic-opaque", "sk-test", "Describe this synthetic", "data:image", "Authorization"} {
				require.NotContains(t, string(encoded), secret)
			}
		})
	}
}

func TestPreforwardTimingClosesOnCredentialError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	collector := requesttiming.New(time.Now(), 0)
	ctx := requesttiming.With(context.Background(), collector)
	upstream := &preforwardBenchmarkUpstream{}
	svc := newOpenAIImageGenerationControlTestService(nil)
	svc.httpUpstream = upstream
	account := newOpenAIImageGenerationControlTestAccount()
	account.Credentials = map[string]any{}
	c, _ := newOpenAIImageGenerationControlTestContext(true, "synthetic-test")
	c.Request = c.Request.WithContext(ctx)
	_, err := svc.Forward(ctx, c, account, []byte(`{"model":"gpt-5.4","input":"hello"}`))
	require.Error(t, err)
	require.Zero(t, upstream.calls)
	var snapshot requesttiming.Snapshot
	collector.WhenFinished(func(s requesttiming.Snapshot) { snapshot = s })
	collector.Finish(http.StatusBadGateway, false)
	require.NotEmpty(t, snapshot.Spans)
	for _, span := range snapshot.Spans {
		require.GreaterOrEqual(t, span.EndMS, span.StartMS)
		require.LessOrEqual(t, span.EndMS, snapshot.TotalMS)
	}
}
