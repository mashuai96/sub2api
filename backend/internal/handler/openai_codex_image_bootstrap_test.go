//go:build unit

package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// Synthetic reproduction of the 2026-12-05 incident: the old injected
// delegation is harmless until native image history disables normalization.
func TestCodexDelegationReplayWithCompletedImageGeneration(t *testing.T) {
	for _, wire := range []string{"http_json", "http_sse", "ws"} {
		t.Run(wire, func(t *testing.T) {
			prefix := `{"model":"gpt-6-astra","metadata":{"n":9007199254740993}`
			if wire == "http_sse" {
				prefix += `,"stream":true`
			} else if wire == "ws" {
				prefix += `,"type":"response.create"`
			}
			body := []byte(prefix + `,"input":[` +
				`{"type":"function_call_output","namespace":"codex_app","name":"send_message_to_thread","id":"fco_injected","output":` + mustJSON(t, delegationEnvelope) + `},` +
				`{ "type":"custom_tool_call", "id":"ctc_fixture", "call_id":"call_original", "name":"exec", "input":"fixture only" },` +
				`{ "type":"custom_tool_call_output", "call_id":"call_original", "output":"done" },` +
				`{ "type":"image_generation_call", "id":"ig_fixture", "status":"completed", "result":"Zml4dHVyZQ==", "revised_prompt":"fixture \u003conly\u003e" },` +
				`{"type":"message","role":"user","content":"continue"}]}`)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			h := &OpenAIGatewayHandler{}
			require.False(t, h.validateFunctionCallOutputRequest(c, body, zap.NewNop()))
			got, changed := normalizeCodexDelegationBootstrap(body)
			require.True(t, changed, "completed native image history must not strand a verified delegation")
			if wire == "ws" {
				frame, err := service.NormalizeOpenAIWSBootstrapContext(body)
				require.Nil(t, err)
				require.Equal(t, got, frame, "HTTP and WS must apply the same conversion")
			}
			require.Equal(t, "user", gjson.GetBytes(got, "input.0.role").String())
			require.Equal(t, delegationEnvelope, gjson.GetBytes(got, "input.0.content.0.text").String())
			require.False(t, gjson.GetBytes(got, "input.0.call_id").Exists())
			for _, path := range []string{"input.1", "input.2", "input.3", "input.4", "metadata"} {
				require.Equal(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(got, path).Raw, path)
			}
			w = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(w)
			require.True(t, h.validateFunctionCallOutputRequest(c, got, zap.NewNop()))
			again, changed := normalizeCodexDelegationBootstrap(got)
			require.False(t, changed)
			require.Equal(t, got, again)
		})
	}
}

func TestCodexBootstrapHTTPIngressAndPreviousOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, identity, previous string
		owned, stream            bool
		status                   int
	}{
		{"json", `"call_original"`, "", false, false, 200},
		{"sse", `"call_original"`, "", false, true, 200},
		{"owned_pointer", `"call_original"`, "resp_known", true, false, 200},
		{"owned_pointer_without_account", `"call_original"`, "resp_known", true, false, 409},
		{"unowned_pointer", `"call_original"`, "resp_known", false, false, 400},
		{"cache_miss", `"call_original"`, "resp_missing", false, true, 400},
		{"missing_id", "", "", false, false, 400},
		{"blank_id", `" "`, "", false, true, 400},
		{"null_id", "null", "", false, false, 400},
		{"numeric_id", "42", "", false, false, 400},
		{"owned_pointer_cannot_supply_id", "", "resp_known", true, false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := pageContextRequest(t,
				codexDelegationReplayItem(),
				map[string]any{"type": "image_generation_call", "id": "ig_fixture", "status": "completed", "result": "Zml4dHVyZQ=="},
				map[string]any{"type": "function_call", "name": "read_file", "call_id": "call_original", "arguments": "{}"},
				map[string]any{"type": "function_call_output", "output": "preserve the genuine result"},
				map[string]any{"role": "user", "content": "continue"},
			)
			var err error
			body, err = sjson.SetBytes(body, "model", "gpt-5.1")
			require.NoError(t, err)
			body, err = sjson.SetBytes(body, "stream", tc.stream)
			require.NoError(t, err)
			if tc.identity != "" {
				body, err = sjson.SetRawBytes(body, "input.3.call_id", []byte(tc.identity))
				require.NoError(t, err)
			}
			if tc.previous != "" {
				body, err = sjson.SetBytes(body, "previous_response_id", tc.previous)
				require.NoError(t, err)
			}
			upstream := &codexPageContextUpstream{}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, service.Account{
				ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
				Credentials: map[string]any{"api_key": "synthetic"},
			})
			group := int64(7)
			fire := func(payload []byte) (*gin.Context, *httptest.ResponseRecorder) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(payload)))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{
					ID: 201, GroupID: &group, Group: &service.Group{ID: group, Platform: service.PlatformOpenAI}, User: &service.User{ID: 101},
					AllowLongContext: true, // previous_response_id has an opaque input-token budget
				})
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 101})
				h.Responses(c)
				return c, w
			}
			previous := tc.previous
			if tc.name == "owned_pointer" {
				// Obtain both the owner and account bindings from an actual
				// completed fixture turn; an owner marker alone is insufficient.
				seed, err := sjson.DeleteBytes(body, "previous_response_id")
				require.NoError(t, err)
				_, seedResponse := fire(seed)
				require.Equal(t, 200, seedResponse.Code, seedResponse.Body.String())
				previous = gjson.Get(seedResponse.Body.String(), "id").String()
				require.NotEmpty(t, previous)
				body, err = sjson.SetBytes(body, "previous_response_id", previous)
				require.NoError(t, err)
				upstream.sends, upstream.body = 0, nil
			} else if tc.owned {
				require.NoError(t, h.gatewayService.BindOpenAIHTTPResponseOwner(context.Background(), group, tc.previous, 101, 201))
			} else if tc.previous == "resp_known" {
				require.NoError(t, h.gatewayService.BindOpenAIHTTPResponseOwner(context.Background(), group, tc.previous, 102, 202))
			}
			c, w := fire(body)
			require.Equal(t, tc.status, w.Code, fmt.Sprintf("%s; %s", w.Body.String(), c.GetString(service.OpsUpstreamErrorMessageKey)))
			if tc.status == 200 {
				require.Equal(t, 1, upstream.sends)
				require.Equal(t, "user", gjson.GetBytes(upstream.body, "input.0.role").String())
				require.Equal(t, "Zml4dHVyZQ==", gjson.GetBytes(upstream.body, "input.1.result").String())
				require.Equal(t, "call_original", gjson.GetBytes(upstream.body, "input.3.call_id").String())
				require.Equal(t, "preserve the genuine result", gjson.GetBytes(upstream.body, "input.3.output").String())
				if previous != "" {
					require.Equal(t, previous, gjson.GetBytes(upstream.body, "previous_response_id").String())
				}
			} else {
				require.Zero(t, upstream.sends, "do not dispatch or replay a damaged/unauthorized continuation")
				require.Contains(t, w.Body.String(), "invalid_request_error")
			}
		})
	}
}
