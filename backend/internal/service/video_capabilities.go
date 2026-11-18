package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Profiles match public or mapped model names. An explicit profile list is an
// allowlist; unsupported parameters are rejected before a paid submission.
type VideoModelCapability struct {
	AudioRequiresVisual    bool                          `json:"audio_requires_visual,omitempty"`
	UpstreamModel          string                        `json:"upstream_model,omitempty"`
	Family                 string                        `json:"family,omitempty"`
	Description            string                        `json:"description,omitempty"`
	Notes                  string                        `json:"notes,omitempty"`
	Disabled               bool                          `json:"disabled,omitempty"`
	Rules                  []VideoFieldRule              `json:"rules,omitempty"`
	BooleanPolicies        map[string]VideoBooleanPolicy `json:"boolean_policies,omitempty"`
	Model                  string                        `json:"model"`
	MinDuration            int                           `json:"min_duration,omitempty"`
	MaxDuration            int                           `json:"max_duration,omitempty"`
	DefaultDuration        int                           `json:"default_duration,omitempty"`
	Durations              []int                         `json:"durations,omitempty"`
	Resolutions            []string                      `json:"resolutions,omitempty"`
	Fields                 []string                      `json:"fields"`
	MaxReferenceImages     int                           `json:"max_reference_images,omitempty"`
	MaxReferenceVideos     int                           `json:"max_reference_videos,omitempty"`
	MaxReferenceAudio      int                           `json:"max_reference_audio,omitempty"`
	MinReferenceImages     int                           `json:"min_reference_images,omitempty"`
	ReferenceModeMinImages int                           `json:"reference_mode_min_images,omitempty"`
	Modes                  []string                      `json:"modes,omitempty"`
	AspectRatios           []string                      `json:"aspect_ratios,omitempty"`
	FrameEncoding          string                        `json:"frame_encoding,omitempty"`
	GeometryEncoding       string                        `json:"geometry_encoding,omitempty"`
	DefaultResolution      string                        `json:"default_resolution,omitempty"`
}

func videoModelCapabilities(account *Account) ([]VideoModelCapability, error) {
	if account == nil {
		return nil, errors.New("missing video account")
	}
	value := account.Credentials["video_model_capabilities"]
	if value == nil {
		return nil, nil
	}
	b, err := json.Marshal(value)
	if str, ok := value.(string); ok {
		b = []byte(str)
	}
	if err != nil {
		return nil, err
	}
	var profiles []VideoModelCapability
	if err := json.Unmarshal(b, &profiles); err != nil {
		return nil, fmt.Errorf("invalid video model capabilities: %w", err)
	}
	if len(profiles) > 100 {
		return nil, errors.New("at most 100 video model profiles are allowed")
	}
	for _, p := range profiles {
		if err := validateVideoBooleanPolicies(p.BooleanPolicies, p.Rules); err != nil {
			return nil, err
		}
		if len(p.UpstreamModel) > 256 || len(p.Family) > 100 || len(p.Description) > 2000 || len(p.Notes) > 4000 {
			return nil, errors.New("video model metadata is too large")
		}
		if err := validateVideoFieldRules(p.Rules); err != nil {
			return nil, err
		}
		if strings.TrimSpace(p.Model) == "" {
			return nil, errors.New("video profile requires a model")
		}
		if _, err := path.Match(p.Model, "model"); err != nil {
			return nil, errors.New("invalid video model pattern")
		}
		if p.MinDuration < 0 || p.MaxDuration < 0 || p.MaxDuration > 3600 || p.DefaultDuration < 0 || (p.MaxDuration > 0 && p.MinDuration > p.MaxDuration) || p.MaxReferenceImages < 0 || p.MaxReferenceVideos < 0 || p.MaxReferenceImages > 100 || p.MaxReferenceVideos > 30 {
			return nil, errors.New("invalid video model capability bounds")
		}
		for _, d := range p.Durations {
			if d < 1 || d > 3600 {
				return nil, errors.New("invalid allowed video duration")
			}
		}
		for _, r := range p.Resolutions {
			if _, ok := LookupVideoBillingResolution(r); !ok {
				return nil, errors.New("invalid video profile resolution")
			}
		}
		for _, f := range p.Fields {
			if !standardVideoFields[f] {
				return nil, fmt.Errorf("unknown video capability field %s", f)
			}
		}
		if p.MinReferenceImages < 0 || p.MinReferenceImages > 100 || p.ReferenceModeMinImages < 0 || p.ReferenceModeMinImages > 100 || p.MaxReferenceAudio < 0 || p.MaxReferenceAudio > 30 || (p.MaxReferenceImages > 0 && p.MinReferenceImages > p.MaxReferenceImages) {
			return nil, errors.New("invalid video reference limits")
		}
		if p.FrameEncoding != "" && p.FrameEncoding != "images" && p.FrameEncoding != "first_last_frame" {
			return nil, errors.New("invalid video frame encoding")
		}
		if p.GeometryEncoding != "" && p.GeometryEncoding != "size" && p.GeometryEncoding != "resolution" {
			return nil, errors.New("invalid video geometry encoding")
		}
		if p.DefaultResolution != "" {
			if _, ok := LookupVideoBillingResolution(p.DefaultResolution); !ok || (len(p.Resolutions) > 0 && !slices.Contains(p.Resolutions, p.DefaultResolution)) {
				return nil, errors.New("invalid default video resolution")
			}
		}
		for _, mode := range p.Modes {
			if !slices.Contains([]string{"text2video", "image2video", "frames2video", "reference"}, mode) {
				return nil, errors.New("invalid video mode capability")
			}
		}
	}
	return profiles, nil
}

func resolveVideoCapability(account *Account, provider VideoProvider, req VideoRequest) (VideoCapability, error) {
	cap := provider.Capability()
	if p, ok := provider.(interface {
		CapabilityForAccount(*Account) (VideoCapability, error)
	}); ok {
		var err error
		cap, err = p.CapabilityForAccount(account)
		if err != nil {
			return cap, err
		}
	}
	profiles, err := videoModelCapabilities(account)
	if err != nil {
		return cap, err
	}
	if len(profiles) > 0 {
		matched := false
		for _, p := range profiles {
			public, _ := path.Match(p.Model, req.Model)
			mapped, _ := path.Match(p.Model, account.GetMappedModel(req.Model))
			if p.Model != "*" && !public && !mapped {
				continue
			}
			matched = true
			if err := checkVideoBooleanPolicies(req, p); err != nil {
				return cap, err
			}
			if p.Disabled {
				return cap, errors.New("video model is disabled in adaptation rules")
			}
			if p.AudioRequiresVisual && len(req.ReferenceAudio) > 0 && len(req.ReferenceURLs)+len(req.ReferenceVideos) == 0 && req.ImageURL == "" {
				return cap, videoParameterError(req.Model, "reference_audio", len(req.ReferenceAudio), "at least one image or video", "audio reference requires an image or video for this model", nil)
			}
			if p.MinDuration > 0 {
				cap.MinDurationSec = p.MinDuration
			}
			if p.MaxDuration > 0 {
				cap.MaxDurationSec = p.MaxDuration
			}
			if p.DefaultDuration > 0 {
				cap.DefaultDurationSec = p.DefaultDuration
			}
			if len(p.Resolutions) > 0 {
				cap.Resolutions = p.Resolutions
			}
			seconds := req.DurationSec
			if seconds == 0 {
				seconds = cap.DefaultDurationSec
			}
			if len(p.Durations) > 0 && !slices.Contains(p.Durations, seconds) {
				return cap, videoParameterError(req.Model, "seconds", seconds, p.Durations,
					fmt.Sprintf("duration is not enabled for this video model %q; received %d; allowed seconds: %v", req.Model, seconds, p.Durations), nil)
			}
			images := len(req.ReferenceURLs)
			if req.ImageURL != "" {
				images++
			}
			if req.LastFrameURL != "" {
				images++
			}
			if images < p.MinReferenceImages {
				return cap, videoParameterError(req.Model, "input_reference / images", images,
					map[string]int{"min": p.MinReferenceImages, "max": p.MaxReferenceImages},
					fmt.Sprintf("this video model requires a reference image: model %q needs %d-%d images; received %d", req.Model, p.MinReferenceImages, p.MaxReferenceImages, images), nil)
			}
			if p.MaxReferenceImages > 0 && images > p.MaxReferenceImages {
				return cap, videoParameterError(req.Model, "input_reference / images", images, map[string]int{"max": p.MaxReferenceImages},
					fmt.Sprintf("too many reference images for this model %q: received %d; maximum %d", req.Model, images, p.MaxReferenceImages), nil)
			}
			if p.MaxReferenceVideos > 0 && len(req.ReferenceVideos) > p.MaxReferenceVideos {
				return cap, videoParameterError(req.Model, "reference_videos", len(req.ReferenceVideos), map[string]int{"max": p.MaxReferenceVideos},
					fmt.Sprintf("too many reference videos for this model %q: received %d; maximum %d", req.Model, len(req.ReferenceVideos), p.MaxReferenceVideos), nil)
			}
			if p.MaxReferenceAudio > 0 && len(req.ReferenceAudio) > p.MaxReferenceAudio {
				return cap, videoParameterError(req.Model, "reference_audio", len(req.ReferenceAudio), map[string]int{"max": p.MaxReferenceAudio},
					fmt.Sprintf("too many reference audio items for this model %q: received %d; maximum %d", req.Model, len(req.ReferenceAudio), p.MaxReferenceAudio), nil)
			}
			if req.Mode != "" && len(p.Modes) > 0 && !slices.Contains(p.Modes, req.Mode) {
				return cap, videoParameterError(req.Model, "mode", req.Mode, p.Modes,
					fmt.Sprintf("video mode %s is not supported by model %s; supported modes: %s", req.Mode, req.Model, strings.Join(p.Modes, ", ")), nil)
			}
			if req.Mode == "reference" && images < p.ReferenceModeMinImages {
				return cap, videoParameterError(req.Model, "images", images, map[string]int{"min": p.ReferenceModeMinImages},
					fmt.Sprintf("this model needs more images for reference mode: model %q needs at least %d; received %d; use image2video for a first frame", req.Model, p.ReferenceModeMinImages, images), nil)
			}
			if req.AspectRatio != "" && len(p.AspectRatios) > 0 && !slices.Contains(p.AspectRatios, req.AspectRatio) {
				return cap, videoParameterError(req.Model, "aspect_ratio", req.AspectRatio, p.AspectRatios,
					fmt.Sprintf("aspect_ratio is not supported by model %s: received %q; supported ratios: %s", req.Model, req.AspectRatio, strings.Join(p.AspectRatios, ", ")), nil)
			}
			if p.Fields != nil {
				var unsupported []string
				for _, f := range videoOptionalFields(req) {
					if !slices.Contains(p.Fields, f) && p.BooleanPolicies[f].Mode == "" {
						unsupported = append(unsupported, f)
					}
				}
				if len(unsupported) == 1 {
					return cap, unsupportedVideoFieldsError(req.Model, unsupported[0], unsupported, p.Fields,
						fmt.Sprintf("video field %s is not enabled for this model %q; enabled optional fields: %s; omit it or choose a compatible model", unsupported[0], req.Model, strings.Join(p.Fields, ", ")))
				}
				if len(unsupported) > 1 {
					return cap, unsupportedVideoFieldsError(req.Model, "fields", unsupported, p.Fields,
						fmt.Sprintf("video fields %s are not enabled for model %s; enabled optional fields: %s; omit them or choose a compatible model", strings.Join(unsupported, ", "), req.Model, strings.Join(p.Fields, ", ")))
				}
			}
			break
		}
		if !matched {
			return cap, errors.New("video model is not enabled in account capabilities")
		}
	}
	if cap.MinDurationSec > cap.MaxDurationSec || cap.DefaultDurationSec < cap.MinDurationSec || cap.DefaultDurationSec > cap.MaxDurationSec {
		return cap, errors.New("video profile default duration is outside its bounds")
	}
	return cap, validateVideoProtocolFields(provider.Name(), req)
}

func videoOptionalFields(req VideoRequest) []string {
	b, _ := json.Marshal(req)
	var fields map[string]any
	_ = json.Unmarshal(b, &fields)
	for _, f := range []string{"model", "prompt", "duration", "resolution", "extra", "mode", "resolution_explicit"} {
		delete(fields, f)
	}
	result := make([]string, 0, len(fields))
	for f := range fields {
		result = append(result, f)
	}
	slices.Sort(result)
	return result
}

func validateVideoProtocolFields(protocol string, req VideoRequest) error {
	allowed := map[string][]string{
		VideoProtocolWan:         {"aspect_ratio", "negative_prompt", "seed", "generate_audio"},
		VideoProtocolMiniMax:     {"image"},
		VideoProtocolSeedanceArk: {"aspect_ratio", "image", "last_frame", "reference_images", "reference_videos", "reference_audio", "seed", "generate_audio"},
		VideoProtocolGrok:        {"aspect_ratio", "image", "reference_images", "seed"},
		VideoProtocolOpenAIVideo: {"size", "quality", "aspect_ratio", "image", "last_frame", "reference_images", "negative_prompt", "seed", "generate_audio", "reference_videos", "reference_audio", "watermark", "reasoning_effort"},
	}
	if fields, ok := allowed[protocol]; ok {
		for _, f := range videoOptionalFields(req) {
			if !slices.Contains(fields, f) {
				return fmt.Errorf("video protocol %s does not support field %s", protocol, f)
			}
		}
	}
	if protocol != VideoProtocolJSON && len(req.Extra) > 0 {
		return errors.New("extra video fields require a configured JSON adapter")
	}
	if req.LastFrameURL != "" && req.ImageURL == "" {
		return errors.New("last_frame requires an image/first frame")
	}
	if protocol == VideoProtocolSeedanceArk && req.ImageURL != "" && (len(req.ReferenceURLs)+len(req.ReferenceVideos)+len(req.ReferenceAudio) > 0) {
		return errors.New("first/last-frame input cannot be mixed with reference media")
	}
	return nil
}

func matchingVideoProfile(account *Account, model string) (VideoModelCapability, error) {
	profiles, err := videoModelCapabilities(account)
	if err != nil {
		return VideoModelCapability{}, err
	}
	for _, p := range profiles {
		public, _ := path.Match(p.Model, model)
		mapped, _ := path.Match(p.Model, account.GetMappedModel(model))
		if public || mapped || (p.UpstreamModel != "" && p.UpstreamModel == model) {
			return p, nil
		}
	}
	return VideoModelCapability{}, nil
}

func videoInputMode(req VideoRequest) string {
	if len(req.ReferenceVideos) > 0 {
		return "reference_video"
	}
	if len(req.ReferenceURLs)+len(req.ReferenceAudio) > 0 {
		return "reference"
	}
	if req.LastFrameURL != "" {
		return "first_last_frame"
	}
	if req.ImageURL != "" {
		return "image"
	}
	return "text"
}
