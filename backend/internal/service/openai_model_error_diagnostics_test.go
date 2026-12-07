package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestHandleErrorResponse_StructuredModel404(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"model", `{"error":{"code":"model_not_found","type":"invalid_request_error","param":"model","message":"Unsupported model"}}`, 404},
		{"proxy", `<html>404 model_not_found</html>`, 502},
		{"message_only", `{"error":{"message":"model_not_found"}}`, 502},
		{"echo", `{"error":{"code":"not_found","param":"model_not_found"}}`, 502},
		{"invalid_json", `{"error":{"code":"model_not_found"}} trailing`, 502},
		{"top_level", `{"code":"model_not_found"}`, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			account := newOpenAIUpstreamErrorTestAccount()
			account.Type = AccountTypeAPIKey
			account.Extra = map[string]any{AccountExtraUpstreamRequestIDHeader: "X-Codex2API-Request-ID"}
			resp := newOpenAIUpstreamErrorResponse(404, tc.body)
			resp.Header.Set("X-Request-ID", "proxy-id")
			resp.Header.Set("X-Codex2API-Request-ID", "acx-id")
			_, err := svc.handleErrorResponse(context.Background(), resp, c, account, nil)
			require.Error(t, err)
			require.Equal(t, tc.want, rec.Code)
			events, ok := c.Get(OpsUpstreamErrorsKey)
			require.True(t, ok)
			require.Equal(t, "acx-id", events.([]*OpsUpstreamErrorEvent)[0].UpstreamRequestID)
			if tc.want == 404 {
				require.Equal(t, "model_not_found", gjson.Get(rec.Body.String(), "error.code").String())
				require.Equal(t, "model", gjson.Get(rec.Body.String(), "error.param").String())
			}
			require.False(t, isOpenAIStructuredModelNotFoundError(502, []byte(tc.body)))
		})
	}
}

func TestUpstreamErrorRequestIDBinding(t *testing.T) {
	headers := http.Header{"X-Request-Id": {"proxy-id"}, "X-Codex2api-Request-Id": {"acx-id"}}
	account := &Account{Extra: map[string]any{AccountExtraUpstreamRequestIDHeader: "X-Codex2API-Request-ID"}}
	require.Equal(t, "acx-id", upstreamErrorRequestID(account, headers))
	delete(headers, "X-Codex2api-Request-Id")
	require.Empty(t, upstreamErrorRequestID(account, headers), "missing configured ID must not misattribute the proxy ID")
	require.Equal(t, "proxy-id", upstreamErrorRequestID(nil, headers))
}
