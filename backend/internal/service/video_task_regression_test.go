// Regression coverage for the async video audit findings.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

type auditVideoRepo struct {
	VideoTaskRepository
	mu           sync.Mutex
	tasks        map[string]*VideoTask
	inflight     int
	countHook    func()
	storageScans int
}

func (r *auditVideoRepo) GetByTaskID(_ context.Context, id string) (*VideoTask, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.tasks[id]
	if !ok {
		return nil, ErrVideoTaskNotFound
	}
	copy := *v
	return &copy, nil
}
func (r *auditVideoRepo) Create(_ context.Context, task *VideoTask) (*VideoTask, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := *task
	r.tasks[task.TaskID] = &copy
	r.inflight++
	return task, nil
}
func (r *auditVideoRepo) MarkSubmitted(_ context.Context, id, providerID, model string, _ json.RawMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	task := r.tasks[id]
	task.ProviderTaskID, task.UpstreamModel, task.Status = providerID, model, VideoTaskProcessing
	return nil
}
func (r *auditVideoRepo) ClaimBilling(_ context.Context, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tasks[id].BillingClaimedAt != nil {
		return false, nil
	}
	now := time.Now()
	r.tasks[id].BillingClaimedAt = &now
	return true, nil
}
func (r *auditVideoRepo) ReleaseBillingClaim(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tasks[id].BillingClaimedAt = nil
	return nil
}
func (r *auditVideoRepo) SetUpstreamVideoURL(_ context.Context, id, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tasks[id].UpstreamVideoURL = &value
	return nil
}
func (r *auditVideoRepo) CountInflight(context.Context, int64) (int, error) {
	r.mu.Lock()
	n := r.inflight
	r.mu.Unlock()
	if r.countHook != nil {
		r.countHook()
	}
	return n, nil
}
func (r *auditVideoRepo) ListExpired(context.Context, int) ([]*VideoTask, error) { return nil, nil }
func (r *auditVideoRepo) ListStorableExpired(context.Context, time.Time, int) ([]*VideoTask, error) {
	r.storageScans++
	return nil, nil
}

type auditVideoAccounts struct{ account *Account }

func (a auditVideoAccounts) GetByID(context.Context, int64) (*Account, error) { return a.account, nil }

type auditVideoPricing struct{ pricing *VideoGroupPricing }

func (p *auditVideoPricing) GetVideoGroupPricing(context.Context, int64) (*VideoGroupPricing, error) {
	return p.pricing, nil
}

type auditVideoStorage struct{}

func (auditVideoStorage) Save(_ context.Context, key, _ string, _ []byte) (string, error) {
	return "https://storage.invalid/" + key, nil
}

type auditVideoTransport func(*http.Request) (*http.Response, error)

func (f auditVideoTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type auditVideoHTTP struct {
	HTTPUpstream
	requestURL string
}

func (u *auditVideoHTTP) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.requestURL = r.URL.String()
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"provider-task"}`))}, nil
}

type auditVideoProvider struct {
	name        string
	result      VideoProgress
	mu          sync.Mutex
	lastRequest VideoRequest
}

func (p *auditVideoProvider) Name() string { return p.name }
func (p *auditVideoProvider) Capability() VideoCapability {
	return VideoCapability{Resolutions: []string{"480p", "720p", "1080p"}, MinDurationSec: 1, MaxDurationSec: 15, DefaultDurationSec: 8}
}
func (p *auditVideoProvider) Query(context.Context, *VideoRuntime, string) (VideoProgress, error) {
	return p.result, nil
}
func (p *auditVideoProvider) Submit(_ context.Context, _ *VideoRuntime, req VideoRequest) (string, json.RawMessage, error) {
	p.mu.Lock()
	p.lastRequest = req
	p.mu.Unlock()
	return "provider-task", json.RawMessage(`{}`), nil
}

func auditVideoFixture(t *testing.T) (*VideoTaskService, *auditVideoRepo, *auditVideoProvider, *Account) {
	t.Helper()
	provider := &auditVideoProvider{name: "audit_" + t.Name(), result: VideoProgress{
		Status: VideoTaskSucceeded,
		Result: &VideoResult{UpstreamURL: "https://cdn.invalid/video.mp4", DurationSec: 8, Resolution: "720p"},
	}}
	RegisterVideoProvider(provider)
	id := int64(1)
	task := &VideoTask{TaskID: "vidtask_audit", UserID: 1, APIKeyID: 1, GroupID: &id, AccountID: 1,
		Protocol: provider.Name(), Model: "public-video", ProviderTaskID: "provider-task",
		Status: VideoTaskProcessing, EstimatedResolution: "1080p", EstimatedDurationSec: 8,
		PricingMode: VideoPricingPerSecond, ExpiresAt: time.Now().Add(time.Hour)}
	repo := &auditVideoRepo{tasks: map[string]*VideoTask{task.TaskID: task}}
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"video_protocol": provider.Name(), "model_mapping": map[string]any{"public-video": "real-upstream-model"}}}
	unit := 0.1
	pricing := &auditVideoPricing{pricing: &VideoGroupPricing{Mode: VideoPricingPerSecond,
		Price480P: &unit, Price720P: &unit, Price1080P: &unit, MaxInflightPerUser: 5}}
	client := &http.Client{Transport: auditVideoTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"video/mp4"}}, Body: io.NopCloser(strings.NewReader("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"))}, nil
	})}
	uploader := NewVideoResultUploader(auditVideoStorage{}, "video/", 1024, client)
	billing := &BillingService{fallbackPrices: map[string]*ModelPricing{}}
	return NewVideoTaskService(repo, pricing, auditVideoAccounts{account}, billing, uploader, nil, nil), repo, provider, account
}

func TestAuditVideoMissingResolutionMustKeepSubmitted1080P(t *testing.T) {
	cases := []struct {
		name, body string
		parse      func([]byte) VideoProgress
	}{
		{"grok", `{"status":"done","video":{"url":"https://cdn.invalid/v.mp4","duration":8}}`, parseGrokVideoStatus},
		{"openai_video", `{"status":"completed","video":{"url":"https://cdn.invalid/v.mp4","duration":8}}`, parseOpenAIVideoStatus},
		{"seedance", `{"status":"succeeded","content":{"video_url":"https://cdn.invalid/v.mp4","duration":8}}`, parseSeedanceStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _, provider, _ := auditVideoFixture(t)
			provider.result = tc.parse([]byte(tc.body))
			out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, "vidtask_audit")
			if err != nil {
				t.Fatal(err)
			}
			if out.Settlement == nil {
				t.Fatal("expected a settlement")
			}
			if got := out.Settlement.Completion.Resolution; got != "1080p" {
				t.Fatalf("submitted=1080p, upstream omitted resolution, billed=%s; want 1080p", got)
			}
		})
	}
}

func TestAuditVideoOrdinaryGroupMultiplierMustAffectFinalCharge(t *testing.T) {
	s, _, _, _ := auditVideoFixture(t)
	out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, "vidtask_audit")
	if err != nil {
		t.Fatal(err)
	}
	// RecordUsage resolves the group's multiplier, then calls this function with
	// the service's override. This is the same cost path as the video handler.
	gateway := &OpenAIGatewayService{}
	key := &APIKey{Group: &Group{RateMultiplier: 2}}
	result := &OpenAIForwardResult{VideoCount: 1, VideoCostOverride: out.Settlement.Cost}
	cost := gateway.calculateOpenAIVideoCost(context.Background(), "public-video", key, result, 2)
	if math.Abs(cost.ActualCost-1.6) > 1e-9 {
		t.Fatalf("0.10/s x 8s x group multiplier 2: got %v, want 1.6", cost.ActualCost)
	}
}

func TestAuditVideoSubmitMustApplyAccountModelMapping(t *testing.T) {
	s, _, provider, account := auditVideoFixture(t)
	if account.GetMappedModel("public-video") != "real-upstream-model" {
		t.Fatal("invalid test account mapping")
	}
	id := int64(1)
	_, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &id, Account: account,
		Protocol: provider.Name(), Request: VideoRequest{Model: "public-video", Prompt: "test", Resolution: "720p", DurationSec: 8}})
	if err != nil {
		t.Fatal(err)
	}
	if got := provider.lastRequest.Model; got != "real-upstream-model" {
		t.Fatalf("provider received model=%q; configured upstream model=%q", got, "real-upstream-model")
	}
}

func TestAuditVideoOpenAIBaseMustNotDuplicateVersion(t *testing.T) {
	upstream := &auditVideoHTTP{}
	rt := &VideoRuntime{Account: &Account{ID: 1}, BaseURL: "https://provider.invalid/v1", Upstream: upstream}
	_, _, err := NewOpenAIVideoProvider().Submit(context.Background(), rt, VideoRequest{Model: "video", Prompt: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(upstream.requestURL, "/v1/v1/") {
		t.Fatalf("invalid version duplication: %s", upstream.requestURL)
	}
}

func TestAuditVideoUnlimitedQuotaMustAllowMoreThanFive(t *testing.T) {
	s, repo, _, _ := auditVideoFixture(t)
	repo.inflight = 5
	if err := s.checkInflightQuota(context.Background(), 1, &VideoGroupPricing{MaxInflightPerUser: 0}); err != nil {
		t.Fatalf("configured 0 means unlimited, but request was rejected: %v", err)
	}
}

func TestAuditVideoStorageCleanupMustRunWithoutExpiredJobs(t *testing.T) {
	s, repo, _, _ := auditVideoFixture(t)
	cleanup := NewVideoTaskCleanupServiceWithUploader(repo, s.uploader)
	cleanup.sweepOnce(context.Background())
	if repo.storageScans != 1 {
		t.Fatalf("storage cleanup scans=%d; want 1 even when no inflight task expired", repo.storageScans)
	}
}

func TestAuditVideoRetryMustSurviveBillingFailure(t *testing.T) {
	s, repo, _, _ := auditVideoFixture(t)
	url := "https://cdn.invalid/video.mp4"
	repo.tasks["vidtask_audit"].Status = VideoTaskFailed
	repo.tasks["vidtask_audit"].UpstreamVideoURL = &url
	owner := VideoTaskOwner{UserID: 1, APIKeyID: 1}
	out, err := s.RetryStorage(context.Background(), owner, "vidtask_audit")
	if err != nil || out.Settlement == nil {
		t.Fatalf("first retry: out=%+v err=%v", out, err)
	}
	// Emulate settleAndComplete's branch when RecordUsage fails: release claim,
	// leave the durable task incomplete, then allow a client to retry.
	if err := s.ReleaseBillingClaim(context.Background(), "vidtask_audit"); err != nil {
		t.Fatal(err)
	}
	_, err = s.RetryStorage(context.Background(), owner, "vidtask_audit")
	if err != nil {
		t.Fatalf("retry after billing failure is unrecoverable: %v", err)
	}
}

func TestAuditVideoStoredURLCanRetryAfterAccountDeletion(t *testing.T) {
	s, repo, _, _ := auditVideoFixture(t)
	url := "https://cdn.invalid/video.mp4"
	task := repo.tasks["vidtask_audit"]
	task.Status = VideoTaskFailed
	task.UpstreamVideoURL = &url
	task.BillingSnapshot = &VideoBillingSnapshot{AccountType: AccountTypeAPIKey, RateMultiplier: 1}
	s.accounts = auditVideoAccounts{account: nil}
	out, err := s.RetryStorage(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, task.TaskID)
	if err != nil || out == nil || out.Settlement == nil {
		t.Fatalf("retry with saved output and deleted account: out=%+v err=%v", out, err)
	}
	if out.Settlement.Completion.StorageKey == "" {
		t.Fatal("retry did not transfer the saved video to object storage")
	}
}

func TestAuditVideoDownloadMustRejectJSONErrorBody(t *testing.T) {
	client := &http.Client{Transport: auditVideoTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":"expired link"}`))}, nil
	})}
	uploader := NewVideoResultUploader(auditVideoStorage{}, "video/", 1024, client)
	stored, err := uploader.Upload(context.Background(), "vidtask_audit", "https://cdn.invalid/video")
	if err == nil {
		t.Fatalf("JSON error accepted as a billable video: %+v", stored)
	}
}

func TestAuditVideoDeletedOutputMustNotAdvertiseDownload(t *testing.T) {
	now := time.Now()
	task := &VideoTask{Status: VideoTaskSucceeded, StorageDeletedAt: &now,
		Result: json.RawMessage(`{"url":"https://storage.invalid/deleted.mp4","duration_seconds":8}`)}
	view := videoTaskToView(task)
	if view.Video != nil && view.Video.URL != "" {
		t.Fatalf("deleted output still advertises URL: %s", view.Video.URL)
	}
}

func TestAuditVideoBillingRetryMustHaveStableFingerprint(t *testing.T) {
	commandForPoll := func(pollID string) *UsageBillingCommand {
		ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, pollID)
		return buildUsageBillingCommand("grok-video:vidtask_audit", &UsageLog{Model: "video"}, &postUsageBillingParams{
			Cost: &CostBreakdown{TotalCost: 0.8, ActualCost: 0.8}, User: &User{ID: 1},
			APIKey: &APIKey{ID: 1}, Account: &Account{ID: 1, Type: AccountTypeAPIKey},
			VideoTaskID:        "vidtask_audit",
			RequestPayloadHash: resolveUsageBillingPayloadFingerprint(ctx, ""),
		})
	}
	a, b := commandForPoll("poll-one"), commandForPoll("poll-two")
	if a.RequestFingerprint != b.RequestFingerprint {
		t.Fatal("same task/charge gets different billing fingerprint on next poll; durable dedup rejects recovery after task completion write fails")
	}
}

func TestAuditVideoConcurrentSubmitMustRespectInflightLimit(t *testing.T) {
	s, repo, provider, account := auditVideoFixture(t)
	originalAccount := *account
	s.pricing.(*auditVideoPricing).pricing.MaxInflightPerUser = 1
	repo.countHook = func() { time.Sleep(20 * time.Millisecond) }
	id := int64(1)
	input := CreateInput{UserID: 1, APIKeyID: 1, GroupID: &id, Account: account, Protocol: provider.Name(),
		Request: VideoRequest{Model: "public-video", Prompt: "test", Resolution: "720p", DurationSec: 8}}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := s.Create(context.Background(), input); results <- err }()
	}
	success := 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			success++
		} else if !errors.Is(err, ErrVideoTaskTooManyInflight) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("limit=1, concurrent accepted tasks=%d; expected exactly 1", success)
	}
	require.Equal(t, originalAccount, *account, "video preparation must not mutate the shared account or its mapping cache")
}
