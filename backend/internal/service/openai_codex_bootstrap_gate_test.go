//go:build unit

package service

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Whenever the ungated bootstrap path rewrites a body, the gate must admit it.
func TestCodexCallOutputGateAdmitsEveryRewrite(t *testing.T) {
	u := func(hex string) string { return `\` + "u" + hex }
	output := `"<heartbeat><automation_id>fixture</automation_id></heartbeat>"`
	items := []string{
		`{"type":"function_call_output","namespace":"codex_app","name":"automation_update","output":` + output + `}`,
		`{"type":"function_call_output","namespace":"codex_app","name":"` + u("0061") + `utomation_update","output":` + output + `}`,
		`{"` + u("0074") + `ype":"function_call_output","namespace":"codex_app","name":"automation_update","output":` + output + `}`,
		`{"type":"function_call_output","namespace":"codex_app","name":"automation_update","name":"other","output":` + output + `}`,
		`{"type":"function_call_output","call_id":"c","output":"ok"}`,
		`{"type":"message","role":"user","content":"automation_update function_call_output caf` + u("00e9") + `"}`,
		`{"type":"function_call","call_id":"c","name":"automation_update"}`,
	}
	rng := rand.New(rand.NewSource(11))
	rewrites := 0
	for i := 0; i < 3000; i++ {
		var parts []string
		for n := rng.Intn(3); n >= 0; n-- {
			parts = append(parts, items[rng.Intn(len(items))])
		}
		body := []byte(`{"model":"gpt-5","tools":[{"type":"function","name":"automation_update"}],"input":[` + strings.Join(parts, ",") + `]}`)
		_, rewritten := normalizeCodexCallOutputBootstrap(body, isCodexAutomationCandidate, false)
		if rewritten {
			rewrites++
			require.True(t, MayContainCodexCallOutputCandidate(body, "automation_update"), "%s", body)
		}
	}
	require.Positive(t, rewrites)
}
