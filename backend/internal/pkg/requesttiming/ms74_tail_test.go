//go:build unit

package requesttiming

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestMS74Tail(t *testing.T) {
	c := New(time.Now(), 900000)
	ctx := With(context.Background(), c)
	Correlate(ctx, "req_private", "private-gateway")
	for _, typ := range []string{"response.created", "response.output_text.delta", "response.function_call_arguments.delta", "response.output_item.done", "response.completed"} {
		raw := []byte(`{"type":"` + typ + `","delta":"text","response":{"tools":["` + strings.Repeat("q", 71000) + `"],"usage":{},"output":[]}}`)
		Content(ctx, raw, typ)
	}
	Output(ctx, true, true, "completed")
	TerminalFlushed(ctx, "response.completed")
	c.Written(time.Now(), 4, errors.New("disconnected"), false)
	state, failed := DeliveryState(ctx)
	require.True(t, failed)
	require.Contains(t, state, "failed")
	c.Finish(200, false)
	c.WhenFinished(func(s Snapshot) {
		require.Positive(t, s.StreamTail.CatalogCopies)
		require.Greater(t, s.StreamTail.TerminalBytes, 65536)
		require.Contains(t, s.Events, "last_text")
		require.Contains(t, s.Events, "last_tool")
		require.Contains(t, s.Events, "last_item_done")
		b, _ := json.Marshal(s)
		require.NotContains(t, string(b), "private")
		require.NotContains(t, string(b), strings.Repeat("q", 40))
	})
}
