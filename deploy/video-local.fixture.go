// Isolated acceptance fixture. This is never included in the production binary.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type job struct {
	ID, Model, Scenario string
	Polls, Downloads    int
	Seconds             int
	Resolution          string
}

var mu sync.Mutex
var jobs = map[string]*job{}
var submissions, textRequests int

func send(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
func value(m map[string]any, key string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}
func setting(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func main() {
	if os.Getenv("LOCAL_INGRESS") == "true" {
		for port, target := range map[string]string{"19090": setting("FIXTURE_APP", "http://203.0.113.5:8080"), "19092": setting("FIXTURE_STORAGE", "http://203.0.113.3:19092"), "19093": setting("FIXTURE_ORIGIN", "http://203.0.113.4:8081")} {
			u, _ := url.Parse(target)
			proxy := httputil.NewSingleHostReverseProxy(u)
			proxy.FlushInterval = -1
			go func(port string) { log.Fatal(http.ListenAndServe(":"+port, proxy)) }(port)
		}
		select {}
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			send(w, map[string]bool{"ok": true})
			return
		}
		if r.URL.Path == "/control/stats" {
			mu.Lock()
			defer mu.Unlock()
			send(w, map[string]any{"jobs": jobs, "submissions": submissions, "text_requests": textRequests})
			return
		}
		if r.URL.Path == "/control/release" && r.Method == http.MethodPost {
			mu.Lock()
			j := jobs[r.URL.Query().Get("task_id")]
			if j != nil {
				j.Scenario = "normal"
			}
			mu.Unlock()
			send(w, map[string]bool{"released": j != nil})
			return
		}
		if r.URL.Path == "/v1/chat/completions" || r.URL.Path == "/v1/responses" {
			text(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/video/") {
			id := strings.TrimPrefix(r.URL.Path, "/video/")
			mu.Lock()
			j := jobs[id]
			if j == nil {
				mu.Unlock()
				http.NotFound(w, r)
				return
			}
			j.Downloads++
			fail := j.Scenario == "storage_retry" && j.Downloads == 1
			mu.Unlock()
			if fail {
				http.Error(w, "synthetic download outage", 503)
				return
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"))
			_, _ = w.Write(make([]byte, 1<<20))
			return
		}
		if r.Method == http.MethodPost {
			var data map[string]any
			if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&data); err != nil {
				http.Error(w, "invalid JSON", 400)
				return
			}
			prompt := value(data, "prompt")
			if input, ok := data["input"].(map[string]any); ok {
				prompt = value(input, "prompt")
			}
			if content, ok := data["content"].([]any); ok && len(content) > 0 {
				if item, ok := content[0].(map[string]any); ok {
					prompt = value(item, "text")
				}
			}
			scenario := strings.TrimPrefix(prompt, "scenario:")
			params := data
			if p, ok := data["parameters"].(map[string]any); ok {
				params = p
			}
			seconds := 5
			if n, ok := params["duration"].(float64); ok {
				seconds = int(n)
			}
			res := strings.ToLower(value(params, "resolution"))
			if res == "" {
				res = "720p"
			}
			mu.Lock()
			submissions++
			id := fmt.Sprintf("fixture-%d", submissions)
			jobs[id] = &job{ID: id, Model: value(data, "model"), Scenario: scenario, Seconds: seconds, Resolution: res}
			mu.Unlock()
			if scenario == "unknown" {
				if h, ok := w.(http.Hijacker); ok {
					conn, _, _ := h.Hijack()
					_ = conn.Close()
					return
				}
			}
			send(w, map[string]any{"id": id, "task_id": id, "output": map[string]any{"task_id": id}, "base_resp": map[string]any{"status_code": 0}})
			return
		}
		id := r.URL.Query().Get("task_id")
		if id == "" {
			id = r.URL.Query().Get("file_id")
		}
		if id == "" {
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			id = parts[len(parts)-1]
		}
		mu.Lock()
		j := jobs[id]
		if j == nil {
			mu.Unlock()
			http.NotFound(w, r)
			return
		}
		j.Polls++
		copy := *j
		mu.Unlock()
		link := setting("FIXTURE_ORIGIN", "http://203.0.113.4:8081") + "/video/" + id
		if copy.Scenario == "ssrf" {
			link = "http://127.0.0.1:8080/health"
		}
		state := "succeeded"
		if copy.Polls < 2 || copy.Scenario == "long" {
			state = "processing"
		}
		if copy.Scenario == "failed" {
			state = "failed"
		}
		if copy.Scenario == "badprice" {
			copy.Resolution = "1080p"
		}
		if copy.Scenario == "overduration" {
			copy.Seconds = 60
		}
		if strings.Contains(r.URL.Path, "/files/retrieve") {
			send(w, map[string]any{"file": map[string]any{"download_url": link}, "base_resp": map[string]any{"status_code": 0}})
			return
		}
		if strings.Contains(r.URL.Path, "/query/video_generation") {
			mm := map[string]string{"succeeded": "Success", "processing": "Processing", "failed": "Fail"}[state]
			send(w, map[string]any{"status": mm, "file_id": id, "base_resp": map[string]any{"status_code": 0}})
			return
		}
		send(w, map[string]any{"id": id, "status": state, "url": link, "duration": copy.Seconds, "resolution": copy.Resolution,
			"content": map[string]any{"video_url": link, "duration": copy.Seconds, "resolution": copy.Resolution},
			"video":   map[string]any{"url": link, "duration": copy.Seconds},
			"output":  map[string]any{"task_id": id, "task_status": strings.ToUpper(state), "video_url": link},
			"usage":   map[string]any{"duration": copy.Seconds, "video_resolution": copy.Resolution}})
	})
	log.Fatal(http.ListenAndServe(":8081", nil))
}
func text(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		http.Error(w, "invalid", 400)
		return
	}
	mu.Lock()
	textRequests++
	id := fmt.Sprintf("synthetic-text-%d", textRequests)
	mu.Unlock()
	model := value(data, "model")
	stream, _ := data["stream"].(bool)
	if strings.HasSuffix(r.URL.Path, "/chat/completions") {
		if !stream {
			send(w, map[string]any{"id": id, "object": "chat.completion", "model": model, "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "synthetic-ok"}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 3, "total_tokens": 13}, "service_tier": "default"})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, item := range []map[string]any{{"id": id, "object": "chat.completion.chunk", "model": model, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": "synthetic-ok"}}}}, {"id": id, "object": "chat.completion.chunk", "model": model, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 3, "total_tokens": 13}, "service_tier": "default"}} {
			b, _ := json.Marshal(item)
			fmt.Fprintf(w, "data: %s\n\n", b)
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		return
	}
	response := map[string]any{"id": "resp_" + id, "object": "response", "status": "completed", "created_at": time.Now().Unix(), "model": model, "service_tier": "default", "output": []any{map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "synthetic-ok"}}}}, "usage": map[string]any{"input_tokens": 10, "output_tokens": 3, "total_tokens": 13}}
	if !stream {
		send(w, response)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range []map[string]any{{"type": "response.created", "response": map[string]any{"id": response["id"], "model": model, "status": "in_progress"}}, {"type": "response.output_text.delta", "delta": "synthetic-ok", "item_id": "msg_fixture", "output_index": 0, "content_index": 0}, {"type": "response.completed", "response": response}} {
		b, _ := json.Marshal(event)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], b)
		w.(http.Flusher).Flush()
	}
}
