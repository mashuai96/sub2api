package service

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
)

type CataloguePrice struct {
	Field string  `json:"field"`
	Spec  string  `json:"spec,omitempty"`
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
}
type CatalogueItem struct {
	GroupID   int64                     `json:"group_id"`
	GroupName string                    `json:"group_name"`
	Model     string                    `json:"model"`
	Platform  string                    `json:"platform"`
	ModelKind string                    `json:"model_kind,omitempty"`
	Prices    map[string]CataloguePrice `json:"prices"`
}

// Snapshot visibility is stored separately from the customer-facing payload.
type CatalogueSnapshotItem struct {
	CatalogueItem
	Private bool `json:"private"`
}
type CataloguePriceChange struct {
	Field  string   `json:"field"`
	Spec   string   `json:"spec,omitempty"`
	Unit   string   `json:"unit"`
	Before *float64 `json:"before"`
	After  *float64 `json:"after"`
}
type CatalogueChange struct {
	ID        int64                  `json:"id"`
	GroupID   int64                  `json:"group_id"`
	GroupName string                 `json:"group_name"`
	Model     string                 `json:"model"`
	Platform  string                 `json:"platform"`
	ModelKind string                 `json:"model_kind,omitempty"`
	Kind      string                 `json:"kind"`
	Private   bool                   `json:"-"`
	Changes   []CataloguePriceChange `json:"changes"`
	CreatedAt time.Time              `json:"created_at"`
}
type CatalogueAccess struct {
	UserID         int64
	AllowedGroups  []int64
	RestrictPublic bool
	Denied         map[int64][]string
}
type CatalogueFeed struct {
	Items       []CatalogueChange `json:"items"`
	Counts      map[string]int64  `json:"counts"`
	Unread      map[string]int64  `json:"unread"`
	ReadThrough int64             `json:"read_through"`
	LatestID    int64             `json:"latest_id"`
	NextCursor  int64             `json:"next_cursor"`
	CheckedAt   *time.Time        `json:"checked_at"`
}
type CatalogueChangeRepository interface {
	Capture(context.Context, time.Duration, func(context.Context) ([]CatalogueSnapshotItem, error)) error
	Feed(context.Context, CatalogueAccess, string, int64, int, int64) (*CatalogueFeed, error)
	MarkRead(context.Context, int64, int64) error
}
type CatalogueChangesService struct {
	plaza *ModelPlazaService
	repo  CatalogueChangeRepository
}

func NewCatalogueChangesService(plaza *ModelPlazaService, repo CatalogueChangeRepository) *CatalogueChangesService {
	return &CatalogueChangesService{plaza: plaza, repo: repo}
}
func (s *CatalogueChangesService) Capture(ctx context.Context) error {
	return s.capture(ctx, 0)
}
func (s *CatalogueChangesService) capture(ctx context.Context, minAge time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.repo.Capture(ctx, minAge, func(ctx context.Context) ([]CatalogueSnapshotItem, error) {
		// Only the published configuration is tracked, never transient account health.
		catalogue := *s.plaza
		catalogue.gatewayService = nil
		groups, err := catalogue.ListGroups(ctx)
		if err != nil {
			return nil, err
		}
		return BuildCatalogueSnapshot(groups), nil
	})
}
func (s *CatalogueChangesService) Feed(ctx context.Context, access CatalogueAccess, kind string, before int64, limit int, read int64) (*CatalogueFeed, error) {
	if err := s.capture(ctx, 30*time.Second); err != nil {
		return nil, err
	}
	return s.repo.Feed(ctx, access, kind, before, limit, read)
}
func (s *CatalogueChangesService) MarkRead(ctx context.Context, access CatalogueAccess, through int64) error {
	feed, err := s.repo.Feed(ctx, access, "", 0, 1, 0)
	if err != nil {
		return err
	}
	if through > feed.LatestID {
		through = feed.LatestID
	}
	if through < 0 {
		through = 0
	}
	return s.repo.MarkRead(ctx, access.UserID, through)
}
func BuildCatalogueSnapshot(groups []PlazaGroup) []CatalogueSnapshotItem {
	out := make([]CatalogueSnapshotItem, 0)
	for _, g := range groups {
		group := CatalogueItem{GroupID: g.ID, GroupName: g.Name, Platform: g.Platform, ModelKind: "group", Prices: map[string]CataloguePrice{}}
		group.Prices["rate"] = CataloguePrice{Field: "group_rate", Unit: "multiplier", Value: g.RateMultiplier}
		if g.ImageRateIndependent {
			group.Prices["image_rate"] = CataloguePrice{Field: "image_rate", Unit: "multiplier", Value: g.ImageRateMultiplier}
		}
		if g.VideoRateIndependent {
			group.Prices["video_rate"] = CataloguePrice{Field: "video_rate", Unit: "multiplier", Value: g.VideoRateMultiplier}
		}
		if g.PeakRateEnabled {
			group.Prices["peak_rate"] = CataloguePrice{Field: "peak_rate", Spec: g.PeakStart + "-" + g.PeakEnd, Unit: "multiplier", Value: g.PeakRateMultiplier}
		}
		out = append(out, CatalogueSnapshotItem{CatalogueItem: group, Private: g.IsExclusive})
		for _, m := range g.Models {
			item := CatalogueItem{GroupID: g.ID, GroupName: g.Name, Model: m.Name, Platform: m.Platform, ModelKind: catalogueModelKind(m), Prices: cataloguePrices(m)}
			out = append(out, CatalogueSnapshotItem{CatalogueItem: item, Private: g.IsExclusive})
		}
	}
	sort.Slice(out, func(i, j int) bool { return catalogueKey(out[i]) < catalogueKey(out[j]) })
	return out
}

// Classification is display metadata only; it never changes pricing or billing.
func catalogueModelKind(m PlazaModel) string {
	p := m.Pricing
	if p != nil && (len(p.VideoPriceRules) > 0 || p.BillingMode == "video") {
		return "video"
	}
	if isOpenAIImageModel(m.Name) || isImageGenerationModel(m.Name) || (p != nil && (p.BillingMode == BillingModeImage || p.ImageOutputPrice != nil)) {
		return "image"
	}
	name := strings.ToLower(m.Name)
	if strings.Contains(name, "audio") || strings.Contains(name, "realtime") || strings.HasPrefix(name, "whisper") || strings.HasPrefix(name, "tts-") {
		return "audio"
	}
	if p != nil && p.BillingMode == BillingModeToken {
		return "text"
	}
	return "other"
}

func cataloguePrices(m PlazaModel) map[string]CataloguePrice {
	result := map[string]CataloguePrice{}
	p := m.Pricing
	if p == nil {
		return result
	}
	add := func(field, spec, unit string, value *float64) {
		if value != nil {
			result[field+"/"+spec] = CataloguePrice{field, spec, unit, *value}
		}
	}
	add("input", "", "token", p.InputPrice)
	add("output", "", "token", p.OutputPrice)
	add("cache_read", "", "token", p.CacheReadPrice)
	add("cache_write", "", "token", p.CacheWritePrice)
	add("cache_write_1h", "", "token", p.CacheWrite1hPrice)
	add("image_input", "", "token", p.ImageInputPrice)
	add("image_output", "", "token", p.ImageOutputPrice)
	add("request", "", "request", p.PerRequestPrice)
	add("fast", "", "multiplier", p.FastMultiplier)
	add("flex", "", "multiplier", p.FlexMultiplier)
	for effort, value := range p.ReasoningEffortMultipliers {
		add("reasoning", effort, "multiplier", &value)
	}
	for _, tier := range p.Intervals {
		max := "*"
		if tier.MaxTokens != nil {
			max = fmt.Sprint(*tier.MaxTokens)
		}
		spec := fmt.Sprintf("%s [%d-%s]", tier.TierLabel, tier.MinTokens, max)
		add("input", spec, "token", tier.InputPrice)
		add("output", spec, "token", tier.OutputPrice)
		add("cache_read", spec, "token", tier.CacheReadPrice)
		add("cache_write", spec, "token", tier.CacheWritePrice)
		add("cache_write_1h", spec, "token", tier.CacheWrite1hPrice)
		add("request", spec, "request", tier.PerRequestPrice)
		add("input_factor", spec, "multiplier", tier.InputMultiplier)
		add("output_factor", spec, "multiplier", tier.OutputMultiplier)
		add("cache_read_factor", spec, "multiplier", tier.CacheReadMultiplier)
		add("cache_write_factor", spec, "multiplier", tier.CacheWriteMultiplier)
	}
	for i, r := range p.VideoPriceRules {
		// Include conditions and order: first matching video rule determines billing.
		spec := fmt.Sprintf("#%d %s %s %ds-%ds %s", i+1, r.Resolution, r.Quality, r.MinDuration, r.MaxDuration, r.InputMode)
		if r.HasReferenceVideo != nil {
			spec += fmt.Sprintf(" ref=%t", *r.HasReferenceVideo)
		}
		if r.GenerateAudio != nil {
			spec += fmt.Sprintf(" audio=%t", *r.GenerateAudio)
		}
		spec = strings.TrimSpace(spec)
		unit := "second"
		if r.Mode == VideoPricingPerRequest {
			unit = "request"
		}
		add("video", spec, unit, &r.UnitPrice)
		multiplier := 1.0
		if r.PriceMultiplier != nil {
			multiplier = *r.PriceMultiplier
		}
		add("video_factor", spec, "multiplier", &multiplier)
	}
	if m.TimePricing != nil {
		for _, period := range m.TimePricing.Periods {
			spec := fmt.Sprintf("%s %s-%s weekdays=%t", m.TimePricing.Timezone, period.StartTime, period.EndTime, m.TimePricing.WeekdaysOnly)
			add("time_rate", spec, "multiplier", &period.Multiplier)
		}
	}
	return result
}
func catalogueKey(item CatalogueSnapshotItem) string {
	return fmt.Sprintf("%d/%s/%s", item.GroupID, item.Platform, item.Model)
}
func DiffCatalogue(before, after []CatalogueSnapshotItem) []CatalogueChange {
	old, next := map[string]CatalogueSnapshotItem{}, map[string]CatalogueSnapshotItem{}
	keys := map[string]bool{}
	for _, v := range before {
		key := catalogueKey(v)
		old[key] = v
		keys[key] = true
	}
	for _, v := range after {
		key := catalogueKey(v)
		next[key] = v
		keys[key] = true
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	events := make([]CatalogueChange, 0)
	for _, key := range ordered {
		a, existsA := old[key]
		b, existsB := next[key]
		item := b
		if !existsB {
			item = a
		}
		kind := "price"
		if !existsA {
			kind = "added"
		} else if !existsB {
			kind = "removed"
		}
		if item.Model == "" && kind != "price" {
			continue
		}
		if kind == "price" && reflect.DeepEqual(a.Prices, b.Prices) {
			continue
		}
		event := CatalogueChange{GroupID: item.GroupID, GroupName: item.GroupName, Model: item.Model, Platform: item.Platform, ModelKind: item.ModelKind, Kind: kind, Private: a.Private || b.Private, Changes: []CataloguePriceChange{}}
		priceKeys := map[string]bool{}
		for k := range a.Prices {
			priceKeys[k] = true
		}
		for k := range b.Prices {
			priceKeys[k] = true
		}
		sorted := make([]string, 0, len(priceKeys))
		for k := range priceKeys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			x, ax := a.Prices[k]
			y, by := b.Prices[k]
			if ax && by && x == y {
				continue
			}
			display := y
			if !by {
				display = x
			}
			change := CataloguePriceChange{Field: display.Field, Spec: display.Spec, Unit: display.Unit}
			if ax {
				v := x.Value
				change.Before = &v
			}
			if by {
				v := y.Value
				change.After = &v
			}
			event.Changes = append(event.Changes, change)
		}
		events = append(events, event)
	}
	return events
}
