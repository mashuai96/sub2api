package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const compat409Rejection = `{"error":{"code":"continuation_context_unavailable","details":{"message":"continuation_nonportable_history","recovery":{"execution":"not_started"},"item":{"type":"message","readable":true,"opaque_field":"encrypted_content","predicate":"history_still_opaque"}}}}`
const compat409Request = `{"model":"gpt-5.1","stream":false,"previous_response_id":"resp_parent","input":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"first"},{"type":"output_text","text":"second"}],"encrypted_content":"bad-msg"},{"type":"reasoning","summary":[{"type":"summary_text","text":"summary"}],"encrypted_content":"bad-reasoning"},{"type":"compaction","encrypted_content":"bad-compaction"},{"type":"function_call","name":"lookup","call_id":"call_original","arguments":"{}"},{"type":"function_call_output","call_id":"call_original","output":"receipt"},{"type":"message","role":"user","content":"continue"}]}`

func compat409Context(key, group int64, session string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("User-Agent", "fixture/1.0")
	if session != "" {
		c.Request.Header.Set("Session-Id", session)
	}
	c.Request.Header.Set("X-Codex-Turn-State", "turn-fixture")
	c.Set("api_key", &APIKey{ID: key, GroupID: &group, AllowLongContext: true})
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	return c
}

func compat409Account(id int64, passthrough bool) *Account {
	return &Account{ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{3, 4, 5, 7},
		Credentials: map[string]any{"base_url": "https://fixture.example/v1", "api_key": "fixture-only"},
		Extra:       map[string]any{openAI409CompatExtra: true, "openai_passthrough": passthrough, "openai_responses_supported": true}}
}

func compat409Response(status int, body string) *http.Response {
	content := "application/json"
	if strings.HasPrefix(body, "data:") {
		content = "text/event-stream"
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{content}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestOpenAI409CiphertextStrictMatch(t *testing.T) {
	raw := []byte(compat409Rejection)
	require.True(t, matchesOpenAI409Ciphertext(409, raw))
	require.False(t, matchesOpenAI409Ciphertext(400, raw))
	for _, field := range []string{"code", "details.message", "details.recovery.execution", "details.item.type", "details.item.readable", "details.item.opaque_field", "details.item.predicate"} {
		t.Run(field, func(t *testing.T) {
			missing, err := sjson.DeleteBytes(raw, "error."+field)
			require.NoError(t, err)
			require.False(t, matchesOpenAI409Ciphertext(409, missing))
			changed, err := sjson.SetBytes(raw, "error."+field, "true")
			require.NoError(t, err)
			require.False(t, matchesOpenAI409Ciphertext(409, changed))
		})
	}
	for _, state := range []string{"started", "unknown", "possibly_started", "completed", "NOT_STARTED"} {
		require.False(t, matchesOpenAI409Ciphertext(409, []byte(strings.Replace(compat409Rejection, "not_started", state, 1))))
	}
	require.False(t, matchesOpenAI409Ciphertext(409, []byte(strings.Replace(compat409Rejection, `"readable":true`, `"readable":false,"readable":true`, 1))))
	require.False(t, matchesOpenAI409Ciphertext(409, append(raw, 'x')))
}

func TestOpenAI409CiphertextForward(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("passthrough=%t/stream=%t", passthrough, stream), func(t *testing.T) {
				ctx := context.Background()
				c := compat409Context(6, 7, "fixture-session")
				body, err := sjson.SetBytes([]byte(compat409Request), "stream", stream)
				require.NoError(t, err)
				success := `{"id":"resp_ok","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`
				if stream {
					success = "data: " + `{"type":"response.output_text.delta","delta":"ok"}` + "\n\ndata: " + `{"type":"response.completed","response":` + success + "}\n\n"
				}
				up := &httpUpstreamSequenceRecorder{responses: []*http.Response{compat409Response(409, compat409Rejection), compat409Response(200, success)}}
				s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
				account := compat409Account(42, passthrough)
				res, err := s.Forward(ctx, c, account, body)
				require.NoError(t, err)
				require.NotNil(t, res)
				require.Equal(t, passthrough, c.GetBool("openai_passthrough"))
				require.Equal(t, 2, up.callCount)
				require.Contains(t, string(up.bodies[0]), "bad-msg")
				clean := up.bodies[1]
				require.NotContains(t, string(clean), "encrypted_content")
				require.Equal(t, "resp_parent", gjson.GetBytes(clean, "previous_response_id").Str)
				require.JSONEq(t, gjson.GetBytes(up.bodies[0], "input.0.content").Raw, gjson.GetBytes(clean, "input.0.content").Raw)
				require.Equal(t, "summary", gjson.GetBytes(clean, "input.1.summary.0.text").Str)
				require.Equal(t, "call_original", gjson.GetBytes(clean, "input.2.call_id").Str)
				require.Equal(t, "call_original", gjson.GetBytes(clean, "input.3.call_id").Str)
				require.Equal(t, "receipt", gjson.GetBytes(clean, "input.3.output").Str)
				for _, header := range []string{"Session-Id", "Session_id", "X-Codex-Turn-State", "Authorization"} {
					require.Equal(t, up.reqs[0].Header.Get(header), up.reqs[1].Header.Get(header))
				}
				require.Equal(t, up.reqs[0].URL.String(), up.reqs[1].URL.String())
				next := strings.Replace(string(body), `"content":"continue"`, `"content":"continue","encrypted_content":"new-cipher"`, 1)
				up.responses = append(up.responses, compat409Response(200, success))
				_, err = s.Forward(ctx, compat409Context(6, 7, "fixture-session"), account, []byte(next))
				require.NoError(t, err)
				require.Equal(t, 3, up.callCount)
				require.NotContains(t, string(up.bodies[2]), "bad-msg")
				require.Contains(t, string(up.bodies[2]), "new-cipher")
			})
		}
	}
}

func TestOpenAI409CiphertextScope(t *testing.T) {
	ctx := context.Background()
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	body := []byte(compat409Request)
	account := compat409Account(9, false)
	c := compat409Context(2, 3, "session-a")
	r := newOpenAI409Compat(ctx, c, account, body)
	_, ok := r.recover(s, ctx, c, account, compat409Response(409, ""), []byte(compat409Rejection), body, true)
	require.True(t, ok)
	require.NotContains(t, r.key, "session-a")
	digests := s.sessionInvalidEncryptedContentDigests(3, r.key)
	require.Contains(t, digests, openAIEncryptedContentDigest("bad-msg"))
	require.NotContains(t, digests, "bad-msg")
	for _, tc := range []struct {
		key, group, account int64
		session             string
	}{{1, 3, 9, "session-a"}, {2, 4, 9, "session-a"}, {2, 3, 10, "session-a"}, {2, 3, 9, "session-b"}, {2, 3, 9, ""}} {
		other := newOpenAI409Compat(ctx, compat409Context(tc.key, tc.group, tc.session), compat409Account(tc.account, false), body)
		require.Equal(t, body, other.filter(s, ctx, body))
	}
	c = compat409Context(2, 3, "")
	r = newOpenAI409Compat(ctx, c, account, body)
	require.Empty(t, r.key)
	_, ok = r.recover(s, ctx, c, account, compat409Response(409, ""), []byte(compat409Rejection), body, true)
	require.True(t, ok)
	require.Equal(t, body, newOpenAI409Compat(ctx, compat409Context(2, 3, ""), account, body).filter(s, ctx, body))
	delete(account.Extra, openAI409CompatExtra)
	require.Nil(t, newOpenAI409Compat(ctx, compat409Context(2, 3, "session-a"), account, body))
}

func TestOpenAI409CiphertextNoReplay(t *testing.T) {
	t.Run("restricted_key", func(t *testing.T) {
		c := compat409Context(4, 5, "session")
		getAPIKeyFromContext(c).AllowLongContext = false
		up := &httpUpstreamSequenceRecorder{}
		s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
		_, err := s.Forward(context.Background(), c, compat409Account(10, false), []byte(compat409Request))
		require.ErrorContains(t, err, APIKeyContextLengthExceededMessage)
		require.Zero(t, up.callCount)
	})
	for _, reason := range []string{"off", "ws", "compact", "compact_v2", "chat", "canceled", "downstream_canceled", "written", "incomplete", "opaque_only", "not_openai", "different_account", "already_used"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := compat409Context(4, 5, "session")
			s := &OpenAIGatewayService{cfg: &config.Config{}}
			a := compat409Account(10, false)
			body := []byte(compat409Request)
			switch reason {
			case "off":
				a.Extra[openAI409CompatExtra] = false
			case "ws":
				SetOpenAIClientTransport(c, OpenAIClientTransportWS)
			case "compact":
				c.Request.URL.Path = "/v1/responses/compact"
			case "compact_v2":
				MarkOpenAINativeCompactionV2(c)
			case "chat":
				c.Request.URL.Path = "/v1/chat/completions"
			case "canceled":
				cancel()
			case "downstream_canceled":
				c.Request = c.Request.WithContext(ctx)
				cancel()
				ctx = context.Background()
			case "written":
				c.Writer.WriteHeaderNow()
			case "opaque_only":
				body = []byte(`{"input":[{"type":"message","encrypted_content":"opaque"},{"type":"compaction","encrypted_content":"only"}]}`)
			case "not_openai":
				a.Platform = PlatformAnthropic
			case "already_used":
				c.Set(openAIHTTPEncryptedRetryUsed, true)
			}
			r := newOpenAI409Compat(ctx, c, a, body)
			if reason == "different_account" {
				a.ID++
			}
			got, retry := r.recover(s, ctx, c, a, compat409Response(409, ""), []byte(compat409Rejection), body, reason != "incomplete")
			require.False(t, retry)
			require.Equal(t, body, got)
			require.False(t, s.getOpenAIWSStateStore().HasAnySessionInvalidEncryptedContent())
		})
	}
}

func TestOpenAI409CiphertextSharedBudget(t *testing.T) {
	const bad400 = `{"error":{"code":"invalid_encrypted_content","message":"The encrypted content could not be verified.","param":"input[1].encrypted_content"}}`
	for _, first := range []int{400, 409} {
		for _, second := range []int{400, 409} {
			t.Run(fmt.Sprintf("%d-%d", first, second), func(t *testing.T) {
				rejection := func(n int) *http.Response {
					if n == 400 {
						return compat409Response(n, bad400)
					}
					return compat409Response(n, compat409Rejection)
				}
				up := &httpUpstreamSequenceRecorder{responses: []*http.Response{rejection(first), rejection(second), compat409Response(200, `{"id":"unexpected"}`)}}
				s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
				input := compat409Request
				if first == 400 {
					input = `{"model":"gpt-5.1","input":[{"type":"reasoning","encrypted_content":"only-cipher","summary":[]},{"type":"message","role":"user","content":"hello"}]}`
				}
				c := compat409Context(6, 7, "")
				_, err := s.Forward(context.Background(), c, compat409Account(1, false), []byte(input))
				require.Error(t, err)
				require.Equal(t, 2, up.callCount)
				require.True(t, c.GetBool(openAIHTTPEncryptedRetryUsed))
			})
		}
	}
}
