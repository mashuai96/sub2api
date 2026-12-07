package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMS54UnambiguousViewParity(t *testing.T) {
	cases := []string{``, `null`, `true`, `0`, `1e999`, `"text"`, `{}`, `[]`, `{"a":1,"a":2}`,
		`{"a":1,"\u0061":2}`, `{"a":{"x":1},"b":{"x":2}}`, `{"a":[{"x":1,"x":2}]}`,
		`{"\ud800":1,"\ufffd":2}`, `{"\ud800":1,"\ud801":2}`, `{"\ud800\udc00":1}`,
		`{"x":true} false`, `{"x":01}`, `{"x":NaN}`, `{"x":"\u0000"}`, `{"x":[null,false,1e-30]}`,
		string([]byte{'{', '"', 0xff, '"', ':', '1', '}'})}
	for _, depth := range []int{127, 128, 129, 130} {
		cases = append(cases, strings.Repeat("[", depth)+"0"+strings.Repeat("]", depth))
	}
	for _, invalid := range []string{string([]byte{0xff}), string([]byte{0xfe}), string([]byte{0xc0}), string([]byte{0xed, 0xa0, 0x80})} {
		cases = append(cases, `{"`+invalid+`":1,"\ufffd":2}`)
		cases = append(cases, `{"`+invalid+`":1,"`+string([]byte{0xff})+`":2}`)
	}
	rng := rand.New(rand.NewSource(54))
	for i := 0; i < 1500; i++ {
		v := map[string]any{"input": []any{map[string]any{"type": "message", "content": strings.Repeat("x", rng.Intn(250))},
			map[string]any{"n": json.Number(fmt.Sprintf("%de-30", rng.Int63())), "k": []any{nil, true, "\\u"}}}}
		encoded, err := json.Marshal(v)
		require.NoError(t, err)
		cases = append(cases, string(encoded))
	}
	for _, body := range cases {
		require.Equal(t, openAIEncryptedJSONUnambiguous([]byte(body)), openAIUnambiguousJSONView([]byte(body)), "body=%q", body)
	}
}

func FuzzMS54UnambiguousView(f *testing.F) {
	for _, value := range []string{`{"input":[]}`, `{"a":1,"\u0061":2}`, `[{"x":"\ud800"}]`, `1e999`, issue715OpaqueBody} {
		f.Add([]byte(value))
	}
	f.Add([]byte("{\"\xff\":1,\"\\ufffd\":2}"))
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 256<<10 {
			t.Skip()
		}
		require.Equal(t, openAIEncryptedJSONUnambiguous(body), openAIUnambiguousJSONView(body))
	})
}

func TestMS54RequestAnalysisMutationAndRoundBoundaries(t *testing.T) {
	ctx, closeContext := WithOpenAIRequestAnalysis(context.Background())
	defer closeContext()
	body := ms49Body(128 << 10)
	key := cachedOpenAIAnalysisInputKey(ctx, body)
	require.Equal(t, openAIAnalysisInputKey(body), key)
	mutated := append([]byte(nil), body...)
	pos := bytes.Index(mutated, []byte("synthetic"))
	mutated[pos] = 'S'
	require.NotEqual(t, key, cachedOpenAIAnalysisInputKey(ctx, mutated))
	require.Equal(t, openAIAnalysisInputKey(mutated), cachedOpenAIAnalysisInputKey(ctx, mutated))
	for _, oauth := range []bool{true, false} {
		want, err := normalizeOpenAIReasoningMetadataView(body, oauth)
		require.NoError(t, err)
		got, err := cachedOpenAIReasoningMetadata(ctx, body, oauth)
		require.NoError(t, err)
		require.Equal(t, want, got)
		_, err = cachedOpenAIReasoningMetadata(ctx, got, oauth)
		require.NoError(t, err)
		mutatedCopy := bytes.Replace(got, []byte("synthetic"), []byte("Synthetic"), 1)
		actual, err := cachedOpenAIReasoningMetadata(ctx, mutatedCopy, oauth)
		require.NoError(t, err)
		expected, err := normalizeOpenAIReasoningMetadataView(mutatedCopy, oauth)
		require.NoError(t, err)
		require.Equal(t, expected, actual)
	}
	other, done := WithOpenAIRequestAnalysis(ctx)
	defer done()
	require.Empty(t, openAIAnalysisFrom(other).entries, "each new WS round owns pure observations")
	closeContext()
	cachedOpenAIAnalysisInputKey(ctx, body)
	require.Empty(t, openAIAnalysisFrom(ctx).entries)
}

type ms54MixedBillingFixture struct {
	UsageBillingBatchRepository
	DurableUsageBillingRepository
	UsageSettlementRepository
}

func TestMS54MixedBillingProviderPreservesJournalContract(t *testing.T) {
	repo := &ms54MixedBillingFixture{}
	lanes := &UsageBillingLaneCombiner{repo: repo}
	provided := ProvideUsageBillingRepository(lanes)
	_, durable := provided.(DurableUsageBillingRepository)
	require.True(t, durable)
	_, direct := provided.(UsageSettlementRepository)
	require.False(t, direct, "do not mix Redis debit deltas with ms53 invalidation while sharing data")
}

func TestMS54ControlsDigestCacheContentAndLifetime(t *testing.T) {
	ctx, done := WithOpenAIRequestAnalysis(context.Background())
	defer done()
	body := append([]byte(`{"instructions":"keep-a","tools":[],"input":"`), bytes.Repeat([]byte("x"), 128<<10)...)
	body = append(body, []byte(`"}`)...)
	want := openAI409ControlsDigest(body)
	require.Equal(t, want, cachedOpenAIControlsDigest(ctx, body))
	require.Equal(t, want, cachedOpenAIControlsDigest(ctx, append([]byte(nil), body...)))
	position := bytes.Index(body, []byte("keep-a")) + len("keep-")
	body[position] = 'b'
	require.NotEqual(t, want, cachedOpenAIControlsDigest(ctx, body))
	require.Equal(t, openAI409ControlsDigest(body), cachedOpenAIControlsDigest(ctx, body))
	next, release := WithOpenAIRequestAnalysis(ctx)
	defer release()
	require.Empty(t, openAIAnalysisFrom(next).entries)
	done()
	cachedOpenAIControlsDigest(ctx, body)
	require.Empty(t, openAIAnalysisFrom(ctx).entries)
}

func BenchmarkMS54JSONValidation(b *testing.B) {
	for _, size := range []int{8 << 10, 1 << 20, 16 << 20} {
		body := ms49Body(size)
		for _, candidate := range []bool{false, true} {
			b.Run(fmt.Sprintf("bytes=%d/candidate=%v", len(body), candidate), func(b *testing.B) {
				b.SetBytes(int64(len(body)))
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					valid := false
					if candidate {
						valid = openAIUnambiguousJSONView(body)
					} else {
						valid = openAIEncryptedJSONUnambiguous(body)
					}
					if !valid {
						b.Fatal("invalid synthetic body")
					}
				}
			})
		}
	}
}
