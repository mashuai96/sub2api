package service

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Call immediately before EVERY managed network attempt, after proxy/slot waits.
// Cookie/ticket restoration and plugin transport belong to the legacy account
// lifecycle and cannot run for an independently authorized registration.
func (s *OpenAIGatewayService) fenceAuthConnectionEgress(ctx context.Context, req *http.Request, a *Account) error {
	if a.RequireInitialProxy() && (a.AuthConnectionID != "" || a.HasManagedOpenAIConnections()) {
		return ErrOAuthInitialProxyRouteConflict
	}
	if a == nil || a.AuthConnectionID == "" {
		return nil
	}
	if s.excelOAuthReauth == nil {
		return errors.New("authorization connection fence unavailable")
	}
	if reader, ok := s.excelOAuthReauth.repo.(interface {
		ReadAuthConnectionFence(context.Context, int64, string) (bool, *OpenAIAuthConnection, error)
	}); ok {
		managed, current, err := reader.ReadAuthConnectionFence(ctx, a.ID, a.AuthConnectionID)
		if err != nil {
			return err
		}
		if !managed || current == nil || current.AccountID != a.ID || current.ID != a.AuthConnectionID ||
			current.Revision != a.AuthConnectionRevision || current.Status != "active" ||
			(current.RefreshState != "" && current.RefreshState != "idle") || len(current.Capabilities) == 0 ||
			current.CooldownUntil != nil && time.Now().Before(*current.CooldownUntil) {
			return connectionChanged()
		}
	} else if err := s.excelOAuthReauth.validateAuthConnectionPolicy(ctx, a); err != nil {
		return err
	} else if err := s.excelOAuthReauth.ValidateAuthConnectionSend(ctx, a); err != nil {
		return err
	}
	if req != nil {
		req.Header.Del("Cookie")
		req.Header.Del(openAICodexTurnStateHeader)
	}
	return nil
}
