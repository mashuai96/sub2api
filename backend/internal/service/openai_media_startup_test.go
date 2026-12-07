package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMediaStartupPreservesLongImageHeadersAndCallerDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		selfBuilt  bool
	}{
		{"responses_image_tool", `{"model":"gpt-5.4","tools":[{"type":"image_generation"}]}`, false},
		{"images_converted_to_responses", `{"model":"gpt-5.4"}`, true},
		{"image_model", `{"model":"gpt-image-2"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{OpenAIResponseHeaderTimeout: 60, OpenAIUploadTimeoutSeconds: 3, ACXRecoveryOrigins: []string{"https://mock.invalid"}}}}
				ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
				defer cancel()
				if tc.selfBuilt {
					ctx = withOpenAIImagesSelfBuiltRequest(ctx)
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
				// Text-only caller hints are not a media deadline; the real context still is.
				c.Request.Header.Set(acxRecoveryVersionHeader, "1")
				c.Request.Header.Set(acxRecoveryDeadlineHeader, "1")
				ctx = s.withOpenAIHTTPBudget(ctx, c, []byte(tc.body))
				ctx, release := detachUpstreamContext(ctx)
				defer release()
				req, err := http.NewRequestWithContext(ctx, "POST", "https://mock.invalid/v1/responses", strings.NewReader(tc.body))
				require.NoError(t, err)
				req, g := s.guardOpenAIHTTPRequest(req, &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey})
				defer g.close()
				require.Empty(t, req.Header.Get(acxRecoveryVersionHeader))
				require.Empty(t, req.Header.Get(acxRecoveryDeadlineHeader))
				httptrace.ContextClientTrace(req.Context()).WroteRequest(httptrace.WroteRequestInfo{})
				time.Sleep(120 * time.Second)
				synctest.Wait()
				require.NoError(t, req.Context().Err(), "long image header wait must exceed the text ceiling")
				f := &UpstreamFailoverError{}
				ConstrainOpenAIRecovery(c, f)
				require.False(t, f.RecoveryReplayDenied, "zero text deadline must not become expired")
				resp, err := g.finish(&http.Response{Body: io.NopCloser(strings.NewReader("image")), Request: req}, nil)
				require.NoError(t, err)
				defer resp.Body.Close()
				time.Sleep(31 * time.Second)
				synctest.Wait()
				require.ErrorIs(t, req.Context().Err(), context.DeadlineExceeded, "explicit caller deadline survives headers and detachment")
			})
		})
	}
}

func TestMediaStartupDoesNotExemptTextOrVisionInput(t *testing.T) {
	for _, body := range []string{`{"model":"gpt-5.4","input":"hello"}`, `{"model":"gpt-5.4","input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,eA=="}]}]}`, `{"model":"gpt-5.4","tools":[{"type":"namespace","name":"image_gen","tools":[]}]}`} {
		synctest.Test(t, func(t *testing.T) {
			s := &OpenAIGatewayService{}
			ctx := s.withOpenAIHTTPBudget(context.Background(), nil, []byte(body))
			req, _ := http.NewRequestWithContext(ctx, "POST", "https://mock.invalid/v1/responses", nil)
			req, g := s.guardOpenAIHTTPRequest(req, &Account{Platform: PlatformOpenAI})
			defer g.close()
			time.Sleep(61 * time.Second)
			synctest.Wait()
			var phase *openAIHTTPPhaseTimeout
			require.ErrorAs(t, context.Cause(req.Context()), &phase)
			require.Equal(t, "recovery_deadline_exhausted", phase.phase)
		})
	}
}

type delayedMediaHeaderUpstream struct {
	HTTPUpstream
	req     *http.Request
	elapsed time.Duration
	err     error
}

func (u *delayedMediaHeaderUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.req = r
	start := time.Now()
	select {
	case <-r.Context().Done():
		u.err = r.Context().Err()
		return nil, u.err
	case <-time.After(120 * time.Second):
	}
	u.elapsed = time.Since(start)
	return &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"fixture_stop","message":"synthetic media validation complete"}}`))}, nil
}
func (u *delayedMediaHeaderUpstream) DoWithTLS(r *http.Request, p string, a int64, n int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, a, n)
}

func TestMediaStartupActualForwardPathsKeepExistingHeaderBudget(t *testing.T) {
	for _, path := range []string{"responses", "images"} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				upstream := &delayedMediaHeaderUpstream{}
				s := newOpenAIImageGenerationControlTestService(nil)
				s.httpUpstream = upstream
				s.cfg.Gateway.OpenAIResponseHeaderTimeout = 60
				s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://api.openai.com"}
				c, _ := newOpenAIImageGenerationControlTestContext(true, "fixture/1.0")
				a := newOpenAIImageGenerationControlTestAccount()
				if path == "responses" {
					_, _ = s.Forward(context.Background(), c, a, []byte(`{"model":"gpt-5.4","input":"fixture","tools":[{"type":"image_generation"}],"stream":false}`))
				} else {
					a.Type = AccountTypeOAuth
					a.Credentials = map[string]any{"access_token": "fixture-token"}
					body := []byte(`{"model":"gpt-image-2","prompt":"fixture","size":"1024x1024"}`)
					c.Request = httptest.NewRequest("POST", openAIImagesGenerationsEndpoint, strings.NewReader(string(body)))
					parsed, err := s.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					_, _ = s.ForwardImages(context.Background(), c, a, body, parsed, "")
				}
				require.NotNil(t, upstream.req)
				require.NoError(t, upstream.err)
				require.Equal(t, 120*time.Second, upstream.elapsed)
				require.Empty(t, upstream.req.Header.Get(acxRecoveryDeadlineHeader))
			})
		})
	}
}

func TestRecoveryV1PositiveMetadataCannotAuthorizeUnknownStreamReplay(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	for _, code := range []string{"server_error", "upstream_timeout", "quota_exceeded"} {
		body := []byte(`{"error":{"code":"` + code + `","details":{"recovery":{"version":1,"execution":"not_started","replay_safe":true,"automatic_retry_exhausted":false,"remaining_ms":10000}}}}`)
		f := &UpstreamFailoverError{}
		constrainUnprovenHTTPStreamReplay(c, &Account{Platform: PlatformOpenAI}, f, body)
		require.Equal(t, code != "quota_exceeded", f.RecoveryReplayDenied)
	}
}
