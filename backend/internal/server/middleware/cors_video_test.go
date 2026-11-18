package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCORSVideoErrorsAndPreflight(t *testing.T) {
	r := gin.New()
	r.Use(CORS(config.CORSConfig{AllowedOrigins: []string{"https://canvas.best"}}))
	r.POST("/v1/videos", func(c *gin.Context) { c.AbortWithStatusJSON(400, gin.H{"error": "invalid_video_request"}) })
	r.GET("/v1/videos/:id", func(c *gin.Context) { c.AbortWithStatusJSON(401, gin.H{"error": "API_KEY_REQUIRED"}) })
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"POST", "/v1/videos", 400}, {"GET", "/v1/videos/test", 401}, {"OPTIONS", "/v1/videos", 204}} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Origin", "https://canvas.best")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "Authorization,Content-Type,Idempotency-Key")
		r.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, []string{"https://canvas.best"}, w.Header().Values("Access-Control-Allow-Origin"))
		require.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"))
		require.Contains(t, w.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key")
		require.Contains(t, w.Header().Get("Access-Control-Expose-Headers"), "Retry-After")
	}
}
