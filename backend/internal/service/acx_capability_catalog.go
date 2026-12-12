package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Only operator-selected, exact internal origins may contribute a capability
// overlay. The shared DB mapping stays unchanged (including on the other slot).
// Never populate arbitrary models from a remote catalog. Review is the only
// additive capability, and only with pricing + a current positive receipt.
type acxModelReceipt struct {
	mu            sync.Mutex
	refresh       func() (*Account, map[string]bool, bool)
	source        [32]byte
	models        map[string]bool
	review        bool
	next, expires time.Time
	fetching      bool
}

var acxCatalogs sync.Map // explicitly configured account IDs only
func acxSource(a *Account) [32]byte {
	return sha256.Sum256([]byte(a.GetOpenAIBaseURL() + "\x00" + a.GetOpenAIApiKey()))
}
func (s *OpenAIGatewayService) registerACXCatalogs() {
	if s == nil || s.cfg == nil || s.accountRepo == nil || s.httpUpstream == nil || len(s.cfg.Gateway.ACXRecoveryOrigins) == 0 {
		return
	}
	for i, v := range strings.Split(os.Getenv("SUBMS_ACX_CATALOG_ACCOUNTS"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || id <= 0 || i >= 32 {
			continue
		}
		entry := &acxModelReceipt{}
		entry.refresh = func() (*Account, map[string]bool, bool) {
			ctx, cancel := context.WithTimeout(WithHTTPUpstreamRedirectsDisabled(context.Background()), 3*time.Second)
			defer cancel()
			a, err := s.accountRepo.GetByID(ctx, id)
			if err != nil || !s.trustedACXAccount(a) || a.GetOpenAIApiKey() == "" || a.ProxyID != nil || a.ParentAccountID != nil || a.Status != StatusActive || !a.Schedulable {
				return nil, nil, false
			}
			response, err := s.fetchNativeOpenAIModelsListWithPolicy(ctx, a, openAIModelsReadWhitelist)
			if err != nil || response == nil || len(response.Body) > 2<<20 {
				return nil, nil, false
			}
			var result struct {
				Data []struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if json.Unmarshal(response.Body, &result) != nil || result.Data == nil || len(result.Data) > 4096 {
				return nil, nil, false
			}
			models := map[string]bool{}
			for _, m := range result.Data {
				if m.ID != "" && len(m.ID) <= 256 {
					models[m.ID] = true
				}
			}
			priced := false
			if s.billingService != nil && models[codexAutoReviewModel] {
				price, err := s.billingService.GetModelPricing(codexAutoReviewModel)
				priced = err == nil && price != nil
			}
			return a, models, priced
		}
		acxCatalogs.Store(id, entry)
		entry.schedule()
	}
}
func (e *acxModelReceipt) schedule() {
	e.mu.Lock()
	if e.fetching || e.refresh == nil || time.Now().Before(e.next) {
		e.mu.Unlock()
		return
	}
	e.fetching = true
	e.mu.Unlock()
	go func() {
		a, models, priced := e.refresh()
		e.mu.Lock()
		defer e.mu.Unlock()
		e.fetching = false
		e.next = time.Now().Add(30 * time.Second)
		if a == nil || models == nil {
			e.next = time.Now().Add(10 * time.Second)
			return
		}
		changed := e.source != acxSource(a) || e.review != priced || len(e.models) != len(models)
		e.source = acxSource(a)
		e.models = models
		e.review = priced
		e.expires = time.Now().Add(90 * time.Second)
		if changed {
			slog.Info("gateway.acx_capability_receipt", "account_id", a.ID, "model_count", len(models), "review_priced_and_authorized", priced)
		}
	}()
}
func acxCatalogFor(a *Account) (map[string]bool, bool) {
	if a == nil || !a.IsOpenAIApiKey() {
		return nil, false
	}
	raw, ok := acxCatalogs.Load(a.ID)
	if !ok {
		return nil, false
	}
	e := raw.(*acxModelReceipt)
	e.schedule()
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Now().After(e.expires) || e.source != acxSource(a) {
		return nil, false
	}
	return e.models, e.review && e.models[codexAutoReviewModel]
}
func acxEffectiveMapping(a *Account, base map[string]string) map[string]string {
	if len(base) == 0 {
		return base
	}
	_, enabled := acxCatalogFor(a)
	if !enabled {
		return base
	}
	if _, exists := base[codexAutoReviewModel]; exists {
		return base
	}
	m := make(map[string]string, len(base)+1)
	for k, v := range base {
		m[k] = v
	}
	m[codexAutoReviewModel] = codexAutoReviewModel
	return m
}
func invalidateACXModel(a *Account) {
	if a == nil {
		return
	}
	if raw, ok := acxCatalogs.Load(a.ID); ok {
		e := raw.(*acxModelReceipt)
		e.mu.Lock()
		e.review = false
		e.next = time.Time{}
		e.mu.Unlock()
		e.schedule()
	}
}

func (s *GatewayService) filterACXListing(ctx context.Context, group *int64, platform string, models []string) []string {
	if s == nil || s.cfg == nil || s.accountRepo == nil || platform != PlatformOpenAI || group == nil || os.Getenv("SUBMS_ACX_CATALOG_ACCOUNTS") == "" {
		return models
	}
	accounts, err := s.listModelCatalogAccounts(ctx, group)
	if err != nil || len(accounts) == 0 {
		return models
	}
	supported := map[string]bool{}
	active := false
	review := false
	for i := range accounts {
		a := &accounts[i]
		remote, ok := acxCatalogFor(a)
		active = active || remote != nil
		review = review || ok
		for _, model := range append(append([]string(nil), models...), codexAutoReviewModel) {
			if !a.IsModelAllowedInGroup(group, model) || !a.IsModelSupported(model) {
				continue
			}
			target := a.GetMappedModel(model)
			if remote != nil && !remote[target] {
				continue
			}
			if s.checkChannelPricingRestriction(ctx, group, model) || s.isUpstreamModelRestrictedByChannel(ctx, *group, a, model) {
				continue
			}
			supported[model] = true
		}
	}
	if !active {
		return models
	}
	out := make([]string, 0, len(models)+1)
	seen := false
	for _, id := range models {
		if supported[id] {
			out = append(out, id)
			seen = seen || id == codexAutoReviewModel
		}
	}
	if review && !seen && supported[codexAutoReviewModel] {
		out = append(out, codexAutoReviewModel)
	}
	return out
}
