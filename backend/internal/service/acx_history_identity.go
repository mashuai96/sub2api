package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

// Only explicit client identities can name a history. Never derive one from
// prompt text, a request ID, or a shared upstream account. The optional
// progress protocol keeps its original session-header-only contract.
func (s *OpenAIGatewayService) WithACXHistoryIdentity(ctx context.Context, h http.Header, key *APIKey, model string, body []byte, stream bool) context.Context {
	session, sessionOK := oneIdentity(h, "Session-Id", "Session_id")
	conversation, conversationOK := oneIdentity(h, "Conversation-Id", "Conversation_id")
	thread, threadOK := oneIdentity(h, "X-Codex-Thread-Id", "Thread-Id", "Thread_id")
	if !sessionOK || !conversationOK || !threadOK || session == "" && conversation == "" ||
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
	bound, _ := s.WithACXProgress(ctx, scoped, key, model).Value(acxScopeKey{}).(acxScope)
	if bound.principal == "" {
		return ctx
	}
	extra, _ := json.Marshal([]any{"history-only/v1", session, conversation, branch, stream})
	return context.WithValue(ctx, acxScopeKey{}, acxScope{principal: keyedACX(bound.principal, string(extra))})
}
