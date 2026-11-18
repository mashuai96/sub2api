package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type videoDirectBillingRepo struct {
	*openAIRecordUsageBillingRepoStub
	DurableUsageBillingRepository // Any outbox call would panic instead of hiding it.
}

func TestVideoRecordUsageKeepsFrozenCostAndOneAtomicWritePath(t *testing.T) {
	usage := &openAIRecordUsageLogRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usage, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	repo := &videoDirectBillingRepo{openAIRecordUsageBillingRepoStub: &openAIRecordUsageBillingRepoStub{}}
	svc.usageBillingRepo = repo
	groupID, rate := int64(7), 0.5
	input := &OpenAIRecordUsageInput{
		VideoTaskID: "vidtask_frozen", VideoBillingSnapshot: &VideoBillingSnapshot{},
		User: &User{ID: 1}, APIKey: &APIKey{ID: 2, GroupID: &groupID, Group: &Group{ID: 7, RateMultiplier: 99}},
		Account: &Account{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
		Result: &OpenAIForwardResult{RequestID: "vidtask_frozen", Model: "synthetic-video", VideoCount: 1,
			VideoResolution: "1080p", VideoDurationSeconds: 31, VideoQuality: "high", BillingTierOverride: "per_request",
			VideoCostOverride:           &CostBreakdown{TotalCost: 2, ActualCost: 1, BillingMode: string(BillingModeVideo)},
			VideoRateMultiplierOverride: &rate, Duration: 45 * time.Second},
	}
	var firstFingerprint string
	for _, poll := range []string{"client-poll", "worker-recovery"} {
		ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, poll)
		require.NoError(t, svc.RecordUsage(ctx, input))
		cmd := repo.lastCmd
		require.Equal(t, input.VideoTaskID, cmd.VideoTaskID)
		require.Equal(t, "grok-video:vidtask_frozen", cmd.RequestID)
		require.Equal(t, 1.0, cmd.BalanceCost)
		require.NotNil(t, cmd.VideoUsageLog)
		require.Equal(t, 31, *cmd.VideoUsageLog.VideoDurationSeconds)
		require.Equal(t, "high", *cmd.VideoUsageLog.VideoQuality)
		require.Equal(t, "per_request", *cmd.VideoUsageLog.BillingTier)
		require.Equal(t, rate, cmd.VideoUsageLog.RateMultiplier)
		require.Nil(t, cmd.VideoUsageLog.FirstTokenMs)
		require.Equal(t, 45000, *cmd.VideoUsageLog.DurationMs)
		if firstFingerprint != "" {
			require.Equal(t, firstFingerprint, cmd.RequestFingerprint)
		}
		firstFingerprint = cmd.RequestFingerprint
	}
	require.Zero(t, usage.calls, "usage must be inserted by the atomic billing transaction")
	require.Equal(t, 2, repo.calls)
}

func TestVideoPublicErrorsNeverExposeUpstreamDiagnostics(t *testing.T) {
	for _, code := range []string{"VIDEO_STORAGE_FAILED", "VIDEO_SUBMIT_FAILED", "VIDEO_SUBMIT_OUTCOME_UNKNOWN", "https://upstream.invalid/secret"} {
		payload, err := json.Marshal(VideoError{Code: code, Message: "https://upstream.invalid/video?secret=credential"})
		require.NoError(t, err)
		view := videoTaskToView(&VideoTask{Status: VideoTaskFailed, Error: payload})
		require.NotEmpty(t, view.Error)
		require.NotContains(t, string(view.Error), "upstream.invalid")
		require.NotContains(t, string(view.Error), "credential")
	}
	view := videoTaskToView(&VideoTask{Status: VideoTaskProcessing})
	require.Empty(t, view.Error)
}

func TestVideoInvalidRequestRetainsBadRequestAndCause(t *testing.T) {
	cause := errors.New("unsupported duration")
	err := invalidVideoRequest(cause)
	require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	require.ErrorIs(t, err, cause)
}

func TestVideoModelPricesKeepPerSecondUnits(t *testing.T) {
	billing := &BillingService{}
	pricing := &VideoGroupPricing{ModelPrices: map[string]map[string]float64{"grok-imagine-video": {"720p": 0.25}}}
	second := billing.videoPerSecondUnitPrice("grok-imagine-video", "720p", pricing)
	require.Equal(t, 0.25, second)
	require.Equal(t, second*float64(VideoBillingDefaultDurationSeconds), billing.videoPerRequestUnitPrice("grok-imagine-video", "720p", pricing))
	zero := 0.0
	pricing.PerRequestPrice720P = &zero
	require.Zero(t, billing.videoPerRequestUnitPrice("grok-imagine-video", "720p", pricing))
}

func TestVideoSubmitAcceptedWithoutIDIsUncertain(t *testing.T) {
	for _, provider := range []VideoProvider{NewOpenAIVideoProvider(), NewSeedanceVideoProvider(nil), NewGrokVideoProvider(nil), &JSONVideoProvider{}} {
		t.Run(provider.Name(), func(t *testing.T) {
			calls := 0
			account := &Account{ID: 1, Platform: PlatformGrok, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"base_url": "https://video.invalid", "api_key": "synthetic", "video_protocol_config": JSONVideoConfig{
					SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url",
				}}}
			runtime := newVideoRuntime(account, videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 202, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"status":"queued"}`))}, nil
			}))
			_, _, err := provider.Submit(context.Background(), runtime, VideoRequest{Model: "video", Prompt: "test", DurationSec: 8, Resolution: "720p"})
			require.True(t, errors.Is(err, ErrVideoSubmitOutcomeUnknown), "%v", err)
			require.Equal(t, 1, calls)
		})
	}
}

func TestVideoDownloadRedirectDoesNotLeakCredentialsToSubdomain(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: auditVideoTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			require.Equal(t, "Bearer synthetic", r.Header.Get("Authorization"))
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://cdn.video.invalid/result.mp4"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		require.Empty(t, r.Header.Get("Authorization"))
		require.Empty(t, r.Header.Get("X-API-Key"))
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42")), Request: r}, nil
	})}
	uploader := NewVideoResultUploader(auditVideoStorage{}, "video/", 1024, client)
	_, err := uploader.UploadWithHeaders(context.Background(), "vidtask_safe", "https://video.invalid/content", map[string]string{"Authorization": "Bearer synthetic", "X-API-Key": "synthetic"})
	require.NoError(t, err)
	require.Equal(t, 2, calls)
}

func TestVideoCapabilityRequiresConfiguredUsableAccount(t *testing.T) {
	account := &Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"video_protocol": VideoProtocolOpenAIVideo, "base_url": "https://video.invalid", "api_key": "synthetic"}}
	require.True(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityVideoGeneration))
	account.Type = AccountTypeOAuth
	require.False(t, account.SupportsVideoGeneration())
	account.Type = AccountTypeAPIKey
	account.Credentials["video_protocol"] = "typo"
	require.False(t, account.SupportsVideoGeneration())
	account.Credentials["video_protocol"] = VideoProtocolGrok
	account.Platform = PlatformGrok
	account.Extra = map[string]any{GrokMediaEligibleExtraKey: false}
	require.False(t, account.SupportsVideoGeneration())
}

func TestVideoSimpleModePersistsUsageWithoutBalanceCharge(t *testing.T) {
	for _, windows := range []bool{false, true} {
		repo := &simpleModeUsageBillingRepoStub{}
		log := &UsageLog{UserID: 7, APIKeyID: 13, AccountID: 9, RequestID: "vidtask_simple", VideoCount: 1, ActualCost: 3.25}
		params := &postUsageBillingParams{VideoTaskID: "vidtask_simple", VideoBillingDisabled: true,
			Cost: &CostBreakdown{TotalCost: 3.25, ActualCost: 3.25}, User: &User{ID: 7}, APIKey: &APIKey{ID: 13, RateLimit5h: 10},
			Account: &Account{ID: 9, Type: AccountTypeAPIKey}, SimpleModeKeyRateLimitOnly: windows}
		applied, err := applyUsageBilling(context.Background(), log.RequestID, log, params, &billingDeps{deferredService: &DeferredService{}}, repo)
		require.NoError(t, err)
		require.True(t, applied)
		cmd := repo.cmds[0]
		require.Zero(t, cmd.BalanceCost)
		require.Zero(t, cmd.SubscriptionCost)
		require.Zero(t, cmd.VideoUsageLog.ActualCost)
		require.Equal(t, windows, cmd.APIKeyRateLimitCost > 0)
	}
}
