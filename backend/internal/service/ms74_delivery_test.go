//go:build unit

package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type ms74Heads struct {
	GatewayCache
	scope, lease, head string
}

func (h *ms74Heads) ACXReserveHead(ctx context.Context, scope, token string) (string, bool, error) {
	h.scope, h.lease = scope, token
	return h.head, true, nil
}
func (h *ms74Heads) ACXFinishHead(_ context.Context, scope, lease, head string) error {
	if h.scope == scope && lease == h.lease {
		h.head = head
	}
	return nil
}
func ms74Fixture() (*OpenAIGatewayService, *Account, *APIKey) {
	c := &config.Config{}
	c.Gateway.ACXRecoveryOrigins = []string{"http://acx.local:29007"}
	c.JWT.Secret = strings.Repeat("local-fixture-only-", 3)
	c.Gateway.OpenAIWS.Enabled = true
	c.Gateway.OpenAIWS.APIKeyEnabled = true
	c.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	a := &Account{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "http://acx.local:29007", "api_key": "test-secret", "model_mapping": map[string]any{"text": "text"}}}
	g := int64(75)
	return &OpenAIGatewayService{cfg: c, cache: &ms74Heads{}}, a, &APIKey{ID: 9, UserID: 2, GroupID: &g, Group: &Group{ID: g, Platform: PlatformOpenAI}}
}
func TestMS74HandshakeAndProof(t *testing.T) {
	s, a, k := ms74Fixture()
	h := s.cache.(*ms74Heads)
	prev := ""
	var lastScope string
	for i := 0; i < 3; i++ {
		collector := requesttiming.New(time.Now(), 0)
		ctx := requesttiming.With(context.Background(), collector)
		hdr := http.Header{"Session-Id": {"a"}}
		ctx = s.WithACXProgress(ctx, hdr, k, "text")
		scope := ctx.Value(acxScopeKey{}).(acxScope)
		k2 := *k
		k2.UserID++
		require.NotEqual(t, scope.principal, s.WithACXProgress(ctx, hdr, &k2, "text").Value(acxScopeKey{}).(acxScope).principal)
		payload := []byte(`{"input":"test"}`)
		req, _ := http.NewRequestWithContext(ctx, "POST", "http://acx.local:29007/v1/responses", bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer test-secret")
		req.Header.Set("X-ACX-Progress-Proof", "spoofed")
		req = applyOpenAIRecoveryHeaders(req, a, time.Now().Add(time.Minute), s.cfg.Gateway.ACXRecoveryOrigins...)
		done := s.prepareACXProgress(req, a)
		if i == 0 {
			require.Empty(t, req.Header.Get("X-ACX-Progress-Proof"))
		} else {
			sha := sha256.Sum256(payload)
			ns := req.Header.Get("X-ACX-Progress-Scope")
			require.Len(t, ns, 64)
			if lastScope != "" {
				require.Equal(t, lastScope, ns)
			}
			lastScope = ns
			require.Equal(t, prev, req.Header.Get("X-ACX-Progress-Parent"))
			require.Equal(t, keyedACX("test-secret", "v1\n"+ns+"\n"+prev+"\n"+hex.EncodeToString(sha[:])), req.Header.Get("X-ACX-Progress-Proof"))
			b, e := io.ReadAll(req.Body)
			require.NoError(t, e)
			require.Equal(t, payload, b)
		}
		id, _ := uuid.NewV7()
		resp := &http.Response{StatusCode: 200, Header: http.Header{}}
		resp.Header.Set("X-ACX-Progress-Version", "1")
		resp.Header.Set("X-Codex2API-Request-ID", id.String())
		done(resp, nil)
		require.Empty(t, resp.Header.Get("X-ACX-Progress-Version"))
		requesttiming.Output(ctx, true, true, "completed")
		requesttiming.Outcome(ctx, "success", false)
		if i != 2 {
			requesttiming.TerminalFlushed(ctx, "response.completed")
		}
		collector.Finish(200, false)
		if i == 1 {
			prev = id.String()
			require.Equal(t, prev, h.head)
		} else {
			require.Empty(t, h.head)
		}
	}
}
func TestMS74ContractStops(t *testing.T) {
	s, a, _ := ms74Fixture()
	req, _ := http.NewRequest("POST", "http://acx.local:29007/v1/responses", nil)
	for _, r := range []struct {
		code   string
		status int
	}{{"model_not_allowed", 403}, {"no_available_account", 503}, {"upstream_balance_insufficient", 503}, {"api_key_quota_exhausted", 429}, {"continuation_context_unavailable", 409}, {"acx_upstream_wait_exhausted", 504}} {
		resp := &http.Response{Request: req, StatusCode: r.status, Header: http.Header{}}
		b := []byte(`{"error":{"code":"` + r.code + `","details":{"reason":"conflicting_context_tool_call"}}}`)
		f := s.acxFinalFailure(nil, a, resp, b, true)
		require.NotNil(t, f)
		require.True(t, f.RecoveryReplayDenied)
		require.False(t, f.ShouldRetryNextAccount())
		require.Equal(t, r.status, f.ClientStatusCode)
		require.Nil(t, s.acxFinalFailure(nil, a, resp, b, false))
		req.Host = "not-the-origin"
		require.Nil(t, s.acxFinalFailure(nil, a, resp, b, true))
		req.Host = ""
	}
	require.True(t, isUpstreamBalanceRefusal([]byte(`{"error":{"message":"Insufficient account balance"}}`)))
	require.False(t, isUpstreamBalanceRefusal([]byte(`{"error":{"type":"permission_error","message":"Insufficient account balance"}}`)))
}
func TestMS74IsolatedBridgeAndCatalog(t *testing.T) {
	s, a, k := ms74Fixture()
	t.Setenv("SUBMS_WS_HTTP_BRIDGE_GROUPS", "75")
	_, ready := s.ACXBridgeIngress(context.Background(), k)
	require.True(t, ready)
	require.True(t, s.isOpenAIAccountTransportCompatible(a, OpenAIACXBridgeIngress, "text"))
	require.False(t, s.isOpenAIAccountTransportCompatible(a, OpenAIUpstreamTransportResponsesWebsocketV2Ingress, "text"))
	e := &acxModelReceipt{source: acxSource(a), models: map[string]bool{codexAutoReviewModel: true}, review: true, expires: time.Now().Add(time.Minute)}
	acxCatalogs.Store(a.ID, e)
	defer acxCatalogs.Delete(a.ID)
	require.True(t, a.IsModelSupported(codexAutoReviewModel))
	require.False(t, a.IsModelSupported("text"))
	a.Credentials["base_url"] = "http://elsewhere.local"
	require.False(t, a.IsModelSupported(codexAutoReviewModel))
	require.False(t, s.isOpenAIAccountTransportCompatible(a, OpenAIACXBridgeIngress, "text"))
}
func TestMS74ImageOptionalAndProtected(t *testing.T) {
	s, k, _ := optionalImageFixture()
	for _, r := range []struct {
		input string
		ok    bool
	}{{"explain this", true}, {"draw a cat", false}} {
		_, ok := s.ProjectOptionalImageTool(context.Background(), k, "gpt-6.1-sol", []byte(`{"input":"`+r.input+`","tools":[{"type":"image_generation","partial_images":0,"quality":null}]}`))
		require.Equal(t, r.ok, ok)
	}
}
func TestMS74BackupUnreadable(t *testing.T) {
	r := newMockSettingRepo()
	s := newTestBackupService(r, nil, &mockObjectStore{})
	b, _ := json.Marshal(BackupS3Config{SecretAccessKey: strings.Repeat("x", 64), Bucket: "unit"})
	ctx := context.Background()
	require.NoError(t, r.Set(ctx, settingKeyBackupS3Config, string(b)))
	view, err := s.GetS3Config(ctx)
	require.NoError(t, err)
	require.True(t, view.SecretNeedsUpdate)
	require.Empty(t, view.SecretAccessKey)
	_, err = s.UpdateS3Config(ctx, BackupS3Config{Bucket: "other"})
	require.ErrorIs(t, err, ErrBackupSecretUnreadable)
	require.ErrorIs(t, s.TestS3Connection(ctx, BackupS3Config{}), ErrBackupSecretUnreadable)
	raw, _ := r.GetValue(ctx, settingKeyBackupS3Config)
	require.Equal(t, string(b), raw)
	_, err = s.UpdateS3Config(ctx, BackupS3Config{Bucket: "unit", SecretAccessKey: "fixture-only"})
	require.NoError(t, err)
	cfg, err := s.loadS3Config(ctx)
	require.NoError(t, err)
	require.Equal(t, "fixture-only", cfg.SecretAccessKey)
}
