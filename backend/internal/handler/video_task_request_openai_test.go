package handler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 客户端按 router.yy2img.ai 文档提交时用的是 seconds / input_reference / images，
// 入口必须认这些字段名，否则参数会被静默丢掉。
func TestParseVideoTaskRequestAcceptsOpenAIFields(t *testing.T) {
	body := []byte(`{
		"model":"wan3.0-video",
		"prompt":"rainy neon street",
		"seconds":"5",
		"resolution":"720p",
		"aspect_ratio":"16:9",
		"input_reference":"https://example.com/first.png",
		"images":["https://example.com/ref-1.png","https://example.com/ref-2.png"]
	}`)
	req, err := parseVideoTaskRequest(body)
	require.NoError(t, err)
	require.Equal(t, "wan3.0-video", req.Model)
	require.Equal(t, 5, req.DurationSec)
	require.Equal(t, "720p", req.Resolution)
	require.True(t, req.ResolutionExplicit)
	require.Equal(t, "16:9", req.AspectRatio)
	require.Equal(t, "https://example.com/first.png", req.ImageURL)
	require.Equal(t, []string{"https://example.com/ref-1.png", "https://example.com/ref-2.png"}, req.ReferenceURLs)
}

// seconds 允许字符串和整数两种写法。
func TestParseVideoTaskRequestAcceptsNumericSeconds(t *testing.T) {
	req, err := parseVideoTaskRequest([]byte(`{"model":"veo-3.1","prompt":"x","seconds":8}`))
	require.NoError(t, err)
	require.Equal(t, 8, req.DurationSec)
}

// 只给 size 时按像素换算计费档位与画面比例，且不再回传 resolution。
func TestParseVideoTaskRequestDerivesGeometryFromSize(t *testing.T) {
	req, err := parseVideoTaskRequest([]byte(`{"model":"veo-3.1","prompt":"x","size":"1280x720"}`))
	require.NoError(t, err)
	require.Equal(t, "720p", req.Resolution)
	require.Equal(t, "16:9", req.AspectRatio)
	require.False(t, req.ResolutionExplicit, "size 已表达尺寸，不应再回传 resolution")

	vertical, err := parseVideoTaskRequest([]byte(`{"model":"veo-3.1","prompt":"x","size":"720x1280"}`))
	require.NoError(t, err)
	require.Equal(t, "720p", vertical.Resolution)
	require.Equal(t, "9:16", vertical.AspectRatio)

	hd, err := parseVideoTaskRequest([]byte(`{"model":"wan3.0-video","prompt":"x","size":"1920x1080"}`))
	require.NoError(t, err)
	require.Equal(t, "1080p", hd.Resolution)
	require.Equal(t, "16:9", hd.AspectRatio)
}

// 旧的内部字段名继续可用，避免已接入的客户端失效。
func TestParseVideoTaskRequestKeepsLegacyFields(t *testing.T) {
	req, err := parseVideoTaskRequest([]byte(`{
		"model":"x","prompt":"y","duration":6,
		"image":"https://e.com/a.png",
		"reference_images":["https://e.com/b.png"]
	}`))
	require.NoError(t, err)
	require.Equal(t, 6, req.DurationSec)
	require.Equal(t, "https://e.com/a.png", req.ImageURL)
	require.Equal(t, []string{"https://e.com/b.png"}, req.ReferenceURLs)
}

func TestParseVideoTaskRequestRejectsConflictingFields(t *testing.T) {
	_, err := parseVideoTaskRequest([]byte(`{
		"model":"x","prompt":"y","seconds":"9","duration":3,
		"input_reference":"https://e.com/new.png","image":"https://e.com/old.png"
	}`))
	require.ErrorContains(t, err, "disagree")
	for _, field := range []string{
		`"unknown":true`, `"size":"1280x720","resolution":"1080p"`,
		`"input_reference":"https://e.com/new.png","image":"https://e.com/old.png"`,
		`"images":["https://e.com/a.png"],"reference_images":["https://e.com/b.png"]`,
		`"size":"1280x720","aspect_ratio":"9:16"`,
	} {
		_, err := parseVideoTaskRequest([]byte(`{"model":"video","prompt":"test",` + field + `}`))
		require.Error(t, err, field)
	}
}

func TestParseVideoTaskRequestAudioAndReferences(t *testing.T) {
	req, err := parseVideoTaskRequest([]byte(`{"model":"video","prompt":"test","reference_videos":["https://example.com/v.mp4"],"reference_audio":["https://example.com/a.mp3"],"generate_audio":false}`))
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/v.mp4"}, req.ReferenceVideos)
	require.Equal(t, []string{"https://example.com/a.mp3"}, req.ReferenceAudio)
	require.NotNil(t, req.GenerateAudio)
	require.False(t, *req.GenerateAudio)
}

func TestParseVideoTaskRequestRejectsMissingPromptAndImage(t *testing.T) {
	_, err := parseVideoTaskRequest([]byte(`{"model":"x"}`))
	require.Error(t, err)
}

// 未传分辨率时按最低档估价，但不标记为显式，避免把兜底值发给上游。
func TestParseVideoTaskRequestFallsBackWithoutMarkingExplicit(t *testing.T) {
	req, err := parseVideoTaskRequest([]byte(`{"model":"x","prompt":"y"}`))
	require.NoError(t, err)
	require.Equal(t, "480p", req.Resolution)
	require.False(t, req.ResolutionExplicit)
}

func TestParseVideoTaskRequestRejectsInvalidExplicitInputs(t *testing.T) {
	for _, field := range []string{`"seconds":0`, `"seconds":-1`, `"seconds":1.5`, `"seconds":"invalid"`, `"seconds":null`, `"duration":false`, `"input_reference":{"file_id":"file-test"}`, `"input_reference":null`} {
		_, err := parseVideoTaskRequest([]byte(`{"model":"video","prompt":"test",` + field + `}`))
		require.Error(t, err, field)
	}
}
