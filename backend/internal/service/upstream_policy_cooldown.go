package service

import "github.com/tidwall/gjson"

// Exact structured codes only. Message text may contain user-controlled input.
func isUpstreamPolicyCooldownCode(code string) bool {
	switch code {
	case "fingerprint_replay_cooldown", "conversation_cyber_locked", "user_cyber_cooldown":
		return true
	default:
		return false
	}
}

func normalizeOpsPolicyCooldown(entry *OpsInsertErrorLogInput) bool {
	if entry == nil || entry.Platform != PlatformOpenAI || entry.ErrorPhase == "account_auth" ||
		(entry.StatusCode != 400 && entry.StatusCode != 200) {
		return false
	}
	v := structuredUpstreamError([]byte(entry.ErrorBody))
	if !v.IsObject() || v.Get("code").Type != gjson.String || !isUpstreamPolicyCooldownCode(v.Get("code").String()) {
		return false
	}
	if s := v.Get("status_code"); s.Exists() && (s.Type != gjson.Number || s.Int() != 400 || s.Float() != 400) {
		return false
	}
	if entry.UpstreamStatusCode != nil && *entry.UpstreamStatusCode != 0 && *entry.UpstreamStatusCode != 400 {
		return false
	}
	entry.ErrorType, entry.ErrorPhase = "policy_cooldown", "request"
	entry.ErrorOwner, entry.IsBusinessLimited = "provider", true
	return true
}
