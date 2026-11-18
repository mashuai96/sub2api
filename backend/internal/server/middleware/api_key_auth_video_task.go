package middleware

import (
	"net/http"
	"strings"
)

// Retrieval still authenticates ownership, but an exhausted balance must not
// prevent delivery of work already reserved and paid for.
func isAsyncVideoTaskRead(method, path string) bool {
	if strings.HasPrefix(path, "/v1/") {
		path = strings.TrimPrefix(path, "/v1")
	}
	if !strings.HasPrefix(path, "/videos/") {
		return false
	}
	parts := strings.Split(path, "/")
	if len(parts) < 3 || parts[1] != "videos" {
		return false
	}
	if parts[2] == "tasks" {
		if method == http.MethodGet && len(parts) == 3 {
			return true
		}
		parts = append(parts[:2], parts[3:]...)
	}
	if len(parts) < 3 || !strings.HasPrefix(parts[2], "vidtask_") {
		return false
	}
	if method == http.MethodGet {
		return len(parts) == 3 || (len(parts) == 4 && parts[3] == "content")
	}
	return method == http.MethodPost && len(parts) == 4 && (parts[3] == "cancel" || parts[3] == "retry-storage")
}
