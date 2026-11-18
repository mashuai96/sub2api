//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
)

// All payloads, credentials and responses in these benchmarks are synthetic.
func preforwardSyntheticBody(size int, image, metadata bool) []byte {
	var body strings.Builder
	body.Grow(size + size/64)
	body.WriteString(`{"model":"gpt-5.4","stream":true,"store":false,"service_tier":"priority","reasoning":{"effort":"high"},"input":[{"type":"reasoning","encrypted_content":"synthetic-opaque","summary":[]`)
	if metadata {
		body.WriteString(`,"status":"completed","content":[{"type":"reasoning_text","text":"synthetic reasoning"}]`)
	}
	body.WriteString(`}`)
	if image {
		body.WriteString(`,{"role":"user","content":[{"type":"input_text","text":"Describe this synthetic attachment"},{"type":"input_image","image_url":"data:image/png;base64,`)
		body.WriteString(strings.Repeat("A", size))
		body.WriteString(`"}]}`)
	} else {
		for remaining := size; remaining > 0; {
			n := min(4096, remaining)
			body.WriteString(`,{"role":"user","content":[{"type":"input_text","text":"`)
			body.WriteString(strings.Repeat("a", n))
			body.WriteString(`"}]}`)
			remaining -= n
		}
	}
	body.WriteString(`],"opaque":9007199254740993}`)
	return []byte(body.String())
}

func BenchmarkPreForwardReasoningReplay(b *testing.B) {
	for _, size := range []int{1, 5, 20} {
		for _, image := range []bool{false, true} {
			for _, metadata := range []bool{false, true} {
				name := fmt.Sprintf("%dMiB/image=%t/metadata=%t", size, image, metadata)
				b.Run(name, func(b *testing.B) {
					body := preforwardSyntheticBody(size<<20, image, metadata)
					b.SetBytes(int64(len(body)))
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						out, changed, err := normalizeOpenAIResponsesReasoningContentReplay(body)
						if err != nil || changed != metadata {
							b.Fatalf("normalization failed: changed=%t err=%v", changed, err)
						}
						runtime.KeepAlive(out)
					}
				})
			}
		}
	}
}

// There is no socket or HTTP client: this drains the prepared body in memory.
type preforwardBenchmarkUpstream struct{ calls int }

func (u *preforwardBenchmarkUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	if _, err := io.Copy(io.Discard, req.Body); err != nil {
		return nil, err
	}
	_ = req.Body.Close()
	const response = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_synthetic\",\"model\":\"gpt-5.4\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
}

func (u *preforwardBenchmarkUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func BenchmarkPreForwardNativeHTTP(b *testing.B) {
	gin.SetMode(gin.TestMode)
	for _, size := range []int{1, 5, 20} {
		for _, image := range []bool{false, true} {
			for _, metadata := range []bool{false, true} {
				name := fmt.Sprintf("%dMiB/image=%t/metadata=%t", size, image, metadata)
				b.Run(name, func(b *testing.B) {
					body := preforwardSyntheticBody(size<<20, image, metadata)
					upstream := &preforwardBenchmarkUpstream{}
					svc := newOpenAIImageGenerationControlTestService(nil)
					svc.httpUpstream = upstream
					account := newOpenAIImageGenerationControlTestAccount()
					b.SetBytes(int64(len(body)))
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						c, _ := newOpenAIImageGenerationControlTestContext(true, "synthetic-benchmark")
						result, err := svc.Forward(context.Background(), c, account, body)
						if err != nil || result == nil || upstream.calls != i+1 {
							b.Fatalf("native HTTP preparation failed: calls=%d err=%v", upstream.calls, err)
						}
					}
				})
			}
		}
	}
}

func BenchmarkPreForwardTraceOverhead(b *testing.B) {
	gin.SetMode(gin.TestMode)
	for _, enabled := range []bool{false, true} {
		b.Run(fmt.Sprintf("enabled=%t", enabled), func(b *testing.B) {
			body := preforwardSyntheticBody(1024, false, true)
			upstream := &preforwardBenchmarkUpstream{}
			svc := newOpenAIImageGenerationControlTestService(nil)
			svc.httpUpstream = upstream
			account := newOpenAIImageGenerationControlTestAccount()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ctx := context.Background()
				var collector *requesttiming.Collector
				if enabled {
					collector = requesttiming.New(time.Now(), int64(len(body)))
					ctx = requesttiming.With(ctx, collector)
				}
				c, _ := newOpenAIImageGenerationControlTestContext(true, "synthetic-benchmark")
				c.Request = c.Request.WithContext(ctx)
				result, err := svc.Forward(ctx, c, account, body)
				if err != nil || result == nil {
					b.Fatal(err)
				}
				if collector != nil {
					collector.Finish(http.StatusOK, false)
				}
			}
		})
	}
}
