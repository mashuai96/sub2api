// Standalone, offline cache-billing fixture. Never linked into the application.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

var sequence atomic.Uint64

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodPost || (r.URL.Path != "/v1/responses" && r.URL.Path != "/v1/messages") {
			http.NotFound(w, r)
			return
		}
		var input struct {
			Model string `json:"model"`
			Stream bool `json:"stream"`
			Input json.RawMessage `json:"input"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			http.Error(w, "invalid synthetic request", 400)
			return
		}
		id := fmt.Sprintf("resp_cache_fixture_%d", sequence.Add(1))
		read := 8000
		if strings.Contains(string(input.Input), "zero-cache") { read = 0 }
		w.Header().Set("x-request-id", id)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/messages" {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "type": "message", "role": "assistant", "model": input.Model,
				"content": []any{map[string]any{"type": "text", "text": "synthetic-ok"}}, "stop_reason": "end_turn",
				"usage": map[string]any{"input_tokens": 10000-read, "cache_read_input_tokens": read, "output_tokens": 10}})
			return
		}
		response := map[string]any{"id": id, "object": "response", "status": "completed", "created_at": time.Now().Unix(), "model": input.Model,
			"output": []any{map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "synthetic-ok"}}}},
			"usage": map[string]any{"input_tokens": 10000, "input_tokens_details": map[string]any{"cached_tokens": read}, "output_tokens": 10, "total_tokens": 10010}}
		if !input.Stream { _ = json.NewEncoder(w).Encode(response); return }
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []map[string]any{
			{"type": "response.created", "response": map[string]any{"id": id, "model": input.Model, "status": "in_progress"}},
			{"type": "response.output_text.delta", "delta": "synthetic-ok", "item_id": "msg_fixture", "output_index": 0, "content_index": 0},
			{"type": "response.completed", "response": response},
		} {
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], data)
			w.(http.Flusher).Flush()
		}
	})
	if err := http.ListenAndServe(":8081", nil); err != nil { panic(err) }
}
