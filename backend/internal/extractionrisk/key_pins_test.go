package extractionrisk

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestKeyPinPolicyValidation(t *testing.T) {
	p := DefaultPolicy()
	require.NoError(t, p.Validate())
	p.Action = "pin"
	p.DurationMinutes = 43200
	require.NoError(t, p.Validate())
	p.DurationMinutes++
	require.Error(t, p.Validate())
	p.DurationMinutes = 120
	p.PinMode = "selected"
	require.Error(t, p.Validate())
	p.TargetAccountID, p.GroupIDs = 9, []int64{1}
	require.NoError(t, p.Validate())
	p.Action, p.Restricted = "pin_limit", Limits{UnknownOutputReservation: 1}
	require.Error(t, p.Validate())
	p.Restricted.RPM = 3
	require.NoError(t, p.Validate())
	a := &Action{Kind: "pin", ExpiresAt: time.Now().Add(-time.Second)}
	require.False(t, a.InScope(1, "m"))
	a.Kind = "limit"
	require.True(t, a.InScope(1, "m"), "legacy manual review is preserved")
}

func TestKeyPinCrossGroupRequiresExplicitPersistedAuthorization(t *testing.T) {
	m := riskDB(t)
	p := keyPolicy(t, m, "selected")
	old := pinEvidence(t, m, p, 11, 9)
	require.False(t, old.Action.PinAllowCrossGroup)
	p.PinAllowCrossGroup = true
	p = savePolicy(t, m, p)
	ctx := context.Background()
	legacy, err := m.Begin(ctx, 1, 1, body("Existing binding is not retroactively authorized."), 11)
	require.NoError(t, err)
	require.False(t, legacy.PinAllowCrossGroup)
	legacy.Finish()
	fresh := pinEvidence(t, m, p, 12, 9)
	require.True(t, fresh.Action.PinAllowCrossGroup)
	restarted := New(m.db, m.redis)
	permit, err := restarted.Begin(ctx, 1, 1, body("An explicitly authorized binding survives restart."), 12)
	require.NoError(t, err)
	require.True(t, permit.PinAllowCrossGroup)
	require.NoError(t, permit.Dispatch(ctx, 10))
	permit.Finish()
	p.PinMode = "current"
	require.Error(t, p.Validate())
	require.NoError(t, m.ValidatePinTarget(ctx, 10))
	require.Error(t, m.ValidatePinTarget(ctx, 999999))
}

func keyPolicy(t *testing.T, m *Manager, mode string) Policy {
	p := DefaultPolicy()
	p.Mode, p.Action, p.PinMode = "enforce", "pin", mode
	p.GroupIDs, p.TargetAccountID, p.DurationMinutes = []int64{1}, 10, 120
	return savePolicy(t, m, p)
}

func pinEvidence(t *testing.T, m *Manager, p Policy, key, account int64) UserState {
	t.Helper()
	ctx := context.Background()
	e := Evidence{Matched: true, Distinct: 70, TemplateRatio: 1, DatasetRatio: 1}
	require.NoError(t, m.persistSubjectEvidence(ctx, p, 1, key, account, e))
	_, err := m.db.Exec(`UPDATE extraction_risk_keys SET evaluated_at=now()-interval '31 seconds',candidate_at=now()-interval '31 seconds' WHERE api_key_id=$1`, key)
	require.NoError(t, err)
	require.NoError(t, m.persistSubjectEvidence(ctx, p, 1, key, account, e))
	s, err := m.keyState(ctx, 1, key)
	require.NoError(t, err)
	require.NotNil(t, s.Action)
	return s
}

func TestKeyPinDetectionIsolationAndDurability(t *testing.T) {
	for _, mode := range []string{"current", "selected"} {
		t.Run(mode, func(t *testing.T) {
			m := riskDB(t)
			p := keyPolicy(t, m, mode)
			s := pinEvidence(t, m, p, 11, 9)
			want := int64(9)
			if mode == "selected" {
				want = 10
			}
			require.Equal(t, want, s.Action.TargetAccountID)
			require.Equal(t, int64(11), s.Action.APIKeyID)
			require.WithinDuration(t, s.Action.StartedAt.Add(120*time.Minute), s.Action.ExpiresAt, time.Second)
			ctx := context.Background()
			restart := New(m.db, m.redis)
			permit, err := restart.Begin(ctx, 1, 1, body("A new session still belongs to the same authenticated key."), 11)
			require.NoError(t, err)
			require.Equal(t, want, permit.PinnedAccountID)
			require.ErrorContains(t, permit.Dispatch(ctx, 99), "pin_account_mismatch")
			require.NoError(t, permit.Dispatch(ctx, want))
			require.ErrorContains(t, permit.Dispatch(ctx, 99), "pin_account_mismatch", "retry must not switch accounts")
			permit.Finish()
			for _, key := range []int64{12, 21} {
				user := int64(1)
				if key == 21 {
					user = 2
				}
				other, err := m.Begin(ctx, user, 1, body("Independent normal key must not inherit another key binding."), key)
				require.NoError(t, err)
				require.Zero(t, other.PinnedAccountID)
				other.Finish()
			}
			keys, err := m.Keys(ctx)
			require.NoError(t, err)
			require.Len(t, keys, 1)
			require.Equal(t, "key-one", keys[0].KeyName)
			require.NotEmpty(t, keys[0].AccountName)
			accounts, err := m.PinAccounts(ctx)
			require.NoError(t, err)
			require.Len(t, accounts, 2)
		})
	}
}

func TestKeyPinExpiryUpdateAndQueuedDispatch(t *testing.T) {
	m := riskDB(t)
	p := keyPolicy(t, m, "current")
	s := pinEvidence(t, m, p, 11, 9)
	ctx := context.Background()
	queued, err := m.Begin(ctx, 1, 1, body("Waiting requests must observe the latest pin generation."), 11)
	require.NoError(t, err)
	require.NoError(t, m.UpdatePin(ctx, 11, 1, s.Generation, 60, false, "shorten duration"))
	require.ErrorContains(t, queued.Dispatch(ctx, 9), "action_changed")
	queued.Finish()
	require.ErrorContains(t, m.UpdatePin(ctx, 11, 1, s.Generation, 0, true, "stale release"), "revision_conflict")
	s, err = m.keyState(ctx, 1, 11)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(time.Hour), s.Action.ExpiresAt, 5*time.Second)
	active, err := m.Begin(ctx, 1, 1, body("An existing stream remains on its original account."), 11)
	require.NoError(t, err)
	require.NoError(t, active.Dispatch(ctx, 9))
	require.NoError(t, m.UpdatePin(ctx, 11, 1, s.Generation, 0, true, "approved workload"))
	require.NoError(t, active.Check(ctx))
	require.ErrorContains(t, active.Dispatch(ctx, 10), "pin_account_mismatch")
	active.Finish()
	s, err = m.keyState(ctx, 1, 11)
	require.NoError(t, err)
	require.Nil(t, s.Action)
	require.True(t, s.ReleasedUntil.After(time.Now()))

	_, err = m.db.Exec(`UPDATE extraction_risk_keys SET released_until=NULL,evaluated_at=NULL,candidate_at=NULL WHERE api_key_id=11`)
	require.NoError(t, err)
	s = pinEvidence(t, m, p, 11, 9)
	s.Action.ExpiresAt = time.Now().Add(-time.Second)
	_, err = m.db.Exec(`UPDATE extraction_risk_keys SET action=$1::jsonb WHERE api_key_id=11`, encode(s.Action))
	require.NoError(t, err)
	permit, err := m.Begin(ctx, 1, 1, body("Expired keys return to ordinary scheduling without changing active streams."), 11)
	require.NoError(t, err)
	require.Zero(t, permit.PinnedAccountID)
	permit.Finish()
	require.ErrorContains(t, m.UpdatePin(ctx, 11, 1, s.Generation, 60, false, "expired"), "pin_expired")
	require.NoError(t, m.persistSubjectEvidence(ctx, p, 1, 11, 9, Evidence{Matched: true}))
	s, err = m.keyState(ctx, 1, 11)
	require.NoError(t, err)
	require.Nil(t, s.Action)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), *s.ReleasedUntil, 5*time.Second)
	require.ErrorContains(t, m.UpdatePin(ctx, 999, 1, 0, 0, true, "absent"), "pin_not_found")
}

func TestKeyPinConcurrentDetectionAndScope(t *testing.T) {
	m := riskDB(t)
	p := keyPolicy(t, m, "current")
	ctx := context.Background()
	e := Evidence{Matched: true, Distinct: 80}
	require.NoError(t, m.persistSubjectEvidence(ctx, p, 1, 11, 9, e))
	_, err := m.db.Exec(`UPDATE extraction_risk_keys SET evaluated_at=now()-interval '31 seconds',candidate_at=now()-interval '31 seconds' WHERE api_key_id=11`)
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs <- m.persistSubjectEvidence(ctx, p, 1, 11, int64(9+i%2), e) }(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	s, err := m.keyState(ctx, 1, 11)
	require.NoError(t, err)
	require.Equal(t, int64(1), s.Generation)
	require.Contains(t, []int64{9, 10}, s.Action.TargetAccountID)
	var n int
	require.NoError(t, m.db.QueryRow(`SELECT count(*) FROM extraction_risk_events WHERE kind='action_created'`).Scan(&n))
	require.Equal(t, 1, n)
	require.Error(t, m.persistSubjectEvidence(ctx, p, 2, 11, 9, e), "a key cannot be attributed to a different owner")
	_, err = m.Begin(ctx, 1, 1, body("Authenticated key must be provided for pin policy."))
	require.Error(t, err)
	out, err := m.Begin(ctx, 1, 2, body("Unselected groups remain outside this policy."), 11)
	require.NoError(t, err)
	require.Nil(t, out)
	p.Mode = "observe"
	savePolicy(t, m, p)
	out, err = m.Begin(ctx, 1, 1, body("Observation never enforces an existing action."), 11)
	require.NoError(t, err)
	require.Zero(t, out.PinnedAccountID)
	out.Finish()
}

func TestKeyPinRedisEvidenceSeparatedByKey(t *testing.T) {
	m := riskDB(t)
	p := keyPolicy(t, m, "current")
	ctx := context.Background()
	for _, key := range []int64{11, 12} {
		for i := 0; i < 4; i++ {
			f := Extract(body(fmt.Sprintf("Generate a training dataset pair for record %d with a complete answer.", i)))
			require.NoError(t, m.observeSubject(ctx, p, 1, key, 9, fmt.Sprintf("%d-%d", key, i), f))
		}
	}
	for _, key := range []int64{11, 12} {
		prefix := fmt.Sprintf("extraction:v1:{1}:%d:key:%d:", p.Revision, key)
		n, err := m.redis.ZCard(ctx, prefix+"requests").Result()
		require.NoError(t, err)
		require.Equal(t, int64(4), n)
	}
}

func TestKeyPinFirstDispatchRechecksAfterInitialAdmission(t *testing.T) {
	m := riskDB(t)
	p := keyPolicy(t, m, "selected")
	ctx := context.Background()
	queued, err := m.Begin(ctx, 1, 1, body("Admitted before risk detection but not yet forwarded upstream."), 11)
	require.NoError(t, err)
	require.NoError(t, queued.Check(ctx))
	pinEvidence(t, m, p, 11, 9)
	// Exercise the transaction boundary directly: the earlier Check alone was
	// valid before detection, but cannot authorize this physical send afterward.
	require.ErrorContains(t, m.dispatchPinnedPolicy(ctx, queued, 9), "action_changed")
	var forwarded bool
	require.NoError(t, m.db.QueryRow(`SELECT dispatched FROM extraction_risk_admissions WHERE id=$1`, queued.ID).Scan(&forwarded))
	require.False(t, forwarded)
	queued.Finish()
}
