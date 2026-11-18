package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/tidwall/gjson"
)

const VideoProtocolWan = "wan_video"
const VideoProtocolMiniMax = "minimax_video"

// These adapters cover explicit native contracts, not arbitrary compatible relays.
type WanVideoProvider struct{}

func (*WanVideoProvider) Name() string { return VideoProtocolWan }
func (*WanVideoProvider) Capability() VideoCapability {
	return VideoCapability{Resolutions: []string{"720p", "1080p"}, MinDurationSec: 2, MaxDurationSec: 15, DefaultDurationSec: 5}
}
func (*WanVideoProvider) ValidateRequestForAccount(a *Account, r VideoRequest) error {
	if a.GetMappedModel(r.Model) != "wan2.7-t2v" {
		return errors.New("wan_video currently supports wan2.7-t2v; use an explicitly configured adapter for other contracts")
	}
	if r.AspectRatio != "" && r.AspectRatio != "16:9" && r.AspectRatio != "9:16" && r.AspectRatio != "1:1" && r.AspectRatio != "4:3" && r.AspectRatio != "3:4" {
		return errors.New("unsupported Wan aspect ratio")
	}
	if r.Size != "" {
		return errors.New("wan_video uses resolution and aspect_ratio, not pixel size")
	}
	return nil
}
func (*WanVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, r VideoRequest) (string, json.RawMessage, error) {
	base, err := nativeVideoBase(rt, "/api/v1")
	if err != nil {
		return "", nil, err
	}
	input := map[string]any{"prompt": r.Prompt}
	if r.NegativePrompt != "" {
		input["negative_prompt"] = r.NegativePrompt
	}
	parameters := map[string]any{"resolution": strings.ToUpper(r.Resolution), "duration": r.DurationSec}
	if r.AspectRatio != "" {
		parameters["ratio"] = r.AspectRatio
	}
	if r.Seed != nil {
		parameters["seed"] = *r.Seed
	}
	if r.GenerateAudio != nil {
		parameters["audio"] = *r.GenerateAudio
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, base+"/services/aigc/video-generation/video-synthesis", map[string]any{"model": r.Model, "input": input, "parameters": parameters}, map[string]string{"X-DashScope-Async": "enable"})
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.Body, newVideoUpstreamFailure(resp, rt)
	}
	id := gjsonString(resp.Body, "output.task_id")
	if id == "" {
		return "", resp.Body, ErrVideoSubmitOutcomeUnknown
	}
	return id, resp.Body, nil
}
func (*WanVideoProvider) Query(ctx context.Context, rt *VideoRuntime, id string) (VideoProgress, error) {
	base, err := nativeVideoBase(rt, "/api/v1")
	if err != nil {
		return VideoProgress{}, err
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodGet, base+"/tasks/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return VideoProgress{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VideoProgress{}, newVideoUpstreamFailure(resp, rt)
	}
	p := VideoProgress{Status: VideoTaskProcessing, Raw: resp.Body}
	switch strings.ToUpper(gjsonString(resp.Body, "output.task_status")) {
	case "SUCCEEDED":
		link := gjsonString(resp.Body, "output.video_url")
		if link == "" {
			return p, errors.New("Wan completed without video URL")
		}
		p.Status = VideoTaskSucceeded
		p.Progress = 100
		p.Result = &VideoResult{UpstreamURL: link, DurationSec: int(gjson.GetBytes(resp.Body, "usage.duration").Int()), Resolution: normalizeVideoTaskResolution(gjsonString(resp.Body, "usage.video_resolution"))}
	case "FAILED", "CANCELED":
		p.Status = VideoTaskFailed
		p.Error = videoUpstreamError(resp)
	case "UNKNOWN":
		return p, errors.New("Wan task status is unknown; reconciliation required if persistent")
	}
	return videoProgressWithUpstreamStatus(p, resp.StatusCode), nil
}

type MiniMaxVideoProvider struct{}

func (*MiniMaxVideoProvider) Name() string { return VideoProtocolMiniMax }
func (*MiniMaxVideoProvider) Capability() VideoCapability {
	return VideoCapability{Resolutions: []string{"1080p"}, MinDurationSec: 6, MaxDurationSec: 6, DefaultDurationSec: 6}
}
func (*MiniMaxVideoProvider) ValidateRequestForAccount(a *Account, r VideoRequest) error {
	if a.GetMappedModel(r.Model) != "MiniMax-Hailuo-2.3" {
		return errors.New("minimax_video currently supports MiniMax-Hailuo-2.3 at 1080p/6s")
	}
	if r.Resolution != "1080p" || (r.DurationSec != 0 && r.DurationSec != 6) {
		return errors.New("this MiniMax profile supports 1080p/6s only")
	}
	return nil
}
func (*MiniMaxVideoProvider) Submit(ctx context.Context, rt *VideoRuntime, r VideoRequest) (string, json.RawMessage, error) {
	base, err := nativeVideoBase(rt, "/v1")
	if err != nil {
		return "", nil, err
	}
	payload := map[string]any{"model": r.Model, "prompt": r.Prompt, "duration": r.DurationSec, "resolution": strings.ToUpper(r.Resolution)}
	if r.ImageURL != "" {
		payload["first_frame_image"] = r.ImageURL
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodPost, base+"/video_generation", payload, nil)
	if err != nil {
		return "", nil, err
	}
	if err = miniMaxVideoResponseError(resp, rt); err != nil {
		return "", resp.Body, err
	}
	id := gjsonString(resp.Body, "task_id")
	if id == "" {
		return "", resp.Body, ErrVideoSubmitOutcomeUnknown
	}
	return id, resp.Body, nil
}
func (*MiniMaxVideoProvider) Query(ctx context.Context, rt *VideoRuntime, id string) (VideoProgress, error) {
	base, err := nativeVideoBase(rt, "/v1")
	if err != nil {
		return VideoProgress{}, err
	}
	resp, err := doVideoUpstream(ctx, rt, http.MethodGet, base+"/query/video_generation?task_id="+url.QueryEscape(id), nil, nil)
	if err != nil {
		return VideoProgress{}, err
	}
	if err = miniMaxVideoResponseError(resp, rt); err != nil {
		return VideoProgress{}, err
	}
	p := VideoProgress{Status: VideoTaskProcessing, Raw: resp.Body}
	switch strings.ToLower(gjsonString(resp.Body, "status")) {
	case "fail", "failed":
		p.Status = VideoTaskFailed
		p.Error = videoUpstreamError(resp)
	case "success":
		fileID := gjsonString(resp.Body, "file_id")
		if fileID == "" {
			return p, errors.New("MiniMax completed without file id")
		}
		file, err := doVideoUpstream(ctx, rt, http.MethodGet, base+"/files/retrieve?file_id="+url.QueryEscape(fileID), nil, nil)
		if err != nil {
			return p, err
		}
		if err = miniMaxVideoResponseError(file, rt); err != nil {
			return p, err
		}
		link := gjsonString(file.Body, "file.download_url")
		if link == "" {
			return p, errors.New("MiniMax file has no download URL")
		}
		p.Status = VideoTaskSucceeded
		p.Progress = 100
		p.Result = &VideoResult{UpstreamURL: link, ContentType: "video/mp4"}
	}
	return videoProgressWithUpstreamStatus(p, resp.StatusCode), nil
}
func miniMaxVideoResponseError(r *videoUpstreamResponse, rt *VideoRuntime) error {
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return newVideoUpstreamFailure(r, rt)
	}
	if code := gjson.GetBytes(r.Body, "base_resp.status_code"); code.Exists() && code.Int() != 0 {
		return newVideoUpstreamFailure(r, rt)
	}
	return nil
}
func nativeVideoBase(rt *VideoRuntime, suffix string) (string, error) {
	if rt == nil || rt.Account == nil || strings.TrimSpace(rt.BaseURL) == "" {
		return "", errors.New("native video adapter requires an account base URL")
	}
	base := strings.TrimRight(rt.BaseURL, "/")
	if !strings.HasSuffix(base, suffix) {
		base += suffix
	}
	return base, nil
}
