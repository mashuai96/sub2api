package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoTaskErrorPreservesStatusWithoutLeakingCause(t *testing.T) {
	for _, status := range []int{400, 403, 404, 409, 429, 502, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			r := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(r)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/tasks/test", nil)
			err := infraerrors.New(status, "VIDEO_TEST", "safe message").WithCause(errors.New("https://upstream.invalid/private?token=secret"))
			videoTaskError(c, fmt.Errorf("wrapped: %w", err))
			require.Equal(t, status, r.Code)
			require.JSONEq(t, `{"error":{"type":"VIDEO_TEST","code":"VIDEO_TEST","message":"safe message"}}`, r.Body.String())
			require.Equal(t, "no-store", r.Header().Get("Cache-Control"))
		})
	}
}

func TestVideoTaskUnknownErrorIsPrivate(t *testing.T) {
	r := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(r)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/tasks/test", nil)
	videoTaskError(c, errors.New("download https://upstream.invalid/private?token=secret failed"))
	require.Equal(t, http.StatusInternalServerError, r.Code)
	require.NotContains(t, r.Body.String(), "upstream.invalid")
	require.NotContains(t, r.Body.String(), "secret")
}
