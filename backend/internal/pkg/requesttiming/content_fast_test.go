package requesttiming

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/transportdiag"
	"github.com/stretchr/testify/require"
)

func TestTypedContentTimingKeepsToolReasoningAndTextSeparate(t *testing.T) {
	c := New(time.Now(), 0)
	ctx, tr := StartResponseAttempt(With(context.Background(), c), 1, 0, transportdiag.Route{Upstream: "websocket"})
	for _, bad := range []string{`{"type":"response.output_text.delta","delta":42}`, `{"type":"response.output_text.delta","delta":"x"`, `{"type":"response.completed","response":{"output":[{"type":"message","content":[{"text":"not a first delta"}]}]}}`} {
		Content(ctx, []byte(bad))
	}
	Content(ctx, []byte(`{"type":"response.function_call_arguments.delta","delta":"{}"}`))
	Content(ctx, []byte(`{"type":"response.reasoning_text.delta","delta":"reason"}`))
	Content(ctx, []byte(`{"type":"response.output_text.delta","delta":"visible"}`))
	tr.FinishResponseAttempt(nil, "completed")
	var got Snapshot
	c.WhenFinished(func(s Snapshot) { got = s })
	c.Finish(200, false)
	for _, event := range []string{"first_tool_content", "first_reasoning", "first_visible_text"} {
		require.Contains(t, got.Attempts[0].Events, event)
	}
	require.NotNil(t, DeriveContentObservation(got).ToolContentFirstMS)
	require.NotContains(t, got.Events, "first_semantic")
	require.NotContains(t, got.Events, "first_visible")
}

func BenchmarkContentTerminalTelemetry(b *testing.B) {
	data := []byte(`{"type":"response.completed","response":{"output":[{"content":[{"text":"` + strings.Repeat("x", 1<<20) + `"}]}]}}`)
	b.Run("typed_filter", func(b *testing.B) {
		c := New(time.Now(), 0)
		ctx := With(context.Background(), c)
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			Content(ctx, data)
		}
	})
	b.Run("prior_full_decode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			var event struct {
				Type  string `json:"type"`
				Delta string `json:"delta"`
				Text  string `json:"text"`
				Item  struct {
					Type    string `json:"type"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"item"`
			}
			_ = json.Unmarshal(data, &event)
		}
	})
}
