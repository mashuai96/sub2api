package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const VideoAdaptationSetting = "video_adaptation_sources_v1"

var ErrVideoAdaptationConflict = infraerrors.Conflict("VIDEO_ADAPTATION_CONFLICT", "Adaptation rules changed; reload before saving")
var videoSourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var videoAspectRatio = regexp.MustCompile(`^[1-9][0-9]{0,3}:[1-9][0-9]{0,3}$`)

type VideoAdaptationSource struct {
	Version   int                    `json:"version,omitempty"`
	Disabled  bool                   `json:"disabled,omitempty"`
	Transport *JSONVideoConfig       `json:"transport,omitempty"`
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	BaseURL   string                 `json:"base_url"`
	Protocol  string                 `json:"protocol"`
	Profiles  []VideoModelCapability `json:"profiles"`
}

type VideoAdaptationCatalog struct {
	Revision string                  `json:"revision"`
	Sources  []VideoAdaptationSource `json:"sources"`
}

// Only configuration needed by the adaptation editor; never return credentials.
type VideoAdaptationAccount struct {
	ID       int64                  `json:"id"`
	Name     string                 `json:"name"`
	BaseURL  string                 `json:"base_url"`
	Protocol string                 `json:"protocol"`
	SourceID string                 `json:"source_id"`
	Models   []string               `json:"models"`
	Profiles []VideoModelCapability `json:"profiles"`
}

type videoAdaptationCAS interface {
	CompareAndSetVideoAdaptations(context.Context, string, string) error
}

func videoAdaptationRevision(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *SettingService) readVideoAdaptations(ctx context.Context) (VideoAdaptationCatalog, string, error) {
	out := VideoAdaptationCatalog{Sources: []VideoAdaptationSource{}}
	if s == nil || s.settingRepo == nil {
		return out, "", errors.New("video adaptation store unavailable")
	}
	raw, err := s.settingRepo.GetValue(ctx, VideoAdaptationSetting)
	if errors.Is(err, ErrSettingNotFound) {
		raw, err = "", nil
	}
	if err != nil {
		return out, "", err
	}
	if raw != "" {
		if len(raw) > 2*1024*1024 || json.Unmarshal([]byte(raw), &out.Sources) != nil {
			return out, "", errors.New("invalid stored video adaptation sources")
		}
	}
	if out.Sources == nil {
		out.Sources = []VideoAdaptationSource{}
	}
	for i := range out.Sources {
		if out.Sources[i].Profiles == nil {
			out.Sources[i].Profiles = []VideoModelCapability{}
		}
	}
	out.Revision = videoAdaptationRevision(raw)
	return out, raw, nil
}

func (s *SettingService) GetVideoAdaptations(ctx context.Context) (VideoAdaptationCatalog, error) {
	out, _, err := s.readVideoAdaptations(ctx)
	return out, err
}

func normalizeVideoSourceURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("source URL must be HTTP(S), without credentials, query or fragment")
	}
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/"), nil
}

func ValidateVideoAdaptationSources(sources []VideoAdaptationSource) error {
	if len(sources) > 100 {
		return errors.New("at most 100 adaptation sources are allowed")
	}
	ids := map[string]bool{}
	for _, source := range sources {
		if !videoSourceID.MatchString(source.ID) || ids[source.ID] || strings.TrimSpace(source.Name) == "" || len(source.Name) > 200 {
			return errors.New("invalid or duplicate video adaptation source")
		}
		ids[source.ID] = true
		if source.Transport != nil {
			if source.Protocol != VideoProtocolOpenAIVideo && source.Protocol != VideoProtocolJSON {
				return errors.New("configured transport requires openai_video or json_video")
			}
			if _, err := videoJSONConfig(&Account{Credentials: map[string]any{"video_protocol_config": source.Transport}}); err != nil {
				return err
			}
		}
		if _, err := normalizeVideoSourceURL(source.BaseURL); err != nil {
			return err
		}
		if !slices.Contains([]string{VideoProtocolOpenAIVideo, VideoProtocolGrok, VideoProtocolSeedanceArk, VideoProtocolWan, VideoProtocolMiniMax, VideoProtocolJSON}, source.Protocol) {
			return errors.New("invalid video adaptation protocol")
		}
		a := &Account{Credentials: map[string]any{"video_model_capabilities": source.Profiles}}
		if _, err := videoModelCapabilities(a); err != nil {
			return err
		}
		models := map[string]bool{}
		for _, p := range source.Profiles {
			if len(p.BooleanPolicies) > 0 {
				if source.Transport != nil && source.Transport.BasePayload == "" && source.Transport.Rules == nil && p.Rules == nil {
					return errors.New("boolean policies require explicit transport rules")
				}
				for _, policy := range p.BooleanPolicies {
					if policy.Mode == "fixed" && (source.Transport == nil || (source.Transport.BasePayload == "" && source.Transport.Rules == nil && p.Rules == nil)) {
						return errors.New("fixed boolean behavior requires configured transport")
					}
				}
				if source.Transport != nil && source.Transport.BasePayload == "" {
					for key, policy := range p.BooleanPolicies {
						if _, exists := source.Transport.Defaults[key]; exists && policy.Mode == "fixed" {
							return errors.New("fixed boolean policy conflicts with transport defaults")
						}
					}
				}
				if source.Protocol != VideoProtocolOpenAIVideo && source.Protocol != VideoProtocolJSON {
					return errors.New("boolean policies require openai_video or json_video transport")
				}
				if source.Protocol == VideoProtocolJSON && (source.Transport == nil || (source.Transport.Rules == nil && source.Transport.BasePayload == "")) {
					return errors.New("JSON boolean policies require explicit transport rules")
				}
				if source.Transport != nil && p.Rules == nil {
					if err := validateVideoBooleanPolicies(p.BooleanPolicies, source.Transport.Rules); err != nil {
						return err
					}
				}
			}
			if models[p.Model] || len(p.Model) > 256 {
				return errors.New("duplicate or invalid adaptation model")
			}
			models[p.Model] = true
			if p.MinDuration > 3600 || (p.MaxReferenceImages > 0 && p.ReferenceModeMinImages > p.MaxReferenceImages) {
				return fmt.Errorf("invalid bounds for model %s", p.Model)
			}
			if source.Protocol != VideoProtocolJSON {
				provider := map[string]VideoProvider{
					VideoProtocolOpenAIVideo: NewOpenAIVideoProvider(), VideoProtocolGrok: NewGrokVideoProvider(nil),
					VideoProtocolSeedanceArk: NewSeedanceVideoProvider(nil), VideoProtocolWan: &WanVideoProvider{}, VideoProtocolMiniMax: &MiniMaxVideoProvider{},
				}[source.Protocol]
				cap := provider.Capability()
				if p.MinDuration > 0 {
					cap.MinDurationSec = p.MinDuration
				}
				if p.MaxDuration > 0 {
					cap.MaxDurationSec = p.MaxDuration
				}
				if p.DefaultDuration > 0 {
					cap.DefaultDurationSec = p.DefaultDuration
				}
				if cap.DefaultDurationSec < cap.MinDurationSec || cap.DefaultDurationSec > cap.MaxDurationSec || (len(p.Durations) > 0 && !slices.Contains(p.Durations, cap.DefaultDurationSec)) {
					return fmt.Errorf("model %s needs a default duration within its allowed durations", p.Model)
				}
			}
			if p.DefaultDuration > 3600 || (p.MinDuration > 0 && p.DefaultDuration > 0 && p.DefaultDuration < p.MinDuration) || (p.MaxDuration > 0 && p.DefaultDuration > p.MaxDuration) {
				return fmt.Errorf("model %s default duration is outside its bounds", p.Model)
			}
			if len(p.Durations) > 0 && p.DefaultDuration > 0 && !slices.Contains(p.Durations, p.DefaultDuration) {
				return fmt.Errorf("model %s default duration must be an allowed duration", p.Model)
			}
			for _, d := range p.Durations {
				if (p.MinDuration > 0 && d < p.MinDuration) || (p.MaxDuration > 0 && d > p.MaxDuration) {
					return fmt.Errorf("model %s allowed duration is outside its bounds", p.Model)
				}
			}
			for _, ratio := range p.AspectRatios {
				if ratio != "adaptive" && !videoAspectRatio.MatchString(ratio) {
					return fmt.Errorf("invalid aspect ratio for model %s", p.Model)
				}
			}
		}
	}
	return nil
}

func (s *SettingService) SaveVideoAdaptations(ctx context.Context, next VideoAdaptationCatalog, accounts []VideoAdaptationAccount) (VideoAdaptationCatalog, error) {
	current, raw, err := s.readVideoAdaptations(ctx)
	if err != nil {
		return current, err
	}
	if next.Revision != current.Revision {
		return current, ErrVideoAdaptationConflict
	}
	if next.Sources == nil {
		next.Sources = []VideoAdaptationSource{}
	}
	for i := range next.Sources {
		if next.Sources[i].Profiles == nil {
			next.Sources[i].Profiles = []VideoModelCapability{}
		}
		previous := VideoAdaptationSource{}
		for _, source := range current.Sources {
			if source.ID == next.Sources[i].ID {
				previous = source
				break
			}
		}
		candidate := next.Sources[i]
		candidate.Version = previous.Version
		if reflect.DeepEqual(candidate, previous) {
			next.Sources[i].Version = previous.Version
		} else {
			next.Sources[i].Version = previous.Version + 1
		}
	}
	if err := ValidateVideoAdaptationSources(next.Sources); err != nil {
		return current, infraerrors.BadRequest("INVALID_VIDEO_ADAPTATION", err.Error())
	}
	byID := make(map[string]VideoAdaptationSource, len(next.Sources))
	for _, source := range next.Sources {
		byID[source.ID] = source
	}
	for _, account := range accounts {
		if account.SourceID == "" {
			continue
		}
		source, ok := byID[account.SourceID]
		if !ok {
			return current, infraerrors.BadRequest("VIDEO_SOURCE_IN_USE", "Cannot remove a source bound to an account")
		}
		if len(source.Profiles) == 0 {
			return current, infraerrors.BadRequest("VIDEO_SOURCE_IN_USE", "A bound source requires at least one model rule")
		}
		if err := videoAdaptationMatchesAccount(source, account.Protocol, account.BaseURL); err != nil {
			return current, infraerrors.BadRequest("VIDEO_SOURCE_IN_USE", "Bound accounts must keep their source protocol and URL")
		}
	}
	b, err := json.Marshal(next.Sources)
	if err != nil || len(b) > 2*1024*1024 {
		return current, infraerrors.BadRequest("INVALID_VIDEO_ADAPTATION", "Adaptation catalog is too large")
	}
	store, ok := s.settingRepo.(videoAdaptationCAS)
	if !ok {
		return current, errors.New("video adaptation atomic storage unavailable")
	}
	if err := store.CompareAndSetVideoAdaptations(ctx, string(b), raw); err != nil {
		return current, err
	}
	next.Revision = videoAdaptationRevision(string(b))
	return next, nil
}

func videoAdaptationMatchesAccount(source VideoAdaptationSource, protocol, baseURL string) error {
	a, err := normalizeVideoSourceURL(baseURL)
	b, sourceErr := normalizeVideoSourceURL(source.BaseURL)
	if err != nil || sourceErr != nil || source.Protocol != protocol || a != b {
		return errors.New("video adaptation source does not match the account URL and protocol")
	}
	return nil
}

// Resolve on a copy, once per new task. Polling and account fingerprints retain
// the original account, so rule edits cannot interrupt an accepted video job.
func (s *SettingService) ApplyVideoAdaptation(ctx context.Context, account *Account) (*Account, error) {
	id := account.GetCredential("video_adaptation_source_id")
	if id == "" {
		return account, nil
	}
	catalog, err := s.GetVideoAdaptations(ctx)
	if err != nil {
		return nil, err
	}
	for _, source := range catalog.Sources {
		if source.ID != id {
			continue
		}
		if source.Disabled {
			return nil, errors.New("video adaptation source is disabled")
		}
		if err := videoAdaptationMatchesAccount(source, account.VideoProtocol(), account.VideoBaseURL()); err != nil {
			return nil, err
		}
		if len(source.Profiles) == 0 {
			return nil, errors.New("video adaptation source has no model rules")
		}
		copy := *account
		copy.Credentials = maps.Clone(account.Credentials)
		copy.Credentials["video_model_capabilities"] = source.Profiles
		copy.Credentials["video_adaptation_version"] = source.Version
		copy.Credentials["video_adaptation_revision"] = catalog.Revision
		if source.Transport != nil {
			copy.Credentials["video_protocol_config"] = source.Transport
		} else {
			delete(copy.Credentials, "video_protocol_config")
		}
		return &copy, nil
	}
	return nil, errors.New("video adaptation source is unavailable")
}

func (s *adminServiceImpl) validateVideoAdaptationBinding(ctx context.Context, account *Account) error {
	if account.GetCredential("video_adaptation_source_id") == "" {
		return nil
	}
	resolved, err := s.settingService.ApplyVideoAdaptation(ctx, account)
	if err != nil {
		return infraerrors.BadRequest("INVALID_VIDEO_ADAPTATION", err.Error())
	}
	if err := ValidateVideoAccountConfiguration(resolved); err != nil {
		return infraerrors.BadRequest("INVALID_VIDEO_ADAPTATION", err.Error())
	}
	return nil
}

func VideoAdaptationAccountFromAccount(account *Account) (VideoAdaptationAccount, error) {
	profiles, err := videoModelCapabilities(account)
	if err != nil {
		return VideoAdaptationAccount{}, err
	}
	baseURL, err := normalizeVideoSourceURL(account.VideoBaseURL())
	if err != nil {
		return VideoAdaptationAccount{}, err
	}
	models := make([]string, 0)
	for model := range account.GetModelMapping() {
		models = append(models, model)
	}
	slices.Sort(models)
	return VideoAdaptationAccount{ID: account.ID, Name: account.Name, BaseURL: baseURL, Protocol: account.VideoProtocol(),
		SourceID: account.GetCredential("video_adaptation_source_id"), Models: models, Profiles: profiles}, nil
}
