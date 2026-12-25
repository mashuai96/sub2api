package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type adaptiveFailoverAccountRepoStub struct {
	*openAIWSFailoverHandlerAccountRepoStub
}

func (s *adaptiveFailoverAccountRepoStub) SetError(_ context.Context, id int64, errMsg string) error {
	for i := range s.accounts {
		if s.accounts[i].ID == id {
			s.accounts[i].Status = service.StatusError
			s.accounts[i].ErrorMessage = errMsg
			break
		}
	}
	return nil
}

func (s *adaptiveFailoverAccountRepoStub) SetTempUnschedulable(_ context.Context, id int64, until time.Time, reason string) error {
	for i := range s.accounts {
		if s.accounts[i].ID == id {
			u := until
			s.accounts[i].TempUnschedulableUntil = &u
			s.accounts[i].TempUnschedulableReason = reason
			break
		}
	}
	return nil
}

func (s *adaptiveFailoverAccountRepoStub) ClearTempUnschedulable(_ context.Context, _ int64) error {
	return nil
}

func (s *adaptiveFailoverAccountRepoStub) ClearRateLimit(_ context.Context, _ int64) error {
	return nil
}

func (s *adaptiveFailoverAccountRepoStub) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	return nil
}

func writeAdaptiveBridgeSSEResponse(w http.ResponseWriter, responseID string) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprintf(
		w,
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":%q,\"object\":\"response\",\"model\":\"gpt-5.1\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":{\"input_tokens\":4,\"output_tokens\":2,\"total_tokens\":6}}}\n\n",
		responseID,
	)
}

func readCompletedWSResponseID(t *testing.T, ctx context.Context, conn *coderws.Conn) string {
	t.Helper()
	for {
		_, raw, err := conn.Read(ctx)
		require.NoError(t, err)
		eventType := gjson.GetBytes(raw, "type").String()
		if eventType == "response.completed" {
			return gjson.GetBytes(raw, "response.id").String()
		}
		if eventType == "error" || eventType == "response.failed" {
			t.Fatalf("unexpected error frame: %s", string(raw))
		}
	}
}

func TestOpenAIWSAdaptiveIngress_MixedPoolHTTPOnlyAccountBridgesWithoutDisconnect(t *testing.T) {
	var wsHandshakes atomic.Int32
	var httpPosts atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			wsHandshakes.Add(1)
			http.Error(w, "unexpected upstream websocket dial", http.StatusBadRequest)
			return
		}
		turn := httpPosts.Add(1)
		writeAdaptiveBridgeSSEResponse(w, fmt.Sprintf("resp_bridge_turn_%d", turn))
	}))
	defer upstream.Close()

	harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
		t,
		upstream.URL,
		http.Header{"Session-Id": {"adaptive-mixed-pool"}},
		map[string]string{
			service.SettingKeyCyberSessionBlockEnabled:   "false",
			service.SettingKeyOpenAIWebSocketIngressMode: service.OpenAIWebSocketIngressModeAuto,
		},
		nil,
		func(k *service.APIKey) { k.AllowLongContext = true },
		func(account *service.Account, cfg *config.Config, _ *service.HTTPUpstream, _ *service.AccountRepository) {
			cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
			account.Extra = map[string]any{
				"openai_apikey_responses_websockets_v2_enabled": false,
				"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModeOff,
			}
		},
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"hello"}`)))
	require.Equal(t, "resp_bridge_turn_1", readCompletedWSResponseID(t, ctx, harness.clientConn))

	require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"previous_response_id":"resp_bridge_turn_1","input":"follow up"}`)))
	require.Equal(t, "resp_bridge_turn_2", readCompletedWSResponseID(t, ctx, harness.clientConn))

	require.Zero(t, wsHandshakes.Load())
	require.EqualValues(t, 2, httpPosts.Load())
}

func TestOpenAIWSAdaptiveIngress_CtxPoolHandshakeRejectedFallsBackInPlaceAndCoolsDown(t *testing.T) {
	for _, status := range []int{http.StatusUpgradeRequired, http.StatusBadGateway} {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			var wsHandshakes atomic.Int32
			var httpPosts atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
					wsHandshakes.Add(1)
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":{"message":"websocket not supported by upstream relay"}}`))
					return
				}
				turn := httpPosts.Add(1)
				writeAdaptiveBridgeSSEResponse(w, fmt.Sprintf("resp_ctxpool_fallback_%d", turn))
			}))
			defer upstream.Close()

			harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
				t,
				upstream.URL,
				http.Header{"Session-Id": {"adaptive-ctxpool-fallback"}},
				map[string]string{
					service.SettingKeyCyberSessionBlockEnabled:   "false",
					service.SettingKeyOpenAIWebSocketIngressMode: service.OpenAIWebSocketIngressModeAuto,
				},
				nil,
				func(k *service.APIKey) { k.AllowLongContext = true },
				func(account *service.Account, cfg *config.Config, _ *service.HTTPUpstream, _ *service.AccountRepository) {
					cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = false
					cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
					account.Extra = map[string]any{
						"openai_apikey_responses_websockets_v2_enabled": true,
						"responses_websockets_v2_enabled":               true,
					}
				},
			)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"turn one"}`)))
			require.Equal(t, "resp_ctxpool_fallback_1", readCompletedWSResponseID(t, ctx, harness.clientConn))

			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"previous_response_id":"resp_ctxpool_fallback_1","input":"turn two"}`)))
			require.Equal(t, "resp_ctxpool_fallback_2", readCompletedWSResponseID(t, ctx, harness.clientConn))

			require.EqualValues(t, 1, wsHandshakes.Load(), "first connection should attempt WS handshake once and fall back to HTTP in-place")
			require.EqualValues(t, 2, httpPosts.Load())

			secondConn, resp, err := coderws.Dial(ctx, harness.wsURL, &coderws.DialOptions{
				HTTPHeader: http.Header{"Session-Id": {"adaptive-ctxpool-second"}},
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
			defer func() { _ = secondConn.CloseNow() }()

			require.NoError(t, secondConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"second connection"}`)))
			require.Equal(t, "resp_ctxpool_fallback_3", readCompletedWSResponseID(t, ctx, secondConn))

			require.EqualValues(t, 1, wsHandshakes.Load(), "cooldown must skip upstream WS dial on subsequent connections")
			require.EqualValues(t, 3, httpPosts.Load())
		})
	}
}

func TestOpenAIWSAdaptiveIngress_PassthroughHandshakeRejectedFallsBackInPlaceAndCoolsDown(t *testing.T) {
	for _, status := range []int{http.StatusUpgradeRequired, http.StatusNotFound} {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			var wsHandshakes atomic.Int32
			var httpPosts atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
					wsHandshakes.Add(1)
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":{"message":"websocket endpoint unavailable"}}`))
					return
				}
				turn := httpPosts.Add(1)
				writeAdaptiveBridgeSSEResponse(w, fmt.Sprintf("resp_passthrough_fallback_%d", turn))
			}))
			defer upstream.Close()

			harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
				t,
				upstream.URL,
				http.Header{"Session-Id": {"adaptive-passthrough-fallback"}},
				map[string]string{
					service.SettingKeyCyberSessionBlockEnabled:   "false",
					service.SettingKeyOpenAIWebSocketIngressMode: service.OpenAIWebSocketIngressModeAuto,
				},
				nil,
				nil,
				func(account *service.Account, cfg *config.Config, _ *service.HTTPUpstream, _ *service.AccountRepository) {
					cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
					cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
					account.Extra = map[string]any{
						"openai_apikey_responses_websockets_v2_enabled": true,
						"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModePassthrough,
					}
				},
			)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"hello passthrough"}`)))
			require.Equal(t, "resp_passthrough_fallback_1", readCompletedWSResponseID(t, ctx, harness.clientConn))
			require.EqualValues(t, 1, wsHandshakes.Load())
			require.EqualValues(t, 1, httpPosts.Load())

			secondConn, resp, err := coderws.Dial(ctx, harness.wsURL, &coderws.DialOptions{
				HTTPHeader: http.Header{"Session-Id": {"adaptive-passthrough-second"}},
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
			defer func() { _ = secondConn.CloseNow() }()

			require.NoError(t, secondConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"second passthrough"}`)))
			require.Equal(t, "resp_passthrough_fallback_2", readCompletedWSResponseID(t, ctx, secondConn))
			require.EqualValues(t, 1, wsHandshakes.Load(), "cooldown must prevent repeated passthrough WS dial")
			require.EqualValues(t, 2, httpPosts.Load())
		})
	}
}

func TestOpenAIWSAdaptiveIngress_PassthroughStrictWSNeverFallsBackToHTTP(t *testing.T) {
	for _, mode := range []string{"ws", "shadow"} {
		for _, status := range []int{http.StatusUpgradeRequired, http.StatusBadGateway} {
			t.Run(fmt.Sprintf("%s/status_%d", mode, status), func(t *testing.T) {
				var handshakes, httpPosts atomic.Int32
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
						handshakes.Add(1)
						w.WriteHeader(status)
						_, _ = w.Write([]byte(`{"error":{"message":"websocket handshake unavailable"}}`))
						return
					}
					httpPosts.Add(1)
					writeAdaptiveBridgeSSEResponse(w, "resp_shadow_fallback")
				}))
				defer upstream.Close()
				harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
					t, upstream.URL, http.Header{"Session-Id": {"adaptive-strict-" + mode}},
					map[string]string{
						service.SettingKeyCyberSessionBlockEnabled:   "false",
						service.SettingKeyOpenAIWebSocketIngressMode: service.OpenAIWebSocketIngressModeAuto,
					}, nil, func(k *service.APIKey) { k.AllowLongContext = true },
					func(account *service.Account, cfg *config.Config, _ *service.HTTPUpstream, _ *service.AccountRepository) {
						cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
						cfg.Gateway.OpenAIWS.SmartProtocol.Enabled = true
						cfg.Gateway.OpenAIWS.SmartProtocol.Mode = mode
						account.Extra = map[string]any{
							"openai_apikey_responses_websockets_v2_enabled": true,
							"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModePassthrough,
							"openai_responses_supported":                    true,
						}
					},
				)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","store":true,"stream":true,"input":"short strict turn"}`)))
				if mode == "shadow" {
					require.Equal(t, "resp_shadow_fallback", readCompletedWSResponseID(t, ctx, harness.clientConn))
					require.EqualValues(t, 1, httpPosts.Load(), "shadow remains eligible for adaptive fallback")
				} else {
					for {
						_, raw, err := harness.clientConn.Read(ctx)
						if err != nil {
							require.NotEqual(t, coderws.StatusCode(-1), coderws.CloseStatus(err), "strict failure must close, not stall")
							break
						}
						require.NotEqual(t, "response.completed", gjson.GetBytes(raw, "type").String(), "strict WS cannot replay over HTTP")
					}
					require.Zero(t, httpPosts.Load(), "passthrough must carry the strict context into its handshake fallback decision")
				}
				require.EqualValues(t, 1, handshakes.Load())
			})
		}
	}
}

func TestOpenAIWSAdaptiveIngress_SmallInputGuardCanSelectEligibleHTTPBackup(t *testing.T) {
	for _, tc := range []struct {
		name         string
		mode         string
		backupGuard  bool
		wantComplete bool
	}{
		{"auto_eligible_http_backup", service.OpenAIWebSocketIngressModeAuto, false, true},
		{"auto_both_accounts_guarded", service.OpenAIWebSocketIngressModeAuto, true, false},
		{"nonadaptive_keeps_ws_only", service.OpenAIWebSocketIngressModeEnabled, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var guardedCalls, backupPosts, backupHandshakes atomic.Int32
			guarded := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				guardedCalls.Add(1)
				http.Error(w, "guarded account must not be dispatched", http.StatusInternalServerError)
			}))
			defer guarded.Close()
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
					backupHandshakes.Add(1)
					http.Error(w, "HTTP-only backup", http.StatusUpgradeRequired)
					return
				}
				backupPosts.Add(1)
				writeAdaptiveBridgeSSEResponse(w, "resp_small_input_backup")
			}))
			defer backup.Close()
			harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
				t, guarded.URL, http.Header{"Session-Id": {"adaptive-small-input-" + tc.name}},
				map[string]string{
					service.SettingKeyCyberSessionBlockEnabled:   "false",
					service.SettingKeyOpenAIWebSocketIngressMode: tc.mode,
				}, nil, func(k *service.APIKey) { k.AllowLongContext = true },
				func(primary *service.Account, cfg *config.Config, _ *service.HTTPUpstream, accountRepo *service.AccountRepository) {
					cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
					primary.ID, primary.Priority = 9910, 1
					primary.Extra[service.SmallInputGuardEnabledKey] = true
					primary.Extra[service.SmallInputGuardThresholdKey] = 500
					httpAccount := service.Account{
						ID: 9911, Name: "unguarded-http-backup", Platform: service.PlatformOpenAI,
						Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
						Priority: 2, Concurrency: 2, GroupIDs: append([]int64(nil), primary.GroupIDs...),
						Credentials: map[string]any{"api_key": "sk-test-backup", "base_url": backup.URL},
						Extra: map[string]any{
							"openai_apikey_responses_websockets_v2_enabled": false,
							"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModeOff,
							service.SmallInputGuardEnabledKey:               tc.backupGuard,
							service.SmallInputGuardThresholdKey:             500,
						},
					}
					*accountRepo = &adaptiveFailoverAccountRepoStub{
						openAIWSFailoverHandlerAccountRepoStub: &openAIWSFailoverHandlerAccountRepoStub{
							accounts: []service.Account{*primary, httpAccount},
						},
					}
				},
			)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"hello"}`)))
			if tc.wantComplete {
				require.Equal(t, "resp_small_input_backup", readCompletedWSResponseID(t, ctx, harness.clientConn))
				require.EqualValues(t, 1, backupPosts.Load())
			} else {
				_, _, err := harness.clientConn.Read(ctx)
				require.Error(t, err)
				require.Equal(t, coderws.StatusTryAgainLater, coderws.CloseStatus(err))
				require.Contains(t, err.Error(), service.SmallInputGuardMessage)
				require.Zero(t, backupPosts.Load(), "fallback cannot waive a backup guard or enable adaptive mode")
			}
			require.Zero(t, guardedCalls.Load(), "native WS account's own guard must remain enforced")
			require.Zero(t, backupHandshakes.Load(), "eligible backup is HTTP-only")
		})
	}
}

func TestOpenAIWSAdaptiveIngress_Credential401AndQuota429FailoverInsteadOfSameAccountHTTP(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{
			name:   "credential_401",
			status: http.StatusUnauthorized,
			body:   `{"error":{"type":"invalid_request_error","code":"invalid_api_key","message":"Incorrect API key provided"}}`,
		},
		{
			name:   "quota_429",
			status: http.StatusTooManyRequests,
			body:   `{"error":{"type":"insufficient_quota","code":"insufficient_quota","message":"You exceeded your current quota"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var primaryWSHandshakes atomic.Int32
			var primaryHTTPPosts atomic.Int32
			var backupHTTPPosts atomic.Int32

			primaryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
					primaryWSHandshakes.Add(1)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				primaryHTTPPosts.Add(1)
				http.Error(w, "must not downgrade auth/quota failure to same-account HTTP", http.StatusInternalServerError)
			}))
			defer primaryServer.Close()

			backupServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backupHTTPPosts.Add(1)
				writeAdaptiveBridgeSSEResponse(w, "resp_healthy_backup")
			}))
			defer backupServer.Close()

			harness := newOpenAIWSPassthroughHandlerHarnessWithKey(
				t,
				primaryServer.URL,
				http.Header{"Session-Id": {"adaptive-failover-" + tc.name}},
				map[string]string{
					service.SettingKeyCyberSessionBlockEnabled:   "false",
					service.SettingKeyOpenAIWebSocketIngressMode: service.OpenAIWebSocketIngressModeAuto,
				},
				nil,
				nil,
				func(primary *service.Account, cfg *config.Config, _ *service.HTTPUpstream, accountRepo *service.AccountRepository) {
					cfg.Gateway.MaxAccountSwitches = 2
					cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
					primary.ID = 9910
					primary.Priority = 1
					primary.Credentials = map[string]any{"api_key": "sk-bad", "base_url": primaryServer.URL}
					primary.Extra = map[string]any{
						"openai_apikey_responses_websockets_v2_enabled": true,
						"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModePassthrough,
					}
					backup := service.Account{
						ID:          9911,
						Name:        "healthy-http-backup",
						Platform:    service.PlatformOpenAI,
						Type:        service.AccountTypeAPIKey,
						Status:      service.StatusActive,
						Schedulable: true,
						Priority:    2,
						Concurrency: 2,
						GroupIDs:    append([]int64(nil), primary.GroupIDs...),
						Credentials: map[string]any{"api_key": "sk-good", "base_url": backupServer.URL},
						Extra: map[string]any{
							"openai_apikey_responses_websockets_v2_enabled": false,
							"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModeOff,
						},
					}
					*accountRepo = &adaptiveFailoverAccountRepoStub{
						openAIWSFailoverHandlerAccountRepoStub: &openAIWSFailoverHandlerAccountRepoStub{
							accounts: []service.Account{*primary, backup},
						},
					}
				},
			)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":"failover test"}`)))
			require.Equal(t, "resp_healthy_backup", readCompletedWSResponseID(t, ctx, harness.clientConn))

			require.EqualValues(t, 1, primaryWSHandshakes.Load())
			require.Zero(t, primaryHTTPPosts.Load(), "explicit credential/quota rejection must never fall back to HTTP on the broken account")
			require.EqualValues(t, 1, backupHTTPPosts.Load(), "request must fail over to healthy HTTP backup without client disconnect")
		})
	}
}
