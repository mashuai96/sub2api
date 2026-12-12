//go:build unit

package middleware

import (
	"bytes"
	"compress/gzip"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMS74SSEWire(t *testing.T) {
	t.Setenv("SUBMS_SSE_GZIP_GROUPS", "75")
	catalog := strings.Repeat(`{"name":"fixture","description":"read a specific resource"},`, 1200)
	for _, tt := range []struct {
		enc   string
		group int64
		zip   bool
	}{{"gzip, br", 75, true}, {"gzip;q=0, br", 75, false}, {"gzip", 74, false}, {"identity", 75, false}, {"gzip;q=0.3,identity;q=1", 75, false}, {"gzip;q=NaN", 75, false}} {
		r := gin.New()
		r.Use(StripExternalACXHeaders(), RequestTiming())
		var frame []byte
		var firstReady bool
		rec := httptest.NewRecorder()
		r.POST("/v1/responses", func(c *gin.Context) {
			require.Empty(t, c.GetHeader("X-ACX-Progress-Proof"))
			c.Set(string(ContextKeyAPIKey), &service.APIKey{ID: 3, UserID: 2, GroupID: &tt.group, Group: &service.Group{ID: tt.group, Platform: service.PlatformOpenAI}})
			c.Header("Content-Type", "text/event-stream; charset=utf-8")
			c.Header("Content-Length", "1")
			for i, typ := range []string{"response.created", "response.in_progress", "response.output_text.delta", "response.completed"} {
				b := []byte("event: " + typ + "\ndata: {\"type\":\"" + typ + "\",\"response\":{\"tools\":[" + strings.TrimSuffix(catalog, ",") + "]}}\n\n")
				frame = append(frame, b...)
				n, e := c.Writer.Write(b)
				require.NoError(t, e)
				require.Equal(t, len(b), n)
				require.NoError(t, service.FlushGatewayResponse(c.Writer))
				if i == 0 && tt.zip {
					z, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
					require.NoError(t, err)
					raw := make([]byte, len(b))
					_, err = io.ReadFull(z, raw)
					require.NoError(t, err)
					firstReady = bytes.Equal(raw, b)
					_ = z.Close()
				}
			}
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(strings.Repeat("x", 874380)))
		req.Header.Set("Accept-Encoding", tt.enc)
		req.Header.Set("X-ACX-Progress-Proof", "forged")
		r.ServeHTTP(rec, req)
		if tt.zip {
			require.True(t, firstReady)
			require.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
			require.Empty(t, rec.Header().Get("Content-Length"))
			z, e := gzip.NewReader(rec.Body)
			require.NoError(t, e)
			raw, e := io.ReadAll(z)
			require.NoError(t, e)
			require.NoError(t, z.Close())
			require.Equal(t, frame, raw)
		} else {
			require.Empty(t, rec.Header().Get("Content-Encoding"))
			require.Equal(t, frame, rec.Body.Bytes())
		}
	}
}
