// Package imagemcp adapts existing authenticated image routes without adding a
// second scheduler, wallet or task store.
package imagemcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxBody = 1 << 20
const maxResult = 2 << 20

type requestKey struct{}
type envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	ID      json.RawMessage `json:"id"`
}

var taskID = regexp.MustCompile(`^imgtask_[a-f0-9]{32}$`)

// NewHandler only dispatches fixed local routes through the supplied router.
// Every request is authenticated by the existing usage endpoint. Each image
// operation then goes through its full normal admission and ownership checks.
func NewHandler(dispatcher http.Handler, origins []string) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "riyue-image", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Image tools use your existing API key, permissions and billing. Catalog visibility is not proof generation will succeed. generate_image costs allowance and must be explicitly requested. After submission, query its task ID. Never automatically repeat a submission after timeout, cancellation or uncertain result.",
	})
	textField := func(max int) map[string]any {
		return map[string]any{"type": "string", "minLength": 1, "maxLength": max}
	}
	object := func(fields map[string]any, required ...string) map[string]any {
		result := map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
		if len(required) > 0 {
			result["required"] = required
		}
		return result
	}
	specs := []struct {
		name, description string
		readOnly          bool
		schema            map[string]any
	}{
		{"list_image_models", "List image models exposed by the existing image catalog. This is a read-only query; it does not generate an image.", true, object(map[string]any{})},
		{"image_doctor", "Check whether the existing image catalog is accessible. Does not test generation or claim provider readiness.", true, object(map[string]any{})},
		{"explain_image_capability", "Find a model in the image catalog; unknown size or format support remains unknown.", true, object(map[string]any{"model": textField(256)}, "model")},
		{"generate_image", "Submit ONE paid image task through the existing async image gateway. Returns a task ID. Do not retry automatically.", false, object(map[string]any{"model": textField(256), "prompt": textField(16000), "size": textField(64), "quality": textField(32)}, "model", "prompt")},
		{"get_image_task", "Read an existing task owned by this API key, including its result when available. Never submits a new task.", true, object(map[string]any{"task_id": map[string]any{"type": "string", "pattern": taskID.String()}}, "task_id")},
	}
	for _, spec := range specs {
		name := spec.name
		mcp.AddTool(server, &mcp.Tool{Name: name, Description: spec.description, InputSchema: spec.schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: spec.readOnly}}, func(ctx context.Context, _ *mcp.CallToolRequest, args map[string]any) (*mcp.CallToolResult, any, error) {
			req, _ := ctx.Value(requestKey{}).(*http.Request)
			if req == nil {
				return failure("Authenticated request context is unavailable"), nil, nil
			}
			// The SDK may detach its context; preserve the original HTTP cancellation.
			return execute(req.Context(), dispatcher, req, name, args), nil, nil
		})
	}
	protection := http.NewCrossOriginProtection()
	for _, origin := range origins {
		if origin != "*" {
			_ = protection.AddTrustedOrigin(strings.TrimSpace(origin))
		}
	}
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, CrossOriginProtection: protection})
	slots := make(chan struct{}, 64)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !originAllowed(r, origins) {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Use POST", http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 16384 {
			http.Error(w, "API key required", http.StatusUnauthorized)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			http.Error(w, "Use application/json", http.StatusUnsupportedMediaType)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "Request too large", http.StatusRequestEntityTooLarge)
			return
		}
		var rpc envelope
		if len(bytes.TrimSpace(body)) == 0 || bytes.TrimSpace(body)[0] != '{' || json.Unmarshal(body, &rpc) != nil || rpc.JSONRPC != "2.0" || rpc.Method == "" {
			http.Error(w, "One JSON-RPC request is required", http.StatusBadRequest)
			return
		}
		if rpc.Method == "tools/call" && (len(rpc.ID) == 0 || string(rpc.ID) == "null") {
			http.Error(w, "Tool calls require a response ID", http.StatusBadRequest)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "3")
			http.Error(w, "MCP capacity reached", http.StatusTooManyRequests)
			return
		}
		authCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		code, _, authErr := dispatch(authCtx, dispatcher, r, "GET", "/v1/usage", nil)
		cancel()
		if authErr != nil || code < 200 || code >= 300 {
			if code < 400 || code > 599 {
				code = http.StatusServiceUnavailable
			}
			http.Error(w, "API key authentication unavailable or denied", code)
			return
		}
		// Context belongs only to this request; no credentials are stored in sessions.
		r = r.WithContext(context.WithValue(r.Context(), requestKey{}, r))
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		transport.ServeHTTP(noStoreResponse{w}, r)
	})
}

func execute(ctx context.Context, router http.Handler, req *http.Request, name string, args map[string]any) *mcp.CallToolResult {
	// Single-image tools use the same authorized model catalog as the normal
	// gateway. The Gemini batch catalog has a separate switch and permissions.
	method, path := "GET", "/v1/models"
	var body []byte
	switch name {
	case "generate_image":
		model, _ := args["model"].(string)
		prompt, _ := args["prompt"].(string)
		if strings.TrimSpace(model) == "" || len(model) > 256 || strings.TrimSpace(prompt) == "" || len(prompt) > 64000 {
			return failure("model and prompt are required")
		}
		payload := map[string]any{"model": model, "prompt": prompt, "n": 1}
		for _, field := range []string{"size", "quality"} {
			if value, ok := args[field].(string); ok {
				payload[field] = value
			}
		}
		body, _ = json.Marshal(payload)
		method = "POST"
		path = "/v1/images/generations/async"
	case "get_image_task":
		id, _ := args["task_id"].(string)
		if !taskID.MatchString(id) {
			return failure("Invalid task ID")
		}
		path = "/v1/images/tasks/" + id
	case "list_image_models", "image_doctor", "explain_image_capability":
	default:
		return failure("Unknown tool")
	}
	code, raw, err := dispatch(ctx, router, req, method, path, body)
	if err != nil {
		return failure("Gateway result is uncertain. Check existing task or usage history; do not resubmit automatically.")
	}
	if code < 200 || code >= 300 {
		return failure(fmt.Sprintf("Existing image gateway returned HTTP %d. Check key permissions, feature configuration and usage. Do not automatically retry generation.", code))
	}
	var value map[string]any
	if json.Unmarshal(raw, &value) != nil {
		return failure("Invalid gateway response. Check task or usage history before further action.")
	}
	var result any
	switch name {
	case "list_image_models", "image_doctor", "explain_image_capability":
		models := []map[string]any{}
		data, ok := value["data"].([]any)
		if !ok {
			return failure("Image catalog format is unavailable")
		}
		for _, item := range data {
			if m, ok := item.(map[string]any); ok {
				if id, ok := m["id"].(string); ok && isNativeImageModel(id) {
					models = append(models, map[string]any{"id": id, "provider": m["provider"]})
				}
			}
		}
		if name == "explain_image_capability" {
			wanted, _ := args["model"].(string)
			found := false
			for _, m := range models {
				if m["id"] == wanted {
					found = true
				}
			}
			result = map[string]any{"model": wanted, "listed": found, "size_support": "unknown", "quality_support": "unknown", "note": "Catalog listing does not verify generation. Use documented model parameters."}
		} else if name == "image_doctor" {
			result = map[string]any{"catalog_accessible": true, "model_count": len(models), "generation_tested": false}
		} else {
			result = map[string]any{"data": models}
		}
	default:
		clean := map[string]any{}
		for _, key := range []string{"id", "task_id", "status", "object", "created_at", "completed_at", "expires_at", "http_status"} {
			if v, ok := value[key]; ok {
				clean[key] = v
			}
		}
		if name == "generate_image" {
			id, _ := clean["id"].(string)
			if !taskID.MatchString(id) {
				return failure("Task identity is missing. Check usage; do not resubmit automatically.")
			}
		}
		urls := []string{}
		seenURLs := map[string]bool{}
		appendURL := func(u string) {
			if safeURL(u) && !seenURLs[u] {
				seenURLs[u] = true
				urls = append(urls, u)
			}
		}
		if u, ok := value["image_url"].(string); ok {
			appendURL(u)
		}
		if output, ok := value["result"].(map[string]any); ok {
			if data, ok := output["data"].([]any); ok {
				for _, item := range data {
					if m, ok := item.(map[string]any); ok {
						if u, ok := m["url"].(string); ok {
							appendURL(u)
						}
					}
				}
			}
		}
		if len(urls) > 0 {
			clean["image_urls"] = urls
		}
		// Authenticated same-gateway content reads also support HTTP-only object
		// storage without exposing its link to a browser's mixed-content policy.
		id, _ := clean["id"].(string)
		if taskID.MatchString(id) {
			paths := []string{}
			if values, ok := value["image_content_paths"].([]any); ok {
				for _, item := range values {
					path, ok := item.(string)
					prefix := "/v1/images/tasks/" + id + "/content/"
					if !ok || !strings.HasPrefix(path, prefix) {
						continue
					}
					index, err := strconv.Atoi(strings.TrimPrefix(path, prefix))
					if err == nil && index >= 0 && index < 16 && path == prefix+strconv.Itoa(index) {
						paths = append(paths, path)
					}
					if len(paths) == 4 {
						break
					}
				}
			}
			if len(paths) > 0 {
				clean["image_content_paths"] = paths
			}
		}
		result = clean
	}
	encoded, err := json.Marshal(result)
	if err != nil || len(encoded) > maxResult {
		return failure("Result too large")
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}}}
}

func dispatch(ctx context.Context, router http.Handler, original *http.Request, method, path string, body []byte) (int, []byte, error) {
	if ctx.Err() != nil {
		return 0, nil, ctx.Err()
	}
	req := original.Clone(ctx)
	req.Method = method
	req.URL = &url.URL{Path: path}
	req.RequestURI = path
	req.ContentLength = int64(len(body))
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = nil
	// This is an in-process dispatch to the same server, not an external fetch.
	// Preserve configured forwarding headers so IP ACLs see the original request.
	req.Header = original.Header.Clone()
	for _, key := range []string{"Cookie", "Content-Length", "Mcp-Session-Id", "Mcp-Protocol-Version", "Last-Event-Id"} {
		req.Header.Del(key)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	out := &boundedResponse{header: make(http.Header)}
	router.ServeHTTP(out, req)
	if out.overflow {
		return out.status, nil, fmt.Errorf("result too large")
	}
	if ctx.Err() != nil {
		return out.status, nil, ctx.Err()
	}
	return out.status, out.body.Bytes(), nil
}
func failure(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}

// Restrict the catalog to models handled by the existing OpenAI/Grok Images
// endpoint. Text models with image INPUT are not image generation models.
func isNativeImageModel(id string) bool {
	name := strings.ToLower(strings.TrimSpace(id))
	return strings.HasPrefix(name, "gpt-image-") || strings.HasPrefix(name, "dall-e-") ||
		strings.HasPrefix(name, "grok-imagine-image") || strings.HasPrefix(name, "grok-2-image")
}
func safeURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
func originAllowed(r *http.Request, origins []string) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	for _, o := range origins {
		if o != "*" && o == raw {
			return true
		}
	}
	return false
}

type boundedResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (w *boundedResponse) Header() http.Header { return w.header }
func (w *boundedResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *boundedResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	if w.body.Len()+len(p) > maxResult {
		w.overflow = true
	} else if !w.overflow {
		_, _ = w.body.Write(p)
	}
	return len(p), nil
}

type noStoreResponse struct{ http.ResponseWriter }

func (w noStoreResponse) WriteHeader(status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(status)
}
func (w noStoreResponse) Write(p []byte) (int, error) {
	w.Header().Set("Cache-Control", "no-store")
	return w.ResponseWriter.Write(p)
}
func (w noStoreResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
