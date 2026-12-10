package upstreamcontract

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type memorySettings struct {
	mu    sync.Mutex
	value string
	fail  bool
}

func (s *memorySettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return nil, errors.New("offline")
	}
	return map[string]string{SettingKey: s.value}, nil
}
func (s *memorySettings) Set(_ context.Context, _, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("offline")
	}
	s.value = value
	return nil
}

func TestPolicyScopeAndPersistence(t *testing.T) {
	ctx := context.Background()
	repo := &memorySettings{}
	m := New(repo, nil)
	defaults, err := m.Get(ctx)
	require.NoError(t, err)
	require.True(t, defaults.Applies(7))
	require.False(t, defaults.Applies(0))
	selected := Settings{Enabled: true, Scope: "selected", GroupIDs: []int64{8, 7}, Guidance: true, Monitor: true}
	saved, err := m.Save(ctx, selected)
	require.NoError(t, err)
	require.Equal(t, []int64{7, 8}, saved.GroupIDs)
	saved.GroupIDs[0] = 99
	runtime := m.Runtime(ctx)
	require.True(t, runtime.Applies(7))
	require.False(t, runtime.Applies(9))
	second := New(repo, nil)
	value, err := second.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, []int64{7, 8}, value.GroupIDs)
	inside := WithScope(ctx, value, 7)
	outside := WithScope(ctx, value, 9)
	require.True(t, GuidanceEnabled(inside))
	require.False(t, GuidanceEnabled(outside))
	value.Enabled = false
	_, err = m.Save(ctx, value)
	require.NoError(t, err)
	require.False(t, m.Runtime(ctx).Applies(7))
}
func TestPolicyValidationAndUnavailableStore(t *testing.T) {
	for _, v := range []Settings{{Scope: "bad"}, {Enabled: true, Scope: "selected"}, {Scope: "selected", GroupIDs: []int64{-1}}, {Scope: "all", GroupIDs: []int64{1, 1}}} {
		require.Error(t, v.Validate())
	}
	repo := &memorySettings{}
	m := New(repo, nil)
	ctx := context.Background()
	_, err := m.Get(ctx)
	require.NoError(t, err)
	repo.fail = true
	_, err = m.Save(ctx, Settings{Scope: "selected"})
	require.Error(t, err)
	m.expires = time.Time{}
	require.False(t, m.Runtime(ctx).Applies(7))
	require.False(t, m.Health().SettingsAvailable)
	repo.fail = false
	repo.value = `{"enabled":true,"scope":"unknown"}`
	m.expires = time.Time{}
	require.False(t, m.Runtime(ctx).Applies(7))
}
func TestPolicyConcurrentSnapshots(t *testing.T) {
	m := New(&memorySettings{}, nil)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for n := 0; n < 20; n++ {
				if i%3 == 0 {
					_, err := m.Save(ctx, Settings{Enabled: true, Scope: "selected", GroupIDs: []int64{7}, Guidance: true})
					require.NoError(t, err)
				} else {
					_ = m.Runtime(ctx).Applies(7)
				}
			}
		}(i)
	}
	wg.Wait()
}
