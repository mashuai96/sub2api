package service

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/stretchr/testify/require"
)

type presendProjectionRepo struct {
	turnAdmissionRepo
	projected int
	aiReads   int
}

func (r *presendProjectionRepo) GetOpenAITurnAdmissionSnapshot(context.Context, int64) (*OpenAITurnAdmissionSnapshot, error) {
	r.projected++
	managed := false
	return &OpenAITurnAdmissionSnapshot{Account: r.account, Parent: r.parent, IndependentControlsRead: true, AuthConnectionsManaged: &managed}, r.err
}
func (r *presendProjectionRepo) AIOpsRuntime(context.Context, []int64) (map[int64]AIOpsRuntime, error) {
	r.aiReads++
	return nil, errors.New("must be combined")
}

func TestPresendAuthorityEveryAttemptAndWSTurn(t *testing.T) {
	for _, change := range []string{"disabled", "deleted", "pause", "group", "model", "credentials", "read_error"} {
		t.Run(change, func(t *testing.T) {
			selected := ticketTestAccount(7)
			selected.GroupIDs = []int64{9}
			latest := *selected
			r := &presendProjectionRepo{turnAdmissionRepo: turnAdmissionRepo{account: &latest}}
			s := &OpenAIGatewayService{accountRepo: r, requireLatestTurnAdmission: true}
			_, err := s.admitOpenAITurnForGroup(context.Background(), 9, true, selected, "gpt-6-astra")
			require.NoError(t, err)
			switch change {
			case "disabled":
				latest.Status = "disabled"
			case "deleted":
				r.account = nil
			case "pause":
				latest.PerformancePaused = true
			case "group":
				latest.GroupIDs = nil
			case "model":
				latest.AccountGroups = []AccountGroup{{AccountID: 7, GroupID: 9, AllowedModels: []string{"other"}}}
			case "credentials":
				latest.Credentials = maps.Clone(selected.Credentials)
				latest.Credentials["access_token"] = "rotated"
			case "read_error":
				r.err = errors.New("read failed")
			}
			got, err := s.admitOpenAITurnForGroup(context.Background(), 9, true, selected, "gpt-6-astra")
			if change == "credentials" {
				require.NoError(t, err)
				require.Equal(t, "rotated", got.Credentials["access_token"])
			} else {
				require.True(t, IsOpenAITurnAdmissionError(err), "%v", err)
			}
			require.Equal(t, 2, r.projected)
			require.Zero(t, r.reads)
			require.Zero(t, r.aiReads)
		})
	}
}

func TestPresendCandidateBatchDoesNotLeakToSendContext(t *testing.T) {
	cache := &schedulerBatchCacheStub{accounts: map[int64]*Account{1: {ID: 1}, 2: {ID: 2}}}
	s := &OpenAIGatewayService{schedulerSnapshot: &SchedulerSnapshotService{cache: cache}}
	base := context.Background()
	ctx, err := s.candidateSnapshotContext(base, []Account{{ID: 1}, {ID: 2}})
	require.NoError(t, err)
	require.Len(t, cache.batches, 1)
	require.Nil(t, base.Value(openAICandidateSnapshotKey{}))
	require.Len(t, ctx.Value(openAICandidateSnapshotKey{}).(map[int64]*Account), 2)
	_, err = s.candidateSnapshotContext(base, []Account{{ID: 1}})
	require.NoError(t, err)
	require.Len(t, cache.batches, 2, "new selection must reread")
}
