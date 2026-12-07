package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Unlike a helper-only test, these open the actual ingress socket, submit two
// turns, and inspect bytes passed to the isolated upstream fixture in all modes.
func TestCodexBootstrapWSIngressFirstAndFollowup(t *testing.T) {
	for _, mode := range []string{OpenAIWSIngressModePassthrough, OpenAIWSIngressModeCtxPool, OpenAIWSIngressModeHTTPBridge} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cfg := passthroughLifecycleConfig()
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 5
			cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds = 5
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			account := passthroughLifecycleAccount()
			account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
			staged := newStagedPassthroughConn()
			svc := newPassthroughLifecycleService(cfg, staged)
			captured := &openAIWSCaptureConn{}
			httpFixture := &httpUpstreamRecorder{}
			for turn := 1; turn <= 2; turn++ {
				event := fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_fixture_%d","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":1,"output_tokens":1}}}`, turn)
				captured.events = append(captured.events, []byte(event))
				httpFixture.responses = append(httpFixture.responses, &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader("data: " + event + "\n\ndata: [DONE]\n\n")),
				})
			}
			if mode == OpenAIWSIngressModeCtxPool {
				pool := newOpenAIWSConnPool(cfg)
				pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: captured})
				svc.openaiWSPool = pool
			}
			if mode == OpenAIWSIngressModeHTTPBridge {
				svc.httpUpstream = httpFixture
			}
			server, done := startPassthroughLifecycleServer(t, ctx, svc, account)
			defer server.Close()
			body := bootstrapHistoryFixture(t)
			client := dialPassthroughLifecycleClientWithPayload(t, server, string(body))
			defer func() { _ = client.CloseNow() }()
			var writes [][]byte
			for turn := 1; turn <= 2; turn++ {
				if turn > 1 {
					writeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
					err := client.Write(writeCtx, coderws.MessageBinary, body)
					stop()
					require.NoError(t, err)
				}
				if mode == OpenAIWSIngressModePassthrough {
					writes = append(writes, requirePassthroughUpstreamWrite(t, staged, 3*time.Second))
					staged.Send(fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_fixture_%d","status":"completed","model":"gpt-5.1","usage":{"input_tokens":1,"output_tokens":1}}}`, turn))
				}
				for {
					event, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
					require.NoError(t, err)
					if gjson.GetBytes(event, "type").String() == "response.completed" {
						break
					}
				}
			}
			require.NoError(t, client.Close(coderws.StatusNormalClosure, "fixture complete"))
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("ingress did not settle")
			}
			if mode == OpenAIWSIngressModeCtxPool {
				for _, item := range captured.writes {
					encoded, err := json.Marshal(item)
					require.NoError(t, err)
					writes = append(writes, encoded)
				}
			} else if mode == OpenAIWSIngressModeHTTPBridge {
				writes = httpFixture.bodies
			}
			require.Len(t, writes, 2, "one dispatch per user turn; no replay")
			for _, sent := range writes {
				require.Equal(t, "user", gjson.GetBytes(sent, "input.0.role").String())
				require.Equal(t, bootstrapDelegationText, gjson.GetBytes(sent, "input.0.content.0.text").String())
				require.Equal(t, "image_generation_call", gjson.GetBytes(sent, "input.1.type").String())
				require.Equal(t, "Zml4dHVyZQ==", gjson.GetBytes(sent, "input.1.result").String())
				require.Equal(t, "call_original", gjson.GetBytes(sent, "input.2.call_id").String())
				require.Equal(t, "original result", gjson.GetBytes(sent, "input.3.output").String())
				require.False(t, gjson.GetBytes(sent, "input.0.call_id").Exists())
				require.False(t, gjson.GetBytes(sent, "input.1.call_id").Exists())
			}
		})
	}
}

func TestCodexBootstrapWSIngressRejectsUnidentifiedOutputBeforeDispatch(t *testing.T) {
	for _, mode := range []string{OpenAIWSIngressModePassthrough, OpenAIWSIngressModeCtxPool, OpenAIWSIngressModeHTTPBridge} {
		for _, rejectedTurn := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s/turn_%d", mode, rejectedTurn), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				cfg := passthroughLifecycleConfig()
				cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 5
				cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds = 5
				cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
				cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
				account := passthroughLifecycleAccount()
				account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
				staged := newStagedPassthroughConn()
				svc := newPassthroughLifecycleService(cfg, staged)
				event := `{"type":"response.completed","response":{"id":"resp_fixture_1","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":1,"output_tokens":1}}}`
				captured := &openAIWSCaptureConn{events: [][]byte{[]byte(event)}}
				httpFixture := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader("data: " + event + "\n\ndata: [DONE]\n\n")),
				}}
				if mode == OpenAIWSIngressModeCtxPool {
					pool := newOpenAIWSConnPool(cfg)
					pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: captured})
					svc.openaiWSPool = pool
				} else if mode == OpenAIWSIngressModeHTTPBridge {
					svc.httpUpstream = httpFixture
				}
				good := bootstrapHistoryFixture(t)
				bad, err := sjson.DeleteBytes(good, "input.3.call_id")
				require.NoError(t, err)
				first := bad
				if rejectedTurn == 2 {
					first = good
				}
				server, done := startPassthroughLifecycleServer(t, ctx, svc, account)
				defer server.Close()
				client := dialPassthroughLifecycleClientWithPayload(t, server, string(first))
				defer func() { _ = client.CloseNow() }()
				if rejectedTurn == 2 {
					if mode == OpenAIWSIngressModePassthrough {
						requirePassthroughUpstreamWrite(t, staged, 3*time.Second)
						staged.Send(event)
					}
					for {
						frame, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
						require.NoError(t, err)
						if gjson.GetBytes(frame, "type").String() == "response.completed" {
							break
						}
					}
					writeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
					err = client.Write(writeCtx, coderws.MessageText, bad)
					stop()
					require.NoError(t, err)
				}
				// Service rejection may use a WS close handshake. Read it so
				// the fixture acknowledges the close instead of blocking the
				// server while the test waits for its completion channel.
				for frames := 0; frames < 4; frames++ {
					if _, err := readPassthroughLifecycleFrame(t, client, 3*time.Second); err != nil {
						break
					}
				}
				select {
				case err := <-done:
					var closeErr *OpenAIWSClientCloseError
					require.True(t, errors.As(err, &closeErr), "expected a local refusal, got %v", err)
					require.Equal(t, coderws.StatusPolicyViolation, closeErr.StatusCode())
					require.Contains(t, closeErr.Reason(), "call_id")
				case <-time.After(5 * time.Second):
					t.Fatal("invalid output did not settle locally")
				}
				if mode == OpenAIWSIngressModePassthrough {
					require.Empty(t, staged.writes, "the malformed turn must never be dispatched or replayed")
				} else if mode == OpenAIWSIngressModeCtxPool {
					require.Len(t, captured.writes, rejectedTurn-1)
				} else {
					require.Len(t, httpFixture.bodies, rejectedTurn-1)
				}
			})
		}
	}
}
