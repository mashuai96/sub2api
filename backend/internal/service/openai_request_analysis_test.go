package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/stretchr/testify/require"
)

func ms49Body(size int) []byte {
	body := strings.Replace(issue715OpaqueBody, "fixture envelope", strings.Repeat("synthetic ", size/10), 1)
	return []byte(body)
}

func TestMS49AnalysisIdentityLifetimeAndBounds(t *testing.T) {
	ctx, release := WithOpenAIRequestAnalysis(context.Background())
	defer release()
	collector := requesttiming.New(time.Now(), -1)
	ctx = requesttiming.With(ctx, collector)
	body := ms49Body(70 << 10)
	before := cachedOpenAIInputDigest(ctx, body)
	require.Equal(t, openAIAgentRecoveryInputDigest(body), before)
	require.Equal(t, before, cachedOpenAIInputDigest(ctx, append([]byte(nil), body...)))
	items := cachedOpenAIItemDigests(ctx, body)
	require.NotEmpty(t, items)
	items[0] = [32]byte{}
	require.NotEqual(t, items, cachedOpenAIItemDigests(ctx, body), "cached slices must not escape mutable")
	require.True(t, cachedOpenAIUnambiguous(ctx, body))
	require.True(t, cachedOpenAIUnambiguous(ctx, body))
	index := bytes.Index(body, []byte("synthetic"))
	body[index] = 'S'
	require.NotEqual(t, before, cachedOpenAIInputDigest(ctx, body), "same buffer is not body identity")
	require.Equal(t, openAIAgentRecoveryInputDigest(body), cachedOpenAIInputDigest(ctx, body))
	bad := append(append([]byte(nil), body[:len(body)-1]...), []byte(`,"input":[]}`)...)
	require.False(t, cachedOpenAIUnambiguous(ctx, bad), "duplicate fields cannot reuse validation")
	other, closeOther := WithOpenAIRequestAnalysis(context.Background())
	defer closeOther()
	require.Empty(t, openAIAnalysisFrom(other).entries, "contexts, not client request IDs, own entries")
	var snapshot requesttiming.Snapshot
	collector.WhenFinished(func(s requesttiming.Snapshot) { snapshot = s })
	collector.Finish(200, false)
	require.Positive(t, snapshot.BodyWork["input_digest_hit"].Count)
	require.Positive(t, snapshot.BodyWork["json_validate_hit"].Count)
	cache := openAIAnalysisFrom(ctx)
	for i := 0; i < 30; i++ {
		cache.put(openAIAnalysisEntry{kind: 1, key: sha256.Sum256([]byte{byte(i)})})
	}
	require.Len(t, cache.entries, 12)
	key := sha256.Sum256([]byte("too many"))
	cache.put(openAIAnalysisEntry{kind: 2, key: key, items: make([][32]byte, 4097)})
	_, found := cache.get(2, key)
	require.False(t, found)
	release()
	require.Empty(t, cache.entries)
	cachedOpenAIInputDigest(ctx, body)
	require.Empty(t, cache.entries, "released contexts cannot retain later work")
}

func TestMS49AnalysisConcurrentReaders(t *testing.T) {
	ctx, release := WithOpenAIRequestAnalysis(context.Background())
	defer release()
	body := ms49Body(70 << 10)
	want := openAIAgentRecoveryInputDigest(body)
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 5; j++ {
				require.Equal(t, want, cachedOpenAIInputDigest(ctx, body))
				require.True(t, cachedOpenAIUnambiguous(ctx, body))
			}
		}()
	}
	workers.Wait()
}

func TestMS49FinalReplayBytes(t *testing.T) {
	body := ms49Body(70 << 10)
	req, err := http.NewRequest(http.MethodPost, "https://example.invalid/v1/responses", bytes.NewReader(body))
	require.NoError(t, err)
	bindOpenAIReplayBody(req, body)
	a, err := req.GetBody()
	require.NoError(t, err)
	b, err := req.GetBody()
	require.NoError(t, err)
	defer a.Close()
	defer b.Close()
	_, err = io.CopyN(io.Discard, a, 50)
	require.NoError(t, err)
	whole, err := io.ReadAll(b)
	require.NoError(t, err)
	require.Equal(t, body, whole)
	read, err := readOpenAIReplayBody(context.Background(), req)
	require.NoError(t, err)
	require.Same(t, &body[0], &read[0], "known final body must not be copied")
	clone := req.Clone(context.Background())
	clone.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(`{"input":[]}`)), nil }
	read, err = readOpenAIReplayBody(context.Background(), clone)
	require.NoError(t, err)
	require.Equal(t, `{"input":[]}`, string(read), "a later adapter must replace the proof bytes")
	wantErr := errors.New("fixture read failure")
	clone.GetBody = func() (io.ReadCloser, error) { return nil, wantErr }
	_, err = readOpenAIReplayBody(context.Background(), clone)
	require.ErrorIs(t, err, wantErr)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = readOpenAIReplayBody(ctx, req)
	require.ErrorIs(t, err, context.Canceled)
}

func TestMS49AnalysisNeverCachesOwnerGrants(t *testing.T) {
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture"}}
	body := ms49Body(70 << 10)
	issue715LearnRoute(t, svc, account, string(body))
	c, _ := newTurnStateTestContext(t, 715, "fixture-session")
	c.Set("api_key", &APIKey{ID: 715, GroupID: int64Ptr(715)})
	ctx, release := WithOpenAIRequestAnalysis(context.Background())
	defer release()
	ctx = svc.WithOpenAIAgentMessageRecovery(ctx, c, body, "fixture-session", "gpt-6-astra")
	req, err := http.NewRequest(http.MethodPost, "https://native.example/v1/responses", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer fixture")
	bindOpenAIReplayBody(req, body)
	finish, err := svc.prepareOpenAIAgentRecoveryAttempt(ctx, account, req)
	require.NoError(t, err)
	finish(false)
	other := *account
	other.ID++
	_, err = svc.prepareOpenAIAgentRecoveryAttempt(ctx, &other, req)
	require.Error(t, err, "same cached input cannot authorize another account")
	for key, binding := range svc.agentMessageRecovery.bindings {
		binding.conflicted = true
		svc.agentMessageRecovery.bindings[key] = binding
	}
	_, err = svc.prepareOpenAIAgentRecoveryAttempt(ctx, account, req)
	require.Error(t, err, "owner fence changes must be reread after cache hits")
}

func TestMS49ReasoningProjectionParity(t *testing.T) {
	for _, input := range []string{
		`[]`, `null`, `"question"`, `[null,1,"message"]`,
		`[{"type":"message","id":"msg_x","role":"user","content":"keep"},{"type":"reasoning","id":"rs_a","status":null,"encrypted_content":"a","summary":null,"n":9007199254740993}]`,
		`[{"type":"reasoning","id":null,"status":"done","summary":[{"type":"summary_text","text":"keep"}],"encrypted_content":"a"},{"type":"function_call","call_id":"c1","name":"f","arguments":"{}"},{"type":"function_call_output","call_id":"c1","output":"keep"}]`,
		`[{"type":"reasoning","encrypted_content":" ","summary":null},{"type":"reasoning","id":"rs_a","encrypted_content":"b"},{"type":"reasoning","id":12,"status":false,"encrypted_content":"c"}]`,
		`[{"ty\u0070e":"reasoning","i\u0064":"rs_x","su\u006dmary":null,"st\u0061tus":"done","encrypted_content":"a"}]`,
	} {
		for _, store := range []string{"true", "false", "null"} {
			for _, oauth := range []bool{false, true} {
				body := []byte(` {"store":` + store + `,"input":` + input + `,"unknown":{"n":1e-20}} `)
				original := append([]byte(nil), body...)
				var want, got []byte
				var err error
				if oauth {
					want, err = projectOpenAIOAuthReasoningMetadata(body)
					got, _ = normalizeOpenAIReasoningMetadataView(body, true)
				} else {
					want, err = normalizeOpenAIReplayMetadata(body)
					clean, _, cleanErr := sanitizeOpenAIResponsesInputItemIDs(body)
					require.NoError(t, cleanErr)
					got, _ = normalizeOpenAIReasoningMetadataView(clean, false)
				}
				require.NoError(t, err)
				var expected, actual any
				require.NoError(t, decodeOpenAIJSONUseNumber(want, &expected))
				require.NoError(t, decodeOpenAIJSONUseNumber(got, &actual))
				require.Equal(t, expected, actual, "oauth=%v body=%s", oauth, body)
				require.Equal(t, original, body, "projection must not mutate source")
			}
		}
	}
}

func TestMS49PayloadShapeDoesNotContainContent(t *testing.T) {
	collector := requesttiming.New(time.Now(), -1)
	ctx := requesttiming.With(context.Background(), collector)
	secret := strings.Repeat("not-a-real-customer-secret", 50000)
	body, err := json.Marshal(map[string]any{"tools": []any{map[string]any{"type": "function", "name": "private-name"}}, "input": []any{
		map[string]any{"type": "message", "content": []any{map[string]any{"type": "input_image", "image_url": secret}}},
		map[string]any{"type": "function_call_output", "output": "private-tool-result"},
		map[string]any{"type": "reasoning", "encrypted_content": "private-cipher"},
	}})
	require.NoError(t, err)
	ObserveOpenAIPayloadShape(ctx, body)
	var snapshot requesttiming.Snapshot
	collector.WhenFinished(func(s requesttiming.Snapshot) { snapshot = s })
	collector.Finish(200, false)
	require.EqualValues(t, 3, snapshot.PayloadShape.InputItems)
	require.EqualValues(t, 1, snapshot.PayloadShape.AttachmentCount)
	require.EqualValues(t, len(body), snapshot.PayloadShape.Bytes)
	require.Positive(t, snapshot.PayloadShape.ToolResultBytes)
	encoded, err := json.Marshal(snapshot)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private-")
	require.NotContains(t, string(encoded), "customer-secret")
}
