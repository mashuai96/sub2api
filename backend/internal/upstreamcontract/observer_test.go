package upstreamcontract

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestObserverProtocolTerminalsAcrossChunks(t *testing.T) {
	for _, body := range []string{`{"stop_reason":"refusal","stop_details":{"type":"refusal"}}`, `{"choices":[{"finish_reason":"content_filter"}]}`, `{"status":"incomplete","incomplete_details":{"reason":"content_filter"}}`} {
		t.Run(body, func(t *testing.T) {
			for _, stream := range []bool{false, true} {
				o := NewObserver(stream)
				raw := body
				if stream {
					raw = "event: terminal\r\ndata: " + body + "\r\n\r\n"
				}
				for i := range []byte(raw) {
					o.Feed([]byte(raw[i : i+1]))
				}
				require.Equal(t, map[string]string{"refusal": "content_filter"}, o.Finish(nil))
			}
		})
	}
}
func TestObserverReasonAndProbeTrailers(t *testing.T) {
	o := NewObserver(true)
	o.Feed([]byte(": heartbeat\n\ndata: {\"error\":{\"reason\":\"conversation_context_error\"}}\n\n"))
	require.Equal(t, "conversation_context_error", o.Finish(nil)["rejection"])
	o = NewObserver(false)
	o.Feed([]byte(`{"content":[{"text":"fixed synthetic response"}],"stop_reason":"end_turn"}`))
	h := make(http.Header)
	h.Set(http.TrailerPrefix+"X-Sub2-Probe-Guard", "1")
	require.Equal(t, map[string]string{"probe": "probe_guard"}, o.Finish(h))
}
func TestObserverDoesNotTreatUserTextOrPartialFramesAsEvents(t *testing.T) {
	for _, raw := range []string{`{"content":[{"text":"content_blocked refusal hi ping test"}]}`, `{"error":{"reason":""}}`, `{"error":{"reason":22}}`, `{"error":{"reason":"x\nAuthorization: secret"}}`} {
		o := NewObserver(false)
		o.Feed([]byte(raw))
		require.Empty(t, o.Finish(nil))
	}
	o := NewObserver(true)
	o.Feed([]byte("data: {\"delta\":{\"stop_reason\":\"refusal\"}}\n"))
	require.Empty(t, o.Finish(nil))
}
func TestObserverBoundedMemoryAndRecoveryAfterLargeFrame(t *testing.T) {
	o := NewObserver(true)
	o.Feed([]byte("data: " + strings.Repeat("x", MaxFrameBytes*2) + "\n\n"))
	o.Feed([]byte("data: {\"choices\":[{\"finish_reason\":\"content_filter\"}]}\n\n"))
	require.Equal(t, "content_filter", o.Finish(nil)["refusal"])
	require.EqualValues(t, 1, o.Skipped())
	o = NewObserver(false)
	o.Feed([]byte(fmt.Sprintf(`{"body":%q}`, strings.Repeat("x", MaxFrameBytes*2))))
	require.Empty(t, o.Finish(nil))
	require.EqualValues(t, 1, o.Skipped())
}

func TestObserverNativeRefusalTerminals(t *testing.T) {
	for _, body := range []string{
		`{"choices":[{"message":{"role":"assistant","refusal":"fixture refusal"},"finish_reason":"stop"}]}`,
		`{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"fixture refusal"}]}]}`,
	} {
		o := NewObserver(false)
		o.Feed([]byte(body))
		require.Equal(t, "refusal", o.Finish(nil)["refusal"])
	}
	for _, body := range []string{
		`{"type":"response.refusal.done","refusal":"fixture refusal"}`,
		`{"type":"response.completed","response":{"output":[{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"fixture refusal"}]}]}}`,
	} {
		o := NewObserver(true)
		o.Feed([]byte("data: " + body + "\n\n"))
		require.Equal(t, "refusal", o.Finish(nil)["refusal"])
	}
	for _, finishMatchingChoice := range []bool{false, true} {
		o := NewObserver(true)
		o.Feed([]byte("data: {\"choices\":[{\"index\":1,\"delta\":{\"refusal\":\"fixture\"}}]}\n\n"))
		o.Feed([]byte("data: {\"choices\":[{\"index\":0,\"finish_reason\":\"stop\"}]}\n\n"))
		if finishMatchingChoice {
			o.Feed([]byte("data: {\"choices\":[{\"index\":1,\"finish_reason\":\"stop\"}]}\n\n"))
		}
		require.Equal(t, finishMatchingChoice, o.Finish(nil)["refusal"] == "refusal")
	}
}
