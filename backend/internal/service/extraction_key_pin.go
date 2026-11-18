package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
)

// Only an immutable, administrator-authorized pin may cross account membership.
// Customer group/model authorization and every account health guard still apply.
func extractionPinAllowsGroup(ctx context.Context, account *Account, groupID *int64) bool {
	p := extractionrisk.FromContext(ctx)
	return p != nil && p.PinAllowCrossGroup && p.PinnedAccountID > 0 &&
		account != nil && account.Platform == PlatformOpenAI && account.ID == p.PinnedAccountID &&
		groupID != nil && p.GroupID == *groupID
}

func (s *OpenAIGatewayService) selectExtractionPinnedAccount(ctx context.Context, req OpenAIAccountScheduleRequest) (*AccountSelectionResult, OpenAIAccountScheduleDecision, bool, error) {
	p := extractionrisk.FromContext(ctx)
	d := OpenAIAccountScheduleDecision{}
	if p == nil || p.PinnedAccountID <= 0 {
		return nil, d, false, nil
	}
	fail := func(code, message string, status int) (*AccountSelectionResult, OpenAIAccountScheduleDecision, bool, error) {
		err := &extractionrisk.Denial{Code: code, Message: message, Status: status}
		if status == 503 {
			err.RetryAfter = 30
		}
		extractionrisk.ReportDenial(ctx, err)
		return nil, d, true, err
	}
	if err := p.Check(ctx); err != nil {
		extractionrisk.ReportDenial(ctx, err)
		return nil, d, true, err
	}
	if req.Platform != PlatformOpenAI || req.RequiredImageCapability != "" || derefGroupID(req.GroupID) != p.GroupID {
		return fail("extraction_pin_scope_conflict", "Pinned route cannot leave the original authorized group", 409)
	}
	if _, excluded := req.ExcludedIDs[p.PinnedAccountID]; excluded {
		return fail("extraction_pin_unavailable", "Pinned account is unavailable; cross-account fallback is disabled", 503)
	}
	if req.GuardianParentAccountID > 0 && req.GuardianParentAccountID != p.PinnedAccountID {
		return fail("extraction_pin_context_conflict", "Task belongs to a different account; contact the administrator", 409)
	}
	owner := req.StickyAccountID
	if strings.TrimSpace(req.PreviousResponseID) != "" {
		store := s.getOpenAIWSStateStore()
		if store == nil {
			return fail("extraction_pin_context_conflict", "Continuation ownership is unavailable", 409)
		}
		id, err := store.GetResponseAccount(ctx, derefGroupID(req.GroupID), req.PreviousResponseID)
		if err != nil || id != p.PinnedAccountID {
			return fail("extraction_pin_context_conflict", "Continuation belongs to another or unknown account; submit complete portable history", 409)
		}
		owner = id
	}
	if p.Features.Opaque && owner != p.PinnedAccountID {
		return fail("extraction_pin_context_conflict", "Protected context cannot be moved to the pinned account", 409)
	}
	if s.checkChannelPricingRestriction(ctx, req.GroupID, req.RequestedModel) {
		return fail("extraction_pin_model_unavailable", "Requested model is not permitted on this route", 503)
	}
	req.StickyAccountID = p.PinnedAccountID
	req.PreserveStickyBinding, req.StrictSessionAffinity, req.DisableStickyEscape = true, true, true
	req.PreviousResponseCanMove, req.StickyWeighted = false, false
	if req.SessionHash == "" {
		req.SessionHash = fmt.Sprintf("extraction-key:%d", p.APIKeyID)
	}
	scheduler := &defaultOpenAIAccountScheduler{service: s, stats: newOpenAIAccountRuntimeStats()}
	selection, _, err := scheduler.selectBySessionHash(ctx, req)
	if err != nil || selection == nil || selection.Account == nil {
		return fail("extraction_pin_unavailable", "Pinned account is unavailable; cross-account fallback is disabled", 503)
	}
	if selection.Account.ID != p.PinnedAccountID {
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		return fail("extraction_pin_account_mismatch", "Account does not match the fixed binding", 503)
	}
	if err := s.checkOpenAIAgentRecoveryAccount(ctx, selection.Account); err != nil {
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		return fail("extraction_pin_context_conflict", "Recovery ownership conflicts with the fixed binding", 409)
	}
	owned := ownedPriorityScheduleRequest(req)
	selection.priorityRequest = &owned
	d.Layer, d.SelectedAccountID, d.SelectedAccountType = "key_pin", selection.Account.ID, selection.Account.Type
	return selection, d, true, nil
}
