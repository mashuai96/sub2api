package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const bootstrapDelegationText = `<codex_delegation><source_thread_id>fixture-thread</source_thread_id><input>continue the fixture task</input></codex_delegation>`

func bootstrapDelegationFixture(t *testing.T) string {
	t.Helper()
	text, err := json.Marshal(bootstrapDelegationText)
	require.NoError(t, err)
	return `{"type":"function_call_output","namespace":"codex_app","name":"send_message_to_thread","id":"fco_injected","output":` + string(text) + `}`
}

func bootstrapImageFixture() string {
	return `{ "type":"image_generation_call", "id":"ig_fixture", "status":"completed", "result":"Zml4dHVyZQ==", "revised_prompt":"synthetic fixture" }`
}

func bootstrapHistoryFixture(t *testing.T) []byte {
	t.Helper()
	return []byte(`{"type":"response.create","model":"gpt-5.1","stream":true,"input":[` +
		bootstrapDelegationFixture(t) + `,` + bootstrapImageFixture() + `,` +
		`{"type":"function_call","call_id":"call_original","name":"read_file","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"call_original","output":"original result"},` +
		`{"type":"message","role":"user","content":"continue"}]}`)
}

func TestCodexBootstrapCompletedNativeHistoryBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, item string
		accept     bool
	}{
		{"completed_image", bootstrapImageFixture(), true},
		{"completed_web", `{"type":"web_search_call","id":"ws_fixture","status":"completed"}`, true},
		{"completed_x_search", `{"type":"x_search_call","id":"xs_fixture","status":"completed"}`, true},
		{"search_missing_id", `{"type":"web_search_call","status":"completed"}`, false},
		{"search_in_progress", `{"type":"web_search_call","id":"ws_fixture","status":"in_progress"}`, false},
		{"search_bad_identity", `{"type":"web_search_call","id":"ws_fixture","status":"completed","call_id":42}`, false},
		{"file_search_missing_id", `{"type":"file_search_call","status":"completed"}`, false},
		{"tool_search_conflicting_alias", `{"type":"tool_search_call","id":"ts_fixture","tool_call_id":"call_real"}`, false},
		{"coexisting_alias", `{"type":"function_call_output","namespace":"agent","name":"browser_tabs","tool_call_id":"call_real","output":"<tabs/>"}`, false},
		{"coexisting_null_alias", `{"type":"function_call_output","namespace":"agent","name":"browser_tabs","tool_call_id":null,"output":"<tabs/>"}`, false},
		{"missing_id", `{"type":"image_generation_call","status":"completed","result":"fixture"}`, false},
		{"numeric_id", `{"type":"image_generation_call","id":123,"status":"completed","result":"fixture"}`, false},
		{"blank_id", `{"type":"image_generation_call","id":" ","status":"completed","result":"fixture"}`, false},
		{"in_progress", `{"type":"image_generation_call","id":"ig_fixture","status":"in_progress","result":"fixture"}`, false},
		{"failed", `{"type":"image_generation_call","id":"ig_fixture","status":"failed","result":"fixture"}`, false},
		{"missing_result", `{"type":"image_generation_call","id":"ig_fixture","status":"completed"}`, false},
		{"null_result", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":null}`, false},
		{"object_result", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":{}}`, false},
		{"blank_result", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":" "}`, false},
		{"numeric_call_id", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":"fixture","call_id":42}`, false},
		{"null_call_id", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":"fixture","call_id":null}`, false},
		{"blank_call_id", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":"fixture","call_id":""}`, false},
		{"alias_call_id", `{"type":"image_generation_call","id":"ig_fixture","status":"completed","result":"fixture","tool_call_id":"call_original"}`, false},
		{"unknown_builtin", `{"type":"unknown_call","id":"x_fixture","status":"completed","result":"fixture"}`, false},
		{"computer_call", `{"type":"computer_call","id":"cu_fixture","status":"completed"}`, false},
		{"duplicate_type", `{"type":"image_generation_call","type":"function_call_output","id":"ig_fixture","status":"completed","result":"fixture"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"input":[` + bootstrapDelegationFixture(t) + `,` + tc.item + `]}`)
			got, changed := NormalizeCodexBootstrapContext(body)
			require.Equal(t, tc.accept, changed)
			require.Equal(t, gjson.GetBytes(body, "input.1").Raw, gjson.GetBytes(got, "input.1").Raw)
			if !tc.accept {
				require.Equal(t, body, got)
			}
		})
	}
}

func TestCodexBootstrapNeverGuessesGenuineOutputIdentity(t *testing.T) {
	for name, field := range map[string]string{
		"missing": "", "empty": `,"call_id":""`, "blank": `,"call_id":"  "`,
		"null": `,"call_id":null`, "number": `,"call_id":42`, "bool": `,"call_id":true`,
		"array": `,"call_id":["call_original"]`, "object": `,"call_id":{"id":"call_original"}`,
		"unverified_alias": `,"tool_call_id":"call_original"`,
	} {
		for _, calls := range []int{0, 1, 2} {
			for _, previous := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/candidates_%d/previous_%t", name, calls, previous), func(t *testing.T) {
					items := []string{bootstrapDelegationFixture(t), bootstrapImageFixture()}
					for i := 0; i < calls; i++ {
						items = append(items, fmt.Sprintf(`{"type":"function_call","call_id":"call_original_%d","name":"exec","arguments":"{}"}`, i))
					}
					items = append(items, `{"type":"function_call_output","name":"exec","id":"fco_unrelated","output":"keep this genuine result"`+field+`}`)
					body := []byte(`{"input":[` + strings.Join(items, ",") + `]}`)
					if previous {
						var err error
						body, err = sjson.SetBytes(body, "previous_response_id", "resp_fixture")
						require.NoError(t, err)
					}
					got, changed := NormalizeCodexBootstrapContext(body)
					require.False(t, changed, "an available call or response pointer is not proof of result identity")
					require.Equal(t, body, got)
					require.True(t, ValidateFunctionCallOutputContextBytes(got).HasFunctionCallOutputMissingCallID)
					frame, err := NormalizeOpenAIWSBootstrapContext(body)
					require.NotNil(t, err)
					require.Contains(t, err.Error(), "call_id")
					require.Equal(t, body, frame, "do not drop outputs or synthesize an identity")
				})
			}
		}
	}
}

func TestCodexBootstrapExactOriginalPairAndLargeNativeResult(t *testing.T) {
	body, err := sjson.SetBytes(bootstrapHistoryFixture(t), "input.1.result", strings.Repeat("Zml4dHVyZQ==", 175000))
	require.NoError(t, err)
	got, changed := NormalizeCodexBootstrapContext(body)
	require.True(t, changed)
	require.Equal(t, bootstrapDelegationText, gjson.GetBytes(got, "input.0.content.0.text").String())
	for _, path := range []string{"input.1", "input.2", "input.3", "input.4"} {
		require.True(t, gjson.GetBytes(body, path).Raw == gjson.GetBytes(got, path).Raw, "untouched history must be byte-exact: %s", path)
	}
	require.False(t, gjson.GetBytes(got, "input.1.call_id").Exists())
	coverage := AnalyzeToolCallOutputContextCoverageBytes(got)
	require.True(t, coverage.ContextCoversAllCallIDs)
	frame, frameErr := NormalizeOpenAIWSBootstrapContext(body)
	require.Nil(t, frameErr)
	require.True(t, string(got) == string(frame))
	// The image ID cannot stand in for a genuine tool call's missing context.
	orphan := []byte(`{"input":[` + bootstrapImageFixture() + `,{"type":"function_call_output","call_id":"ig_fixture","output":"genuine result"}]}`)
	require.False(t, AnalyzeToolCallOutputContextCoverageBytes(orphan).ContextCoversAllCallIDs)
}

func TestCodexBootstrapMixedEnvelopesWithImage(t *testing.T) {
	body := []byte(`{"input":[` + bootstrapDelegationFixture(t) + `,` + bootstrapImageFixture() + `,{"type":"function_call_output","namespace":"codex_app","name":"automation_update","output":"<heartbeat><automation_id>fixture</automation_id></heartbeat>"}]}`)
	got, changed := NormalizeCodexBootstrapContext(body)
	require.True(t, changed)
	require.Equal(t, "user", gjson.GetBytes(got, "input.0.role").String())
	require.Equal(t, "user", gjson.GetBytes(got, "input.2.role").String())
	require.Equal(t, gjson.GetBytes(body, "input.1").Raw, gjson.GetBytes(got, "input.1").Raw)
}

func TestCodexBootstrapDoesNotAuthorizePreviousResponseOrRecoverCacheMiss(t *testing.T) {
	ctx := context.Background()
	svc := &OpenAIGatewayService{}
	require.NoError(t, svc.BindOpenAIHTTPResponseOwner(ctx, 7, "resp_known", 101, 201))
	for _, tc := range []struct {
		name, response   string
		group, user, key int64
		owned            bool
	}{
		{"authorized", "resp_known", 7, 101, 201, true},
		{"other_user_key", "resp_known", 7, 102, 202, false},
		{"other_group", "resp_known", 8, 101, 201, false},
		{"cache_miss", "resp_unknown", 7, 101, 201, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := sjson.SetBytes(bootstrapHistoryFixture(t), "previous_response_id", tc.response)
			require.NoError(t, err)
			got, changed := NormalizeCodexBootstrapContext(body)
			require.True(t, changed)
			require.Equal(t, tc.response, gjson.GetBytes(got, "previous_response_id").String())
			owned, err := svc.ValidateOpenAIHTTPResponseOwner(ctx, tc.group, gjson.GetBytes(got, "previous_response_id").String(), tc.user, tc.key)
			require.NoError(t, err)
			require.Equal(t, tc.owned, owned)
		})
	}
}

func TestCodexBootstrapWSDoesNotRewriteOtherFrames(t *testing.T) {
	for _, body := range []string{`{"type":"session.update","input":[` + bootstrapDelegationFixture(t) + `]}`, `{"type":"response.cancel"}`, `{"input":`} {
		got, err := NormalizeOpenAIWSBootstrapContext([]byte(body))
		require.Nil(t, err)
		require.Equal(t, body, string(got))
	}
}
