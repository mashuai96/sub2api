//go:build unit

package handler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCodexCallOutputGateSkipsDeclaredToolsWithoutCandidate(t *testing.T) {
	body := []byte(`{"model":"gpt-5","tools":[{"type":"function","name":"automation_update"},{"type":"function","name":"create_thread"}],` +
		`"input":[{"type":"function_call","call_id":"c1","name":"shell"},{"type":"function_call_output","call_id":"c1","output":"ok"}]}`)
	require.False(t, mayContainCodexCallOutputCandidate(body, "automation_update"))
	require.False(t, mayContainCodexCallOutputCandidate(body, "create_thread", "send_message_to_thread"))
	for name, normalize := range map[string]func([]byte) ([]byte, bool){
		"untrusted":  normalizeCodexUntrustedContext,
		"automation": normalizeCodexAutomationBootstrap,
		"delegation": normalizeCodexDelegationBootstrap,
	} {
		t.Run(name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(10, func() {
				got, changed := normalize(body)
				if changed || &got[0] != &body[0] {
					t.Fatal("non-candidate body must be returned unchanged")
				}
			})
			require.Zero(t, allocs)
		})
	}
}
