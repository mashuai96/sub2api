package service

// Templates are copied into the database by an explicit administrator action.
// Running rules never depend on this compiled example catalog.
func VideoAdaptationTemplates() []VideoAdaptationSource {
	common := func() *JSONVideoConfig {
		return &JSONVideoConfig{SubmitPath: "/v1/videos", QueryPath: "/v1/videos/{id}", ContentPath: "/v1/videos/{id}/content", TaskIDPath: "id||task_id||request_id||data.id", StatusPath: "status||data.status", URLPath: "video_url||url||data.video_url||data.url||video.url", DurationPath: "seconds||duration||duration_seconds||video.duration", ResolutionPath: "resolution||video.resolution", ProgressPath: "progress", ErrorPath: "error.message||error||message", Statuses: map[string]VideoTaskStatus{"pending": VideoTaskQueued, "queued": VideoTaskQueued, "processing": VideoTaskProcessing, "in_progress": VideoTaskProcessing, "running": VideoTaskProcessing, "completed": VideoTaskSucceeded, "succeeded": VideoTaskSucceeded, "success": VideoTaskSucceeded, "failed": VideoTaskFailed, "error": VideoTaskFailed, "canceled": VideoTaskCanceled, "expired": VideoTaskExpired}, MinDuration: 1, MaxDuration: 30, DefaultDuration: 5}
	}
	yy := common()
	yy.SubmitFallbackPath = "/v1/videos/generations"
	yy.URLPath += "||data.video.url||output.url"
	yy.Statuses["done"] = VideoTaskSucceeded
	yy.Statuses["submitted"] = VideoTaskProcessing
	yy.Statuses["failure"] = VideoTaskFailed
	yy.BasePayload = VideoProtocolOpenAIVideo
	yy.Rules = []VideoFieldRule{{From: "mode", Action: "omit", Reason: "Legacy OpenAI-compatible profile determines mode from reference media"}}
	fuyao := common()
	fuyao.Rules = []VideoFieldRule{
		{From: "model", To: "model"}, {From: "prompt", To: "prompt"},
		{From: "duration", To: "duration", Type: "integer"}, {From: "resolution", To: "resolution"}, {From: "mode", To: "mode"},
		{From: "size", Action: "omit", Reason: "Pixel size is validated and represented by resolution plus aspect_ratio"},
		{From: "aspect_ratio", To: "aspect_ratio", Modes: []string{"text2video", "reference"}},
		{From: "aspect_ratio", Action: "omit", Modes: []string{"image2video", "frames2video"}, Reason: "Frame modes use the source image aspect ratio"},
		{From: "image", To: "image"}, {From: "last_frame", To: "image_end"}, {From: "reference_images", To: "images"},
		{From: "reference_videos", To: "videos"}, {From: "reference_audio", To: "audios"}, {From: "generate_audio", To: "generate_audio", Type: "boolean"},
	}
	profiles := []VideoModelCapability{}
	for _, model := range []string{"seedance-2.0-fast（官转）", "seedance-2.0（官转）", "seedance-2.5（官转）"} {
		p := VideoModelCapability{Model: model, Family: "ByteDance · Seedance", MinDuration: 1, MaxDuration: 15, DefaultDuration: 5, DefaultResolution: "720p", Resolutions: []string{"480p", "720p"}, Fields: []string{"aspect_ratio", "size", "image", "reference_images", "reference_videos", "reference_audio", "generate_audio"}, Modes: []string{"text2video", "image2video", "reference"}, AspectRatios: []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}, MaxReferenceImages: 9, MaxReferenceVideos: 3, MaxReferenceAudio: 3, Description: "视频生成，支持图片、视频及音频参考。", Notes: "参考视频附加费以价格表为准；首帧模式按原图比例生成。"}
		if model != "seedance-2.0-fast（官转）" {
			p.Fields = append(p.Fields, "last_frame")
			p.Modes = append(p.Modes, "frames2video")
			p.Resolutions = append(p.Resolutions, "1080p")
		}
		if model == "seedance-2.5（官转）" {
			p.MinDuration = 4
			p.MaxDuration = 30
			p.MaxReferenceImages = 30
			p.MaxReferenceVideos = 10
			p.MaxReferenceAudio = 10
			p.Notes += " 当前开放普通生成；编辑、延长及自动时长暂未开放。"
		} else {
			p.AudioRequiresVisual = true
			p.Notes += " 音频参考须同时提供图片或视频。"
		}
		profiles = append(profiles, p)
	}
	return []VideoAdaptationSource{{ID: "yy2img-video", Name: "YY2IMG 视频", BaseURL: "https://router.yy2img.ai", Protocol: VideoProtocolOpenAIVideo, Transport: yy, Profiles: []VideoModelCapability{}}, {ID: "fuyao-video", Name: "扶摇视频", BaseURL: "https://fuyao47.xyz", Protocol: VideoProtocolOpenAIVideo, Transport: fuyao, Profiles: profiles}}
}
