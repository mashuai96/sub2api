package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/extractionrisk"
	"github.com/stretchr/testify/require"
)

func smallInputTestContext(body string) context.Context {
	return WithAccountSmallInputRequest(context.Background(), "gpt-4.1", []byte(body))
}

func smallInputTestAccount() *Account {
	return &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Concurrency: 1, GroupIDs: []int64{1}, Extra: map[string]any{SmallInputGuardEnabledKey: true, SmallInputGuardThresholdKey: 500}}
}

func TestSmallInputSettingsValidation(t *testing.T) {
	for _, n := range []any{1, 500, int64(1000), float64(1000000), json.Number("42")} {
		require.NoError(t, ValidateAccountSmallInputExtra(map[string]any{SmallInputGuardEnabledKey: true, SmallInputGuardThresholdKey: n}))
	}
	for _, n := range []any{0, -1, 1.5, 1000001, math.NaN(), math.Inf(1), "500", json.Number("1.2"), true} {
		require.Error(t, ValidateAccountSmallInputExtra(map[string]any{SmallInputGuardThresholdKey: n}), "%v", n)
	}
	for _, n := range []any{"true", 1, map[string]any{}} {
		require.Error(t, ValidateAccountSmallInputExtra(map[string]any{SmallInputGuardEnabledKey: n}))
	}
	require.NoError(t, ValidateAccountSmallInputExtra(nil))
	require.NoError(t, ValidateAccountSmallInputExtra(map[string]any{SmallInputGuardEnabledKey: nil, SmallInputGuardThresholdKey: nil}))
}

func TestSmallInputDefaultOffAndInclusiveBoundary(t *testing.T) {
	ctx := smallInputTestContext(`{"input":"hello"}`)
	a := smallInputTestAccount()
	a.Extra = nil
	require.NoError(t, accountSmallInputRejection(ctx, a))
	require.NotEmpty(t, smallInputFrame(ctx).body, "disabled accounts never tokenize the body")
	a.Extra = map[string]any{SmallInputGuardEnabledKey: true}
	n, enabled := a.smallInputGuardThreshold()
	require.True(t, enabled)
	require.Equal(t, 500, n)
	tokens, known := smallInputFrame(ctx).estimate(ctx)
	require.True(t, known)
	require.Greater(t, tokens, 1)
	a.Extra[SmallInputGuardThresholdKey] = tokens
	require.ErrorIs(t, accountSmallInputRejection(ctx, a), ErrAccountSmallInput)
	a.Extra[SmallInputGuardThresholdKey] = tokens - 1
	require.NoError(t, accountSmallInputRejection(ctx, a))
	a.Platform = PlatformAnthropic
	require.NoError(t, accountSmallInputRejection(ctx, a))
	require.NoError(t, accountSmallInputRejection(context.Background(), smallInputTestAccount()), "non-text/probe paths remain unchanged")
}

func TestSmallInputCountsFullInputNotMetadataOrOutputBudget(t *testing.T) {
	for _, body := range []string{
		`{"input":"hello"}`, `{"messages":[{"role":"user","content":"hello"}]}`,
		`{"type":"response.create","response":{"input":"hello"}}`, `{"input":"你好，请回答"}`,
		`{"input":"hello","max_output_tokens":100000,"input_tokens":900000,"usage":{"input_tokens":900000}}`,
		`{"input":"hello","metadata":{"padding":"` + strings.Repeat("large ", 2000) + `"}}`,
	} {
		require.ErrorIs(t, accountSmallInputRejection(smallInputTestContext(body), smallInputTestAccount()), ErrAccountSmallInput)
	}
	for _, field := range []string{"input", "instructions", "system", "tools"} {
		body := map[string]any{"input": "hello", field: strings.Repeat("hello ", 700)}
		if field == "tools" {
			body[field] = []any{map[string]any{"type": "function", "name": "hello", "description": strings.Repeat("hello ", 700)}}
		}
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		ctx := smallInputTestContext(string(raw))
		require.NoError(t, accountSmallInputRejection(ctx, smallInputTestAccount()), field)
		n, known := smallInputFrame(ctx).estimate(ctx)
		require.True(t, known)
		require.Greater(t, n, 500)
	}
	body := `{"messages":[{"role":"system","content":"` + strings.Repeat("hello ", 600) + `"},{"role":"user","content":"ok"}],"cached_tokens":999999}`
	require.NoError(t, accountSmallInputRejection(smallInputTestContext(body), smallInputTestAccount()))
}

func TestSmallInputUnknownIsNotZero(t *testing.T) {
	for _, body := range []string{
		`{`, `{}`, `[]`, `{"input":"hi","previous_response_id":"resp_1"}`,
		`{"input":"hi","conversation":"conv_1"}`,
		`{"input":[{"type":"reasoning","encrypted_content":"opaque"}]}`,
		`{"input":[{"type":"item_reference","id":"msg_1"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://example.invalid/a.png"}]}]}`,
		`{"input":"hi","prompt":{"id":"pmpt_1"}}`,
		`{"input":"draw a house","tools":[{"type":"image_generation"}]}`,
	} {
		ctx := smallInputTestContext(body)
		require.NoError(t, accountSmallInputRejection(ctx, smallInputTestAccount()), body)
		_, known := smallInputFrame(ctx).estimate(ctx)
		require.False(t, known, body)
	}
}

func TestSmallInputTurnRefreshAndConcurrentEstimates(t *testing.T) {
	ctx := smallInputTestContext(`{"input":"hi"}`)
	a := smallInputTestAccount()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { require.ErrorIs(t, accountSmallInputRejection(ctx, a), ErrAccountSmallInput) })
	}
	wg.Wait()
	require.ErrorIs(t, smallInputSelectionError(ctx, ErrNoAvailableAccounts), ErrAccountSmallInput)
	RefreshAccountSmallInputTurn(ctx, "gpt-4.1", []byte(`{"input":"`+strings.Repeat("hello ", 700)+`"}`))
	require.NoError(t, accountSmallInputRejection(ctx, a))
	require.ErrorIs(t, smallInputSelectionError(ctx, ErrNoAvailableAccounts), ErrNoAvailableAccounts)
	RefreshAccountSmallInputTurn(ctx, "gpt-4.1", []byte(`{"input":"small again"}`))
	require.ErrorIs(t, accountSmallInputRejection(ctx, a), ErrAccountSmallInput)
}

func TestSmallInputSchedulersSkipWithoutChangingAccountHealth(t *testing.T) {
	for _, advanced := range []string{"false", "true"} {
		for _, batch := range []bool{false, true} {
			for _, sticky := range []bool{false, true} {
				t.Run(fmt.Sprintf("advanced=%s/batch=%t/sticky=%t", advanced, batch, sticky), func(t *testing.T) {
					a := smallInputTestAccount()
					b := *a
					b.ID, b.Extra, b.Priority = 2, nil, 100
					accounts := []Account{*a, b}
					cfg := &config.Config{}
					cfg.Gateway.Scheduling.LoadBatchEnabled = batch
					svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cfg: cfg,
						cache: &schedulerTestGatewayCache{}, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
						rateLimitService: newOpenAIAdvancedSchedulerRateLimitService(advanced)}
					ctx := smallInputTestContext(`{"input":"hello"}`)
					group := int64(1)
					session := ""
					if sticky {
						session = "sticky"
						require.NoError(t, svc.cache.SetSessionAccountID(ctx, group, session, a.ID, time.Hour))
					}
					selection, _, err := svc.SelectAccountWithScheduler(ctx, &group, "", session, "gpt-4.1", nil, OpenAIUpstreamTransportAny, false)
					require.NoError(t, err)
					require.NotNil(t, selection)
					require.Equal(t, int64(2), selection.Account.ID)
					if selection.ReleaseFunc != nil {
						selection.ReleaseFunc()
					}
					require.True(t, accounts[0].Schedulable)
					require.Nil(t, accounts[0].TempUnschedulableUntil)
					selection, _, err = svc.SelectAccountWithScheduler(ctx, &group, "", "", "gpt-4.1", map[int64]struct{}{2: {}}, OpenAIUpstreamTransportAny, false)
					require.Nil(t, selection)
					require.ErrorIs(t, err, ErrAccountSmallInput)
				})
			}
		}
	}
}

func TestSmallInputSettingsChangeNeverInterruptsSentTurn(t *testing.T) {
	ctx := smallInputTestContext(`{"input":"hello"}`)
	a := smallInputTestAccount()
	a.Extra[SmallInputGuardEnabledKey] = false
	s := &OpenAIGatewayService{}
	require.NoError(t, s.priorityLatencyBeforeSend(ctx, a))
	a.Extra[SmallInputGuardEnabledKey] = true
	require.NoError(t, accountSmallInputRejection(ctx, a))
	b := *a
	b.ID = 2
	require.ErrorIs(t, accountSmallInputRejection(ctx, &b), ErrAccountSmallInput, "a different account still applies its own policy")
	RefreshAccountSmallInputTurn(ctx, "gpt-4.1", []byte(`{"input":"hello"}`))
	require.ErrorIs(t, accountSmallInputRejection(ctx, a), ErrAccountSmallInput, "the next WS turn applies the new setting")
}

func TestSmallInputKeyPinDoesNotEscape(t *testing.T) {
	svc, ctx, _, accounts := keyPinScheduler(t)
	accounts[0].Extra = smallInputTestAccount().Extra
	ctx = WithAccountSmallInputRequest(ctx, "gpt-4.1", []byte(`{"input":"hello"}`))
	group := int64(1)
	selection, _, err := svc.SelectAccountWithScheduler(ctx, &group, "", "", "gpt-4.1", nil, OpenAIUpstreamTransportAny, false)
	require.Nil(t, selection)
	var denial *extractionrisk.Denial
	require.ErrorAs(t, err, &denial)
	require.Equal(t, 503, denial.Status)
}

func TestSmallInputLatestAdmissionAndBoundedRetry(t *testing.T) {
	selected := smallInputTestAccount()
	selected.Extra = nil
	latest := smallInputTestAccount()
	s := &OpenAIGatewayService{accountRepo: &turnAdmissionRepo{account: latest}}
	ctx := smallInputTestContext(`{"input":"hello"}`)
	_, err := s.admitOpenAITurnForGroup(ctx, 1, true, selected, "gpt-4.1")
	require.ErrorIs(t, err, ErrAccountSmallInput)
	require.False(t, IsOpenAIInitialAdmissionRejection(err), "a per-send error alone is not replay permission")
	require.True(t, IsOpenAIInitialAdmissionRejection(markOpenAIInitialAdmissionError(err)))
	latest.Extra[SmallInputGuardEnabledKey] = false
	_, err = s.admitOpenAITurnForGroup(ctx, 1, true, selected, "gpt-4.1")
	require.NoError(t, err)
	require.NotErrorIs(t, smallInputSelectionError(ctx, errors.New("database unavailable")), ErrAccountSmallInput)
}

func TestSmallInputStrictSessionDoesNotEscape(t *testing.T) {
	f := newStrictSessionFixture()
	f.accounts[0].Extra = smallInputTestAccount().Extra
	ctx := smallInputTestContext(`{"input":"hello"}`)
	selected, _, err := f.service.SelectAccountWithScheduler(ctx, f.request.GroupID, "", f.request.SessionHash, f.request.RequestedModel, nil, OpenAIUpstreamTransportAny, false)
	require.Nil(t, selected)
	require.ErrorIs(t, err, ErrAccountSmallInput)
	require.Equal(t, f.accounts[0].ID, f.cache.sessionBindings["openai:rebind-session"])
}

func TestSmallInputRejectionPreservesWSContextBindings(t *testing.T) {
	ctx := smallInputTestContext(`{"input":"hello"}`)
	store := NewOpenAIWSStateStore(nil)
	s := &OpenAIGatewayService{openaiWSStateStore: store}
	a := smallInputTestAccount()
	const groupID int64 = 1
	require.NoError(t, store.BindResponseAccount(ctx, groupID, "resp_1", a.ID, time.Hour))
	store.BindResponseConn("resp_1", "conn-1", time.Hour)
	store.BindSessionTurnState(groupID, "session-1", "turn-1", time.Hour)
	store.BindSessionConn(groupID, "session-1", "conn-1", time.Hour)
	err := accountSmallInputRejection(ctx, a)
	require.ErrorIs(t, err, ErrAccountSmallInput)
	s.invalidateOpenAIWSTurnStateAfterAdmissionFailure(ctx, groupID, "session-1", "resp_1", a.ID, err)
	ownerID, err := store.GetResponseAccount(ctx, groupID, "resp_1")
	require.NoError(t, err)
	require.Equal(t, a.ID, ownerID)
	conn, ok := store.GetResponseConn("resp_1")
	require.True(t, ok)
	require.Equal(t, "conn-1", conn)
	state, ok := store.GetSessionTurnState(groupID, "session-1")
	require.True(t, ok)
	require.Equal(t, "turn-1", state)
	conn, ok = store.GetSessionConn(groupID, "session-1")
	require.True(t, ok)
	require.Equal(t, "conn-1", conn)
}
