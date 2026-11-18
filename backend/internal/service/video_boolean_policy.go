package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type VideoBooleanPolicy struct {
	Mode   string `json:"mode"`
	Value  *bool  `json:"value,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Store only the established fields/rules dialect in task snapshots, so peer
// workers and rollback binaries execute the same already-admitted request.
func compileVideoBooleanSnapshot(snapshot *VideoAdapterSnapshot) error {
	for i := range snapshot.Profiles {
		p := &snapshot.Profiles[i]
		if len(p.BooleanPolicies) == 0 {
			continue
		}
		if snapshot.Transport != nil && snapshot.Transport.BasePayload == "" && snapshot.Transport.Rules == nil && p.Rules == nil {
			return errors.New("boolean policies require explicit transport rules; legacy field mappings cannot be partially replaced")
		}
		if p.Rules == nil && snapshot.Transport != nil {
			p.Rules = slices.Clone(snapshot.Transport.Rules)
		}
		for _, key := range []string{"generate_audio", "watermark"} {
			policy := p.BooleanPolicies[key]
			if policy.Mode == "" {
				continue
			}
			if p.Fields != nil && !slices.Contains(p.Fields, key) {
				p.Fields = append(p.Fields, key)
			}
			if snapshot.Transport != nil {
				if _, exists := snapshot.Transport.Defaults[key]; exists && policy.Mode == "fixed" && snapshot.Transport.BasePayload == "" {
					return errors.New("fixed boolean policy conflicts with transport defaults")
				}
				rule := VideoFieldRule{From: key, To: key, Type: "boolean", Action: "map", Reason: policy.Reason}
				if policy.Mode == "fixed" {
					rule.Action, rule.To, rule.Type = "omit", "", ""
				}
				p.Rules = append(p.Rules, rule)
			} else if policy.Mode == "fixed" {
				return errors.New("fixed boolean behavior requires configured transport for peer-worker compatibility")
			}
		}
		p.BooleanPolicies = nil
	}
	return nil
}

func validateVideoBooleanPolicies(policies map[string]VideoBooleanPolicy, rules []VideoFieldRule) error {
	for key, policy := range policies {
		if key != "generate_audio" && key != "watermark" {
			return errors.New("boolean policies only support generate_audio and watermark")
		}
		if len(policy.Reason) > 500 || (policy.Mode != "passthrough" && policy.Mode != "fixed") {
			return errors.New("invalid video boolean policy")
		}
		if policy.Mode == "fixed" && (policy.Value == nil || strings.TrimSpace(policy.Reason) == "") {
			return errors.New("fixed video boolean policy requires a value and verified behavior evidence")
		}
		if policy.Mode == "passthrough" && policy.Value != nil {
			return errors.New("passthrough video boolean policy cannot force a value")
		}
		for _, rule := range rules {
			if rule.From == key || (rule.To != "" && videoPathsOverlap(rule.To, key)) {
				return errors.New("boolean policy conflicts with an explicit video field rule")
			}
		}
	}
	return nil
}

func videoBooleanValue(req VideoRequest, key string) *bool {
	if key == "generate_audio" {
		return req.GenerateAudio
	}
	return req.Watermark
}

func checkVideoBooleanPolicies(req VideoRequest, profile VideoModelCapability) error {
	if err := validateVideoBooleanPolicies(profile.BooleanPolicies, profile.Rules); err != nil {
		return err
	}
	for _, key := range []string{"generate_audio", "watermark"} {
		policy := profile.BooleanPolicies[key]
		value := videoBooleanValue(req, key)
		if value != nil && policy.Mode == "fixed" && *value != *policy.Value {
			return videoParameterError(req.Model, key, *value, []bool{*policy.Value},
				fmt.Sprintf("model %s has fixed %s=%t; received %t", req.Model, key, *policy.Value, *value), nil)
		}
	}
	return nil
}

func applyVideoBooleanPolicies(payload map[string]any, req VideoRequest, profile VideoModelCapability) error {
	if err := checkVideoBooleanPolicies(req, profile); err != nil {
		return err
	}
	for key, policy := range profile.BooleanPolicies {
		if value := videoBooleanValue(req, key); value != nil {
			if policy.Mode == "fixed" {
				delete(payload, key)
			} else {
				payload[key] = *value
			}
		}
	}
	return nil
}

func videoBooleanPolicyTrace(req VideoRequest, profile VideoModelCapability) []VideoFieldChange {
	steps := []VideoFieldChange{}
	for _, key := range []string{"generate_audio", "watermark"} {
		policy := profile.BooleanPolicies[key]
		value := videoBooleanValue(req, key)
		if value == nil || policy.Mode == "" {
			continue
		}
		step := VideoFieldChange{Stage: "upstream", From: key, To: key, Action: "passthrough", Before: *value, After: *value, Reason: policy.Reason}
		if policy.Mode == "fixed" {
			step.Action, step.After = "omit", nil
		} else if step.Reason == "" {
			step.Reason = "Explicit model policy forwards the requested boolean unchanged for upstream validation"
		}
		steps = append(steps, step)
	}
	return steps
}
