package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

const openAI409CompatExtra = "openai_encrypted_content_409_compat"
const openAIHTTPEncryptedRetryUsed = "openai_http_encrypted_retry_used"

func matchesOpenAI409Ciphertext(status int, rejection []byte) bool {
	if status != http.StatusConflict || !utf8.Valid(rejection) || !openAIEncryptedJSONUnambiguous(rejection) {
		return false
	}
	e := gjson.GetBytes(rejection, "error")
	d := e.Get("details")
	item := d.Get("item")
	return e.IsObject() && d.IsObject() && item.IsObject() &&
		e.Get("code").Str == "continuation_context_unavailable" &&
		d.Get("message").Str == "continuation_nonportable_history" &&
		d.Get("recovery.execution").Str == "not_started" &&
		item.Get("type").Str == "message" && item.Get("readable").Type == gjson.True &&
		item.Get("opaque_field").Str == "encrypted_content" && item.Get("predicate").Str == "history_still_opaque"
}

// Keep the original bytes for tools and all unrelated input items. A 409 may
// only initiate recovery when we actually found a readable encrypted message.
func cleanOpenAI409Ciphertext(body []byte, known map[string]struct{}) ([]byte, []string) {
	if !bytes.Contains(body, []byte("encrypted_content")) && !bytes.Contains(body, []byte(`\u`)) {
		return body, nil
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() || !utf8.Valid(body) || !openAIEncryptedJSONUnambiguous(body) {
		return body, nil
	}
	var items [][]byte
	var digests []string
	message := false
	for _, item := range input.Array() {
		raw := json.RawMessage(item.Raw)
		encrypted := item.Get("encrypted_content")
		if encrypted.Type != gjson.String || strings.TrimSpace(encrypted.Str) == "" {
			items = append(items, raw)
			continue
		}
		digest := openAIEncryptedContentDigest(encrypted.Str)
		if _, hit := known[digest]; known != nil && !hit {
			items = append(items, raw)
			continue
		}
		switch item.Get("type").Str {
		case "message":
			if !openAI409ReadableText(item.Get("content")) {
				items = append(items, raw)
				continue
			}
			clean, err := sjson.DeleteBytes(raw, "encrypted_content")
			if err != nil || gjson.GetBytes(clean, "encrypted_content").Exists() {
				return body, nil
			}
			message = true
			items = append(items, clean)
		case "reasoning", "compaction", "compaction_summary":
			var decoded map[string]any
			if decodeOpenAIJSONUseNumber(raw, &decoded) != nil {
				return body, nil
			}
			clean, changed, keep := sanitizeEncryptedReasoningInputItem(decoded)
			if !changed {
				items = append(items, raw)
				continue
			}
			if keep {
				encoded, err := json.Marshal(clean)
				if err != nil {
					return body, nil
				}
				items = append(items, encoded)
			}
		default:
			items = append(items, raw)
			continue
		}
		digests = append(digests, digest)
	}
	if len(items) == 0 || len(digests) == 0 || (known == nil && !message) {
		return body, nil
	}
	next, err := sjson.SetRawBytes(body, "input", append(append([]byte{'['}, bytes.Join(items, []byte(","))...), ']'))
	if err != nil || !gjson.ValidBytes(next) {
		return body, nil
	}
	return next, digests
}

type openAI409Compat struct {
	accountID, groupID int64
	key                string
	retried            bool
}

func newOpenAI409Compat(ctx context.Context, c *gin.Context, account *Account, body []byte) *openAI409Compat {
	if account == nil || account.Platform != PlatformOpenAI || account.Extra[openAI409CompatExtra] != true ||
		c == nil || c.Request == nil || c.Request.URL == nil || c.Request.Method != http.MethodPost ||
		!strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") ||
		GetOpenAIClientTransport(c) == OpenAIClientTransportWS || isOpenAIResponsesCompactPath(c) ||
		isOpenAINativeCompactionV2(c) || HasCompactionTriggerInInput(body) ||
		isControlledExperiment(ctx) || openAIAgentRecoveryPreservesHistory(ctx) || account.IsCopilotSDKEnabled() {
		return nil
	}
	r := &openAI409Compat{accountID: account.ID, groupID: getOpenAIGroupIDFromContext(c)}
	// Do not use the content-derived sticky hash, a generated prompt cache key
	// or a provider response ID as a client session. Never share with 400/WS.
	id, ok := oneIdentity(c.Request.Header, explicitOpenAIHeaderSessionNames...)
	if ok && id == "" {
		id = c.GetString("openai_409_client_prompt_cache_key")
	}
	if ok && id != "" && r.groupID > 0 && account.ID > 0 && getAPIKeyIDFromContext(c) > 0 {
		r.key = "http409:" + openAIEncryptedLineageKey(c, account.ID, openAIEncryptedContentDigest(id))
	}
	return r
}

func (r *openAI409Compat) filter(s *OpenAIGatewayService, ctx context.Context, body []byte) []byte {
	if r == nil || r.key == "" || r.retried {
		return body
	}
	known := s.sessionInvalidEncryptedContentDigests(r.groupID, r.key)
	if len(known) == 0 {
		return body
	}
	clean, digests := cleanOpenAI409Ciphertext(body, known)
	if len(digests) > 0 {
		logger.FromContext(ctx).Info("openai.http_409_ciphertext_filtered", zap.Int64("account_id", r.accountID), zap.Int("items", len(digests)))
	}
	return clean
}

func (r *openAI409Compat) recover(s *OpenAIGatewayService, ctx context.Context, c *gin.Context, account *Account, resp *http.Response, rejection, body []byte, complete bool) ([]byte, bool) {
	if r == nil || r.retried || !complete || resp == nil || account == nil || account.ID != r.accountID || account.Extra[openAI409CompatExtra] != true ||
		s.acxRecoveryRequest(account, resp.Request) ||
		(resp.ContentLength > 0 && resp.ContentLength != int64(len(rejection))) ||
		c.GetBool(openAIHTTPEncryptedRetryUsed) || ctx.Err() != nil || c.Request.Context().Err() != nil ||
		c.Writer == nil || c.Writer.Written() || !matchesOpenAI409Ciphertext(resp.StatusCode, rejection) {
		return body, false
	}
	clean, digests := cleanOpenAI409Ciphertext(body, nil)
	if len(digests) == 0 || ctx.Err() != nil || c.Request.Context().Err() != nil || c.Writer.Written() {
		return body, false
	}
	r.retried = true
	c.Set(openAIHTTPEncryptedRetryUsed, true)
	if r.key != "" {
		s.markOpenAIWSInvalidEncryptedContentLineage(r.groupID, r.key, digests)
	}
	logger.FromContext(ctx).Info("openai.http_409_ciphertext_retry", zap.Int64("account_id", r.accountID),
		zap.Int("items", len(digests)), zap.Bool("session_scoped", r.key != ""))
	resetNativeSearchAttempt(c, account)
	return clean, true
}
