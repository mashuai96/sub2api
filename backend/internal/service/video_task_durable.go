package service

import (
	"context"
	"encoding/json"
)

// Contains billing metadata only: never persist an API key or upstream credential.
type VideoBillingSnapshot struct {
	Pricing                *VideoGroupPricing
	RateMultiplier         float64
	AccountRateMultiplier  float64
	Group                  *Group
	SubscriptionID         *int64
	Quota                  float64
	RateLimit5h            float64
	RateLimit1d            float64
	RateLimit7d            float64
	UserAgent              string
	IPAddress              string
	QuotaPlatform          string
	ReserveBalance         bool
	AccountType            string
	SimpleMode             bool
	SimpleModeKeyRateLimit bool
}

// DurableVideoTaskRepository is implemented by the SQL repository. The base
// interface is retained for lightweight provider tests and integrations.
type DurableVideoTaskRepository interface {
	CreateGuarded(context.Context, *VideoTask, int, int) (*VideoTask, error)
	MarkSubmissionUncertain(context.Context, string) error
	ClaimProcessing(context.Context, string, string) (bool, error)
	ReleaseProcessing(context.Context, string, string) error
	SaveSettlement(context.Context, *VideoTask, *VideoSettlement) error
	SaveProgress(context.Context, *VideoTask, int, json.RawMessage) error
	SaveOutputMetadata(context.Context, *VideoTask, *VideoResult) error
	MarkStorageFailedClaimed(context.Context, *VideoTask, string, string) error
	FinishProcessing(context.Context, *VideoTask, VideoTaskStatus, *VideoError) error
	ListPending(context.Context, int) ([]*VideoTask, error)
}

// VideoPendingSettlement is frozen before any financial effects are applied.
type VideoPendingSettlement struct {
	Cost       *CostBreakdown
	Completion VideoTaskCompletion
}
