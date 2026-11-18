package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoTaskErrorReturnsProviderReasonAndStatus(t *testing.T) {
	for _, status := range []int{400, 401, 403, 422, 429, 503} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
		failure := &service.VideoUpstreamFailure{Detail: service.VideoError{Code: "VIDEO_UPSTREAM_FAILED", Message: "only 720p is supported", UpstreamCode: "unsupported_resolution", UpstreamStatus: status}}
		videoTaskError(c, service.ErrVideoUpstreamFailed.WithCause(failure))
		want := status
		if status == 401 || status == 403 {
			want = 502
		}
		require.Equal(t, want, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var body struct {
			Error service.VideoError `json:"error"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, failure.Detail, body.Error)
	}
}
