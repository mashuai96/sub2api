package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

// Synthetic mixed history: tool pairs, images, readable and opaque messages.
// This measures the preparation pipeline only, not provider inference or queues.
func ms49BenchmarkBody(mebibytes int) []byte {
	input := make([]any, 0)
	for i := 0; i < mebibytes*16; i++ {
		payload := strings.Repeat(fmt.Sprintf("fixture-%08d-0123456789abcdef ", i), 1900)
		switch i % 4 {
		case 0:
			input = append(input, map[string]any{"type": "message", "role": "user", "content": []any{
				map[string]any{"type": "input_text", "text": payload}}})
		case 1:
			input = append(input, map[string]any{"type": "function_call", "name": "fixture_tool", "call_id": fmt.Sprintf("c%d", i), "arguments": `{"n":9007199254740993}`},
				map[string]any{"type": "function_call_output", "call_id": fmt.Sprintf("c%d", i), "output": payload})
		case 2:
			input = append(input, map[string]any{"type": "message", "role": "user", "content": []any{
				map[string]any{"type": "input_image", "image_url": "data:image/png;base64," + payload}}})
		case 3:
			input = append(input, map[string]any{"type": "agent_message", "author": "fixture", "encrypted_content": payload},
				map[string]any{"type": "reasoning", "id": "rs_fixture", "status": "completed", "encrypted_content": "opaque", "summary": nil})
		}
	}
	body, err := json.Marshal(map[string]any{"model": "fixture-model", "store": false, "input": input,
		"tools": []any{map[string]any{"type": "function", "name": "fixture_tool", "parameters": map[string]any{"type": "object"}}}})
	if err != nil {
		panic(err)
	}
	return body
}

func BenchmarkMS49Preparation(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	for _, size := range []int{1, 20, 65} {
		body := ms49BenchmarkBody(size)
		for _, kind := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
			b.Run(fmt.Sprintf("%dMiB/%s", size, kind), func(b *testing.B) {
				cfg := &config.Config{}
				cfg.Gateway.DisableEncryptedAgentOwnerBinding = true
				svc := &OpenAIGatewayService{cfg: cfg}
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: kind, Credentials: map[string]any{"api_key": "fixture-only", "access_token": "fixture-only"}}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				c.Set("api_key", &APIKey{ID: 123, GroupID: int64Ptr(123)})
				b.ReportAllocs()
				b.SetBytes(int64(len(body)))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					ctx, done := ms49BenchContext(context.Background())
					prepared, err := ms49BenchMetadata(svc, ctx, body)
					if err != nil {
						b.Fatal(err)
					}
					ctx = svc.WithOpenAIAgentMessageRecovery(ctx, c, prepared, "fixture-session", "fixture-model")
					ctx, projected, err := svc.prepareOpenAIAgentOAuthReplay(ctx, account, prepared)
					if err != nil {
						b.Fatal(err)
					}
					req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://fixture.invalid/v1/responses", bytes.NewReader(projected))
					if err != nil {
						b.Fatal(err)
					}
					ms49BenchBind(req, projected)
					finish, err := svc.prepareOpenAIAgentRecoveryAttempt(ctx, account, req)
					if err != nil {
						b.Fatal(err)
					}
					finish(false)
					done()
				}
			})
		}
	}
}
