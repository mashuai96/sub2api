package service

import (
	"encoding/json"
	"regexp"
)

// These are requested and billed dimensions, never measurements of the media.
// They are derived at read time so existing tasks and accounting stay untouched.
type VideoSpecifications struct {
	RequestedSize       string `json:"requested_size,omitempty"`
	RequestedResolution string `json:"requested_resolution,omitempty"`
	RequestedSeconds    int    `json:"requested_seconds,omitempty"`
	BillingResolution   string `json:"billing_resolution,omitempty"`
	BillingSeconds      int    `json:"billing_seconds,omitempty"`
	FileVerified        bool   `json:"file_verified"`
}

var videoSpecificationSize = regexp.MustCompile(`^[0-9]{2,4}x[0-9]{2,4}$`)

func videoTaskSpecifications(task *VideoTask) *VideoSpecifications {
	if task == nil {
		return nil
	}
	var request VideoRequest
	_ = json.Unmarshal(task.RequestPayload, &request)
	result := &VideoSpecifications{}
	if videoSpecificationSize.MatchString(request.Size) {
		result.RequestedSize = request.Size
	}
	result.RequestedResolution, _ = LookupVideoBillingResolution(task.EstimatedResolution)
	if task.EstimatedDurationSec > 0 && task.EstimatedDurationSec <= 3600 {
		result.RequestedSeconds = task.EstimatedDurationSec
	}
	if task.Resolution != nil {
		result.BillingResolution, _ = LookupVideoBillingResolution(*task.Resolution)
	}
	if task.DurationSeconds != nil && *task.DurationSeconds > 0 && *task.DurationSeconds <= 3600 {
		result.BillingSeconds = *task.DurationSeconds
	}
	return result
}
