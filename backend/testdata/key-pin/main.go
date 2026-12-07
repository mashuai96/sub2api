// An isolated synthetic upstream. It never contacts another service.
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
var down bool

func response(body map[string]any, route string) map[string]any {
	return map[string]any{"id": fmt.Sprintf("resp_mock_%d", time.Now().UnixNano()), "object": "response", "created_at": time.Now().Unix(), "status": "completed", "model": body["model"],
		"output": []any{map[string]any{"id": "msg_mock", "type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": "Synthetic completion " + route, "annotations": []any{}}}}},
		"usage":  map[string]any{"input_tokens": 100, "output_tokens": 250, "total_tokens": 350, "input_tokens_details": map[string]any{"cached_tokens": 0}}}
}
func events(body map[string]any, route string) []map[string]any {
	r := response(body, route)
	return []map[string]any{{"type": "response.created", "response": map[string]any{"id": r["id"], "object": "response", "status": "in_progress", "model": body["model"], "output": []any{}}},
		{"type": "response.output_text.delta", "delta": "Synthetic completion " + route, "output_index": 0, "content_index": 0, "item_id": "msg_mock"},
		{"type": "response.completed", "response": r}}
}
func main() {
	http.HandleFunc("/control", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPost {
			var b struct {
				Down bool `json:"down"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			down = b.Down
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"down": down, "counts": counts})
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
			if err != nil {
				return
			}
			defer c.CloseNow()
			for {
				_, raw, err := c.Read(r.Context())
				if err != nil {
					return
				}
				var b map[string]any
				if json.Unmarshal(raw, &b) != nil {
					return
				}
				mu.Lock()
				counts[r.URL.Path]++
				mu.Unlock()
				for i, event := range events(b, r.URL.Path) {
					event["sequence_number"] = i
					data, _ := json.Marshal(event)
					if c.Write(r.Context(), websocket.MessageText, data) != nil {
						return
					}
				}
			}
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		counts[r.URL.Path]++
		failed := down
		mu.Unlock()
		if failed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(503)
			fmt.Fprint(w, `{"error":{"message":"Synthetic upstream unavailable","type":"upstream_error"}}`)
			return
		}
		if stream, _ := b["stream"].(bool); stream {
			w.Header().Set("Content-Type", "text/event-stream")
			for i, event := range events(b, r.URL.Path) {
				event["sequence_number"] = i
				data, _ := json.Marshal(event)
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], data)
				w.(http.Flusher).Flush()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response(b, r.URL.Path))
	})
	server := &http.Server{Addr: ":8084", ReadHeaderTimeout: 5 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		panic(err)
	}
}
