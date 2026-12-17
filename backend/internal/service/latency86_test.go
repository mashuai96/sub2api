//go:build unit && ownerconflict

package service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMS86ShadowBudget(t *testing.T) {
	large := strings.Repeat("x", 70<<10)
	for _, tc := range []struct {
		name, input string
		keep        bool
	}{
		{"text", `"` + large + `"`, false},
		{"escaped", `"` + strings.Repeat(`\u0061`, 12000) + `"`, true},
		{"cipher", `[{"role":"user","content":"task"},{"type":"agent_message","encrypted_content":"` + large + `"}]`, true},
		{"mixed", `[{"role":"user","content":[{"type":"input_text","text":"task"},{"type":"encrypted_content","data":"` + large + `"}]}]`, true},
		{"image", `[{"role":"user","content":[{"type":"input_text","text":"task"},{"type":"input_image","image_url":"` + large + `"}]}]`, false},
		{"sum", `[{"role":"user","content":"` + large[:35000] + `"},{"type":"function_call","name":"tool","call_id":"x","arguments":"{}"},{"type":"function_call_output","call_id":"x","output":"` + large[:35000] + `"}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"m","input":` + tc.input + `}`)
			before := bytes.Clone(body)
			snapshot := openAIReadableShadowCandidate(body)
			require.Equal(t, tc.keep, snapshot != nil)
			require.Equal(t, before, body)
			if snapshot != nil {
				copyInput := bytes.Clone(snapshot.Input)
				clear(body)
				require.Equal(t, copyInput, []byte(snapshot.Input))
			}
		})
	}
}

func TestMS86EscapedEnvelopeAndDuplicate(t *testing.T) {
	ctx, release := WithOpenAIRequestAnalysis(context.Background())
	defer release()
	body := []byte(`{"input":[{"type":"\u0061gent_message","encrypted_content":"` + strings.Repeat("a", 70<<10) + `"}]}`)
	require.True(t, cachedOpenAIUnambiguous(ctx, body))
	first := cachedOpenAIItemDigests(ctx, body)
	require.Len(t, first, 1)
	body[len(body)-5] = 'b'
	require.NotEqual(t, first, cachedOpenAIItemDigests(ctx, body))
	bad := append(body[:len(body)-1], `,"\u0069nput":"other"}`...)
	require.False(t, cachedOpenAIUnambiguous(ctx, bad))
	require.Nil(t, openAIReadableShadowCandidate(bad))
}

// Use the same test file in both release trees. Include the wire gate and
// snapshot construction, with no network, account selection or model call.
func BenchmarkMS86History(b *testing.B) {
	large := strings.Repeat("x", 10<<20)
	for _, tc := range []struct{ name, input string }{
		{"text", `"` + large + `"`},
		{"tool", `[{"role":"user","content":"task"},{"type":"function_call","name":"tool","call_id":"x","arguments":"{}"},{"type":"function_call_output","call_id":"x","output":"` + large + `"}]`},
		{"image", `[{"role":"user","content":[{"type":"input_text","text":"task"},{"type":"input_image","image_url":"` + large + `"}]}]`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			body := []byte(`{"model":"m","input":` + tc.input + `}`)
			svc, c, _, _ := issue1160ShadowFixture()
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ctx, release := WithOpenAIRequestAnalysis(context.Background())
				ctx, wire := svc.RestoreOpenAIReadableShadow(ctx, c, body, "fixture")
				ctx = svc.WithOpenAIAgentMessageRecovery(ctx, c, wire, "fixture", "m")
				r := openAIAgentRecoveryFromContext(ctx)
				if !cachedOpenAIUnambiguous(ctx, wire) || r == nil || r.userID == 0 || !r.shadowReadableIntent {
					b.Fatal("ineligible fixture")
				}
				cachedOpenAIItemDigests(ctx, wire)
				svc.prepareOpenAIReadableShadow(ctx, r, wire)
				if r.shadowCandidate != nil {
					b.Fatal("unexpected oversized snapshot")
				}
				release()
			}
		})
	}
}
