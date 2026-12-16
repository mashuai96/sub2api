package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// The bridge is a separately scoped *downstream* transport, not permission
// to open a native WS to an account configured for HTTP. Recheck the selected
// destination on every bridge ingress. Never switch after a WS send.
const OpenAIACXBridgeIngress OpenAIUpstreamTransport = "acx_http_bridge_ingress"

type acxBridgeGroupKey struct{}

func (s *OpenAIGatewayService) ACXBridgeIngress(ctx context.Context, key *APIKey) (context.Context, bool) {
	return s.acxBridgeForGroups(ctx, key, os.Getenv("SUBMS_WS_HTTP_BRIDGE_GROUPS"))
}

// Fallback-only groups keep native WS selection first. Do not reinterpret
// provider state, an owner lock, or an ambiguous generation as a new turn.
func (s *OpenAIGatewayService) ACXBridgeFallback(ctx context.Context, key *APIKey, body []byte, err error) (context.Context, bool) {
	if !errors.Is(err, ErrNoAvailableAccounts) || ctx.Err() != nil || openAI409HasProviderState(body) || !openAIEncryptedJSONUnambiguous(body) {
		return ctx, false
	}
	if r := openAIAgentRecoveryFromContext(ctx); r != nil && (r.owner != nil || r.delivery != nil || r.lookupErr != nil || r.conflict || r.mixedOwners || r.omittedHistory || len(r.items) > 0) {
		return ctx, false
	}
	return s.acxBridgeForGroups(ctx, key, os.Getenv("SUBMS_WS_HTTP_BRIDGE_FALLBACK_GROUPS"))
}

func (s *OpenAIGatewayService) acxBridgeForGroups(ctx context.Context, key *APIKey, groups string) (context.Context, bool) {
	if s == nil || s.cfg == nil || key == nil || key.GroupID == nil || key.Group == nil || key.Group.Platform != PlatformOpenAI || key.Group.ID != *key.GroupID || len(s.cfg.Gateway.ACXRecoveryOrigins) == 0 || s.wsNodeOwnerEnabled() {
		return ctx, false
	}
	cfg := s.cfg.Gateway.OpenAIWS
	if !cfg.Enabled || !cfg.APIKeyEnabled || cfg.ForceHTTP || !cfg.HTTPBridgeEnabled {
		return ctx, false
	}
	for _, v := range strings.Split(groups, ",") {
		if strings.TrimSpace(v) == strconv.FormatInt(*key.GroupID, 10) {
			return context.WithValue(ctx, acxBridgeGroupKey{}, *key.GroupID), true
		}
	}
	return ctx, false
}
func (s *OpenAIGatewayService) trustedACXAccount(a *Account) bool {
	if s == nil || s.cfg == nil || a == nil || !a.IsOpenAIApiKey() || a.HasManagedOpenAIConnections() || a.IsSIWCEnabled() || a.IsCopilotSDKEnabled() {
		return false
	}
	u, err := url.Parse(a.GetOpenAIBaseURL())
	if err != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/responses"
	r := &http.Request{URL: u, Method: http.MethodPost, Header: http.Header{}}
	return sameACXOrigin(r, s.cfg.Gateway.ACXRecoveryOrigins)
}
func sameACXOrigin(r *http.Request, origins []string) bool {
	if r == nil || r.URL == nil || r.URL.User != nil || r.URL.Opaque != "" || r.Host != "" && !strings.EqualFold(r.Host, r.URL.Host) {
		return false
	}
	host := strings.ToLower(r.URL.Hostname())
	if host == "api.openai.com" || host == "chatgpt.com" {
		return false
	}
	for _, v := range origins {
		u, err := url.Parse(v)
		if err == nil && u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" && u.Opaque == "" && (u.Scheme == "http" || u.Scheme == "https") && u.Scheme == r.URL.Scheme && strings.EqualFold(u.Host, r.URL.Host) {
			return true
		}
	}
	return false
}
