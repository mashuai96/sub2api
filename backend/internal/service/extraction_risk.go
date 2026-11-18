package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/gin-gonic/gin"
)

// Validate local isolation independently of customer billing. Actual upstream
// pool separation remains an explicit operator assertion in the saved policy.
func (s *SettingService) ValidateExtractionIsolation(ctx context.Context, p extractionrisk.Policy) error {
	groups, ok := s.defaultSubGroupReader.(GroupRepository)
	if !ok {
		return errors.New("group repository unavailable")
	}
	for _, id := range p.GroupIDs {
		source, err := groups.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if source == nil || source.Platform != PlatformOpenAI {
			return errors.New("first-release extraction control supports OpenAI text groups only")
		}
	}
	if p.Pinning() && p.PinMode == "selected" {
		if s.ExtractionRisk == nil {
			return errors.New("account repository unavailable")
		}
		if err := s.ExtractionRisk.ValidatePinTarget(ctx, p.TargetAccountID); err != nil {
			return err
		}
		for _, id := range p.GroupIDs {
			if p.PinAllowCrossGroup {
				break
			}
			ids, err := groups.GetAccountIDsByGroupIDs(ctx, []int64{id})
			if err != nil {
				return err
			}
			if !slices.Contains(ids, p.TargetAccountID) {
				return errors.New("selected pin account must belong to every source group; no permission bypass is allowed")
			}
		}
	}
	if !p.Isolation() {
		return nil
	}
	target, err := groups.GetByID(ctx, p.TargetGroupID)
	if err != nil {
		return err
	}
	if target == nil || !target.IsActive() || target.Platform != PlatformOpenAI || target.FallbackGroupID != nil || target.FallbackGroupIDOnInvalidRequest != nil {
		return errors.New("isolation target must be an active OpenAI group without fallback")
	}
	targetIDs, err := groups.GetAccountIDsByGroupIDs(ctx, []int64{target.ID})
	if err != nil {
		return err
	}
	if len(targetIDs) == 0 {
		return errors.New("isolation target has no accounts")
	}
	for _, id := range p.GroupIDs {
		source, err := groups.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if source == nil || source.Platform != target.Platform {
			return errors.New("first-release group isolation requires compatible OpenAI source groups")
		}
	}
	sources, err := groups.GetAccountIDsByGroupIDs(ctx, p.GroupIDs)
	if err != nil {
		return err
	}
	for _, id := range sources {
		if slices.Contains(targetIDs, id) {
			return errors.New("source and target groups share an upstream account")
		}
	}
	return nil
}

func WriteExtractionDenial(c *gin.Context, err error) {
	if c == nil {
		return
	}
	if strings.EqualFold(c.GetHeader("Upgrade"), "websocket") && c.Request.Method == http.MethodGet {
		return
	}
	denial := extractionrisk.Unavailable()
	errors.As(err, &denial)
	if denial.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(denial.RetryAfter))
	}
	MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
	envelope := gin.H{"error": gin.H{"type": "request_protection_error", "code": denial.Code, "message": denial.Message}}
	if c.Writer.Written() {
		c.SSEvent("error", envelope)
		c.Writer.Flush()
		c.Abort()
		return
	}
	c.AbortWithStatusJSON(denial.Status, envelope)
}

func (s *OpenAIGatewayService) checkExtractionAccount(ctx context.Context, c *gin.Context, account *Account) error {
	permit := extractionrisk.FromContext(ctx)
	if permit == nil {
		return nil
	}
	if permit.PinnedAccountID > 0 {
		if account == nil || account.ID != permit.PinnedAccountID {
			err := &extractionrisk.Denial{Code: "extraction_pin_account_mismatch", Message: "Pinned account is unavailable; cross-account fallback is disabled", Status: 503, RetryAfter: 30}
			WriteExtractionDenial(c, err)
			return err
		}
		fresh, err := s.accountRepo.GetByID(ctx, account.ID)
		if err != nil || fresh == nil || !fresh.IsSchedulable() || fresh.Platform != PlatformOpenAI || (!openAIStickyAccountMatchesGroup(fresh, &permit.GroupID) && !extractionPinAllowsGroup(ctx, fresh, &permit.GroupID)) {
			WriteExtractionDenial(c, extractionrisk.Unavailable())
			return extractionrisk.Unavailable()
		}
	}
	if permit.TargetGroupID > 0 {
		if s.channelService == nil || s.channelService.groupRepo == nil {
			return extractionrisk.Unavailable()
		}
		group, err := s.channelService.groupRepo.GetByID(ctx, permit.TargetGroupID)
		if err != nil || group == nil || !group.IsActive() || group.Platform != PlatformOpenAI || group.FallbackGroupID != nil || group.FallbackGroupIDOnInvalidRequest != nil || account == nil {
			err = extractionrisk.Unavailable()
			WriteExtractionDenial(c, err)
			return err
		}
		fresh, err := s.accountRepo.GetByID(ctx, account.ID)
		if err != nil || !extractionTargetAccountAllowed(permit, fresh) || (group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(permit.Features.Model)) {
			err = &extractionrisk.Denial{Code: "extraction_target_unavailable", Message: "Isolated route is unavailable; the protected pool will not be used", Status: http.StatusServiceUnavailable, RetryAfter: 30}
			WriteExtractionDenial(c, err)
			return err
		}
	}
	if err := permit.Check(ctx); err != nil {
		WriteExtractionDenial(c, err)
		return err
	}
	return nil
}

func extractionTargetAccountAllowed(p *extractionrisk.Permit, a *Account) bool {
	if a == nil || a.Platform != PlatformOpenAI || !slices.Contains(a.GroupIDs, p.TargetGroupID) || slices.Contains(a.GroupIDs, p.GroupID) {
		return false
	}
	for _, id := range p.ProtectedGroupIDs {
		if slices.Contains(a.GroupIDs, id) {
			return false
		}
	}
	return true
}

// Isolation is a routing decision, never permission to add a target-account
// surcharge or rewrite the customer's cache usage. Group prices and purchases
// continue to be resolved from the original authenticated API key.
func extractionCustomerBillingAccount(ctx context.Context, account *Account) *Account {
	p := extractionrisk.FromContext(ctx)
	if account == nil || p == nil || (p.TargetGroupID == 0 && (!extractionPinAllowsGroup(ctx, account, &p.GroupID) || openAIStickyAccountMatchesGroup(account, &p.GroupID))) {
		return account
	}
	copy := *account
	copy.GroupRateMultiplier = nil
	copy.Extra = maps.Clone(account.Extra)
	delete(copy.Extra, CacheReadPolicyEnabledKey)
	delete(copy.Extra, OpenAIResponseTierBillingEnabledKey)
	return &copy
}

// Shared physical-send boundary, after account/RPM preparation waits. Retries
// keep the same reservation, but may never leave the isolated account pool.
func (s *OpenAIGatewayService) dispatchExtraction(ctx context.Context, account *Account) error {
	p := extractionrisk.FromContext(ctx)
	if p == nil {
		return nil
	}
	if err := s.checkExtractionAccount(ctx, nil, account); err != nil {
		extractionrisk.ReportDenial(ctx, err)
		return err
	}
	if account == nil {
		return extractionrisk.Unavailable()
	}
	if err := p.Dispatch(ctx, account.ID); err != nil {
		extractionrisk.ReportDenial(ctx, err)
		return err
	}
	return nil
}

func (s *OpenAIGatewayService) CheckExtractionWSTurn(ctx context.Context, c *gin.Context, account *Account) error {
	return s.checkExtractionAccount(ctx, c, account)
}

func extractionRoute(ctx context.Context, groupID *int64, previous, session, model, platform string) (*int64, string, error) {
	permit := extractionrisk.FromContext(ctx)
	if permit == nil || permit.TargetGroupID == 0 {
		return groupID, session, nil
	}
	if platform != PlatformOpenAI || strings.TrimSpace(previous) != "" {
		return nil, "", fmt.Errorf("%w: isolation does not support opaque continuation", ErrNoAvailableAccounts)
	}
	id := permit.TargetGroupID
	return &id, "extraction:" + permit.ActionID + ":" + session, nil
}

// Wrap an existing queue revalidator without replacing identity or entitlements.
func WithExtractionQueueCheck(ctx context.Context) context.Context {
	previous := apiKeyQueueAuthRevalidatorFromContext(ctx)
	if previous == nil {
		return ctx
	}
	return WithAPIKeyQueueAuthRevalidator(ctx, func(ctx context.Context) (int, error) {
		limit, err := previous(ctx)
		if err != nil {
			return limit, err
		}
		if err := extractionrisk.FromContext(ctx).Check(ctx); err != nil {
			return 0, NewAPIKeyQueueAuthRejected(err)
		}
		return limit, nil
	})
}
