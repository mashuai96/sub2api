package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var videoFieldAliases = map[string]string{
	"ratio": "aspect_ratio", "mode_type": "mode",
	"resolution_name": "resolution",
	"aspectRatio":     "aspect_ratio", "durationSeconds": "seconds", "duration_seconds": "seconds",
	"resolutionName": "resolution", "generateAudio": "generate_audio", "negativePrompt": "negative_prompt",
	"firstFrame": "input_reference", "lastFrame": "last_frame", "inputReference": "input_reference",
	"referenceImages": "images", "referenceVideos": "reference_videos", "referenceAudio": "reference_audio",
	"reasoningEffort": "reasoning_effort",
	"image":           "input_reference", "reference_images": "images",
	"image[]": "images", "images[]": "images", "reference_images[]": "images",
	"first_image": "input_reference", "first_frame": "input_reference",
	"image_end": "last_frame", "last_image": "last_frame", "end_image_url": "last_frame",
	"videos": "reference_videos", "audio": "reference_audio", "audios": "reference_audio", "reference_audios": "reference_audio",
}

var videoInputFields = map[string]bool{
	"model": true, "prompt": true, "seconds": true, "duration": true, "resolution": true, "size": true,
	"aspect_ratio": true, "mode": true, "input_reference": true, "image": true, "images": true,
	"reference_images": true, "last_frame": true, "negative_prompt": true, "quality": true,
	"seed": true, "extra": true, "generate_audio": true, "watermark": true, "reasoning_effort": true,
	"reference_videos": true, "reference_audio": true,
}

func canonicalVideoField(key string) string {
	if alias, ok := videoFieldAliases[key]; ok {
		return alias
	}
	return key
}

func videoArrayField(key string) bool {
	key = canonicalVideoField(key)
	return key == "images" || key == "reference_images" || key == "reference_videos" || key == "reference_audio"
}

func normalizedVideoMode(mode string) string {
	switch mode = strings.ToLower(strings.TrimSpace(mode)); mode {
	case "text-to-video", "text_to_video", "t2v":
		return "text2video"
	case "first-frame", "image-to-video", "image_to_video", "i2v":
		return "image2video"
	case "first-last", "first-last-frame", "first_last_frame":
		return "frames2video"
	case "mixed2video", "reference2video":
		return "reference"
	default:
		return mode
	}
}

// Both transports normalize before validation, pricing and persistence. Never
// resolve conflicting aliases by map iteration order or silently discard them.
func normalizeVideoInput(body []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("video request must be a JSON object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("request must contain one JSON object")
	}
	var extra map[string]json.RawMessage
	if raw, ok := fields["extra"]; ok {
		if json.Unmarshal(raw, &extra) != nil || extra == nil {
			return nil, errors.New("extra must be a JSON object")
		}
		delete(fields, "extra")
	}
	out := map[string]json.RawMessage{}
	put := func(key string, value json.RawMessage) error {
		if old, ok := out[key]; ok && !equalVideoJSON(old, value) {
			return fmt.Errorf("video aliases disagree for %s", key)
		}
		out[key] = value
		return nil
	}
	frameRoles := false
	for layer, input := range []map[string]json.RawMessage{fields, extra} {
		keys := make([]string, 0, len(input))
		for key := range input {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, original := range keys {
			key, raw := canonicalVideoField(original), input[original]
			if layer == 1 && (key == "model" || key == "prompt" || key == "extra") {
				return nil, fmt.Errorf("%s must be a top-level video field", key)
			}
			if !videoInputFields[key] {
				if layer == 1 {
					continue
				}
				return nil, fmt.Errorf("unsupported video field %s", original)
			}
			if layer == 1 {
				delete(extra, original)
			}
			switch {
			case key == "input_reference" || key == "image" || key == "last_frame":
				url, role, err := videoMediaURL(raw, "image")
				if err != nil {
					return nil, fmt.Errorf("%s: %w", original, err)
				}
				if (role == "last_frame" && key != "last_frame") || (role == "first_frame" && key == "last_frame") {
					return nil, errors.New("image role conflicts with the frame field")
				}
				raw, _ = json.Marshal(url)
			case videoArrayField(key):
				var entries []json.RawMessage
				if json.Unmarshal(raw, &entries) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
					return nil, fmt.Errorf("%s must be an array", original)
				}
				kind := "image"
				if key == "reference_videos" {
					kind = "video"
				} else if key == "reference_audio" {
					kind = "audio"
				}
				urls := make([]string, 0, len(entries))
				for _, entry := range entries {
					url, role, err := videoMediaURL(entry, kind)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", original, err)
					}
					if role == "first_frame" || role == "last_frame" {
						frameRoles = true
						frame := "input_reference"
						if role == "last_frame" {
							frame = "last_frame"
						}
						value, _ := json.Marshal(url)
						if err := put(frame, value); err != nil {
							return nil, err
						}
					} else {
						urls = append(urls, url)
					}
				}
				raw, _ = json.Marshal(urls)
			case key == "duration" || key == "seconds":
				n, err := parseVideoDuration(raw, nil)
				if err != nil {
					return nil, err
				}
				raw, _ = json.Marshal(n)
			case key == "watermark" || key == "generate_audio":
				raw = bytes.TrimSpace(raw)
				if string(raw) != "true" && string(raw) != "false" {
					return nil, fmt.Errorf("%s must be true or false", key)
				}
			case key == "size" || key == "resolution" || key == "aspect_ratio" || key == "mode" || key == "reasoning_effort":
				var text string
				if json.Unmarshal(raw, &text) != nil || string(raw) == "null" {
					return nil, fmt.Errorf("%s must be a string", key)
				}
				text = strings.ToLower(strings.TrimSpace(text))
				if key == "mode" {
					text = normalizedVideoMode(text)
				}
				if key == "size" {
					if text == "480p" || text == "720p" || text == "1080p" {
						key = "resolution"
					} else if strings.Contains(text, ":") || text == "adaptive" {
						key = "aspect_ratio"
					}
				}
				raw, _ = json.Marshal(text)
			}
			if err := put(key, raw); err != nil {
				return nil, err
			}
		}
	}
	if frameRoles {
		for _, key := range []string{"images", "reference_images", "reference_videos", "reference_audio"} {
			var urls []string
			_ = json.Unmarshal(out[key], &urls)
			if len(urls) > 0 {
				return nil, errors.New("frame roles cannot be mixed with reference media")
			}
		}
	}
	if len(extra) > 0 {
		out["extra"], _ = json.Marshal(extra)
	}
	return json.Marshal(out)
}

func equalVideoJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func videoMediaURL(raw json.RawMessage, kind string) (string, string, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return "", "", errors.New("media URL must not be empty")
		}
		return text, "", nil
	}
	var item map[string]json.RawMessage
	if json.Unmarshal(raw, &item) != nil || item == nil {
		return "", "", errors.New("media must be a URL string or URL object")
	}
	var url, role string
	urlKeys := 0
	for key, value := range item {
		switch key {
		case "role":
			if json.Unmarshal(value, &role) != nil || string(value) == "null" {
				return "", "", errors.New("media role must be a string")
			}
		case "url", kind + "_url":
			urlKeys++
			if urlKeys > 1 {
				return "", "", errors.New("use only one media URL key")
			}
			if json.Unmarshal(value, &url) != nil {
				var nested struct {
					URL string `json:"url"`
				}
				d := json.NewDecoder(bytes.NewReader(value))
				d.DisallowUnknownFields()
				if d.Decode(&nested) != nil {
					return "", "", errors.New("invalid media URL object")
				}
				url = nested.URL
			}
		default:
			return "", "", fmt.Errorf("unsupported media field %s", key)
		}
	}
	role = strings.TrimSpace(role)
	if role != "" && role != "reference_"+kind && !(kind == "image" && (role == "first_frame" || role == "last_frame")) {
		return "", "", errors.New("media role does not match its type")
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return "", "", errors.New("media URL is required")
	}
	return url, role, nil
}

func applyVideoMode(req *service.VideoRequest, mode string) error {
	mode = normalizedVideoMode(mode)
	media := len(req.ReferenceURLs) + len(req.ReferenceVideos) + len(req.ReferenceAudio)
	if req.ImageURL != "" {
		media++
	}
	if req.LastFrameURL != "" {
		media++
	}
	// Canvas uses frames for its optional first/last-image form, including
	// text-only submissions. Explicit image2video/frames2video stay strict.
	if mode == "frames" {
		if media == 0 {
			mode = "text2video"
		} else {
			mode = "frames2video"
		}
	}
	switch mode {
	case "":
		return nil
	case "text2video":
		if media > 0 {
			return errors.New("text2video does not accept reference media")
		}
	case "image2video", "frames2video":
		if len(req.ReferenceVideos)+len(req.ReferenceAudio) > 0 {
			return errors.New("frame generation does not accept reference video or audio")
		}
		images := append([]string(nil), req.ReferenceURLs...)
		if req.ImageURL != "" {
			images = append([]string{req.ImageURL}, images...)
		}
		if req.LastFrameURL != "" {
			if len(images) == 0 {
				return errors.New("last_frame requires a first frame")
			}
			images = append(images, req.LastFrameURL)
		}
		if len(images) < 1 || len(images) > 2 {
			return errors.New("frame generation requires one or two images")
		}
		req.ImageURL, req.LastFrameURL, req.ReferenceURLs = images[0], "", nil
		if len(images) == 2 {
			req.LastFrameURL, mode = images[1], "frames2video"
		} else {
			mode = "image2video"
		}
	case "reference":
		if media == 0 {
			return errors.New("reference mode requires at least one reference")
		}
		if req.LastFrameURL != "" {
			return errors.New("reference mode cannot use a last frame")
		}
		if req.ImageURL != "" {
			req.ReferenceURLs = append([]string{req.ImageURL}, req.ReferenceURLs...)
			req.ImageURL = ""
		}
	case "edit", "extend":
		return fmt.Errorf("unsupported video mode %q; edit and extend require a separately implemented upstream adapter", mode)
	default:
		return fmt.Errorf("unsupported video mode %q; use text2video, image2video, frames2video, frames or reference", mode)
	}
	req.Mode = mode
	return nil
}
