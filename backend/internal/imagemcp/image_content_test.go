package imagemcp

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImageMCPPreservesAuthenticatedContentWhenStorageUsesHTTP(t *testing.T) {
	var generated int
	path := "/v1/images/tasks/" + testTask + "/content/0"
	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/usage" {
			jsonReply(w, map[string]any{"isValid": true})
			return
		}
		if r.URL.Path == "/v1/images/tasks/"+testTask {
			require.Equal(t, "Bearer original-key", r.Header.Get("Authorization"))
			jsonReply(w, map[string]any{"id": testTask, "status": "completed", "image_url": "http://objects.example/result.png?signature=fixture", "image_content_paths": []any{path, "https://attacker.invalid/content", path + "?key=secret", "/v1/images/tasks/imgtask_other/content/0", path + "/../../admin"}})
			return
		}
		generated++
		w.WriteHeader(404)
	}), nil)
	status, body := call(t, h, "original-key", "get_image_task", map[string]any{"task_id": testTask})
	require.Equal(t, 200, status)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(textResult(t, body)), &result))
	require.Equal(t, []any{path}, result["image_content_paths"])
	require.NotContains(t, textResult(t, body), "signature")
	require.NotContains(t, textResult(t, body), "original-key")
	require.NotContains(t, result, "image_urls")
	require.Zero(t, generated)
}
