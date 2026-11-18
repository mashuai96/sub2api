package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func parseVideoCompatBoth(t *testing.T, fields map[string]any) (service.VideoRequest, error) {
	t.Helper()
	body, err := json.Marshal(fields)
	require.NoError(t, err)
	gotJSON, jsonErr := parseVideoTaskRequest(body)
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for key, value := range fields {
		text, ok := value.(string)
		if !ok {
			encoded, err := json.Marshal(value)
			require.NoError(t, err)
			text = string(encoded)
		}
		require.NoError(t, w.WriteField(key, text))
	}
	require.NoError(t, w.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", &buf)
	c.Request.Header.Set("Content-Type", w.FormDataContentType())
	gotForm, _, formErr := parseVideoTaskMultipart(c)
	if jsonErr != nil {
		require.EqualError(t, formErr, jsonErr.Error())
	} else {
		require.NoError(t, formErr)
		require.Equal(t, gotJSON, gotForm)
	}
	return gotJSON, jsonErr
}

func TestVideoCompatCanvasFramesScreenshot(t *testing.T) {
	fields := map[string]any{
		"model": "seedance2.0-933-V", "prompt": "test", "seconds": "6",
		"size": "854x480", "ratio": "16:9", "resolution_name": "480p",
		"generate_audio": true, "watermark": false, "mode": "frames",
	}
	req, err := parseVideoCompatBoth(t, fields)
	require.NoError(t, err)
	require.Equal(t, "text2video", req.Mode)
	require.Equal(t, "16:9", req.AspectRatio)
	require.Equal(t, "480p", req.Resolution)
	require.Equal(t, "854x480", req.Size)
	require.Equal(t, 6, req.DurationSec)
	require.True(t, req.ResolutionExplicit)
	require.True(t, *req.GenerateAudio)
	require.False(t, *req.Watermark)
	require.Empty(t, req.ReferenceURLs)
	stored, err := json.Marshal(req)
	require.NoError(t, err)
	var restored service.VideoRequest
	require.NoError(t, json.Unmarshal(stored, &restored))
	require.Equal(t, req, restored)
}

func TestVideoCompatCanvasFramesInputs(t *testing.T) {
	for _, tt := range []struct {
		name, mode string
		fields     map[string]any
		wantErr    string
	}{
		{"text", "text2video", nil, ""},
		{"one image", "image2video", map[string]any{"input_reference": "https://e.com/a.png"}, ""},
		{"two images", "frames2video", map[string]any{"images": []string{"https://e.com/a.png", "https://e.com/b.png"}}, ""},
		{"named frames", "frames2video", map[string]any{"first_frame": "https://e.com/a.png", "last_frame": "https://e.com/b.png"}, ""},
		{"tail only", "", map[string]any{"last_frame": "https://e.com/b.png"}, "last_frame requires a first frame"},
		{"too many", "", map[string]any{"images": []string{"a", "b", "c"}}, "one or two images"},
		{"reference video", "", map[string]any{"reference_videos": []string{"https://e.com/v.mp4"}}, "does not accept reference video or audio"},
		{"reference audio", "", map[string]any{"reference_audio": []string{"https://e.com/a.mp3"}}, "does not accept reference video or audio"},
		{"explicit frame mode stays strict", "", map[string]any{"mode": "frames2video"}, "one or two images"},
		{"explicit image mode stays strict", "", map[string]any{"mode": "image2video"}, "one or two images"},
		{"edit", "", map[string]any{"mode": "edit"}, "separately implemented upstream adapter"},
		{"unknown", "", map[string]any{"mode": "typo"}, "use text2video"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fields := map[string]any{"model": "video", "prompt": "test", "mode": " FRAMES "}
			for key, value := range tt.fields {
				fields[key] = value
			}
			req, err := parseVideoCompatBoth(t, fields)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.mode, req.Mode)
			if tt.mode == "frames2video" {
				require.NotEmpty(t, req.LastFrameURL)
			}
		})
	}
}

func TestVideoCompatRounded480pGeometry(t *testing.T) {
	for _, tt := range []struct {
		size, ratio, resolution, want string
		invalid                       bool
	}{
		{"854x480", "16:9", "480p", "16:9", false},
		{"480x854", "9:16", "480p", "9:16", false},
		{"854x480", "", "", "16:9", false},
		{"480x854", "", "", "9:16", false},
		{"854x480", "9:16", "480p", "", true},
		{"854x480", "16:9", "720p", "", true},
		{"850x480", "16:9", "480p", "", true},
		{"900x480", "16:9", "480p", "", true},
		{"1280x720", "16:9", "720p", "16:9", false},
		{"720x1280", "9:16", "720p", "9:16", false},
	} {
		t.Run(tt.size+"/"+tt.ratio+"/"+tt.resolution, func(t *testing.T) {
			fields := map[string]any{"model": "video", "prompt": "test", "size": tt.size}
			if tt.ratio != "" {
				fields["ratio"] = tt.ratio
			}
			if tt.resolution != "" {
				fields["resolution_name"] = tt.resolution
			}
			req, err := parseVideoCompatBoth(t, fields)
			if tt.invalid {
				require.ErrorContains(t, err, "conflicts")
				return
			}
			require.NoError(t, err)
			// Explicit resolution does not infer an omitted aspect ratio.
			require.Equal(t, tt.want, req.AspectRatio)
			require.Equal(t, tt.size, req.Size)
		})
	}
}

func TestVideoCompatJSONAndMultipartAgree(t *testing.T) {
	fields := map[string]any{
		"model": "seedance2.5", "prompt": "test", "ratio": "16:9", "seconds": "5", "size": "720p", "mode_type": "mixed2video",
		"images": []any{map[string]any{"image_url": map[string]any{"url": "https://example.com/a.png"}, "role": "reference_image"}},
		"videos": []any{map[string]any{"url": "https://example.com/v.mp4", "role": "reference_video"}},
		"audios": []string{"https://example.com/a.mp3"}, "watermark": false, "generate_audio": false,
		"extra": map[string]any{"duration": 5, "aspect_ratio": "16:9", "resolution": "720p"},
	}
	body, err := json.Marshal(fields)
	require.NoError(t, err)
	want, err := parseVideoTaskRequest(body)
	require.NoError(t, err)
	require.Equal(t, "16:9", want.AspectRatio)
	require.Equal(t, "720p", want.Resolution)
	require.True(t, want.ResolutionExplicit)
	require.Equal(t, "reference", want.Mode)
	require.Len(t, want.ReferenceURLs, 1)
	require.Len(t, want.ReferenceVideos, 1)
	require.Len(t, want.ReferenceAudio, 1)
	require.NotNil(t, want.Watermark)
	require.False(t, *want.Watermark)
	require.False(t, *want.GenerateAudio)
	require.Empty(t, want.Extra)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		text, ok := value.(string)
		if !ok {
			encoded, e := json.Marshal(value)
			require.NoError(t, e)
			text = string(encoded)
		}
		require.NoError(t, writer.WriteField(key, text))
	}
	require.NoError(t, writer.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", &buf)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	got, _, err := parseVideoTaskMultipart(c)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestVideoCompatResolutionNameAlias(t *testing.T) {
	for _, tt := range []struct {
		name       string
		fields     map[string]any
		resolution string
		wantError  bool
	}{
		{"480p", map[string]any{"resolution_name": "480p"}, "480p", false},
		{"720p", map[string]any{"resolution_name": "720p"}, "720p", false},
		{"1080p normalized", map[string]any{"resolution_name": " 1080P "}, "1080p", false},
		{"numeric string", map[string]any{"resolution_name": "720"}, "720", false},
		{"extra alias", map[string]any{"extra": map[string]any{"resolution_name": "720p"}}, "720p", false},
		{"matching canonical", map[string]any{"resolution_name": "720P", "resolution": "720p"}, "720p", false},
		{"matching size", map[string]any{"resolution_name": "720p", "size": "720p"}, "720p", false},
		{"matching pixels", map[string]any{"resolution_name": "720p", "size": "1280x720"}, "720p", false},
		{"matching extra", map[string]any{"resolution_name": "720p", "extra": map[string]any{"resolution": "720p"}}, "720p", false},
		{"canonical conflict", map[string]any{"resolution_name": "720p", "resolution": "1080p"}, "", true},
		{"size conflict", map[string]any{"resolution_name": "1080p", "size": "720p"}, "", true},
		{"pixel conflict", map[string]any{"resolution_name": "1080p", "size": "1280x720"}, "", true},
		{"extra conflict", map[string]any{"resolution": "1080p", "extra": map[string]any{"resolution_name": "720p"}}, "", true},
		{"unsupported resolution", map[string]any{"resolution_name": "4k"}, "", true},
		{"boolean", map[string]any{"resolution_name": true}, "", true},
		{"null", map[string]any{"resolution_name": nil}, "", true},
		{"object", map[string]any{"resolution_name": map[string]any{"value": "720p"}}, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fields := map[string]any{"model": "seedance2.5", "prompt": "test", "seconds": 5}
			for key, value := range tt.fields {
				fields[key] = value
			}
			body, err := json.Marshal(fields)
			require.NoError(t, err)
			gotJSON, jsonErr := parseVideoTaskRequest(body)
			var buf bytes.Buffer
			writer := multipart.NewWriter(&buf)
			for key, value := range fields {
				text, ok := value.(string)
				if !ok {
					encoded, e := json.Marshal(value)
					require.NoError(t, e)
					text = string(encoded)
				}
				require.NoError(t, writer.WriteField(key, text))
			}
			require.NoError(t, writer.Close())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/videos", &buf)
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())
			gotMultipart, _, multipartErr := parseVideoTaskMultipart(c)
			if tt.wantError {
				require.ErrorContains(t, jsonErr, "resolution")
				require.ErrorContains(t, multipartErr, "resolution")
				return
			}
			require.NoError(t, jsonErr)
			require.NoError(t, multipartErr)
			require.Equal(t, tt.resolution, gotJSON.Resolution)
			require.True(t, gotJSON.ResolutionExplicit)
			require.Empty(t, gotJSON.Extra)
			require.Equal(t, gotJSON, gotMultipart)
			stored, err := json.Marshal(gotJSON)
			require.NoError(t, err)
			require.NotContains(t, string(stored), "resolution_name")
		})
	}
}

func TestVideoCompatResolutionNameJSONRequiresString(t *testing.T) {
	_, err := parseVideoTaskRequest([]byte(`{"model":"seedance2.5","prompt":"test","resolution_name":720}`))
	require.ErrorContains(t, err, "resolution must be a string")
}

func TestVideoCompatFrameAliasesAndRoles(t *testing.T) {
	for _, fields := range []string{
		`"mode":"image2video","images":["https://e.com/first.png","https://e.com/last.png"]`,
		`"mode":"frames2video","first_image":{"url":"https://e.com/first.png"},"image_end":"https://e.com/last.png"`,
		`"mode_type":"first-last","images":[{"url":"https://e.com/first.png","role":"first_frame"},{"url":"https://e.com/last.png","role":"last_frame"}]`,
	} {
		req, err := parseVideoTaskRequest([]byte(`{"model":"veo-3.1","prompt":"test",` + fields + `}`))
		require.NoError(t, err)
		require.Equal(t, "https://e.com/first.png", req.ImageURL)
		require.Equal(t, "https://e.com/last.png", req.LastFrameURL)
		require.Equal(t, "frames2video", req.Mode)
		require.Empty(t, req.ReferenceURLs)
	}
	for i := 0; i < 50; i++ {
		req, err := parseVideoTaskRequest([]byte(`{"model":"x","prompt":"test","input_reference":{"url":"https://e.com/a.png"},"images":[{"url":"https://e.com/a.png","role":"first_frame"}]}`))
		require.NoError(t, err)
		require.Equal(t, "https://e.com/a.png", req.ImageURL)
	}
}

func TestVideoCompatRejectsAmbiguousOrUnsupportedInputs(t *testing.T) {
	for _, fields := range []string{
		`"ratio":"16:9","aspect_ratio":"9:16"`, `"extra":{"ratio":"9:16"},"aspect_ratio":"16:9"`,
		`"size":"720p","resolution":"1080p"`, `"extra":{"duration":5},"duration":6`,
		`"mode":"text2video","images":["https://e.com/a.png"]`, `"mode":"reference"`, `"mode":"edit"`, `"mode":"extend"`,
		`"mode":"frames2video","last_image":"https://e.com/a.png"`,
		`"images":[{"url":"https://e.com/a.png","role":"first_frame"},"https://e.com/b.png"]`,
		`"videos":[{"url":"https://e.com/a.mp4","role":"first_frame"}]`,
		`"images":[{"url":"https://e.com/a.png","file_id":"private"}]`,
		`"image":{"url":"","image_url":"https://e.com/a.png"}`, `"ratio":"0:9"`, `"watermark":"false"`, `"generate_audio":null`,
		`"audios":"https://e.com/a.mp3"`, `"extra":{"prompt":"override"}`, `"resolution_explicit":true`,
		`"callback_url":"https://e.com"`, `"fps":24`, `"reasoning_effort":"unknown"`,
	} {
		t.Run(fields, func(t *testing.T) {
			_, err := parseVideoTaskRequest([]byte(`{"model":"video","prompt":"test",` + fields + `}`))
			require.Error(t, err)
		})
	}
}

func TestVideoCompatMultipartRepeatedImagesAndFiles(t *testing.T) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	require.NoError(t, writer.WriteField("model", "veo-3.1"))
	require.NoError(t, writer.WriteField("mode", "frames2video"))
	file, err := writer.CreateFormFile("first_frame", "first.png")
	require.NoError(t, err)
	_, err = file.Write([]byte("\x89PNG\r\n\x1a\nfixture"))
	require.NoError(t, err)
	require.NoError(t, writer.WriteField("last_image", `{"url":"https://e.com/last.png"}`))
	require.NoError(t, writer.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", &buf)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	req, _, err := parseVideoTaskMultipart(c)
	require.NoError(t, err)
	require.Contains(t, req.ImageURL, "data:image/png;base64,")
	require.Equal(t, "https://e.com/last.png", req.LastFrameURL)
}
