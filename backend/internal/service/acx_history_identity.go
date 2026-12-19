package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// Only explicit client identities can name a history. Never derive one from
// prompt text, a request ID, or a shared upstream account. The optional
// progress protocol keeps its original session-header-only contract.
func (s *OpenAIGatewayService) WithACXHistoryIdentity(ctx context.Context, h http.Header, key *APIKey, model string, body []byte, stream bool) context.Context {
	session, sessionOK := oneIdentity(h, "Session-Id", "Session_id")
	conversation, conversationOK := oneIdentity(h, "Conversation-Id", "Conversation_id")
	thread, threadOK := oneIdentity(h, "X-Codex-Thread-Id", "Thread-Id", "Thread_id")
	if !sessionOK || !conversationOK || !threadOK ||
		!utf8.ValidString(session+conversation+thread) || len(body) > 16<<20 {
		return ctx
	}
	// Desktop may send the branch only in client_metadata. A conflicting
	// thread or an auxiliary task must not inherit the main thread's history.
	branch := thread
	merge := func(id string) bool {
		if id == "" || len(id) > 256 || !utf8.ValidString(id) || strings.TrimSpace(id) != id ||
			strings.ContainsAny(id, ",\x00\r\n") || branch != "" && branch != id {
			return false
		}
		branch = id
		return true
	}
	meta := gjson.Result{}
	if openAIWSMayContainClientMetadata(body) {
		root := parseRawJSONView(body)
		if hasDuplicateJSONObjectKeys(root) {
			return ctx
		}
		meta = root.Get("client_metadata")
		if meta.Exists() && meta.Type != gjson.Null && (!meta.IsObject() || len(meta.Raw) > 64<<10 || hasDuplicateJSONObjectKeys(meta)) {
			return ctx
		}
		if id := meta.Get("thread_id"); id.Exists() && (id.Type != gjson.String || !merge(id.Str)) {
			return ctx
		}
	}
	turns := h.Values(openAIWSTurnMetadataHeader)
	if len(turns) > 1 {
		return ctx
	}
	if v := meta.Get(openAIWSTurnMetadataHeader); v.Exists() {
		if v.Type != gjson.String {
			return ctx
		}
		turns = append(append([]string(nil), turns...), v.Str)
	}
	for _, raw := range turns {
		if len(raw) > 8192 || !utf8.ValidString(raw) || !openAIEncryptedJSONUnambiguous([]byte(raw)) {
			return ctx
		}
		t := gjson.Parse(raw)
		if !t.IsObject() {
			return ctx
		}
		if kind := t.Get("request_kind"); kind.Exists() && (kind.Type != gjson.String || kind.Str != "turn") {
			return ctx
		}
		if id := t.Get("thread_id"); id.Exists() && (id.Type != gjson.String || !merge(id.Str)) {
			return ctx
		}
	}
	if (h.Get(openAISubagentHeader) != "" || meta.Get(openAISubagentHeader).Exists()) && branch == "" {
		return ctx
	}
	// A Codex desktop client may have no session header after a proxy drops
	// underscore names. Accept only a unique explicit UUID thread, never a
	// prompt key, window, parent or implicit fallback. This scope is private
	// to history evidence; it is not a provider session or progress lease.
	if session == "" && conversation == "" {
		id, e := uuid.Parse(branch)
		if e != nil || id.String() != branch || (id.Version() != 7 && id.Version() != 4) || id.Variant() != uuid.RFC4122 ||
			h.Get(openAISubagentHeader) != "" || meta.Get(openAISubagentHeader).Exists() || h.Get(codexParentThreadIDHeader) != "" ||
			meta.Get("parent_thread_id").Exists() || meta.Get("subagent_kind").Exists() || len(body) == 0 || !gjson.ValidBytes(body) ||
			!parseRawJSONView(body).IsObject() || hasDuplicateJSONObjectKeys(parseRawJSONView(body)) {
			return ctx
		}
		for _, raw := range turns {
			t := gjson.Parse(raw)
			if t.Get("subagent_kind").Exists() || t.Get("parent_thread_id").Exists() {
				return ctx
			}
		}
		scoped := h.Clone()
		if scoped == nil {
			scoped = make(http.Header)
		}
		scoped.Set("Session-Id", branch)
		scoped.Set("Thread-Id", branch)
		base := s.WithACXProgress(ctx, scoped, key, model)
		bound, _ := base.Value(acxScopeKey{}).(acxScope)
		if bound.principal == "" {
			return ctx
		}
		if !gjson.GetBytes(body, "prompt_cache_key").Exists() && !gjson.GetBytes(body, "previous_response_id").Exists() && !gjson.GetBytes(body, "conversation").Exists() {
			base = context.WithValue(base, acxAliasIdentityKey{}, true)
		}
		scope, _ := json.Marshal([]any{"explicit-thread-only/v1", branch, stream})
		return context.WithValue(base, acxScopeKey{}, acxScope{principal: keyedACX(bound.principal, string(scope))})
	}
	// The ordinary OpenAI allowlist forwards underscore IDs only. Preserve
	// the fact that an explicit hyphenated ID would otherwise be lost. Never
	// derive affinity from the prompt, or override an existing cache owner.
	if (h.Get("Session-Id") != "" || h.Get("Conversation-Id") != "") &&
		h.Get("Session_id") == "" && h.Get("Conversation_id") == "" &&
		!gjson.GetBytes(body, "prompt_cache_key").Exists() &&
		!gjson.GetBytes(body, "previous_response_id").Exists() && !gjson.GetBytes(body, "conversation").Exists() {
		ctx = context.WithValue(ctx, acxAliasIdentityKey{}, true)
	}
	if session != "" && (conversation == "" || conversation == session) && branch == thread {
		if stream {
			return s.WithACXProgress(ctx, h, key, model)
		}
		return s.WithACXConflictIdentity(ctx, h, key, model)
	}
	// Use a private copy for scope derivation only. Do not manufacture
	// outgoing client session headers or progress heads.
	scoped := h.Clone()
	if session == "" {
		scoped.Set("Session-Id", conversation)
	}
	if thread == "" && branch != "" {
		scoped.Set("Thread-Id", branch)
	}
	base := s.WithACXProgress(ctx, scoped, key, model)
	bound, _ := base.Value(acxScopeKey{}).(acxScope)
	if bound.principal == "" {
		return ctx
	}
	extra, _ := json.Marshal([]any{"history-only/v1", session, conversation, branch, stream})
	return context.WithValue(base, acxScopeKey{}, acxScope{principal: keyedACX(bound.principal, string(extra))})
}
