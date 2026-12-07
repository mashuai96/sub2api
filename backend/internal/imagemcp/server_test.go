package imagemcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const testTask = "imgtask_0123456789abcdef0123456789abcdef"

func TestCatalogUsesNormalModelsWhenBatchImagesDisabled(t *testing.T) {
	var batch, generated atomic.Int32
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/usage":
			jsonReply(w, map[string]any{"isValid": true})
		case "/v1/models":
			jsonReply(w, map[string]any{"data": []any{map[string]any{"id": "gpt-image-2"}, map[string]any{"id": "gpt-image-2.6"}, map[string]any{"id": "gpt-6-astra"}, map[string]any{"id": "gpt-vision-input"}}})
		case "/v1/images/batches/models":
			batch.Add(1)
			w.WriteHeader(404)
		default:
			generated.Add(1)
			w.WriteHeader(404)
		}
	}), nil)
	status, result := call(t, h, "authorized", "list_image_models", map[string]any{})
	require.Equal(t, 200, status)
	require.NotEqual(t, true, payload(t, result)["isError"])
	require.Contains(t, textResult(t, result), "gpt-image-2")
	require.NotContains(t, textResult(t, result), "gpt-6-astra")
	require.NotContains(t, textResult(t, result), "vision-input")
	require.Zero(t, batch.Load())
	require.Zero(t, generated.Load())
}

func rpcRequest(t *testing.T, h http.Handler, key, method string, params any) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	require.NoError(t, err)
	req := httptest.NewRequest("POST", "https://site.example/api/mcp/image", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var value map[string]any
	if w.Code == 200 {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &value), w.Body.String())
	}
	return w.Code, value
}
func call(t *testing.T, h http.Handler, key, name string, args map[string]any) (int, map[string]any) {
	return rpcRequest(t, h, key, "tools/call", map[string]any{"name": name, "arguments": args})
}
func payload(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	result, ok := body["result"].(map[string]any)
	require.True(t, ok, body)
	return result
}
func textResult(t *testing.T, body map[string]any) string {
	t.Helper()
	return payload(t, body)["content"].([]any)[0].(map[string]any)["text"].(string)
}
func jsonReply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestDiscoveryRequiresAuthAndExposesOnlyImageTools(t *testing.T) {
	var generations atomic.Int32
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path != "/v1/usage" {
			generations.Add(1)
		}
		jsonReply(w, map[string]any{"remaining": 100})
	}), nil)
	status, _ := rpcRequest(t, h, "bad", "tools/list", map[string]any{})
	require.Equal(t, 401, status)
	status, body := rpcRequest(t, h, "good", "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"}})
	require.Equal(t, 200, status)
	require.Equal(t, "riyue-image", payload(t, body)["serverInfo"].(map[string]any)["name"])
	status, body = rpcRequest(t, h, "good", "tools/list", map[string]any{})
	require.Equal(t, 200, status)
	var names []string
	for _, item := range payload(t, body)["tools"].([]any) {
		names = append(names, item.(map[string]any)["name"].(string))
	}
	require.ElementsMatch(t, []string{"list_image_models", "image_doctor", "explain_image_capability", "generate_image", "get_image_task"}, names)
	require.Zero(t, generations.Load())
}

func TestSubmissionUsesExistingRouteOnceAndReturnsOwnedTask(t *testing.T) {
	var submitted atomic.Int32
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Empty(t, r.Header.Get("Cookie"))
		require.Empty(t, r.Header.Get("Mcp-Session-Id"))
		switch r.URL.Path {
		case "/v1/usage":
			jsonReply(w, map[string]any{"remaining": 1})
		case "/v1/images/generations/async":
			submitted.Add(1)
			require.Equal(t, "POST", r.Method)
			require.Equal(t, "Bearer owner", r.Header.Get("Authorization"))
			var v map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&v))
			require.Equal(t, float64(1), v["n"])
			require.Equal(t, "model-a", v["model"])
			require.Equal(t, "a scene", v["prompt"])
			w.WriteHeader(202)
			jsonReply(w, map[string]any{"id": testTask, "task_id": testTask, "status": "processing", "secret": "DO_NOT_RETURN"})
		case "/v1/images/tasks/" + testTask:
			if r.Header.Get("Authorization") != "Bearer owner" {
				w.WriteHeader(403)
				return
			}
			jsonReply(w, map[string]any{"id": testTask, "status": "completed", "image_url": "https://images.example/result.png", "error": map[string]any{"credentials": "DO_NOT_RETURN"}})
		default:
			w.WriteHeader(404)
		}
	}), nil)
	status, body := call(t, h, "owner", "generate_image", map[string]any{"model": "model-a", "prompt": "a scene"})
	require.Equal(t, 200, status)
	require.NotEqual(t, true, payload(t, body)["isError"])
	require.Contains(t, textResult(t, body), testTask)
	require.NotContains(t, textResult(t, body), "DO_NOT_RETURN")
	require.Equal(t, int32(1), submitted.Load())
	_, body = call(t, h, "other", "get_image_task", map[string]any{"task_id": testTask})
	require.Equal(t, true, payload(t, body)["isError"])
	require.NotContains(t, textResult(t, body), "result.png")
	_, body = call(t, h, "owner", "get_image_task", map[string]any{"task_id": testTask})
	require.Contains(t, textResult(t, body), "result.png")
	require.Equal(t, int32(1), submitted.Load())
}

func TestCatalogDoesNotInventCapabilitiesOrReturnSecrets(t *testing.T) {
	var writes atomic.Int32
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
		}
		if r.URL.Path == "/v1/usage" {
			jsonReply(w, map[string]any{})
			return
		}
		jsonReply(w, map[string]any{"data": []any{map[string]any{"id": "gpt-image-2", "provider": "openai", "credential": "PRIVATE"}}})
	}), nil)
	for _, name := range []string{"list_image_models", "image_doctor", "explain_image_capability"} {
		args := map[string]any{}
		if name == "explain_image_capability" {
			args["model"] = "gpt-image-2"
		}
		_, body := call(t, h, "good", name, args)
		require.NotEqual(t, true, payload(t, body)["isError"])
		require.NotContains(t, textResult(t, body), "PRIVATE")
		if name == "explain_image_capability" {
			require.Contains(t, textResult(t, body), "unknown")
		}
	}
	require.Zero(t, writes.Load())
}

func TestUncertainSubmissionIsNotRetried(t *testing.T) {
	for _, code := range []int{403, 409, 429, 500, 503} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var writes int
			h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/usage" {
					jsonReply(w, map[string]any{})
					return
				}
				writes++
				w.WriteHeader(code)
				_, _ = io.WriteString(w, "upstream private secret")
			}), nil)
			_, body := call(t, h, "owner", "generate_image", map[string]any{"model": "a", "prompt": "a"})
			require.Equal(t, true, payload(t, body)["isError"])
			require.Equal(t, 1, writes)
			require.NotContains(t, textResult(t, body), "private secret")
		})
	}
}

func TestInvalidEnvelopeAndArgumentsNeverGenerate(t *testing.T) {
	var writes atomic.Int32
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			writes.Add(1)
		}
		jsonReply(w, map[string]any{})
	}), nil)
	for _, body := range []string{
		"[]", "null", "{}", strings.Repeat(" ", maxBody+1),
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"generate_image","arguments":{"model":"a","prompt":"b"}}}`,
	} {
		req := httptest.NewRequest("POST", "https://site.example/api/mcp/image", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer good")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.GreaterOrEqual(t, w.Code, 400)
	}
	for _, args := range []map[string]any{{"model": "a", "prompt": "b", "n": 5}, {"model": "a"}, {"model": "a", "prompt": "b", "url": "http://private"}} {
		_, body := call(t, h, "good", "generate_image", args)
		require.True(t, body["error"] != nil || payload(t, body)["isError"] == true)
	}
	_, body := call(t, h, "good", "get_image_task", map[string]any{"task_id": "../../other"})
	require.True(t, body["error"] != nil || payload(t, body)["isError"] == true)
	require.Zero(t, writes.Load())
}

func TestOriginsAndMethods(t *testing.T) {
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { jsonReply(w, map[string]any{}) }), []string{"https://console.example"})
	for _, tc := range []struct {
		method, origin string
		want           int
	}{{"GET", "", 405}, {"DELETE", "", 405}, {"POST", "https://evil.example", 403}, {"POST", "null", 403}, {"POST", "https://console.example", 200}, {"POST", "https://site.example", 200}} {
		req := httptest.NewRequest(tc.method, "https://site.example/api/mcp/image", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Authorization", "Bearer good")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.Equal(t, tc.want, w.Code, w.Body.String())
	}
}

func TestCancellationAndBoundedResults(t *testing.T) {
	var calls int
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := execute(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }), httptest.NewRequest("POST", "https://site.example", nil), "generate_image", map[string]any{"model": "a", "prompt": "b"})
	require.True(t, result.IsError)
	require.Zero(t, calls)
	result = execute(context.Background(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", maxResult+1))
	}), httptest.NewRequest("POST", "https://site.example", nil), "get_image_task", map[string]any{"task_id": testTask})
	require.True(t, result.IsError)
}

func TestConcurrentKeysRemainIsolated(t *testing.T) {
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/usage" {
			jsonReply(w, map[string]any{})
			return
		}
		jsonReply(w, map[string]any{"data": []any{map[string]any{"id": "gpt-image-" + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}}})
	}), nil)
	var wg sync.WaitGroup
	for _, key := range []string{"alpha", "beta", "gamma", "delta"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, body := call(t, h, key, "list_image_models", map[string]any{})
			require.Contains(t, textResult(t, body), key)
		}(key)
	}
	wg.Wait()
}

func TestDispatchPreservesOriginalIPHeadersButRemovesCookies(t *testing.T) {
	req := httptest.NewRequest("POST", "https://site.example/api/mcp/image", nil)
	req.Header.Set("Authorization", "Bearer key")
	req.Header.Set("X-Custom-Client-IP", "192.0.2.9")
	req.Header.Set("Cookie", "session=secret")
	req.Header.Set("Mcp-Session-Id", "old")
	code, _, err := dispatch(context.Background(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "192.0.2.9", r.Header.Get("X-Custom-Client-IP"))
		require.Empty(t, r.Header.Get("Cookie"))
		require.Empty(t, r.Header.Get("Mcp-Session-Id"))
		require.Equal(t, req.RemoteAddr, r.RemoteAddr)
		jsonReply(w, map[string]any{})
	}), req, "GET", "/v1/usage", nil)
	require.NoError(t, err)
	require.Equal(t, 200, code)
}

func TestGenerationReentersGatewayAdmissionAndHonorsAuditDenial(t *testing.T) {
	router := gin.New()
	var admissions, audits, generated int
	router.GET("/v1/usage", func(c *gin.Context) { c.JSON(200, gin.H{}) })
	gateway := router.Group("/v1", func(c *gin.Context) {
		admissions++
		require.Equal(t, "Bearer owner", c.GetHeader("Authorization"))
		c.Next()
	})
	gateway.POST("/images/generations/async", func(c *gin.Context) {
		audits++
		var body struct {
			Prompt string
		}
		require.NoError(t, c.ShouldBindJSON(&body))
		require.Equal(t, "audit blocked prompt", body.Prompt)
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "private audit reason"})
	}, func(c *gin.Context) {
		generated++
		c.JSON(202, gin.H{"id": testTask, "status": "processing"})
	})
	router.POST("/api/mcp/image", gin.WrapH(NewHandler(router, nil)))
	status, body := call(t, router, "owner", "generate_image", map[string]any{"model": "model-a", "prompt": "audit blocked prompt"})
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, true, payload(t, body)["isError"])
	require.Contains(t, textResult(t, body), "403")
	require.NotContains(t, textResult(t, body), "private audit reason")
	require.Equal(t, 1, admissions)
	require.Equal(t, 1, audits)
	require.Zero(t, generated)
}

func TestTaskResultDeduplicatesSummaryURLAndPreservesDistinctImages(t *testing.T) {
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/usage" {
			jsonReply(w, map[string]any{})
			return
		}
		require.Equal(t, "/v1/images/tasks/"+testTask, r.URL.Path)
		jsonReply(w, map[string]any{
			"id": testTask, "status": "completed",
			"image_url": "https://images.example/first.png",
			"result": map[string]any{"data": []any{
				map[string]any{"url": "https://images.example/first.png"},
				map[string]any{"url": "https://images.example/second.png"},
				map[string]any{"url": "https://images.example/second.png"},
				map[string]any{"url": "javascript:alert(1)"},
			}},
		})
	}), nil)
	status, body := call(t, h, "owner", "get_image_task", map[string]any{"task_id": testTask})
	require.Equal(t, http.StatusOK, status)
	var result struct {
		URLs []string `json:"image_urls"`
	}
	require.NoError(t, json.Unmarshal([]byte(textResult(t, body)), &result))
	require.Equal(t, []string{"https://images.example/first.png", "https://images.example/second.png"}, result.URLs)
}
