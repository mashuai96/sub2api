package service

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
)

type VideoAdaptationPreview struct {
	Trace               *VideoTranslationTrace `json:"trace"`
	Payload             map[string]any         `json:"payload"`
	SubmitPath          string                 `json:"submit_path"`
	UpstreamRequestSent bool                   `json:"upstream_request_sent"`
}

func (s *VideoTaskService) PreviewAdaptation(ctx context.Context, sourceID string, req VideoRequest, normalization []VideoFieldChange) (*VideoAdaptationPreview, error) {
	catalog, err := s.adaptations.GetVideoAdaptations(ctx)
	if err != nil {
		return nil, err
	}
	for _, source := range catalog.Sources {
		if source.ID != sourceID {
			continue
		}
		a := &Account{Credentials: map[string]any{"base_url": source.BaseURL, "video_protocol": source.Protocol, "video_adaptation_source_id": source.ID}}
		a, prepared, _, err := s.prepareVideoRequest(ctx, a, req)
		if err != nil {
			return nil, invalidVideoRequest(err)
		}
		cfg, err := videoJSONConfig(a)
		if err != nil {
			return nil, invalidVideoRequest(err)
		}
		profile, _ := matchingVideoProfile(a, req.Model)
		if profile.UpstreamModel != "" {
			prepared.Model = profile.UpstreamModel
		}
		payload, steps, err := buildConfiguredVideoPayload(cfg, a, prepared)
		if err != nil {
			return nil, invalidVideoRequest(err)
		}
		var fields map[string]any
		_ = json.Unmarshal(payload, &fields)
		// Preview uses administrator-supplied test values only, never account credentials.
		return &VideoAdaptationPreview{Trace: &VideoTranslationTrace{SourceID: source.ID, Version: source.Version, Revision: catalog.Revision, Steps: append(normalization, steps...)}, Payload: fields, SubmitPath: cfg.SubmitPath}, nil
	}
	return nil, invalidVideoRequest(errors.New("video adaptation source not found"))
}

// Resolve and validate without network I/O or a paid submission. This same
// preparation is used by admission, conversion preview and the task service.
func (s *VideoTaskService) prepareVideoRequest(ctx context.Context, account *Account, req VideoRequest) (*Account, VideoRequest, VideoCapability, error) {
	var cap VideoCapability
	// Mapping resolution caches on Account. Keep it request-local even when no
	// adaptation profile is configured; scheduler snapshots are shared readers.
	requestAccount := *account
	account = &requestAccount
	if account.GetCredential("video_adaptation_source_id") != "" {
		var err error
		account, err = s.adaptations.ApplyVideoAdaptation(ctx, account)
		if err != nil {
			return nil, req, cap, err
		}
	}
	profile, err := matchingVideoProfile(account, req.Model)
	if err != nil {
		return nil, req, cap, err
	}
	if !req.ResolutionExplicit && req.Size == "" && profile.DefaultResolution != "" {
		req.Resolution = profile.DefaultResolution
	}
	configHasMode := account.VideoProtocol() != VideoProtocolJSON
	if account.Credentials["video_protocol_config"] != nil {
		if cfg, e := videoJSONConfig(account); e == nil {
			configHasMode = cfg.Rules != nil || cfg.BasePayload != "" || cfg.Fields == nil || cfg.Fields["mode"] != ""
		}
	}
	if req.Mode == "" && configHasMode {
		switch {
		case len(req.ReferenceURLs)+len(req.ReferenceVideos)+len(req.ReferenceAudio) > 0:
			req.Mode = "reference"
		case req.LastFrameURL != "":
			req.Mode = "frames2video"
		case req.ImageURL != "":
			req.Mode = "image2video"
		default:
			req.Mode = "text2video"
		}
	}
	if profile.Rules != nil {
		cfg, err := videoJSONConfig(account)
		if err != nil {
			return nil, req, cap, err
		}
		copy := *account
		copy.Credentials = maps.Clone(account.Credentials)
		cfg.Rules = profile.Rules
		copy.Credentials["video_protocol_config"] = cfg
		account = &copy
	}
	provider, ok := videoProviderForAccount(account, account.VideoProtocol())
	if !ok {
		return nil, req, cap, ErrVideoProviderNotFound
	}
	cap, err = resolveVideoCapability(account, provider, req)
	if err != nil {
		return nil, req, cap, err
	}
	if err = ValidateVideoRequest(cap, req); err != nil {
		return nil, req, cap, err
	}
	req.DurationSec = cap.NormalizeDuration(req.DurationSec)
	if validator, ok := provider.(interface {
		ValidateRequestForAccount(*Account, VideoRequest) error
	}); ok {
		if err = validator.ValidateRequestForAccount(account, req); err != nil {
			return nil, req, cap, err
		}
	}
	return account, req, cap, nil
}

// The normal scheduler retains priority, group restrictions and account health.
// Only capability-incompatible or full video accounts are excluded beforehand.
func (s *OpenAIGatewayService) SelectVideoAccount(ctx context.Context, groupID *int64, platform string, req VideoRequest, tasks *VideoTaskService) (*AccountSelectionResult, error) {
	if groupID == nil || tasks == nil {
		return nil, ErrNoAvailableAccounts
	}
	accounts, err := s.accountRepo.ListByGroup(ctx, *groupID)
	if err != nil {
		return nil, err
	}
	excluded := map[int64]struct{}{}
	var firstValidation error
	compatible := 0
	for i := range accounts {
		a := &accounts[i]
		if a.Platform != platform || a.VideoProtocol() == "" || !a.IsModelSupportedInGroup(groupID, req.Model) {
			excluded[a.ID] = struct{}{}
			continue
		}
		_, _, _, validation := tasks.prepareVideoRequest(ctx, a, req)
		if validation != nil {
			excluded[a.ID] = struct{}{}
			if firstValidation == nil {
				firstValidation = validation
			}
			continue
		}
		compatible++
		if err := tasks.checkAccountConcurrency(ctx, a); err != nil {
			if !errors.Is(err, ErrVideoAccountBusy) {
				return nil, err
			}
			excluded[a.ID] = struct{}{}
		}
	}
	if compatible == 0 && firstValidation != nil {
		return nil, invalidVideoRequest(firstValidation)
	}
	selection, _, err := s.SelectAccountWithSchedulerForCapability(ctx, groupID, "", "", req.Model, excluded, OpenAIUpstreamTransportHTTPSSE, OpenAIEndpointCapabilityVideoGeneration, false, false, true, platform)
	return selection, err
}
