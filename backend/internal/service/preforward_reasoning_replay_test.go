//go:build unit

package service

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// The previous implementation's trigger followed by its unchanged full decoder.
func preforwardReasoningReplayReference(body []byte) ([]byte, bool, error) {
	input := parseRawJSONView(body).Get("input")
	if !input.IsArray() {
		return body, false, nil
	}
	needed := false
	input.ForEach(func(_, item gjson.Result) bool {
		if strings.TrimSpace(item.Get("type").String()) == "reasoning" {
			content := item.Get("content")
			needed = item.Get("status").Exists() || (content.IsArray() && len(content.Array()) > 0)
		}
		return !needed
	})
	if !needed {
		return body, false, nil
	}
	return normalizeOpenAIResponsesReasoningContentReplayDecoded(body)
}

func checkPreforwardReplayParity(t *testing.T, body []byte) {
	t.Helper()
	original := bytes.Clone(body)
	want, wantChanged, wantErr := preforwardReasoningReplayReference(body)
	got, gotChanged, gotErr := normalizeOpenAIResponsesReasoningContentReplay(body)
	require.Equal(t, original, body, "caller-owned history must remain immutable")
	require.Equal(t, wantChanged, gotChanged)
	if wantErr != nil {
		require.EqualError(t, gotErr, wantErr.Error())
		return
	}
	require.NoError(t, gotErr)
	if !wantChanged {
		require.Equal(t, want, got)
		return
	}
	var wantValue, gotValue any
	require.NoError(t, decodeOpenAIJSONUseNumber(want, &wantValue))
	require.NoError(t, decodeOpenAIJSONUseNumber(got, &gotValue))
	require.Equal(t, wantValue, gotValue)
	again, changed, err := normalizeOpenAIResponsesReasoningContentReplay(got)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, got, again)
}

func TestPreforwardReasoningReplayParity(t *testing.T) {
	fixtures := []string{
		`{"input":[{"type":"reasoning","status":"completed","content":[{"text":"opaque"}],"summary":[],"encrypted_content":"keep","id":"rs_keep","vendor":9007199254740993}]}`,
		`{"input":[{"type":"reasoning","content":[],"status":null}]}`,
		`{"input":[{"type":"reasoning","content":[null]}]}`,
		`{"input":[{"type":"reasoning","content":null}]}`,
		`{"input":[{"type":"reasoning","content":"keep"}]}`,
		`{"input":[{"type":"reasoning","status":"completed","content":"keep"}]}`,
		`{"input":[{"type":" reasoning ","status":false,"summary":null,"opaque":1e309}]}`,
		`{"input":[null,true,42,"keep",{"type":"message","status":"keep","content":[{"text":"keep"}]}]}`,
		`{"input":[{"type":"reasoning","status":"completed"},null,true,42,"keep",{"type":"function_call_output","call_id":"call_keep","output":{"status":"keep","content":[1]}}]}`,
		`{"input":[{"type":"reasoning","status":"completed","opaque":{"status":"keep","content":[1]}}]}`,
		`{"input":[{"type":"reasoning","status":"completed"}],"input":[]}`,
		`{"input":[],"input":[{"type":"reasoning","status":"completed"}]}`,
		`{"input":[{"type":"reasoning","status":"completed"}],"input":"keep"}`,
		`{"input":[{"type":"reasoning","type":"message","status":"keep"}]}`,
		`{"input":[{"type":"message","type":"reasoning","status":"completed"}]}`,
		`{"input":[{"type":"reasoning","content":[1],"content":[]}]}`,
		`{"input":[{"type":"reasoning","status":null,"sta\u0074us":"completed"}]}`,
		`{"input":[{"type":"reasoning","status":"completed"},{"role":"user","content":"first","content":"last"}]}`,
		`{"input":[{"type":"reasoning","status":"completed"}],"opaque":{"value":1,"value":2}}`,
		`{"inpu\u0074":[{"ty\u0070e":"reasoning","sta\u0074us":"completed","content":[1]}]}`,
		` {"input":[{"type":"reasoning","status":"completed","summary":[{"text":"\ud800"}]}],"opaque":-0.00} `,
		`{"input":[{"type":"reasoning","status":"completed"}]} trailing`,
		`{"input":[{"type":"reasoning","status":"completed"}]`,
		`{"input":[{"type":"reasoning","status":"completed"}]} {}`,
		`{"input":[{"type":"reasoning","status":"completed"}],"opaque":"` + string([]byte{0xff}) + `"}`,
		`[]`, `null`, `{"input":"keep"}`, `{"input":[]}`, `{"input":[} trailing`,
	}
	for i, fixture := range fixtures {
		t.Run(fmt.Sprint(i), func(t *testing.T) { checkPreforwardReplayParity(t, []byte(fixture)) })
	}
}

func TestPreforwardReasoningReplayPreservesRawHistory(t *testing.T) {
	body := preforwardSyntheticBody(1<<20, true, true)
	body = bytes.Replace(body, []byte(`"opaque":9007199254740993`), []byte(`"opaque" : 9007199254740993, "escaped":"\u0061"`), 1)
	original := bytes.Clone(body)
	before := parseRawJSONView(body)
	out, changed, err := normalizeOpenAIResponsesReasoningContentReplay(body)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, original, body)
	after := parseRawJSONView(out)
	require.Equal(t, before.Get("input.1").Raw, after.Get("input.1").Raw)
	require.Equal(t, before.Get("opaque").Raw, after.Get("opaque").Raw)
	require.Equal(t, before.Get("escaped").Raw, after.Get("escaped").Raw)
	require.Equal(t, "priority", after.Get("service_tier").String())
	require.Equal(t, "high", after.Get("reasoning.effort").String())
	require.Equal(t, "synthetic-opaque", after.Get("input.0.encrypted_content").String())
	require.False(t, after.Get("input.0.status").Exists())
	require.False(t, after.Get("input.0.content").Exists())
	checkPreforwardReplayParity(t, body)
}

func TestPreforwardReasoningReplayConcurrent(t *testing.T) {
	body := preforwardSyntheticBody(1<<20, false, true)
	original := bytes.Clone(body)
	results := make(chan []byte, 8)
	errors := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			out, _, err := normalizeOpenAIResponsesReasoningContentReplay(body)
			results <- out
			errors <- err
		})
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		require.NoError(t, err)
	}
	var first []byte
	for out := range results {
		if first == nil {
			first = out
		}
		require.Equal(t, first, out)
	}
	require.Equal(t, original, body)
}

func TestPreforwardReasoningReplayNestedFallback(t *testing.T) {
	for _, extension := range []string{
		`{"duplicate":1,"duplicate":2}`,
		`[{"a":1,"\u0061":2}]`,
		strings.Repeat(`[`, 65) + `0` + strings.Repeat(`]`, 65),
	} {
		body := []byte(`{"input":[{"type":"reasoning","status":"completed"},{"role":"user","content":"keep","vendor":` + extension + `}]}`)
		want, changed, err := preforwardReasoningReplayReference(body)
		require.NoError(t, err)
		require.True(t, changed)
		got, changed, err := normalizeOpenAIResponsesReasoningContentReplay(body)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, want, got, "ambiguous input must retain the previous canonical output")
	}
}

func FuzzPreforwardReasoningReplayParity(f *testing.F) {
	for _, seed := range []string{
		`{"input":[{"type":"reasoning","status":"completed","content":[1]}]}`,
		`{"input":[{"type":"reasoning","status":null}],"input":[]}`,
		`{"input":[{"type":"message","content":"keep"}]}`,
		`{"input":[{"type":"reasoning","content":[1],"content":[]}]} trailing`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 64<<10 {
			t.Skip()
		}
		checkPreforwardReplayParity(t, body)
	})
}
