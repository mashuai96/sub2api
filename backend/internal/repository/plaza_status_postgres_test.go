//go:build video_integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPlazaStatusPostgresTaskOutcomes(t *testing.T) {
	db := usageViewPostgresDB(t)
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	fixtures := []struct {
		group    int64
		status   string
		age      int
		duration *int
	}{
		{987661, "succeeded", 5, ptrStatusInt(90)}, {987661, "succeeded", 5, ptrStatusInt(150)}, {987661, "succeeded", 5, nil},
		{987661, "failed", 5, ptrStatusInt(100)}, {987661, "processing", 5, nil}, {987661, "queued", 5, nil},
		{987661, "succeeded", 61, ptrStatusInt(1)}, {987661, "succeeded", 0, ptrStatusInt(1)}, {987662, "failed", 5, nil},
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM video_tasks WHERE task_id LIKE 'status-fixture-%'`) })
	for i, f := range fixtures {
		created := now.Add(-time.Duration(f.age) * time.Minute)
		var completed any
		if f.duration != nil {
			completed = created.Add(time.Duration(*f.duration) * time.Second)
		}
		_, err := db.Exec(`INSERT INTO video_tasks(task_id,user_id,api_key_id,account_id,group_id,protocol,model,status,created_at,completed_at,expires_at,work_phase)
		VALUES($1,987660,987660,987660,$2,'openai_video','video',$3,$4,$5,$6,'review')`, fmt.Sprintf("status-fixture-%d", i), f.group, f.status, created, completed, now.Add(time.Hour))
		require.NoError(t, err)
	}
	facts, err := NewPlazaStatusRepository(db).VideoFacts(ctx, []int64{987661}, now.Add(-time.Hour), now)
	require.NoError(t, err)
	require.Len(t, facts, 1)
	f := facts[0]
	require.EqualValues(t, 3, f.Completed)
	require.EqualValues(t, 1, f.Failed)
	require.EqualValues(t, 2, f.Pending)
	require.EqualValues(t, 2, f.DurationCount)
	require.Equal(t, 240.0, f.DurationSum)
	require.Equal(t, 11, f.Slot)
	_, err = db.Exec(`UPDATE video_tasks SET status='succeeded',completed_at=$1 WHERE task_id='status-fixture-4'`, now.Add(-time.Minute))
	require.NoError(t, err)
	facts, err = NewPlazaStatusRepository(db).VideoFacts(ctx, []int64{987661}, now.Add(-time.Hour), now)
	require.NoError(t, err)
	require.EqualValues(t, 4, facts[0].Completed)
	require.EqualValues(t, 1, facts[0].Pending)
}

func ptrStatusInt(i int) *int { return &i }
