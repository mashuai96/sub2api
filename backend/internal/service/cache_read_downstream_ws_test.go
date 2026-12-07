//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCacheReadDownstreamWebSocketTurns(t *testing.T) {
	cfg := newOpenAIWSExecutionScopeTestConfig()
	upstream := &openAIWSCaptureConn{events: [][]byte{
		[]byte(`{"type":"response.completed","response":{"id":"resp_wire_first","model":"gpt-5.1","usage":{"input_tokens":64060,"output_tokens":366,"input_tokens_details":{"cached_tokens":53632}}}}`),
		[]byte(`{"type":"response.completed","response":{"id":"resp_wire_second","model":"gpt-5.1","usage":{"input_tokens":64060,"output_tokens":366,"input_tokens_details":{"cached_tokens":53632}}}}`),
	}}
	pool := newOpenAIWSConnPool(cfg)
	pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: upstream})
	defer pool.Close()
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: &httpUpstreamRecorder{}, cache: &stubGatewayCache{},
		openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(),
		openaiWSPool: pool, openaiWSStateStore: NewOpenAIWSStateStore(nil)}
	group := int64(9)
	key := &APIKey{ID: 21, GroupID: &group, User: &User{ID: 7}}
	account := &Account{ID: 454, GroupIDs: []int64{group}, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true, Concurrency: 2, Credentials: map[string]any{"api_key": "fixture"},
		Extra: map[string]any{"responses_websockets_v2_enabled": true, CacheReadPolicyEnabledKey: true,
			"cache_read_mode": "subtract", "cache_read_subtract_min_percent": 5, "cache_read_subtract_max_percent": 10}}
	results := make(chan *OpenAIForwardResult, 2)
	serverErrors := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := coderws.Accept(w, r, nil)
		if err != nil {
			serverErrors <- err
			return
		}
		defer conn.CloseNow()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r
		c.Set("api_key", key)
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		_, first, err := conn.Read(ctx)
		if err != nil {
			serverErrors <- err
			return
		}
		hooks := &OpenAIWSIngressHooks{AfterTurn: func(_ int, result *OpenAIForwardResult, _ error) {
			if result != nil {
				results <- result
			}
		}}
		serverErrors <- svc.ProxyResponsesWebSocketFromClient(ctx, c, conn, account, "fixture", first, hooks)
	}))
	defer server.Close()
	client := dialOpenAIWSExecutionScopeClient(t, server.URL, "cache-wire")
	defer client.CloseNow()
	for index, responseID := range []string{"resp_wire_first", "resp_wire_second"} {
		writeOpenAIWSExecutionScopeRequest(t, client, fmt.Sprintf(`{"type":"response.create","model":"gpt-5.1","stream":true,"store":false,"input":[{"role":"user","content":"turn %d"}]}`, index))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, raw, err := client.Read(ctx)
		cancel()
		require.NoError(t, err)
		require.Equal(t, responseID, gjson.GetBytes(raw, "response.id").String())
		var result *OpenAIForwardResult
		select {
		case result = <-results:
		case <-time.After(5 * time.Second):
			t.Fatal("turn result missing")
		}
		require.NotNil(t, result.cacheReadProjection)
		require.Equal(t, 53632, result.Usage.CacheReadInputTokens)
		logs, bills := &openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageBillingRepoStub{}
		billing := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		require.NoError(t, billing.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, APIKey: key, User: key.User}))
		require.Equal(t, responseID, logs.lastLog.RequestID)
		require.Equal(t, int64(logs.lastLog.CacheReadTokens), gjson.GetBytes(raw, "response.usage.input_tokens_details.cached_tokens").Int())
		require.Equal(t, int64(64426), gjson.GetBytes(raw, "response.usage.total_tokens").Int())
	}
	require.NoError(t, client.Close(coderws.StatusNormalClosure, "done"))
	select {
	case err := <-serverErrors:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}
