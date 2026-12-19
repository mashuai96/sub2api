package service

import (
	"context"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJointSchedulerNoReplay(t *testing.T) {
	for _, pass := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, code := range []string{"scheduler_queue_full", "account_selection_timeout"} {
				t.Run(fmt.Sprintf("pass=%t/stream=%t/%s", pass, stream, code), func(t *testing.T) {
					a := compat409Account(42, pass)
					raw := fmt.Sprintf(`{"error":{"code":"service_unavailable","details":{"scope":"gateway","phase":"pre_dispatch","reason":"%s","recovery":{"version":1,"execution":"not_started","replay_safe":false,"automatic_retry_exhausted":false,"remaining_ms":12000}}}}`, code)
					resp := compat409Response(503, raw)
					resp.Header.Set("Retry-After", "3")
					up := &httpUpstreamSequenceRecorder{responses: []*http.Response{resp}}
					s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
					s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
					c := compat409Context(6, 7, "same")
					_, err := s.Forward(c.Request.Context(), c, a, []byte(fmt.Sprintf(`{"model":"gpt-5.1","stream":%t,"input":[{"role":"user","content":"ok"}]}`, stream)))
					var f *UpstreamFailoverError
					require.ErrorAs(t, err, &f)
					require.Equal(t, 1, up.callCount)
					require.Equal(t, code, f.ClientErrorCode)
					require.Equal(t, 503, f.ClientStatusCode)
					require.Equal(t, "3", f.ResponseHeaders.Get("Retry-After"))
					require.True(t, f.RecoveryReplayDenied)
					require.False(t, f.RetryableOnSameAccount)
					require.Equal(t, NextAccountStop, f.NextAccountAction)
					require.False(t, f.ShouldReportAccountScheduleFailure())
					resp.Request = up.reqs[0]
					require.Nil(t, s.acxFinalFailure(nil, a, resp, []byte(strings.Replace(raw, "pre_dispatch", "unknown", 1)), true))
					require.Nil(t, s.acxFinalFailure(nil, a, resp, []byte(raw), false))
					resp.Request.Header.Del(acxRecoveryVersionHeader)
					require.Nil(t, s.acxFinalFailure(nil, a, resp, []byte(raw), true))
				})
			}
		}
	}
}
func TestJointWithdrawnRoute(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
	a := compat409Account(42, false)
	req, _ := http.NewRequest("POST", "https://fixture.example/v1/responses", nil)
	resp := compat409Response(409, jointStop)
	resp.Request = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	raw := strings.Replace(jointStop, `"retryable":false`, `"owner_reason":"owner_route_unavailable","membership_state":"group_absent","retryable":false`, 1)
	f := s.acxFinalFailure(nil, a, resp, []byte(raw), true)
	require.Contains(t, f.ClientMessage, "已不在授权分组")
	require.Empty(t, f.HistoryClarification)
	s.acxCaps.noteConflict("test", resp, f)
	require.Nil(t, s.acxCaps.recentConflict("test"))
	newer := strings.Replace(raw, "owner_route_unavailable", "owner_not_authorized", 1)
	f = s.acxFinalFailure(nil, a, resp, []byte(newer), true)
	require.Empty(t, f.HistoryClarification)
	require.Contains(t, f.ClientMessage, "已不在授权分组")
	s.acxCaps.noteConflict("updated", resp, f)
	require.Nil(t, s.acxCaps.recentConflict("updated"))
	require.NotContains(t, s.acxFinalFailure(nil, a, resp, []byte(strings.Replace(raw, "not_started", "unknown", 1)), true).ClientMessage, "本次未执行")
}

func TestJointMemoryRetry(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
	a := compat409Account(42, false)
	req, _ := http.NewRequest("POST", "https://fixture.example/v1/responses", nil)
	raw := `{"error":{"code":"service_unavailable","message":"Server request memory capacity is temporarily exhausted; retry later","details":{"reason":"request_memory_capacity","scope":"gateway","retry_after_seconds":1}}}`
	for _, mode := range []string{"ok", "written", "cancelled", "untrusted", "ambiguous"} {
		c := compat409Context(6, 7, "memory")
		resp := compat409Response(503, raw)
		resp.Request = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
		resp.Header.Set("Retry-After", "1")
		sample := raw
		switch mode {
		case "written":
			c.Writer.WriteHeaderNow()
		case "untrusted":
			resp.Request.Header.Del(acxRecoveryVersionHeader)
		case "cancelled":
			ctx, cancel := context.WithCancel(c.Request.Context())
			cancel()
			c.Request = c.Request.WithContext(ctx)
		case "ambiguous":
			sample = strings.Replace(raw, `"scope"`, `"recovery":{"version":1,"execution":"unknown","replay_safe":true,"remaining_ms":2000,"automatic_retry_exhausted":false},"scope"`, 1)
		}
		f := s.acxFinalFailure(c, a, resp, []byte(sample), true)
		require.NotNil(t, f)
		ConstrainOpenAIRecovery(c, f)
		require.Equal(t, mode != "ok", f.RecoveryReplayDenied, mode)
		if mode == "ok" {
			require.Greater(t, f.SameAccountRetryDelay, time.Second)
			require.Equal(t, 1, f.SameAccountRetryMax)
		}
	}
}

func TestJointExplicitThreadOnly(t *testing.T) {
	s, a, k := ms74Fixture()
	const branch = "01930000-0000-7000-8000-000000000099"
	ctx := requesttiming.With(context.Background(), requesttiming.New(time.Now(), 0))
	get := func(h http.Header, body string) acxScope {
		v, _ := s.WithACXHistoryIdentity(ctx, h, k, "text", []byte(body), true).Value(acxScopeKey{}).(acxScope)
		return v
	}
	h := http.Header{"Thread-Id": {branch}}
	first := get(h, "{}")
	require.NotEmpty(t, first.principal)
	require.Nil(t, first.collector)
	require.Equal(t, first, get(nil, `{"client_metadata":{"thread_id":"`+branch+`"}}`))
	require.Equal(t, first, get(http.Header{"X-Codex-Turn-Metadata": {`{"thread_id":"` + branch + `","request_kind":"turn"}`}}, "{}"))
	require.Empty(t, h.Get("Session-Id"))
	require.NotEqual(t, first, get(http.Header{"Session-Id": {branch}}, "{}"))
	require.NotEqual(t, first, get(http.Header{"Thread-Id": {"01930000-0000-7000-8000-000000000098"}}, "{}"))
	k.ID++
	require.NotEqual(t, first, get(h, "{}"))
	k.ID--
	require.Empty(t, get(http.Header{"Thread-Id": {"default"}}, "{}").principal)
	require.Empty(t, get(h, `{"client_metadata":{"thread_id":"different"}}`).principal)
	require.Empty(t, get(h, `{"client_metadata":{"thread_id":"`+branch+`","thread_id":"same"}}`).principal)
	require.Empty(t, get(http.Header{"Thread-Id": {branch}, "X-Codex-Turn-Metadata": {`{"request_kind":"memory"}`}}, "{}").principal)
	require.Empty(t, get(http.Header{"Thread-Id": {branch}, "X-Openai-Subagent": {"review"}}, "{}").principal)
	r, _ := http.NewRequestWithContext(s.WithACXHistoryIdentity(ctx, h, k, "text", []byte("{}"), true), "POST", "http://acx.local:29007/v1/responses", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer fixture")
	r = applyOpenAIRecoveryHeaders(r, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	finish := s.prepareACXProgress(r, a)
	require.Len(t, r.Header.Get("X-ACX-History-Scope"), 64)
	require.Len(t, r.Header.Get(acxLocalAffinity), 64)
	require.Empty(t, r.Header.Get("X-ACX-Progress-Proof"))
	require.Empty(t, r.Header.Get("Session-Id"))
	finish(nil, nil)
}

func TestJointToolEvidenceNotice(t *testing.T) {
	s := &OpenAIGatewayService{cfg: &config.Config{}}
	s.cfg.Gateway.ACXRecoveryOrigins = []string{"https://fixture.example"}
	a := compat409Account(42, false)
	req, _ := http.NewRequest("POST", "https://fixture.example/v1/responses", nil)
	for reason, want := range map[string]string{"custom_proof_missing": "缺少", "exec_proof_mismatch": "不一致", "dependent_task": "无法确定", "private-unknown": "无法核实"} {
		raw := strings.Replace(clarification83, `"clarification_required":"task"`, `"owner_reason":"owner_quota_exhausted","projection_refusal":"`+reason+`","clarification_required":"tool"`, 1)
		resp := compat409Response(409, raw)
		resp.Request = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
		f := s.acxFinalFailure(nil, a, resp, []byte(raw), true)
		require.Equal(t, "tool", f.HistoryClarification)
		msg := clarificationText(f.HistoryClarification, f)
		require.Contains(t, msg, want)
		require.Contains(t, msg, "未计费")
		require.NotContains(t, msg, reason)
		s.acxCaps.noteConflict("proof", resp, f)
		require.Nil(t, s.acxCaps.recentConflict("proof"))
	}
}
func TestJointReceiptEscapes(t *testing.T) {
	raw := []byte(`{"input":[{"type":"custom_tool_call","name":"exec","call_id":"k","input":"synthetic"},{"type":"custom_tool_call_output","call_id":"k","output":"abc<ok>"},{"type":"custom_tool_call_output","call_id":"k","output":[{"type":"input_text","text":"abc\u003cok\u003e"}]}]}`)
	next, shape := inspectToolEcho(raw, true)
	require.Equal(t, 1, shape.Removed)
	require.Equal(t, "abc<ok>", gjson.GetBytes(next, "input.1.output").Str)
	for _, target := range []string{"abc", "other", "abc<ok> ", "abc<ok>\\n", "abc\\ud800"} {
		changed := []byte(strings.Replace(string(raw), `abc\u003cok\u003e`, target, 1))
		result, s := inspectToolEcho(changed, true)
		require.Zero(t, s.Removed)
		require.Equal(t, changed, result)
	}
}

func TestJointChatLimit(t *testing.T) {
	t.Setenv("SUBMS_CHAT_COMPLETION_TOKEN_ROUTES", "42:gpt-6.3-astra")
	a := compat409Account(42, true)
	body := []byte(`{"max_tokens":15,"tools":[{"name":"max_tokens"}],"messages":[{"content":"max_tokens"}]}`)
	out, err := normalizeChatCompletionLimit(a, "gpt-6.3-astra", body)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(out, "max_tokens").Exists())
	require.Equal(t, "15", gjson.GetBytes(out, "max_completion_tokens").Raw)
	require.Equal(t, "max_tokens", gjson.GetBytes(out, "tools.0.name").String())
	for _, in := range []string{`{"max_tokens":-1}`, `{"max_tokens":1.2}`, `{"max_tokens":1,"max_tokens":2}`, `{"max_tokens":1,"max_completion_tokens":2}`, `{"max_tokens":"15"}`} {
		_, e := normalizeChatCompletionLimit(a, "gpt-6.3-astra", []byte(in))
		require.Error(t, e)
	}
	unmodified, e := normalizeChatCompletionLimit(a, "another", body)
	require.NoError(t, e)
	require.Equal(t, body, unmodified)
	a.ID++
	unmodified, e = normalizeChatCompletionLimit(a, "gpt-6.3-astra", body)
	require.NoError(t, e)
	require.Equal(t, body, unmodified)
	a.Extra = map[string]any{"openai_responses_mode": "force_chat_completions", "openai_responses_supported": true}
	ctx := WithOpenAIChatToolSelection(context.Background(), []byte(`{"tools":[{"type":"function"}]}`))
	require.True(t, chatToolProtocolMismatch(ctx, a, "gpt-6.2-sol", OpenAIEndpointCapabilityChatCompletions))
	require.False(t, chatToolProtocolMismatch(context.Background(), a, "gpt-6.2-sol", OpenAIEndpointCapabilityChatCompletions))
	a.Extra["openai_responses_mode"] = "force_responses"
	require.False(t, chatToolProtocolMismatch(ctx, a, "gpt-6.2-sol", OpenAIEndpointCapabilityChatCompletions))
}
func TestJointHalfOpenAndAudit(t *testing.T) {
	now := time.Now()
	state := newOpenAIAccountModelTransientState(5)
	state.recordFailure(42, "model", now, 12*time.Second)
	require.True(t, state.isBlocked(42, "model", now.Add(11*time.Second)))
	var wg sync.WaitGroup
	var allowed, warnings atomic.Int32
	var warning auditWarningWindow
	var digest [32]byte
	gate := make(chan struct{})
	for i := 0; i < 128; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if state.admitProbe(42, "model", make(chan struct{}), now.Add(time.Minute)) {
				allowed.Add(1)
			}
			if _, ok := warning.observe(digest, now); ok {
				warnings.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), allowed.Load())
	require.Equal(t, int32(1), warnings.Load())
	require.True(t, state.admitProbe(42, "unaffected", gate, now.Add(time.Minute)))
	state.recordSuccess(42, "model")
	require.True(t, state.admitProbe(42, "model", gate, now.Add(time.Minute)))
	count, ok := warning.observe(digest, now.Add(5*time.Minute))
	require.True(t, ok)
	require.Equal(t, uint64(128), count)
	digest[0] = 1
	_, ok = warning.observe(digest, now.Add(5*time.Minute))
	require.True(t, ok)
}
