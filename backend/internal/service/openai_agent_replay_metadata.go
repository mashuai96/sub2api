package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// PrepareOpenAIAgentReplayBody is a pre-snapshot stage, never a final-wire
// exemption. Only output metadata is portable here. Readable reasoning,
// ciphertext, tool relationships, array order and JSON numbers remain intact.
// The caller must forward these bytes and freeze them before account builders.
func (s *OpenAIGatewayService) PrepareOpenAIAgentReplayBody(body []byte) ([]byte, error) {
	return s.PrepareOpenAIAgentReplayBodyContext(context.Background(), body)
}

func (s *OpenAIGatewayService) PrepareOpenAIAgentReplayBodyContext(ctx context.Context, body []byte) ([]byte, error) {
	defer requesttiming.Observe(ctx, "history_metadata_normalize")()
	if !s.preserveOpenAIAgentHistoryContext(ctx, body) {
		return body, nil
	}
	if !utf8.Valid(body) || !cachedOpenAIUnambiguous(ctx, body) {
		return nil, openAIAgentRecoveryError("wire_changed")
	}
	clean, _, err := sanitizeOpenAIResponsesInputItemIDs(body)
	if err != nil {
		return nil, err
	}
	return cachedOpenAIReasoningMetadata(ctx, clean, false)
}

// Preserve the historical caller contract without opting into HTTP namespace stripping.
func (s *OpenAIGatewayService) prepareOpenAIAgentOAuthReplay(ctx context.Context, account *Account, body []byte) (context.Context, []byte, error) {
	return s.prepareOpenAIAgentOAuthReplayForTransport(ctx, account, body, false)
}

// Each account attempt derives its expected input from the immutable client history.
func (s *OpenAIGatewayService) prepareOpenAIAgentOAuthReplayForTransport(ctx context.Context, account *Account, body []byte, clientHTTP bool) (context.Context, []byte, error) {
	r := openAIAgentRecoveryFromContext(ctx)
	if r == nil || !r.disableOwnerBinding || !r.preservesHistory() || r.omittedHistory || r.omitted400History || account == nil || !account.IsOpenAI() {
		return ctx, body, nil
	}
	if len(r.replaySource) == 0 || cachedOpenAIInputDigest(ctx, body) != r.inputDigest ||
		cachedOpenAIControlsDigest(ctx, body) != cachedOpenAIControlsDigest(ctx, r.replaySource) {
		return ctx, nil, openAIAgentRecoveryRefusal(ctx, "input_integrity")
	}
	stripNamespaces := clientHTTP && !r.disallowLearning && !account.IsOpenAIPassthroughEnabled() && !account.IsOpenAIResponsesFlattenNamespacesEnabled()
	projected, err := s.projectOpenAIAgentAccountReplayWithNamespacePolicy(ctx, account, r.replaySource, "http", stripNamespaces)
	if err != nil {
		return ctx, nil, err
	}
	input := parseRawJSONView(projected).Get("input")
	next := body
	if input.Raw != parseRawJSONView(body).Get("input").Raw {
		next, err = sjson.SetRawBytes(body, "input", []byte(input.Raw))
	}
	if err != nil {
		return ctx, nil, err
	}
	if tools := parseRawJSONView(projected).Get("tools"); tools.Exists() && tools.Raw != parseRawJSONView(next).Get("tools").Raw {
		next, err = sjson.SetRawBytes(next, "tools", []byte(tools.Raw))
		if err != nil {
			return ctx, nil, err
		}
	}
	private := *r
	private.nativeInputDigest = cachedOpenAIInputDigest(ctx, projected)
	private.nativeReplayPrepared = true
	private.nativeAccountID = account.ID
	return context.WithValue(ctx, openAIAgentRecoveryContextKey{}, &private), next, nil
}

// Historical callers, including native WS overlays, retain namespaces.
func (s *OpenAIGatewayService) projectOpenAIAgentAccountReplay(ctx context.Context, account *Account, source []byte, transport string) ([]byte, error) {
	return s.projectOpenAIAgentAccountReplayWithNamespacePolicy(ctx, account, source, transport, false)
}

func (s *OpenAIGatewayService) projectOpenAIAgentAccountReplayWithNamespacePolicy(ctx context.Context, account *Account, source []byte, transport string, stripNamespaces bool) ([]byte, error) {
	projected := source
	if account.UsesOpenAICodexProtocol() {
		var err error
		if cachedOpenAIUnambiguous(ctx, projected) {
			projected, err = cachedOpenAIReasoningMetadata(ctx, projected, true)
		} else {
			projected, err = projectOpenAIOAuthReasoningMetadata(projected)
		}
		if err == nil && stripNamespaces {
			projected, err = stripOpenAIResponsesInputNamespaces(projected, true)
		}
		if err != nil {
			return nil, err
		}
	}
	// Auto mode retains its existing transport-boundary body preservation.
	projected = s.normalizeRequestTimezone(ctx, account, projected, transport)
	// An opaque item's readable envelope is part of its protected identity,
	// even when role=user makes it eligible for the general timezone builder.
	// Refuse that projection; never authorize it by replacing the item proof.
	if !slices.Equal(cachedOpenAIItemDigests(ctx, source), cachedOpenAIItemDigests(ctx, projected)) {
		return nil, openAIAgentRecoveryRefusal(ctx, "input_integrity")
	}
	return projected, nil
}

// Call only after unambiguous JSON validation. Unchanged items keep their bytes;
// only reasoning metadata is decoded. History order and numeric values stay exact.
func normalizeOpenAIReasoningMetadataView(body []byte, oauth bool) ([]byte, error) {
	view := parseRawJSONView(body)
	input := view.Get("input")
	if !input.IsArray() {
		if oauth {
			return projectOpenAIOAuthReasoningMetadata(body)
		}
		return body, nil
	}
	storeFalse := view.Get("store").Type == gjson.False
	var rebuilt []byte
	offset := 0
	var patchErr error
	input.ForEach(func(_, item gjson.Result) bool {
		if oauth && isStandaloneResponseInput(item) {
			if !item.Get("internal_chat_message_metadata_passthrough").Exists() {
				return true
			}
			encoded, err := sjson.DeleteBytes([]byte(item.Raw), "internal_chat_message_metadata_passthrough")
			if err != nil {
				patchErr = err
				return false
			}
			start := item.Index
			if start < input.Index || start+len(item.Raw) > input.Index+len(input.Raw) {
				patchErr = openAIAgentRecoveryError("wire_changed")
				return false
			}
			if rebuilt == nil {
				rebuilt = make([]byte, 0, len(body))
			}
			rebuilt = append(rebuilt, body[offset:start]...)
			rebuilt = append(rebuilt, encoded...)
			offset = start + len(item.Raw)
			return true
		}
		if strings.TrimSpace(item.Get("type").String()) != "reasoning" || !item.IsObject() {
			return true
		}
		encrypted := item.Get("encrypted_content")
		protected := storeFalse && encrypted.Type == gjson.String && strings.TrimSpace(encrypted.String()) != ""
		removeID := oauth && item.Get("id").Exists() || !oauth && protected && strings.HasPrefix(strings.TrimSpace(item.Get("id").String()), "rs_")
		removeStatus := !oauth && item.Get("status").Exists()
		fillSummary := (oauth || protected) && item.Get("summary").Type == gjson.Null
		if !removeID && !removeStatus && !fillSummary {
			return true
		}
		var fields map[string]any
		if patchErr = decodeOpenAIJSONUseNumber([]byte(item.Raw), &fields); patchErr != nil {
			return false
		}
		if removeID {
			delete(fields, "id")
		}
		if removeStatus {
			delete(fields, "status")
		}
		if fillSummary {
			fields["summary"] = []any{}
		}
		var encoded []byte
		encoded, patchErr = json.Marshal(fields)
		if patchErr != nil {
			return false
		}
		// GJSON indexes are absolute for views backed by the original body.
		start := item.Index
		if start < input.Index || start+len(item.Raw) > input.Index+len(input.Raw) {
			patchErr = openAIAgentRecoveryError("wire_changed")
			return false
		}
		if rebuilt == nil {
			rebuilt = make([]byte, 0, len(body))
		}
		// Append positions are tracked independently from serialized length.
		rebuilt = append(rebuilt, body[offset:start]...)
		rebuilt = append(rebuilt, encoded...)
		offset = start + len(item.Raw)
		return true
	})
	if patchErr != nil {
		return nil, patchErr
	}
	if rebuilt == nil {
		return body, nil
	}
	return append(rebuilt, body[offset:]...), nil
}

// Match the OAuth metadata contract before nativeInputDigest is frozen. For
// independent inputs, only unsupported internal message metadata is removed;
// type/id/name/namespace/output and array order remain intact. The later OAuth
// cleanup must be idempotent, never a reason to rebase a changed final wire.
// Reasoning keeps its existing stateless projection without a general filter.
func projectOpenAIOAuthReasoningMetadata(body []byte) ([]byte, error) {
	var source map[string]any
	if err := decodeOpenAIJSONUseNumber(body, &source); err != nil {
		return nil, err
	}
	input, _ := source["input"].([]any)
	for _, value := range input {
		item, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if isStandaloneResponseInputMap(item) {
			delete(item, "internal_chat_message_metadata_passthrough")
			continue
		}
		if strings.TrimSpace(firstNonEmptyString(item["type"])) != "reasoning" {
			continue
		}
		delete(item, "id")
		if item["summary"] == nil {
			item["summary"] = []any{}
		}
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	return sjson.SetRawBytes(body, "input", encoded)
}

func normalizeOpenAIResponsesReasoningContentReplayProtected(body []byte, protected bool) ([]byte, bool, error) {
	if protected {
		return body, false, nil
	}
	return normalizeOpenAIResponsesReasoningContentReplay(body)
}

func normalizeOpenAIAPIKeyStoreFalseReasoningReplayProtected(body []byte, knownStoreFalse, protected bool) ([]byte, bool, error) {
	if protected {
		return body, false, nil
	}
	return normalizeOpenAIAPIKeyStoreFalseReasoningReplay(body, knownStoreFalse)
}

// The allowlist is internal and fixed. Never attach bodies, ciphertext, item
// digests, route URLs or credentials, including in unexpected-stage fallback.
func openAIAgentRecoveryRefusal(ctx context.Context, stage string) error {
	switch stage {
	case "input_integrity", "body_unreadable", "unsupported_adapter", "route_identity":
	default:
		stage = "route_identity"
	}
	if r := openAIAgentRecoveryFromContext(ctx); r != nil && r.disableOwnerBinding {
		logger.FromContext(ctx).Warn("openai.encrypted_agent_recovery_refused", zap.String("stage", stage))
	}
	return openAIRecoveryDiagnosticError("wire_changed", stage, openAIAgentRecoveryFromContext(ctx))
}

// Shared with readable Beta preparation. This deliberately excludes OAuth
// system promotion, namespace flattening, timezone and call reconstruction.
func normalizeOpenAIReplayMetadata(body []byte) ([]byte, error) {
	clean, _, err := sanitizeOpenAIResponsesInputItemIDs(body)
	if err != nil {
		return nil, err
	}
	var source map[string]any
	if err := decodeOpenAIJSONUseNumber(clean, &source); err != nil {
		return nil, err
	}
	input, _ := source["input"].([]any)
	storeFalse := gjson.GetBytes(clean, "store").Type == gjson.False
	changed := false
	for _, value := range input {
		item, ok := value.(map[string]any)
		if !ok || strings.TrimSpace(firstNonEmptyString(item["type"])) != "reasoning" {
			continue
		}
		if _, exists := item["status"]; exists {
			delete(item, "status")
			changed = true
		}
		encrypted, _ := item["encrypted_content"].(string)
		if !storeFalse || strings.TrimSpace(encrypted) == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(firstNonEmptyString(item["id"])), "rs_") {
			delete(item, "id")
			changed = true
		}
		if item["summary"] == nil {
			item["summary"] = []any{}
			changed = true
		}
	}
	if !changed {
		return clean, nil
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	return sjson.SetRawBytes(clean, "input", encoded)
}
