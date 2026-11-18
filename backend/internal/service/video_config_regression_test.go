package service

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestVideoPricingSnapshotKeepsQualityAndDurationTiers(t *testing.T) {
	s, _, provider, account := auditVideoFixture(t)
	pricing := s.pricing.(*auditVideoPricing).pricing
	pricing.Rules = []VideoPriceRule{
		{Model: "public-video", Quality: "high", Resolution: "720p", MinDuration: 1, MaxDuration: 15, Mode: VideoPricingPerSecond, UnitPrice: 0.2},
		{Model: "public-video", Quality: "high", Resolution: "720p", MinDuration: 16, MaxDuration: 60, Mode: VideoPricingPerSecond, UnitPrice: 0.1},
	}
	provider.result.Result.DurationSec = 12
	id := int64(1)
	created, err := s.Create(context.Background(), CreateInput{UserID: 1, APIKeyID: 1, GroupID: &id, Account: account, Protocol: provider.Name(), Request: VideoRequest{Model: "public-video", Prompt: "test", Resolution: "720p", Quality: "high", DurationSec: 12}})
	if err != nil {
		t.Fatal(err)
	}
	if created.BillingSnapshot == nil || created.BillingSnapshot.Pricing.Rules[0].UnitPrice != 0.2 {
		t.Fatal("pricing snapshot was not saved")
	}
	if math.Abs(*created.HoldAmount-2.4) > 1e-9 {
		t.Fatalf("tiered hold=%v, expected requested 12s x 0.2", *created.HoldAmount)
	}
	pricing.Rules[0].UnitPrice = 0.01
	out, err := s.Get(context.Background(), VideoTaskOwner{UserID: 1, APIKeyID: 1}, created.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Settlement == nil || math.Abs(out.Settlement.Cost.ActualCost-2.4) > 1e-9 {
		t.Fatalf("settled after admin price change: %+v", out.Settlement)
	}
}

func TestVideoActualSecondsAreNotClampedToFifteen(t *testing.T) {
	unit := 0.1
	billing := &BillingService{fallbackPrices: map[string]*ModelPricing{}}
	cost, mode := billing.CalculateVideoTaskCost(VideoPricingPerSecond, "model", "720p", "", 31, &VideoGroupPricing{Price720P: &unit}, 1)
	if mode != VideoPricingPerSecond || math.Abs(cost.ActualCost-3.1) > 1e-9 {
		t.Fatalf("31-second video cost=%v mode=%s", cost.ActualCost, mode)
	}
}

type videoJSONHTTP func(*http.Request) (*http.Response, error)

func (f videoJSONHTTP) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return f(r)
}
func (f videoJSONHTTP) DoWithTLS(r *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return f(r)
}

func TestJSONVideoAdapterMapsRequestStatusAndAuthentication(t *testing.T) {
	config := JSONVideoConfig{SubmitPath: "/jobs", QueryPath: "/jobs/{id}?view=full", TaskIDPath: "data.id", StatusPath: "data.state", URLPath: "data.output.url", DurationPath: "data.output.seconds", ResolutionPath: "data.output.resolution", Fields: map[string]string{"model": "model", "prompt": "input.text", "duration": "settings.seconds", "resolution": "settings.resolution", "quality": "settings.quality"}, Statuses: map[string]VideoTaskStatus{"done": VideoTaskSucceeded}, AuthHeader: "X-Video-Key", AuthPrefix: "Token ", MaxDuration: 60, DefaultDuration: 8}
	account := &Account{ID: 7, Credentials: map[string]any{"video_protocol_config": config}}
	requests := 0
	rt := &VideoRuntime{Account: account, Credential: "secret", BaseURL: "https://video.invalid", Upstream: videoJSONHTTP(func(r *http.Request) (*http.Response, error) {
		requests++
		if got := r.Header.Get("X-Video-Key"); got != "Token secret" {
			t.Errorf("auth=%q", got)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected bearer token")
		}
		body := ""
		if requests == 1 {
			data, _ := io.ReadAll(r.Body)
			body = string(data)
			var payload map[string]any
			if err := json.Unmarshal(data, &payload); err != nil {
				t.Error(err)
			}
			if !strings.Contains(body, `"quality":"high"`) || !strings.Contains(body, `"seconds":31`) {
				t.Errorf("mapped body=%s", body)
			}
			body = `{"data":{"id":"job/42"}}`
		} else {
			if !strings.Contains(r.URL.EscapedPath(), "job%2F42") {
				t.Errorf("query path=%s", r.URL.String())
			}
			body = `{"data":{"state":"done","output":{"url":"https://cdn.invalid/video.mp4","seconds":31,"resolution":"1080p"}}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	provider := &JSONVideoProvider{}
	cap, err := provider.CapabilityForAccount(account)
	if err != nil || cap.MaxDurationSec != 60 {
		t.Fatalf("cap=%+v err=%v", cap, err)
	}
	id, _, err := provider.Submit(context.Background(), rt, VideoRequest{Model: "video", Prompt: "sunrise", DurationSec: 31, Resolution: "1080p", Quality: "high"})
	if err != nil || id != "job/42" {
		t.Fatalf("id=%s err=%v", id, err)
	}
	progress, err := provider.Query(context.Background(), rt, id)
	if err != nil || progress.Status != VideoTaskSucceeded || progress.Result == nil || progress.Result.DurationSec != 31 {
		t.Fatalf("progress=%+v err=%v", progress, err)
	}
}

func TestJSONVideoAdapterRejectsExtraOverride(t *testing.T) {
	config := JSONVideoConfig{SubmitPath: "/jobs", QueryPath: "/jobs/{id}", TaskIDPath: "id", StatusPath: "status", URLPath: "url", ExtraFields: []string{"prompt"}}
	_, err := videoJSONConfig(&Account{Credentials: map[string]any{"video_protocol_config": config}})
	if err == nil {
		t.Fatal("extra field can override standard prompt")
	}
	config.ExtraFields = []string{"input.text"}
	config.Fields = map[string]string{"model": "model", "prompt": "input.text", "duration": "duration", "resolution": "resolution"}
	_, err = videoJSONConfig(&Account{Credentials: map[string]any{"video_protocol_config": config}})
	if err == nil {
		t.Fatal("extra field can override mapped prompt")
	}
}
