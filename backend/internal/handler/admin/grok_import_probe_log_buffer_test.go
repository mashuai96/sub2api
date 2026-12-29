//go:build unit

package admin

import (
	"bytes"
	"sync"
)

// grokProbeLogBuffer supports an asynchronous log writer and assertion reader.
type grokProbeLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *grokProbeLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *grokProbeLogBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

func (b *grokProbeLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
