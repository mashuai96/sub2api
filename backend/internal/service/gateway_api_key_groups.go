package service

import (
	"context"
	"log/slog"
	"math"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// ProbeAPIKeyGroup checks scheduler eligibility without reserving slots,
// registering sessions, setting account errors, or binding sticky accounts.
func (s *GatewayService) ProbeAPIKeyGroup(ctx context.Context, group *Group, model, kind string) (result APIKeyGroupAvailability, probeErr error) {
	if group == nil {
		return APIKeyGroupAvailability{Reason: "group_missing"}, nil
	}
	counts := map[string]int{}
	defer func() {
		if result.Available {
			return
		}
		if probeErr != nil {
			result.Reason = "probe_failed"
		}
		if result.Reason == "" {
			result.Reason = "no_schedulable_account"
		}
		slog.WarnContext(ctx, "gateway.group_candidate_rejected", "group_id", group.ID, "model", model, "reason", result.Reason, "rejections", counts)
	}()
	if primary, restricted := primaryOnlyGroupFromContext(ctx); restricted && (group == nil || group.ID != primary) {
		return APIKeyGroupAvailability{Reason: "primary_only"}, nil
	}
	ctx = s.withGroupContext(ctx, group)
	platform, forced := PlatformDeepseek, true
	var fileOwner int64
	capability := OpenAIEndpointCapabilityDeepseekTools
	if kind == DeepseekToolsGroupKind {
		probe, _ := ctx.Value(openAIFileProbe{}).(bool)
		if probe && group != nil && group.Platform == PlatformOpenAI {
			platform = PlatformOpenAI
			capability = OpenAIEndpointCapabilityFiles
			ctx = WithOpenAIFileScope(ctx)
		} else if group == nil || group.Platform != PlatformDeepseek && group.Platform != PlatformComposite {
			return APIKeyGroupAvailability{Reason: "unsupported_endpoint"}, nil
		}
		if fileID, ok := ctx.Value(deepseekGroupFileKey{}).(string); ok {
			userID, _ := ctx.Value(ctxkey.UserID).(int64)
			binding, err := lookupDeepseekFileBinding(ctx, s.cache, userID, []string{fileID})
			if err != nil {
				return APIKeyGroupAvailability{}, err
			}
			fileOwner = binding.accountID
		}
	} else {
		var err error
		ctx, platform, forced, err = s.resolvePlatform(ctx, &group.ID, group, model)
		if err != nil {
			return APIKeyGroupAvailability{Reason: "platform_unavailable"}, nil
		}
		if group.Platform == PlatformComposite {
			decision, ok, err := s.resolveCompositeRouteDecision(ctx, group, model, CompositeRouteEndpointAny)
			if err != nil {
				return APIKeyGroupAvailability{}, err
			}
			if !ok {
				return APIKeyGroupAvailability{Reason: "no_composite_route"}, nil
			}
			// Pools retain the public model; each candidate applies its own mapping.
			if !isCompositePoolDecision(decision) {
				model = decision.UpstreamModel
			}
			ctx = WithCompositeRouteDecision(ctx, decision)
		}
	}
	if kind == "token" {
		ctx, _ = WithGatewayTokenRequestPricing(ctx)
		ctx = s.withGatewayProfitControlGate(ctx, &group.ID)
	}
	if s.checkChannelPricingRestriction(ctx, &group.ID, model) {
		return APIKeyGroupAvailability{Reason: "channel_price_restricted"}, nil
	}
	accounts, _, err := s.listSchedulableAccounts(ctx, &group.ID, platform, forced)
	if err != nil {
		return APIKeyGroupAvailability{}, err
	}
	ctx = s.withWindowCostPrefetch(ctx, accounts)
	ctx = s.withRPMPrefetch(ctx, accounts)
	eligible := make([]AccountWithConcurrency, 0, len(accounts))
	for i := range accounts {
		account := &accounts[i]
		if kind == DeepseekToolsGroupKind && (!account.SupportsOpenAIEndpointCapability(capability) ||
			!account.matchesSchedulingGroup(&group.ID) || (fileOwner != 0 && fileOwner != account.ID)) {
			continue
		}
		reason := ""
		switch {
		case !s.isAccountSchedulableForSelection(account):
			reason = "not_schedulable"
		case !s.isGatewayAccountProfitEligible(ctx, account):
			reason = "profit_or_price"
		case group.RequirePrivacySet && !account.IsPrivacySet():
			reason = "privacy_required"
		case model != "" && !s.gatewaySchedulingModelSupported(ctx, account, model, &group.ID):
			reason = "model_unsupported"
		case !s.isAccountSchedulableForModelSelection(ctx, account, model):
			reason = "model_cooldown"
		case !s.isAccountSchedulableForQuota(account):
			reason = "quota_exhausted"
		case !s.isAccountSchedulableForWindowCost(ctx, account, false):
			reason = "window_cost"
		case !s.isAccountSchedulableForRPM(ctx, account, false):
			reason = "rpm_limited"
		case s.isUpstreamModelRestrictedByChannel(ctx, group.ID, account, model):
			reason = "upstream_model_restricted"
		}
		if reason != "" {
			counts[reason]++
			continue
		}
		eligible = append(eligible, AccountWithConcurrency{ID: account.ID, MaxConcurrency: account.Concurrency})
	}
	if len(eligible) == 0 {
		if len(accounts) > 0 && counts["model_unsupported"] == len(accounts) {
			return APIKeyGroupAvailability{Reason: "model_unsupported"}, nil
		}
		if len(counts) == 1 {
			for reason, n := range counts {
				if n == len(accounts) {
					return APIKeyGroupAvailability{Reason: reason}, nil
				}
			}
		}
		return APIKeyGroupAvailability{}, nil
	}
	if s.concurrencyService == nil {
		return APIKeyGroupAvailability{Available: true}, nil
	}
	loads, err := s.concurrencyService.GetAccountsLoadBatch(ctx, eligible)
	if err != nil {
		return APIKeyGroupAvailability{}, err
	}
	minLoad := math.Inf(1)
	for _, account := range eligible {
		if account.MaxConcurrency <= 0 {
			return APIKeyGroupAvailability{Available: true}, nil
		}
		load, ok := loads[account.ID]
		if !ok || load == nil {
			continue
		}
		ratio := float64(load.CurrentConcurrency) / float64(account.MaxConcurrency)
		if ratio < minLoad {
			minLoad = ratio
		}
	}
	if math.IsInf(minLoad, 1) {
		return APIKeyGroupAvailability{Reason: "load_unknown"}, nil
	}
	return APIKeyGroupAvailability{Available: true, Busy: minLoad >= 1, Load: minLoad}, nil
}
