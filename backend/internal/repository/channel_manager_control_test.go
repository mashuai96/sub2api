package repository

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestChannelControlAdaptiveGuard(t *testing.T) {
	now := time.Now()
	lease := now.Add(time.Minute)
	priority := 60
	c := service.ChannelControlCommand{Action: "adaptive", ObservedAt: &now, Priority: &priority, FallbackIDs: []int64{2}}
	a := service.ChannelControlAccount{ID: 1, Mode: "auto", LeaseUntil: &lease, Eligible: true, Schedulable: true, Groups: []int64{11}, Priority: 50, BaselinePriority: 50, Domain: "a"}
	peer := a
	peer.ID = 2
	peer.Domain = "b"
	peer.Concurrency = 5
	if err := validateAdaptiveControl(c, a, []service.ChannelControlAccount{peer}, now); err != nil {
		t.Fatal(err)
	}
	t.Run("no-fallback", func(t *testing.T) {
		if validateAdaptiveControl(c, a, nil, now) == nil {
			t.Fatal("no capacity")
		}
	})
	t.Run("expired-lease", func(t *testing.T) {
		v := a
		old := now.Add(-time.Second)
		v.LeaseUntil = &old
		if validateAdaptiveControl(c, v, []service.ChannelControlAccount{peer}, now) == nil {
			t.Fatal("expired lease")
		}
	})
	t.Run("stale-evidence", func(t *testing.T) {
		v := c
		old := now.Add(-3 * time.Minute)
		v.ObservedAt = &old
		if validateAdaptiveControl(v, a, []service.ChannelControlAccount{peer}, now) == nil {
			t.Fatal("stale")
		}
	})
	t.Run("large-step", func(t *testing.T) {
		v := c
		p := 100
		v.Priority = &p
		if validateAdaptiveControl(v, a, []service.ChannelControlAccount{peer}, now) == nil {
			t.Fatal("large step")
		}
	})
	t.Run("cooldown", func(t *testing.T) {
		v := a
		last := now.Add(-9 * time.Minute)
		v.LastAdjustedAt = &last
		if validateAdaptiveControl(c, v, []service.ChannelControlAccount{peer}, now) == nil {
			t.Fatal("cooldown")
		}
	})
	t.Run("same-domain", func(t *testing.T) {
		v := peer
		v.Domain = a.Domain
		if validateAdaptiveControl(c, a, []service.ChannelControlAccount{v}, now) == nil {
			t.Fatal("same domain")
		}
	})
	t.Run("other-control", func(t *testing.T) {
		v := a
		v.ExternalControl = true
		if validateAdaptiveControl(c, v, []service.ChannelControlAccount{peer}, now) == nil {
			t.Fatal("other controller")
		}
	})
}
