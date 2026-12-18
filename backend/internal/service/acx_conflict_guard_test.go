package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/stretchr/testify/require"
)

func TestOpenAI409JointGateway(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"http://172.17.0.1:18083"}
	account := compat409Account(42, false)
	account.Credentials["base_url"] = "http://172.17.0.1:18083/v1"
	r, err := http.NewRequest(http.MethodPost, "http://172.17.0.1:18083/v1/responses", nil)
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer fixture-only")
	r.Header.Set(acxRecoveryVersionHeader, "spoofed")
	r = applyOpenAIRecoveryHeaders(r, account, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	require.Equal(t, "1", r.Header.Get(acxRecoveryVersionHeader))
	require.NotEmpty(t, r.Header.Get(acxRecoveryDeadlineHeader))
	ctx := context.WithValue(context.Background(), acxScopeKey{}, acxScope{principal: "one"})
	body := []byte(`{"input":[{"role":"user","content":"inspect current state"}]}`)
	key := s.acxConflictKey(ctx, r, account, body)
	require.NotEmpty(t, key)
	resp := compat409Response(409, compat409Rejection)
	resp.Request = r
	c := compat409Context(6, 7, "branch")
	compat := newOpenAI409Compat(ctx, c, account, []byte(compat409Request))
	require.NotNil(t, compat)
	_, retry := compat.recover(s, ctx, c, account, resp, []byte(compat409Rejection), []byte(compat409Request), true)
	require.False(t, retry)
	rejection := []byte(`{"error":{"code":"continuation_context_unavailable","details":{"message":"conflicting_context_tool_call","recovery":{"version":1,"execution":"not_started","remaining_ms":30000,"automatic_retry_exhausted":true,"replay_safe":false}}}}`)
	f := s.acxFinalFailure(nil, account, resp, rejection, true)
	require.NotNil(t, f)
	require.NotNil(t, f.Recovery)
	f.Recovery.Execution = "possibly_started"
	s.acxCaps.noteConflict(key, resp, f)
	require.Nil(t, s.acxCaps.recentConflict(key))
	f.Recovery.Execution = "not_started"
	s.acxCaps.noteConflict(key, resp, f)
	stop := s.acxCaps.recentConflict(key)
	require.NotNil(t, stop)
	require.True(t, stop.RecoveryReplayDenied)
	require.Empty(t, stop.ResponseBody)
	require.Equal(t, 409, stop.ClientStatusCode)
	status, code, _, ok := stop.ACXRecoveryClientResponse()
	require.True(t, ok)
	require.Equal(t, 409, status)
	require.Equal(t, "continuation_context_unavailable", code)
	require.Empty(t, s.acxConflictKey(context.Background(), r, account, body))
	require.NotEqual(t, key, s.acxConflictKey(context.WithValue(ctx, acxScopeKey{}, acxScope{principal: "two"}), r, account, body))
	require.NotEqual(t, key, s.acxConflictKey(ctx, r, account, append(body, ' ')))
	account.ID++
	require.NotEqual(t, key, s.acxConflictKey(ctx, r, account, body))
	r.Host = "other.example"
	require.Empty(t, s.acxConflictKey(ctx, r, account, body))
	require.Empty(t, applyOpenAIRecoveryHeaders(r, account, time.Now(), s.cfg.Gateway.ACXRecoveryOrigins...).Header.Get(acxRecoveryVersionHeader))
	for i := 0; i < 4095; i++ {
		s.acxCaps.conflicts[fmt.Sprint(i)] = time.Now().Add(time.Minute)
	}
	s.acxCaps.noteConflict("overflow", resp, f)
	require.NotNil(t, s.acxCaps.recentConflict(key))
	require.Nil(t, s.acxCaps.recentConflict("overflow"))
	s.acxCaps.conflicts["1"] = time.Now().Add(-time.Second)
	s.acxCaps.noteConflict("other", resp, f)
	require.NotNil(t, s.acxCaps.recentConflict("other"))
	s.acxCaps.conflicts[key] = time.Now().Add(-time.Second)
	require.Nil(t, s.acxCaps.recentConflict(key))
}

const jointStop = `{"error":{"code":"continuation_context_unavailable","details":{"message":"conflicting_context_tool_call","retryable":false,"recovery":{"version":1,"execution":"not_started","remaining_ms":3500,"automatic_retry_exhausted":true,"replay_safe":false}}}}`

func TestJointRouteDenialIsNotAToolConflict(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
	a := compat409Account(42, false)
	r, err := http.NewRequest(http.MethodPost, "https://fixture.example/v1/responses", nil)
	require.NoError(t, err)
	r = applyOpenAIRecoveryHeaders(r, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	raw := strings.Replace(jointStop, `"retryable":false`, `"phase":"pre_dispatch","owner_reason":"owner_route_unavailable","reason":"conflicting_context_tool_call","clarification_required":"tool","retryable":false`, 1)
	resp := compat409Response(409, raw)
	resp.Request = r
	f := s.acxFinalFailure(nil, a, resp, []byte(raw), true)
	require.NotNil(t, f)
	require.Empty(t, f.HistoryClarification)
	require.Contains(t, f.ClientMessage, "线路")
	require.True(t, f.RecoveryReplayDenied)
	s.acxCaps.noteConflict("moved", resp, f)
	require.Nil(t, s.acxCaps.recentConflict("moved"))
	uncertain := strings.Replace(raw, "not_started", "possibly_started", 1)
	require.NotContains(t, s.acxFinalFailure(nil, a, resp, []byte(uncertain), true).ClientMessage, "本次未执行")
}

func TestOpenAI409JointHTTP(t *testing.T) {
	for _, pass := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, tc := range []struct {
				status    int
				code, raw string
			}{
				{400, "invalid_encrypted_content", `{"error":{"code":"invalid_encrypted_content","message":"private-cipher","details":{"retryable":false}}}`},
				{400, "upstream_400", `{"error":{"code":"upstream_400","message":"invalid_encrypted_content: private-cipher"}}`},
				{409, "continuation_context_unavailable", compat409Rejection},
				{409, "continuation_context_unavailable", jointStop},
			} {
				t.Run(fmt.Sprintf("passthrough=%t/stream=%t/%s", pass, stream, tc.code), func(t *testing.T) {
					a := compat409Account(42, pass)
					up := &httpUpstreamSequenceRecorder{}
					s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
					s.cfg.JWT.Secret = strings.Repeat("fixture", 8)
					s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
					run := func(session, branch, txt string) {
						c := compat409Context(6, 7, session)
						c.Request.Header.Set("X-Codex-Thread-Id", branch)
						key := getAPIKeyFromContext(c)
						key.UserID = 2
						identify := s.WithACXProgress
						if !stream {
							identify = s.WithACXConflictIdentity
						}
						ctx := identify(requesttiming.With(context.Background(), requesttiming.New(time.Now(), 0)), c.Request.Header, key, "gpt-5.1")
						c.Request = c.Request.WithContext(ctx)
						body := []byte(fmt.Sprintf(`{"model":"gpt-5.1","stream":%t,"input":[{"type":"message","role":"assistant","content":"confirmed","encrypted_content":"old"},{"type":"reasoning","summary":[],"encrypted_content":"opaque"},{"type":"message","role":"user","content":"%s"}]}`, stream, txt))
						up.responses = append(up.responses, compat409Response(tc.status, tc.raw))
						_, err := s.Forward(ctx, c, a, body)
						var failure *UpstreamFailoverError
						require.ErrorAs(t, err, &failure)
						status, code, msg, ok := failure.ACXRecoveryClientResponse()
						require.True(t, ok)
						require.Equal(t, tc.status, status)
						require.Equal(t, tc.code, code)
						require.NotContains(t, msg, "private-cipher")
						require.True(t, failure.RecoveryReplayDenied)
						require.Equal(t, NextAccountStop, failure.NextAccountAction)
						require.Equal(t, pass, c.GetBool("openai_passthrough"))
					}
					run("session", "branch", "continue")
					require.Equal(t, 1, up.callCount)
					require.Equal(t, "1", up.reqs[0].Header.Get(acxRecoveryVersionHeader))
					run("session", "branch", "continue")
					if tc.raw == jointStop {
						require.Equal(t, 1, up.callCount)
						run("session", "branch", "revised")
						run("session", "fork", "continue")
						run("", "fork", "continue")
						run("", "fork", "continue")
						require.Equal(t, 5, up.callCount)
					} else {
						require.Equal(t, 2, up.callCount)
					}
				})
			}
		}
	}
}

func TestOpenAI409NotifyClassification(t *testing.T) {
	raw := []byte(`{"input":[{"type":"custom_tool_call","name":"exec","call_id":"x","input":"notify(dynamic)"},{"type":"custom_tool_call_output","call_id":"x","output":"Script completed\nWall time 1.0 seconds\nOutput:\nok"},{"type":"custom_tool_call_output","name":"exec","call_id":"x","output":[{"type":"input_text","text":"progress"}]}]}`)
	after, shape := inspectToolEcho(raw, true)
	require.Equal(t, 1, shape.NotificationCandidates)
	require.Zero(t, shape.Removed)
	require.Equal(t, raw, after)
	for _, tc := range []struct {
		value   string
		removed int
	}{
		{`"ok"`, 1},
		{`"ok","id":"provider"`, 0},
		{`"ok","status":"pending"`, 0},
		{`"different"`, 0},
	} {
		pair := []byte(`{"input":[{"type":"custom_tool_call","name":"exec","call_id":"x","input":"task"},{"type":"custom_tool_call_output","call_id":"x","output":[{"type":"input_text","text":"ok"}]},{"type":"custom_tool_call_output","name":"exec","call_id":"x","output":` + tc.value + `}]}`)
		got, d := inspectToolEcho(pair, true)
		require.Equal(t, tc.removed, d.Removed)
		if tc.removed == 0 {
			require.Equal(t, pair, got)
		} else {
			require.Contains(t, string(got), `"text":"ok"`)
		}
	}
}

func TestOpenAI409JointIdentity(t *testing.T) {
	s, a, k := ms74Fixture()
	r, err := http.NewRequest("POST", "http://acx.local:29007/v1/responses", nil)
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer fixture")
	r.Header.Set(acxRecoveryVersionHeader, "1")
	r.Header.Set("Session-Id", "session")
	ctx := requesttiming.With(context.Background(), requesttiming.New(time.Now(), 0))
	key := func() string {
		return s.acxConflictKey(s.WithACXProgress(ctx, r.Header, k, "model"), r, a, []byte(`{"input":"continue"}`))
	}
	base := key()
	require.NotEmpty(t, base)
	for _, id := range []*int64{&k.UserID, &k.ID, k.GroupID, &a.ID} {
		*id++
		require.NotEmpty(t, key())
		require.NotEqual(t, base, key())
		*id--
	}
	for _, h := range []string{"X-Codex-Thread-Id", "X-Codex-Turn-State", "X-ACX-Progress-Parent"} {
		r.Header.Set(h, "new")
		require.NotEqual(t, base, key())
		r.Header.Del(h)
	}
	r.Header.Set("Session_id", "ambiguous")
	require.Empty(t, key())
	r.Header.Del("Session_id")
	r.Header.Del(acxRecoveryVersionHeader)
	require.Empty(t, key())
}
