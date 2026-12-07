//go:build unit

package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// A compatibility projection into user text is not evidence that the original
// request was portable. Exercise the real handler/WS rejection path.
func TestBrowserTabsNormalizationDoesNotGrantHandshakeReplay(t *testing.T) {
	for _, browser := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain_text_keeps_existing_safe_retry", true: "ambient_context_keeps_original_replay_veto"}[browser], func(t *testing.T) {
			var handshakes atomic.Int32
			previous := http.DefaultClient
			http.DefaultClient = &http.Client{Transport: incompleteRegionalTransport(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, "websocket", strings.ToLower(req.Header.Get("Upgrade")))
				require.Equal(t, "chatgpt.com", req.URL.Host)
				handshakes.Add(1)
				return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"token_invalidated","type":"authentication_error"}}`)), Request: req}, nil
			})}
			t.Cleanup(func() { http.DefaultClient = previous })
			accounts := []service.Account{}
			for i := int64(1); i <= 2; i++ {
				accounts = append(accounts, service.Account{ID: i, Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true, Priority: int(i), Credentials: map[string]any{"access_token": "fixture-only"}, Extra: map[string]any{"openai_oauth_responses_websockets_v2_enabled": true, "openai_oauth_ws_sse_acceleration": true}})
			}
			httpUpstream := &incompleteRegionalHTTP{}
			h := newOpenAIResponsesFailoverTestHandler(t, httpUpstream, accounts...)
			h.cfg.Gateway.OpenAIWS.Enabled = true
			h.cfg.Gateway.OpenAIWS.OAuthEnabled = true
			h.cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			h.cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			h.cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			t.Cleanup(h.gatewayService.CloseOpenAIWSPool)
			t.Cleanup(h.gatewayService.StopOpenAICodexTicketHarvester)
			body := map[string]any{"model": "gpt-5.4", "stream": true, "input": "hello"}
			if browser {
				item := browserTabsItem()
				delete(item, "namespace")
				body["input"] = []any{item, map[string]any{"role": "user", "content": "hello"}}
			}
			raw, err := json.Marshal(body)
			require.NoError(t, err)
			c, w := newOpenAIResponsesFailoverTestContext(t, nil)
			c.Request.Body = io.NopCloser(strings.NewReader(string(raw)))
			c.Request.ContentLength = int64(len(raw))
			h.Responses(c)
			want := int32(2)
			if browser {
				want = 1
			}
			require.Equal(t, want, handshakes.Load(), w.Body.String())
			require.Zero(t, httpUpstream.calls.Load(), "credential refusal must not replay the POST over HTTP")
		})
	}
}
