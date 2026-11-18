package handler

import (
	"encoding/json"
	"fmt"
	"mime/multipart"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Limit decoded uploads before allocating data URLs; mirrored Canvas fields
// count toward the transport budget even when they collapse to one image.
const videoMultipartTotalImageBytes = 64 << 20

func normalizeVideoMultipartFiles(fields map[string]json.RawMessage, files map[string][]*multipart.FileHeader) ([]service.VideoFieldChange, error) {
	keys := make([]string, 0, len(files))
	var total int64
	count := 0
	for key, list := range files {
		keys = append(keys, key)
		canonical := canonicalVideoField(key)
		if canonical != "input_reference" && canonical != "last_frame" && canonical != "images" {
			return nil, fmt.Errorf("video file field %s is unsupported; use first_frame, last_frame or images for image files", key)
		}
		if canonical != "images" && len(list) != 1 {
			return nil, fmt.Errorf("video file field %s requires exactly one image; received %d", key, len(list))
		}
		for _, file := range list {
			if file == nil || file.Size < 0 || file.Size > videoMultipartMaxReferenceBytes {
				return nil, fmt.Errorf("video file field %s exceeds the per-image limit of %d bytes", key, videoMultipartMaxReferenceBytes)
			}
			total += file.Size
			count++
		}
	}
	if count > 200 || total > videoMultipartTotalImageBytes {
		return nil, fmt.Errorf("video image uploads exceed transport limits: maximum 200 file parts and %d bytes combined", videoMultipartTotalImageBytes)
	}
	slices.Sort(keys)
	var trace []service.VideoFieldChange
	for _, key := range keys {
		canonical := canonicalVideoField(key)
		var entries []json.RawMessage
		if old, exists := fields[key]; exists {
			if canonical != "images" || json.Unmarshal(old, &entries) != nil {
				return nil, fmt.Errorf("conflicting file and URL inputs for video field %s", key)
			}
		}
		for _, file := range files[key] {
			url, err := multipartFileToDataURL(file)
			if err != nil {
				return nil, fmt.Errorf("video file field %s: %w", key, err)
			}
			value, _ := json.Marshal(url)
			if canonical == "images" {
				entries = append(entries, value)
			} else {
				fields[key] = value
			}
		}
		if canonical == "images" {
			fields[key], _ = json.Marshal(entries)
		}
		trace = append(trace, service.VideoFieldChange{Stage: "normalize", From: key, To: canonical, Action: "file_to_data_url", Before: len(files[key]), After: len(files[key]), Reason: "Image file contents normalized; file names and image data are not logged"})
	}
	merged, err := mergeVideoMultipartImages(fields)
	return append(trace, merged...), err
}

func mergeVideoMultipartImages(fields map[string]json.RawMessage) ([]service.VideoFieldChange, error) {
	keys := []string{}
	frames := map[string]bool{}
	for key, raw := range fields {
		switch canonicalVideoField(key) {
		case "images":
			keys = append(keys, key)
		case "input_reference", "last_frame":
			url, _, err := videoMediaURL(raw, "image")
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			frames[url] = true
		}
	}
	slices.Sort(keys)
	// Prefer the canonical list, preserving its order and intentional repeats.
	if i := slices.Index(keys, "images"); i > 0 {
		keys = append([]string{"images"}, append(keys[:i], keys[i+1:]...)...)
	}
	var trace []service.VideoFieldChange
	merged := []json.RawMessage{}
	seen := map[string]int{}
	for _, key := range keys {
		var entries []json.RawMessage
		if err := json.Unmarshal(fields[key], &entries); err != nil {
			return nil, fmt.Errorf("%s must be an image array", key)
		}
		occurrences := map[string]int{}
		removed := 0
		for _, entry := range entries {
			url, role, err := videoMediaURL(entry, "image")
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			identity := role + "\x00" + url
			occurrences[identity]++
			// Explicit first/last roles remain separate, even with identical pixels.
			if (role == "" && frames[url]) || occurrences[identity] <= seen[identity] {
				removed++
				continue
			}
			merged = append(merged, entry)
		}
		for identity, n := range occurrences {
			seen[identity] = max(seen[identity], n)
		}
		if removed > 0 {
			trace = append(trace, service.VideoFieldChange{Stage: "normalize", From: key, To: "images", Action: "deduplicate", Before: len(entries), After: len(entries) - removed, Reason: "Removed identical image content mirrored in another field; explicit frame roles retained"})
		}
		delete(fields, key)
	}
	if len(merged) > 100 {
		return nil, fmt.Errorf("at most 100 reference images are accepted; received %d", len(merged))
	}
	if len(keys) > 0 {
		fields["images"], _ = json.Marshal(merged)
	}
	return trace, nil
}
