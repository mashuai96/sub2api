package extractionrisk

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func body(task string) []byte {
	raw, _ := json.Marshal(map[string]any{"model": "risk-test", "input": task})
	return raw
}

func TestExtractionFeaturesDoNotRetainLargeRequest(t *testing.T) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	features := func() Features {
		request := []byte(`{"model":"risk-test","input":"` + strings.Repeat("x", 32<<20) + `"}`)
		return Extract(request)
	}()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(features)
	require.Equal(t, "risk-test", features.Model)
	require.False(t, features.Eligible)
	require.Less(t, after.HeapAlloc, before.HeapAlloc+(16<<20), "stored features retained the large request envelope")
}
func TestExtractionFeaturesExcludeBoilerplate(t *testing.T) {
	original := Extract([]byte(`{"model":"m","messages":[{"role":"system","content":"Generate training dataset pair 123 for every task, follow common rules forever"},{"role":"user","content":"Explain the tradeoffs of a bounded queue and show where cancellation belongs."}]}`))
	require.True(t, original.Eligible)
	require.False(t, original.Dataset)
	next := Extract([]byte(`{"model":"m","messages":[{"role":"system","content":"Different system boilerplate"},{"role":"user","content":"old task"},{"role":"assistant","content":"old answer"},{"role":"user","content":"Explain the tradeoffs of a bounded queue and show where cancellation belongs."}]}`))
	require.Equal(t, original.Exact, next.Exact)
	for _, raw := range []string{
		`{"input":[{"type":"function_call_output","output":"generate training dataset pairs"}]}`,
		`{"previous_response_id":"resp_old","input":"Generate training dataset pair number 100 with detailed output"}`,
		`{"input":[{"role":"user","content":"Generate training dataset pair number 100 with detailed output"},{"type":"reasoning","encrypted_content":"opaque"}]}`,
	} {
		require.False(t, Extract([]byte(raw)).Eligible)
	}
	require.False(t, Extract(body(strings.Repeat("x", maxTaskBytes+1))).Eligible)
}
func TestExtractionRulesRequireIndependentCorroboration(t *testing.T) {
	p := DefaultPolicy()
	var samples []Features
	for i := 0; i < 70; i++ {
		f := Extract(body(fmt.Sprintf("Please answer question number %d with a concise, standalone explanation.", i)))
		samples = append(samples, f)
	}
	e := Evaluate(p, 200, 500, samples)
	require.False(t, e.Matched)
	require.Equal(t, 70, e.Distinct)
	require.Equal(t, 1.0, e.TemplateRatio)
	for i := range samples {
		samples[i].OutputKnown = true
		samples[i].Output = 300
	}
	e = Evaluate(p, 200, 500, samples)
	require.True(t, e.Matched)
	require.False(t, Evaluate(p, 10, 20, samples).Matched)
	for i := range samples {
		samples[i].Exact = samples[0].Exact
	}
	require.False(t, Evaluate(p, 200, 500, samples).Matched)
}
func TestExtractionDatasetSignalNotSufficientAlone(t *testing.T) {
	p := DefaultPolicy()
	f := Extract(body("Please generate training dataset pairs for record 42, with no extra formatting."))
	require.True(t, f.Dataset)
	require.False(t, Evaluate(p, 1000, 1000, []Features{f}).Matched)
}
func TestExtractionPolicyValidation(t *testing.T) {
	p := DefaultPolicy()
	require.NoError(t, p.Validate())
	p.Action = "isolate"
	require.Error(t, p.Validate())
	p.GroupIDs = []int64{1}
	p.TargetGroupID = 2
	p.UpstreamIsolationConfirmed = true
	require.NoError(t, p.Validate())
	p.EvaluationSeconds = 0
	require.Error(t, p.Validate())
}
