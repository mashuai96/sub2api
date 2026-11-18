package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func canvasMultipart(t *testing.T, mode string, uploads [][2]string) (service.VideoRequest, []byte, error) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range map[string]string{"model": "MiniMax-H3-自部署", "prompt": "fixture", "seconds": "6", "size": "720x1280", "ratio": "9:16", "resolution_name": "720p", "generate_audio": "false", "watermark": "false", "mode": mode} {
		require.NoError(t, w.WriteField(k, v))
	}
	for _, item := range uploads {
		f, err := w.CreateFormFile(item[0], "same-name.png")
		require.NoError(t, err)
		_, err = f.Write([]byte("\x89PNG\r\n\x1a\n" + item[1]))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", &buf)
	c.Request.Header.Set("Content-Type", w.FormDataContentType())
	return parseVideoTaskMultipart(c)
}

func TestCanvasMultipartMirrorAndFrameRoles(t *testing.T) {
	for _, tc := range []struct {
		name, mode, wantMode string
		files                [][2]string
		refs                 int
		last                 bool
	}{
		{"original client", "frames", "image2video", [][2]string{{"first_frame", "a"}, {"images", "a"}}, 0, false},
		{"arrays only", "frames", "image2video", [][2]string{{"images", "a"}}, 0, false},
		{"true frames mirrored", "frames", "frames2video", [][2]string{{"first_frame", "a"}, {"last_frame", "b"}, {"images", "a"}, {"images", "b"}}, 0, true},
		{"same pixels explicit roles", "frames", "frames2video", [][2]string{{"first_frame", "a"}, {"last_frame", "a"}, {"images", "a"}, {"images", "a"}}, 0, true},
		{"different same filenames", "frames", "frames2video", [][2]string{{"first_frame", "a"}, {"images", "b"}}, 0, true},
		{"reference aliases", "reference", "reference", [][2]string{{"image[]", "a"}, {"images", "a"}, {"image[]", "b"}, {"images", "b"}}, 2, false},
		{"reference array", "reference", "reference", [][2]string{{"images[]", "a"}, {"images[]", "b"}}, 2, false},
		{"explicit reference repeats", "reference", "reference", [][2]string{{"images", "a"}, {"images", "a"}}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, body, err := canvasMultipart(t, tc.mode, tc.files)
			require.NoError(t, err)
			require.Equal(t, tc.wantMode, req.Mode)
			require.Len(t, req.ReferenceURLs, tc.refs)
			require.Equal(t, tc.last, req.LastFrameURL != "")
			require.Equal(t, "9:16", req.AspectRatio)
			require.Equal(t, "720p", req.Resolution)
			require.Equal(t, 6, req.DurationSec)
			require.NotNil(t, req.GenerateAudio)
			require.False(t, *req.GenerateAudio)
			require.NotNil(t, req.Watermark)
			require.False(t, *req.Watermark)
			trace, _ := json.Marshal(service.VideoNormalizationTrace(body, req))
			require.NotContains(t, string(trace), "data:image")
			require.NotContains(t, string(trace), "same-name.png")
			if tc.name == "original client" {
				require.Contains(t, string(trace), "deduplicate")
			}
			encoded, _ := json.Marshal(req)
			require.NotContains(t, string(encoded), "InputTrace")
		})
	}
}

func TestCanvasMultipartRejectsBadFilesAndPreservesConflicts(t *testing.T) {
	for _, tc := range []struct {
		files [][2]string
		error string
	}{
		{[][2]string{{"unknown", "a"}}, "unknown"},
		{[][2]string{{"first_frame", "a"}, {"first_frame", "b"}}, "exactly one"},
		{[][2]string{{"first_frame", "a"}, {"input_reference", "b"}}, "aliases disagree"},
		{[][2]string{{"last_frame", "a"}}, "requires a first frame"},
	} {
		_, _, err := canvasMultipart(t, "frames", tc.files)
		require.ErrorContains(t, err, tc.error)
	}
	_, err := normalizeVideoMultipartFiles(map[string]json.RawMessage{}, map[string][]*multipart.FileHeader{"images": {{Size: videoMultipartMaxReferenceBytes + 1}}})
	require.ErrorContains(t, err, "per-image")
	_, err = normalizeVideoMultipartFiles(map[string]json.RawMessage{}, map[string][]*multipart.FileHeader{"images": {{Size: 20 << 20}, {Size: 20 << 20}, {Size: 20 << 20}, {Size: 20 << 20}}})
	require.ErrorContains(t, err, "combined")
}

func TestCanvasMultipartMixedArrayURLs(t *testing.T) {
	fields := map[string]json.RawMessage{"images": json.RawMessage(`["https://example.invalid/a", "https://example.invalid/b"]`), "image[]": json.RawMessage(`["https://example.invalid/a", "https://example.invalid/b"]`)}
	trace, err := normalizeVideoMultipartFiles(fields, nil)
	require.NoError(t, err)
	require.Len(t, trace, 1)
	require.NotContains(t, fields, "image[]")
	require.Equal(t, 2, strings.Count(string(fields["images"]), "https://"))
}
