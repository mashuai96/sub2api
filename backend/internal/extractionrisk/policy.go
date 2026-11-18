// Package extractionrisk implements evidence-based, reversible admission policy.
// A match describes observed batch behavior, never proves a training purpose.
package extractionrisk

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Limits struct {
	RPM                      int   `json:"rpm"`
	Concurrency              int   `json:"concurrency"`
	DailyRequests            int   `json:"daily_requests"`
	DailyOutputTokens        int64 `json:"daily_output_tokens"`
	UnknownOutputReservation int64 `json:"unknown_output_reservation"`
}

type Exemption struct {
	UserID int64     `json:"user_id"`
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

type Policy struct {
	Revision                   int64       `json:"revision"`
	Mode                       string      `json:"mode"`
	GroupIDs                   []int64     `json:"group_ids"`
	Models                     []string    `json:"models"`
	Action                     string      `json:"action"`
	PinMode                    string      `json:"pin_mode"`
	PinAllowCrossGroup         bool        `json:"pin_allow_cross_group,omitempty"`
	TargetAccountID            int64       `json:"target_account_id"`
	TargetGroupID              int64       `json:"target_group_id"`
	UpstreamIsolationConfirmed bool        `json:"upstream_isolation_confirmed"`
	DurationMinutes            int         `json:"duration_minutes"`
	Volume5m                   int         `json:"volume_5m"`
	Volume15m                  int         `json:"volume_15m"`
	MinDistinct                int         `json:"min_distinct"`
	TemplateRatio              float64     `json:"template_ratio"`
	CorroborationRatio         float64     `json:"corroboration_ratio"`
	OutputBandMin              int         `json:"output_band_min"`
	OutputBandMax              int         `json:"output_band_max"`
	EvaluationSeconds          int         `json:"evaluation_seconds"`
	Baseline                   Limits      `json:"baseline"`
	Restricted                 Limits      `json:"restricted"`
	Exemptions                 []Exemption `json:"exemptions"`
}

func DefaultPolicy() Policy {
	return Policy{Revision: 0, Mode: "observe", GroupIDs: []int64{}, Models: []string{},
		Action: "limit", PinMode: "current", DurationMinutes: 30, Volume5m: 150, Volume15m: 450,
		MinDistinct: 60, TemplateRatio: .8, CorroborationRatio: .8,
		OutputBandMin: 200, OutputBandMax: 400, EvaluationSeconds: 30,
		Baseline:   Limits{UnknownOutputReservation: 32768},
		Restricted: Limits{RPM: 5, Concurrency: 2, UnknownOutputReservation: 32768}, Exemptions: []Exemption{}}
}

func (p Policy) Validate() error {
	if !slices.Contains([]string{"off", "observe", "enforce"}, p.Mode) ||
		!slices.Contains([]string{"record", "limit", "isolate", "isolate_limit", "reject", "pin", "pin_limit"}, p.Action) {
		return errors.New("invalid policy mode or action")
	}
	maxDuration := 1440
	if p.PinAllowCrossGroup && (!p.Pinning() || p.PinMode != "selected") {
		return errors.New("cross-group pin authorization requires an administrator-selected account")
	}
	if p.Pinning() {
		maxDuration = 43200
		if !slices.Contains([]string{"current", "selected"}, p.PinMode) || (p.PinMode == "selected" && (p.TargetAccountID <= 0 || len(p.GroupIDs) == 0)) {
			return errors.New("pinning requires current or selected mode; selected requires an account and explicit source groups")
		}
	}
	if p.DurationMinutes < 1 || p.DurationMinutes > maxDuration || p.EvaluationSeconds < 30 || p.EvaluationSeconds > 300 ||
		p.Volume5m < 2 || p.Volume5m > 100000 || p.Volume15m < p.Volume5m || p.Volume15m > 300000 ||
		p.MinDistinct < 2 || p.MinDistinct > 1000 || p.TemplateRatio < .5 || p.TemplateRatio > 1 ||
		p.CorroborationRatio < .5 || p.CorroborationRatio > 1 || p.OutputBandMin < 1 || p.OutputBandMax < p.OutputBandMin || p.OutputBandMax > 1000000 {
		return errors.New("invalid detection threshold (evaluation must be at least 30 seconds)")
	}
	if p.Isolation() && (p.TargetGroupID <= 0 || len(p.GroupIDs) == 0 || slices.Contains(p.GroupIDs, p.TargetGroupID) || !p.UpstreamIsolationConfirmed) {
		return errors.New("isolation requires explicit source groups, a distinct target and confirmed independent upstream account pool")
	}
	if len(p.GroupIDs) > 100 || len(p.Models) > 100 || len(p.Exemptions) > 1000 {
		return errors.New("policy scope is too large")
	}
	for _, id := range p.GroupIDs {
		if id <= 0 {
			return errors.New("invalid source group")
		}
	}
	for _, model := range p.Models {
		if strings.TrimSpace(model) == "" || len(model) > 200 || strings.Contains(model, "*") {
			return errors.New("model scope uses exact model IDs")
		}
	}
	seen := map[int64]bool{}
	for _, e := range p.Exemptions {
		if e.UserID <= 0 || e.Until.IsZero() || strings.TrimSpace(e.Reason) == "" || len(e.Reason) > 200 || seen[e.UserID] {
			return errors.New("exemption requires a unique user, expiry and reason")
		}
		seen[e.UserID] = true
	}
	for _, l := range []Limits{p.Baseline, p.Restricted} {
		if l.RPM < 0 || l.RPM > 100000 || l.Concurrency < 0 || l.Concurrency > 10000 || l.DailyRequests < 0 || l.DailyRequests > 10000000 || l.DailyOutputTokens < 0 || l.DailyOutputTokens > 100000000000 || l.UnknownOutputReservation < 1 || l.UnknownOutputReservation > 10000000 {
			return errors.New("invalid admission limits")
		}
	}
	if (p.Action == "limit" || p.Action == "isolate_limit" || p.Action == "pin_limit") && p.Restricted.RPM == 0 && p.Restricted.Concurrency == 0 && p.Restricted.DailyRequests == 0 && p.Restricted.DailyOutputTokens == 0 {
		return errors.New("restriction must include at least one limit")
	}
	return nil
}

func (p Policy) Isolation() bool { return p.Action == "isolate" || p.Action == "isolate_limit" }
func (p Policy) Pinning() bool   { return p.Action == "pin" || p.Action == "pin_limit" }
func (p Policy) InScope(group int64, model string) bool {
	return (len(p.GroupIDs) == 0 || slices.Contains(p.GroupIDs, group)) && (len(p.Models) == 0 || slices.Contains(p.Models, model))
}
func (p Policy) Exempt(user int64, now time.Time) bool {
	for _, e := range p.Exemptions {
		if e.UserID == user && now.Before(e.Until) {
			return true
		}
	}
	return false
}

type Evidence struct {
	Revision        int64     `json:"policy_revision"`
	Requests5m      int       `json:"requests_5m"`
	Requests15m     int       `json:"requests_15m"`
	Distinct        int       `json:"distinct"`
	LargestTemplate int       `json:"largest_template"`
	TemplateRatio   float64   `json:"template_ratio"`
	DatasetRatio    float64   `json:"dataset_ratio"`
	OutputSamples   int       `json:"output_samples"`
	OutputBandRatio float64   `json:"output_band_ratio"`
	Matched         bool      `json:"matched"`
	Evaluations     int       `json:"evaluations"`
	SampleLimit     int       `json:"sample_limit"`
	MeasuredAt      time.Time `json:"measured_at"`
}

type Action struct {
	ID                 string    `json:"id"`
	Revision           int64     `json:"revision"`
	Kind               string    `json:"kind"`
	GroupIDs           []int64   `json:"group_ids"`
	Models             []string  `json:"models"`
	TargetGroupID      int64     `json:"target_group_id"`
	TargetAccountID    int64     `json:"target_account_id,omitempty"`
	PinAllowCrossGroup bool      `json:"pin_allow_cross_group,omitempty"`
	APIKeyID           int64     `json:"api_key_id,omitempty"`
	Limits             Limits    `json:"limits"`
	StartedAt          time.Time `json:"started_at"`
	ExpiresAt          time.Time `json:"expires_at"`
	Review             bool      `json:"review"`
}

func (a *Action) InScope(group int64, model string) bool {
	return a != nil && (!a.Pinning() || time.Now().Before(a.ExpiresAt)) && (len(a.GroupIDs) == 0 || slices.Contains(a.GroupIDs, group)) && (len(a.Models) == 0 || slices.Contains(a.Models, model))
}

func (a *Action) Pinning() bool { return a != nil && (a.Kind == "pin" || a.Kind == "pin_limit") }

type Denial struct {
	Code       string
	Message    string
	Status     int
	RetryAfter int
}

func (e *Denial) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }
func Unavailable() *Denial {
	return &Denial{"extraction_control_unavailable", "Request protection is temporarily unavailable; please retry later", 503, 30}
}
func Limited(code string, seconds int) *Denial {
	return &Denial{code, "Request limit reached; retry after the indicated interval or contact the administrator", 429, max(1, seconds)}
}
