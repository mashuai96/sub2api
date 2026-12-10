package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const upstreamReasonRejection GatewayFailureReason = "upstream_reason_rejection"

// A structured rejection belongs to this request, not to the credential. A
// later retry of audit_unavailable remains the caller's decision; it does not
// authorize an automatic replay, identity rotation, or a new local penalty.
func upstreamReasonFailure(status int, headers http.Header, body []byte) *UpstreamFailoverError {
	v := structuredUpstreamError(body)
	reason := v.Get("reason")
	if reason.Type != gjson.String || !validUpstreamReason(reason.String()) {
		return nil
	}
	r := reason.String()
	expected := 0
	switch r {
	case "content_blocked", "content_blacklisted", "probe_blocked", "cc_only_endpoint":
		expected = 403
	case "conversation_blocked", "conversation_context_error", "cc_attribution_missing", "cc_request_modified", "cc_not_claude_code":
		expected = 400
	case "audit_unavailable":
		expected = 503
	}
	if status == 0 || status == http.StatusOK {
		status = expected
		if status == 0 {
			for _, path := range openAIStreamErrorStatusPaths {
				n := gjson.GetBytes(body, path)
				if n.Type == gjson.Number && n.Float() == float64(n.Int()) && (n.Int() == 400 || n.Int() == 403 || n.Int() == 503) {
					status = int(n.Int())
					break
				}
			}
		}
	}
	// Authentication and quota errors must retain their existing interpretation.
	if status != 400 && status != 403 && status != 503 {
		return nil
	}
	message := sanitizeUpstreamErrorMessage(v.Get("message").String())
	if message == "" {
		message = "Upstream rejected this request. Review the error reason before retrying."
	}
	code := v.Get("code").String()
	if !validUpstreamReason(code) {
		code = r
	}
	f := &UpstreamFailoverError{StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: body,
		Reason: upstreamReasonRejection, ClientStatusCode: status, ClientErrorCode: code, ClientMessage: message,
		Scope: GatewayFailureScopeRequest, NextAccountAction: NextAccountStop,
		RequestScopedTransient: true, SuppressAccountHealth: true, RecoveryReplayDenied: true}
	if f.ResponseHeaders == nil {
		f.ResponseHeaders = make(http.Header)
	}
	if status == 503 {
		applyACXRetryHint(f, v)
		if f.ResponseHeaders.Get("Retry-After") == "" {
			f.ResponseHeaders.Set("Retry-After", "30")
		}
	}
	if status != 503 {
		f.ResponseHeaders.Set("X-Should-Retry", "false")
	}
	return f
}

func validUpstreamReason(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

type upstreamReasonReplayBody struct {
	io.Reader
	io.Closer
}
type upstreamReasonReadError struct{ err error }

func (r *upstreamReasonReadError) Read([]byte) (int, error) { return 0, r.err }

// Peek only bounded error bodies and restore them for all existing non-matches.
// This runs before compatibility rectification, retry and account-health rules.
func peekUpstreamReasonFailure(resp *http.Response) *UpstreamFailoverError {
	if resp == nil || resp.Body == nil || (resp.StatusCode != 400 && resp.StatusCode != 403 && resp.StatusCode != 503) {
		return nil
	}
	original := resp.Body
	body, err := io.ReadAll(io.LimitReader(original, (256<<10)+1))
	rest := io.Reader(original)
	if err != nil {
		rest = &upstreamReasonReadError{err}
	}
	resp.Body = &upstreamReasonReplayBody{Reader: io.MultiReader(bytes.NewReader(body), rest), Closer: original}
	if err != nil || len(body) > 256<<10 {
		return nil
	}
	return upstreamReasonFailure(resp.StatusCode, resp.Header, body)
}

// WriteUpstreamReasonFailure emits the same reason/code/message on all three
// public APIs, including an error event after a queue heartbeat committed 200.
func WriteUpstreamReasonFailure(c *gin.Context, f *UpstreamFailoverError, protocol string, stream bool) bool {
	if f == nil || f.Reason != upstreamReasonRejection {
		return false
	}
	if c == nil || c.Writer == nil {
		return true
	}
	status, code, message, _ := f.ACXRecoveryClientResponse()
	payload := gin.H{"error": classifiedErrorEnvelope(f, c)}
	if protocol == "messages" {
		payload["type"] = "error"
	}
	setOpsUpstreamError(c, status, message, "")
	if !c.Writer.Written() && !stream {
		for _, k := range []string{"Retry-After", "X-Should-Retry"} {
			if v := f.ResponseHeaders.Get(k); v != "" {
				c.Header(k, v)
			}
		}
		MarkResponseCommitted(c)
		c.JSON(status, payload)
		return true
	}
	MarkOpsStreamFailure(c, classifiedUpstreamErrorType(status), code, message, status)
	MarkResponseCommitted(c)
	payload["type"] = "error"
	data, _ := json.Marshal(payload)
	frame := "data: " + string(data) + "\n\n"
	if protocol != "chat" {
		frame = "event: error\n" + frame
	}
	if protocol == "chat" {
		frame += "data: [DONE]\n\n"
	}
	if !c.Writer.Written() {
		c.Header("Content-Type", "text/event-stream")
	}
	if _, err := io.WriteString(c.Writer, frame); err != nil {
		_ = c.Error(err)
	} else if err := FlushGatewayResponse(c.Writer); err != nil {
		_ = c.Error(err)
	}
	return true
}

// Public probes return a normal zero-usage response. Headers and trailers are
// authoritative; matching a sentence in user/model text is never sufficient.
func IsUpstreamProbeGuard(h http.Header) bool {
	return strings.TrimSpace(h.Get("X-Sub2-Probe-Guard")) != ""
}

// net/http fills Trailer while reading EOF. A cancelled asynchronous scanner may
// still be reading when the forwarder returns, so observe a synchronized copy
// made by that reader, never the transport's mutable map from the return path.
type upstreamProbeBody struct {
	io.ReadCloser
	trailer  http.Header
	mu       sync.Mutex
	observed http.Header
}

func (b *upstreamProbeBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		observed := make(http.Header)
		for _, k := range []string{"X-Sub2-Probe-Guard", "X-Sub2-Probe-Rule"} {
			if v := b.trailer.Get(k); v != "" {
				observed.Set(k, v)
			}
		}
		b.mu.Lock()
		b.observed = observed
		b.mu.Unlock()
	}
	return n, err
}

func (b *upstreamProbeBody) trailers() http.Header {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.observed.Clone()
}

func beginUpstreamProbeObservation(c *gin.Context, resp *http.Response) func() {
	if c == nil || resp == nil {
		return func() {}
	}
	if resp.Header == nil {
		resp.Header = make(http.Header)
	}
	var body *upstreamProbeBody
	if _, offered := resp.Trailer["X-Sub2-Probe-Guard"]; offered && resp.Body != nil {
		body, _ = resp.Body.(*upstreamProbeBody)
		if body == nil {
			body = &upstreamProbeBody{ReadCloser: resp.Body, trailer: resp.Trailer}
			resp.Body = body
		}
	}
	keys := []string{"X-Sub2-Probe-Guard", "X-Sub2-Probe-Rule"}
	for _, k := range keys {
		if v := resp.Header.Get(k); v != "" {
			c.Header(k, v)
		}
		// Declare only trailers offered by the upstream transport.
		if _, ok := resp.Trailer[k]; ok && !c.Writer.Written() {
			declared := false
			for _, line := range c.Writer.Header().Values("Trailer") {
				for _, name := range strings.Split(line, ",") {
					if strings.EqualFold(strings.TrimSpace(name), k) {
						declared = true
					}
				}
			}
			if !declared {
				c.Writer.Header().Add("Trailer", k)
			}
		}
	}
	return func() {
		trailers := http.Header(nil)
		if body != nil {
			trailers = body.trailers()
		} else if resp.Body == nil {
			trailers = resp.Trailer
		}
		for _, k := range keys {
			if v := trailers.Get(k); v != "" {
				resp.Header.Set(k, v)
				if c.Writer.Written() {
					c.Writer.Header().Set(http.TrailerPrefix+k, v)
				} else {
					c.Header(k, v)
				}
			}
		}
	}
}

func upstreamReasonTerminalError(f *UpstreamFailoverError) error {
	return &openAIClassifiedTerminalError{message: fmt.Sprintf("upstream rejection: %s", structuredUpstreamError(f.ResponseBody).Get("reason").String())}
}
