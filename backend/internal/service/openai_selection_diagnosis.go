package service

import (
	"errors"
	"time"
)

// Preserve the typed scheduler verdict. Never derive a permanent rejection
// or retry hint by parsing an error string containing a client model name.
type OpenAISelectionDenial struct {
	Cause   error
	Reason  string
	RetryAt time.Time
}

func (e *OpenAISelectionDenial) Error() string { return e.Cause.Error() }
func (e *OpenAISelectionDenial) Unwrap() error { return e.Cause }

func (st *openAISelectionFilterStats) runtimeBlock(s *OpenAIGatewayService, a *Account, model string) {
	st.exclude("runtime_blocked")
	if a == nil || st.pool != 1 {
		return
	}
	canonical := canonicalOpenAIAccountSchedulingModel(a, model)
	st.retryAt = s.getOpenAIAccountModelTransientState().blockedUntil(a.ID, canonical, time.Now())
}

func (st openAISelectionFilterStats) exhausted(model string, compact bool) error {
	err := noAvailableOpenAISelectionError(model, compact, st.summary(""))
	if !errors.Is(err, ErrNoAvailableAccounts) || st.pool == 0 {
		return err
	}
	for _, key := range []string{"chat_tools_require_responses", "image_model_not_supported", "image_model_not_authorized", "image_model_rate_limited", "runtime_blocked"} {
		if st.reasons[key] == st.pool {
			if key == "runtime_blocked" && st.retryAt.IsZero() {
				return err
			}
			return &OpenAISelectionDenial{Cause: err, Reason: key, RetryAt: st.retryAt}
		}
	}
	return err
}
