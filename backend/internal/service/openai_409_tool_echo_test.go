//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAI409ToolEcho(t *testing.T) {
	const call = `{"type":"custom_tool_call","name":"patch","call_id":"private-call","input":"private-input"}`
	const result = `{"type":"custom_tool_call_output","call_id":"private-call","output":"private-output"}`
	const echo = `{"type":"custom_tool_call_output","call_id":"private-call","name":"patch","output":"private-output","status":"completed"}`
	const prefix = `{"type":"response.create","model":"gpt-6.3-astra","input":[{"role":"user","content":"task"},`
	const suffix = `,{"role":"user","content":"continue"}],"metadata":{"n":9007199254740993}}`
	raw := prefix + call + `,` + result + " , \n" + echo + suffix
	want := prefix + call + `,` + result + suffix
	ctx, next := NormalizeOpenAIToolEcho(context.Background(), []byte(raw))
	require.Equal(t, want, string(next))
	shape := ctx.Value(toolEchoContextKey{}).(toolEchoShape)
	require.Equal(t, 1, shape.Removed)
	require.Equal(t, 2, shape.First)
	require.Equal(t, 3, shape.Second)
	log, err := json.Marshal(shape)
	require.NoError(t, err)
	require.NotContains(t, string(log), "private-")
	ws, closeErr := NormalizeOpenAIWSBootstrapContext([]byte(raw))
	require.Nil(t, closeErr)
	require.JSONEq(t, want, string(ws))
	for _, n := range []int{2, 6} {
		group := strings.Replace(raw, echo, strings.Repeat(echo+",", n-1)+echo, 1)
		clean, diag := inspectToolEcho([]byte(group), true)
		require.Equal(t, want, string(clean))
		require.Equal(t, n, diag.Removed)
	}
	again, _ := inspectToolEcho(next, true)
	require.Equal(t, next, again)
	for label, input := range map[string]string{
		"changed result":     strings.Replace(raw, `"output":"private-output","status"`, `"output":"failed","status"`, 1),
		"wrong name":         strings.Replace(raw, `"name":"patch","output"`, `"name":"other","output"`, 1),
		"missing call":       strings.Replace(raw, call+`,`, "", 1),
		"reissued identity":  strings.Replace(raw, call, call+`,`+call, 1),
		"cross turn":         strings.Replace(raw, result, result+`,{"role":"user","content":"different task"}`, 1),
		"partial":            strings.Replace(raw, "completed", "in_progress", 1),
		"unverified parent":  strings.Replace(raw, `"metadata":`, `"previous_response_id":"resp_prior","metadata":`, 1),
		"ambiguous envelope": strings.Replace(raw, `"input":[`, `"input":[],"input":[`, 1),
		"opaque":             strings.Replace(raw, `"input":"private-input"`, `"encrypted_content":"opaque","input":"private-input"`, 1),
		"fragment":           strings.Replace(raw, `"status":"completed"`, `"part_index":1,"status":"completed"`, 1),
		"later conflict":     strings.Replace(raw, echo, echo+`,`+strings.Replace(echo, "private-output", "changed", 1), 1),
	} {
		t.Run(label, func(t *testing.T) {
			got, d := inspectToolEcho([]byte(input), true)
			require.Equal(t, input, string(got))
			require.Zero(t, d.Removed)
			if label == "changed result" {
				require.Equal(t, 1, d.Different)
			}
		})
	}
}

func TestOpenAI409DiscoveryArgumentReplay(t *testing.T) {
	const start = `{"type":"tool_search_call","call_id":"search-1","execution":"client","arguments":`
	const args = `{"query":"inspect","n":9007199254740993}`
	digest := func(raw string) string {
		fp, ok := openAIToolFingerprint(gjson.Parse(start + raw + `}`))
		require.True(t, ok)
		return fp
	}
	wrap := func(s string) string {
		raw, err := json.Marshal(s)
		require.NoError(t, err)
		return string(raw)
	}
	expected := digest(args)
	require.Equal(t, expected, digest(wrap(`{"n":9007199254740993,"query":"inspect"}`)))
	require.NotEqual(t, expected, digest(wrap(`{"n":9007199254740992,"query":"inspect"}`)))
	require.NotEqual(t, expected, digest(wrap(`{"query":"other","n":9007199254740993}`)))
	for _, bad := range []string{`null`, `[]`, `{"k":1,"k":2}`, `{} {}`, `{"nested":{"encrypted_content":"opaque"}}`, wrap(args)} {
		_, ok := openAIToolFingerprint(gjson.Parse(start + wrap(bad) + `}`))
		require.False(t, ok, bad)
	}
	_, ok := openAIToolFingerprint(gjson.Parse(start + args + `,"arguments":{}}`))
	require.False(t, ok)
}

func TestOpenAIToolProvenanceTerminalAtCapacity(t *testing.T) {
	for _, n := range []int{64, 65} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{}, settingService: NewSettingService(&codexPolicyMigrationRepoStub{values: map[string]string{SettingKeyOpenAI409OmitEncryptedHistoryEnabled: "true"}}, nil)}
			manager, c, a := issue715WSManager(t, svc, context.Background())
			SetOpenAIWSRecoveryPrincipal(c, 715, 715)
			defer manager.abort()
			require.NoError(t, issue715WSBegin(t, manager, a, `{"model":"gpt-6-astra","input":[]}`, "ctx_pool"))
			output := []string{gjson.Get(issue715OpaqueBody, "input.0").Raw}
			for i := 0; i < n; i++ {
				call := fmt.Sprintf(`{"type":"function_call","name":"fixture","call_id":"c%d","arguments":"{}"}`, i)
				output = append(output, call)
				require.NoError(t, manager.write([]byte(`{"type":"response.output_item.done","item":`+call+`}`), func() error { return nil }))
			}
			require.NoError(t, manager.write([]byte(`{"type":"response.completed","response":{"id":"resp_batch","status":"completed","output":[`+strings.Join(output, ",")+`]}}`), func() error { return nil }))
			for _, id := range []string{"c0", "c63"} {
				raw, err := svc.toolProofGet(context.Background(), manager.request.toolKey(id))
				require.NoError(t, err)
				if n == 64 {
					require.True(t, json.Valid([]byte(raw)))
				} else {
					require.Equal(t, "failed", raw)
				}
			}
		})
	}
}
