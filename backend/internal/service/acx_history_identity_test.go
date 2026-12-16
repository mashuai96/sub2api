//go:build unit

package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/stretchr/testify/require"
)

func TestOpenAI409History85Identity(t *testing.T) {
	s, a, k := ms74Fixture()
	ctx := requesttiming.With(context.Background(), requesttiming.New(time.Now(), 0))
	scope := func(h http.Header, body string, stream bool) acxScope {
		v, _ := s.WithACXHistoryIdentity(ctx, h, k, "text", []byte(body), stream).Value(acxScopeKey{}).(acxScope)
		return v
	}
	h := http.Header{"Conversation-Id": {"convo"}}
	first := scope(h, `{}`, true)
	require.NotEmpty(t, first.principal)
	require.Nil(t, first.collector)
	require.Equal(t, first, scope(http.Header{"Conversation_id": {"convo"}}, `{}`, true))
	require.NotEqual(t, first, scope(h, `{}`, false))
	require.NotEqual(t, first, scope(h, `{"client_metadata":{"thread_id":"child"}}`, true))
	ka := *k
	ka.UserID++
	require.NotEqual(t, first, s.WithACXHistoryIdentity(ctx, h, &ka, "text", []byte(`{}`), true).Value(acxScopeKey{}))
	require.Empty(t, h.Get("Session-Id"))
	h.Set("Conversation_id", "other")
	require.Empty(t, scope(h, `{}`, true).principal)
	h = http.Header{"Session-Id": {"convo"}}
	legacy := s.WithACXProgress(ctx, h, k, "text").Value(acxScopeKey{}).(acxScope)
	require.Equal(t, legacy, scope(h, `{}`, true))
	require.NotEqual(t, first, legacy)
	h.Set("Thread-Id", "branch")
	for _, body := range []string{
		`{"client_metadata":{"thread_id":"other"}}`,
		`{"client_metadata":{"thread_id":"branch","thread\u005fid":"other"}}`,
		`{"client_metadata":{"thread_id":"branch"},"client_metadata":{}}`,
		`{"client_metadata":{"x-codex-turn-metadata":"{\"thread_id\":\"other\"}"}}`,
		`{"client_metadata":{"x-codex-turn-metadata":"{\"request_kind\":\"memory\"}"}}`,
	} {
		require.Empty(t, scope(h, body, true).principal, body)
	}
	h.Del("Thread-Id")
	h.Set("X-Codex-Turn-Metadata", `{"thread_id":"branch","request_kind":"turn"}`)
	branch := scope(h, `{}`, true)
	require.NotEmpty(t, branch.principal)
	require.NotEqual(t, legacy, branch)
	require.Nil(t, branch.collector)
	require.Empty(t, scope(nil, `{"prompt_cache_key":"convo"}`, true).principal)
	r, err := http.NewRequestWithContext(s.WithACXHistoryIdentity(ctx, h, k, "text", []byte(`{}`), true), "POST", "http://acx.local:29007/v1/responses", strings.NewReader(`{}`))
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer test-secret")
	r = applyOpenAIRecoveryHeaders(r, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
	s.acxCaps.set(keyedACX("test-secret", "http://acx.local:29007\n"+a.GetBaseURL()), true)
	finish := s.prepareACXProgress(r, a)
	require.Len(t, r.Header.Get("X-ACX-History-Scope"), 64)
	require.Empty(t, r.Header.Get("X-ACX-Progress-Proof"))
	require.Empty(t, s.cache.(*ms74Heads).lease)
	finish(nil, nil)
	t.Setenv("SUBMS_ACX_PROGRESS", "off")
	require.Empty(t, scope(h, `{}`, true).principal)
}
