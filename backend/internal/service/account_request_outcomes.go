package service

// Display-only evidence. These are persisted Responses request traces, not
// all protocols, attempts, transport response headers or a billing denominator.
type AccountRequestOutcomes struct {
	Source           string   `json:"source"`
	Total            int64    `json:"total"`
	Known            int64    `json:"known"`
	Failures         int64    `json:"failures"`
	PolicyRejections int64    `json:"policy_rejections"`
	StreamFailures   int64    `json:"stream_failures"`
	Canceled         int64    `json:"canceled"`
	Incomplete       int64    `json:"incomplete"`
	Unknown          int64    `json:"unknown"`
	Percent          *float64 `json:"percent"`
}
