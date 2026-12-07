package service

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCatalogueChanges(t *testing.T) {
	price := 0.6
	reference := true
	factor := 1.5
	groups := []PlazaGroup{{ID: 62, Name: "Video", Platform: "openai", RateMultiplier: 1, Models: []PlazaModel{{Name: "seedance2.5", Platform: "openai", Pricing: &ChannelModelPricing{VideoPriceRules: []VideoPriceRule{{Model: "seedance2.5", Resolution: "720p", Mode: VideoPricingPerSecond, UnitPrice: price}, {Model: "seedance2.5", Resolution: "720p", Mode: VideoPricingPerSecond, UnitPrice: price, HasReferenceVideo: &reference, PriceMultiplier: &factor}}}}}}}
	baseline := BuildCatalogueSnapshot(groups)
	t.Run("unchanged_and_private_roundtrip", func(t *testing.T) {
		baseline[0].Private = true
		baseline[1].Private = true
		raw, err := json.Marshal(baseline)
		require.NoError(t, err)
		var loaded []CatalogueSnapshotItem
		require.NoError(t, json.Unmarshal(raw, &loaded))
		require.Empty(t, DiffCatalogue(baseline, loaded))
		require.True(t, loaded[1].Private)
	})
	t.Run("reference_multiplier", func(t *testing.T) {
		before := BuildCatalogueSnapshot(groups)
		factor = 1.8
		after := BuildCatalogueSnapshot(groups)
		events := DiffCatalogue(before, after)
		require.Len(t, events, 1)
		require.Equal(t, "price", events[0].Kind)
		require.Len(t, events[0].Changes, 1)
		require.Equal(t, 1.5, *events[0].Changes[0].Before)
		require.Equal(t, 1.8, *events[0].Changes[0].After)
		factor = 1.5
	})
	t.Run("group_multiplier_once", func(t *testing.T) {
		before := BuildCatalogueSnapshot(groups)
		groups[0].RateMultiplier = 2
		events := DiffCatalogue(before, BuildCatalogueSnapshot(groups))
		require.Len(t, events, 1)
		require.Empty(t, events[0].Model)
		require.Equal(t, "group_rate", events[0].Changes[0].Field)
		groups[0].RateMultiplier = 1
	})
	t.Run("add_remove_and_rename", func(t *testing.T) {
		before := BuildCatalogueSnapshot(groups)
		groups[0].Models = append(groups[0].Models, PlazaModel{Name: "new", Platform: "openai"})
		after := BuildCatalogueSnapshot(groups)
		events := DiffCatalogue(before, after)
		require.Len(t, events, 1)
		require.Equal(t, "added", events[0].Kind)
		require.Equal(t, "removed", DiffCatalogue(after, before)[0].Kind)
		groups[0].Name = "Renamed"
		require.Empty(t, DiffCatalogue(after, BuildCatalogueSnapshot(groups)))
	})
	t.Run("privacy_retained_on_removal", func(t *testing.T) {
		old := BuildCatalogueSnapshot(groups)
		for i := range old {
			old[i].Private = true
		}
		events := DiffCatalogue(old, nil)
		require.Len(t, events, 2)
		for _, e := range events {
			require.True(t, e.Private)
		}
	})
}

func TestCatalogueModelKindKeepsMediaPricesVisible(t *testing.T) {
	value := 1.0
	for _, tc := range []struct {
		model PlazaModel
		kind  string
	}{
		{PlazaModel{Name: "gpt-text-fixture", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken}}, "text"},
		{PlazaModel{Name: "gpt-vision-text", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken, ImageInputPrice: &value}}, "text"},
		{PlazaModel{Name: "gpt-image-fixture", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken}}, "image"},
		{PlazaModel{Name: "image-alias", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken, ImageOutputPrice: &value}}, "image"},
		{PlazaModel{Name: "custom-picture", Pricing: &ChannelModelPricing{BillingMode: BillingModeImage}}, "image"},
		{PlazaModel{Name: "custom-movie", Pricing: &ChannelModelPricing{VideoPriceRules: []VideoPriceRule{{UnitPrice: 1}}}}, "video"},
		{PlazaModel{Name: "gpt-audio", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken}}, "audio"},
		{PlazaModel{Name: "whisper-1", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken}}, "audio"},
		{PlazaModel{Name: "unknown"}, "other"},
	} {
		t.Run(tc.model.Name, func(t *testing.T) { require.Equal(t, tc.kind, catalogueModelKind(tc.model)) })
	}
	groups := []PlazaGroup{{ID: 1, Models: []PlazaModel{{Name: "gpt-text-fixture", Pricing: &ChannelModelPricing{BillingMode: BillingModeToken, InputPrice: &value}}}}}
	before := BuildCatalogueSnapshot(groups)
	legacy := BuildCatalogueSnapshot(groups)
	for i := range legacy {
		legacy[i].ModelKind = ""
	}
	require.Empty(t, DiffCatalogue(legacy, before), "classification metadata cannot create a price change")
	value = 2
	events := DiffCatalogue(before, BuildCatalogueSnapshot(groups))
	require.Len(t, events, 1)
	require.Equal(t, "text", events[0].ModelKind)
	require.Equal(t, "price", events[0].Kind)
}
