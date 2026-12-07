package service

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestChannelControlValidation(t *testing.T) {
	now := time.Now()
	priority := 60
	base := ChannelControlCommand{OperationID: uuid.NewString(), Owner: uuid.NewString(), AccountID: 1, ExpectedRevision: 2, Action: "adaptive", Priority: &priority, ObservedAt: &now, EvidenceDigest: strings.Repeat("a", 64)}
	if err := ValidateChannelControlCommand(base); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(*ChannelControlCommand)
	}{
		{"no-operation", func(c *ChannelControlCommand) { c.OperationID = "" }},
		{"no-owner", func(c *ChannelControlCommand) { c.Owner = uuid.Nil.String() }},
		{"no-revision", func(c *ChannelControlCommand) { c.ExpectedRevision = 0 }},
		{"no-evidence", func(c *ChannelControlCommand) { c.ObservedAt = nil }},
		{"no-digest", func(c *ChannelControlCommand) { c.EvidenceDigest = "" }},
		{"unknown-action", func(c *ChannelControlCommand) { c.Action = "delete" }},
		{"hidden-edit", func(c *ChannelControlCommand) { c.Action = "bind"; c.Mode = "manual" }},
		{"automatic-resume", func(c *ChannelControlCommand) { v := true; c.Schedulable = &v }},
		{"automatic-concurrency", func(c *ChannelControlCommand) { v := 10; c.Concurrency = &v }},
		{"invalid-number", func(c *ChannelControlCommand) { v := -1; c.Priority = &v }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			tc.change(&c)
			if ValidateChannelControlCommand(c) == nil {
				t.Fatal("accepted unsafe command")
			}
		})
	}
}
