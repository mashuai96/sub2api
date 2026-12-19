// Local acceptance upstream. It never connects to an external service.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

var mu sync.Mutex
var counts = map[string]int{}
var targetDown bool

func record(path string) { mu.Lock(); counts[path]++; mu.Unlock() }
func events(body map[string]any, path string) []map[string]any {
	model, _ := body["model"].(string)
	id := fmt.Sprintf("resp_mock_%d", time.Now().UnixNano())
	output := []any{map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": "Synthetic completion from " + path, "annotations": []any{}}}}}
	response := map[string]any{"id": id, "object": "response", "created_at": time.Now().Unix(), "model": model, "status": "completed", "output": output, "service_tier": "priority", "usage": map[string]any{"input_tokens": 1000, "output_tokens": 300, "total_tokens": 1300, "input_tokens_details": map[string]any{"cached_tokens": 600}, "output_tokens_details": map[string]any{"reasoning_tokens": 0}}}
	return []map[string]any{
		{"type": "response.created", "sequence_number": 0, "response": map[string]any{"id": id, "status": "in_progress", "model": model}},
		{"type": "response.output_text.delta", "sequence_number": 1, "item_id": "msg_fixture", "output_index": 0, "content_index": 0, "delta": "Synthetic completion from " + path},
		{"type": "response.completed", "sequence_number": 2, "response": response},
	}
}
func main() {
	http.HandleFunc("/control", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == "POST" {
			var c struct {
				Down bool `json:"down"`
			}
			json.NewDecoder(r.Body).Decode(&c)
			targetDown = c.Down
		}
		json.NewEncoder(w).Encode(map[string]any{"counts": counts, "target_down": targetDown})
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		down := targetDown
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/target/") && down {
			http.Error(w, `{"error":{"type":"upstream_error","message":"synthetic target unavailable"}}`, 503)
			return
		}
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
			if err != nil {
				return
			}
			defer conn.CloseNow()
			for {
				_, raw, err := conn.Read(r.Context())
				if err != nil {
					return
				}
				var body map[string]any
				if json.Unmarshal(raw, &body) != nil {
					return
				}
				if v, ok := body["response"].(map[string]any); ok {
					body = v
				}
				record(r.URL.Path)
				for _, event := range events(body, r.URL.Path) {
					data, _ := json.Marshal(event)
					if conn.Write(r.Context(), websocket.MessageText, data) != nil {
						return
					}
				}
			}
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		record(r.URL.Path)
		if text, _ := body["input"].(string); strings.Contains(text, "HOLD_FIXTURE") {
			time.Sleep(1500 * time.Millisecond)
		}
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"id": "chatcmpl_mock", "object": "chat.completion", "created": time.Now().Unix(), "model": body["model"], "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "Synthetic chat"}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 1000, "completion_tokens": 300, "total_tokens": 1300, "prompt_tokens_details": map[string]any{"cached_tokens": 600}}})
			return
		}
		es := events(body, r.URL.Path)
		if stream, _ := body["stream"].(bool); !stream {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(es[2]["response"])
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		for _, event := range es {
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], data)
			w.(http.Flusher).Flush()
		}
	})
	server := &http.Server{Addr: ":8084", ReadHeaderTimeout: 5 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		panic(err)
	}
}
