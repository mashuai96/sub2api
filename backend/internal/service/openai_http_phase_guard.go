package service

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

type openAIHTTPBudgetKey struct{}

const acxAdmissionStartKey = "sub_acx_responses_admission_start"

// Count user and route waits against v1 startup, never the lifetime of a
// streaming response, and never another provider's request budget.
func MarkACXAdmissionStart(c *gin.Context, started time.Time) {
	if c == nil || started.IsZero() {
		return
	}
	if _, ok := c.Get(acxAdmissionStartKey); !ok {
		c.Set(acxAdmissionStartKey, started)
	}
}

const openAIHTTPBudgetGinKey = "openai_http_phase_budget"

// This state belongs to the inbound request, not to a selected account. All
// Forward calls on the same Gin context therefore consume the same deadlines.
type openAIHTTPBudget struct {
	mu                sync.Mutex
	started           time.Time
	preOutputLimit    time.Duration
	uploadDeadline    time.Time
	startupDeadline   time.Time
	admissionDeadline time.Time
	wireDeadline      time.Time // fixed first-dispatch deadline; residual hints only shorten the local guard
	callerDeadline    time.Time
	media             bool
	progress          chan struct{}
	progressOnce      sync.Once
}

func (s *OpenAIGatewayService) withOpenAIHTTPBudget(ctx context.Context, c *gin.Context, bodies ...[]byte) context.Context {
	if budget, ok := ctx.Value(openAIHTTPBudgetKey{}).(*openAIHTTPBudget); ok && budget != nil {
		return ctx
	}
	var budget *openAIHTTPBudget
	if c != nil {
		if value, ok := c.Get(openAIHTTPBudgetGinKey); ok {
			budget, _ = value.(*openAIHTTPBudget)
		}
	}
	if budget == nil {
		budget = &openAIHTTPBudget{started: time.Now(), progress: make(chan struct{})}
		budget.media = OpenAIImagesEndpointFromContext(ctx) || OpenAIImageGenerationIntentFromContext(ctx) || isOpenAIImagesSelfBuiltRequest(ctx) || HTTPUpstreamResponseHeaderTimeoutFromContext(ctx) > 0
		if !budget.media && len(bodies) > 0 {
			// Passive image_gen namespace declarations are not image-generation work.
			budget.media = IsExplicitImageGenerationIntent(openAIResponsesEndpoint, "", bodies[0])
		}
		if !budget.media {
			budget.startupDeadline = budget.started.Add(openAIStartupRecoveryLimit)
		}
		if deadline, ok := ctx.Deadline(); ok {
			budget.callerDeadline = deadline
			if !budget.media && deadline.Before(budget.startupDeadline) {
				budget.startupDeadline = deadline
			}
		}
		if s != nil && s.cfg != nil {
			budget.preOutputLimit = time.Duration(s.cfg.Gateway.OpenAIPreOutputBudgetSeconds) * time.Second
			if seconds := s.cfg.Gateway.OpenAIResponseHeaderTimeout; seconds > 0 && !budget.media {
				deadline := budget.started.Add(time.Duration(seconds) * time.Second)
				if deadline.Before(budget.startupDeadline) {
					budget.startupDeadline = deadline
				}
			}
		}
		if c != nil {
			if c.Request != nil && !budget.media {
				budget.startupDeadline = incomingACXDeadline(c.Request.Header, budget.startupDeadline)
				if start := c.GetTime(acxAdmissionStartKey); !start.IsZero() && !start.After(budget.started) {
					budget.admissionDeadline = start.Add(openAIStartupRecoveryLimit)
				}
			}
			c.Set(openAIHTTPBudgetGinKey, budget)
		}
		budget.wireDeadline = budget.startupDeadline
	}
	return context.WithValue(ctx, openAIHTTPBudgetKey{}, budget)
}

func observeOpenAIHTTPProgress(ctx context.Context) {
	if budget, ok := ctx.Value(openAIHTTPBudgetKey{}).(*openAIHTTPBudget); ok && budget != nil {
		budget.progressOnce.Do(func() { close(budget.progress) })
	}
}

func (s *OpenAIGatewayService) openAIUploadTimeout(account *Account) time.Duration {
	seconds := 0
	if s != nil && s.cfg != nil {
		seconds = s.cfg.Gateway.OpenAIUploadTimeoutSeconds
	}
	if account != nil {
		// An explicit zero disables the global upload limit for this account.
		switch value := account.Extra["openai_upload_timeout_seconds"].(type) {
		case float64:
			if value >= 0 && value <= 1800 && value == float64(int(value)) {
				seconds = int(value)
			}
		case int:
			if value >= 0 && value <= 1800 {
				seconds = value
			}
		}
	}
	return time.Duration(seconds) * time.Second
}

type openAIHTTPPhaseTimeout struct {
	phase string
	cause error
}

func (e *openAIHTTPPhaseTimeout) Error() string {
	if e.phase == "response_header_timeout" {
		return "OpenAI upstream response header timeout; request may still complete upstream; automatic replay disabled"
	}
	return "OpenAI upstream " + e.phase + " deadline exceeded"
}
func (e *openAIHTTPPhaseTimeout) Unwrap() error {
	if e.cause != nil {
		return e.cause
	}
	return context.DeadlineExceeded
}

// ResponseHeaderTimeout starts after upload. A timeout at that point cannot
// prove upstream stopped executing. Track writes without adding another timer,
// and reuse the terminal phase-error path across every HTTP gateway adapter.
// The transport's explicit header-timeout diagnostic is also a veto when a
// custom transport does not emit standard trace callbacks.
func guardOpenAIResponseHeaderTimeout(req *http.Request, account *Account) (*http.Request, func(*http.Response, error) error) {
	if account == nil || account.Platform != PlatformOpenAI {
		return req, func(_ *http.Response, err error) error { return err }
	}
	var submitted atomic.Bool
	var connecting atomic.Bool
	trace := &httptrace.ClientTrace{
		GetConn:          func(string) { connecting.Store(true) },
		GotConn:          func(httptrace.GotConnInfo) { submitted.Store(true) },
		WroteHeaderField: func(string, []string) { submitted.Store(true) },
		WroteHeaders:     func() { submitted.Store(true) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				submitted.Store(true)
			}
		},
	}
	req = req.Clone(httptrace.WithClientTrace(req.Context(), trace))
	return req, func(resp *http.Response, err error) error {
		var phaseErr *openAIHTTPPhaseTimeout
		if err == nil || resp != nil || errors.As(err, &phaseErr) || errors.Is(err, context.Canceled) {
			return err
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() &&
			(submitted.Load() || strings.Contains(err.Error(), "timeout awaiting response headers")) {
			return &openAIHTTPPhaseTimeout{phase: "response_header_timeout", cause: err}
		}
		if submitted.Load() || !connecting.Load() {
			var dns *net.DNSError
			if !submitted.Load() && errors.As(err, &dns) {
				return err
			}
			if IsOpenAITurnAdmissionError(err) || IsOpenAIRPMError(err) {
				return err
			}
			var local *openAIHTTPNotDispatchedError
			if errors.As(err, &local) || errors.Is(err, ErrCodexTicketResponseRejected) {
				return err
			}
			var plugin *PluginTransportError
			if errors.As(err, &plugin) && !plugin.RequestSent {
				return err
			}
			return &openAIHTTPExecutionUnknown{cause: err}
		}
		return err
	}
}

type openAIHTTPPhaseGuard struct {
	ctx         context.Context
	cancel      context.CancelCauseFunc
	uploaded    chan struct{}
	headers     chan struct{}
	stop        chan struct{}
	done        chan struct{}
	uploadOnce  sync.Once
	headersOnce sync.Once
	stopOnce    sync.Once
}

// The guard is installed after upstream cancellation detachment, immediately
// around the actual egress path. It also covers physical TLS/proxy retries.
func (s *OpenAIGatewayService) guardOpenAIHTTPRequest(req *http.Request, account *Account) (*http.Request, *openAIHTTPPhaseGuard) {
	budget, _ := req.Context().Value(openAIHTTPBudgetKey{}).(*openAIHTTPBudget)
	if budget == nil || account == nil || account.Platform != PlatformOpenAI || isControlledExperiment(req.Context()) {
		return applyOpenAIRecoveryHeaders(req, account, time.Time{}), nil
	}
	uploadLimit := s.openAIUploadTimeout(account)
	budget.mu.Lock()
	if uploadLimit > 0 {
		candidate := time.Now().Add(uploadLimit)
		if budget.uploadDeadline.IsZero() || candidate.Before(budget.uploadDeadline) {
			budget.uploadDeadline = candidate
		}
	}
	uploadDeadline := budget.uploadDeadline
	startupDeadline := budget.startupDeadline
	wireDeadline := budget.wireDeadline
	budget.mu.Unlock()
	var origins []string
	if s != nil && s.cfg != nil {
		origins = s.cfg.Gateway.ACXRecoveryOrigins
	}
	req = applyOpenAIRecoveryHeaders(req, account, wireDeadline, origins...)
	if limit := budget.admissionDeadline; !limit.IsZero() && limit.Before(wireDeadline) && s.acxRecoveryRequest(account, req) {
		if limit.Before(startupDeadline) {
			startupDeadline = limit
		}
		req.Header.Set(acxRecoveryDeadlineHeader, strconv.FormatInt(limit.UnixMilli(), 10))
	}
	if uploadLimit <= 0 {
		uploadDeadline = time.Time{}
	}
	var totalDeadline time.Time
	if budget.preOutputLimit > 0 {
		select {
		case <-budget.progress:
		default:
			totalDeadline = budget.started.Add(budget.preOutputLimit)
		}
	}
	if uploadDeadline.IsZero() && totalDeadline.IsZero() && startupDeadline.IsZero() && budget.callerDeadline.IsZero() {
		return req, nil
	}
	base := req.Context()
	deadlineCancel := func() {}
	if !budget.callerDeadline.IsZero() {
		// Client disconnect detachment must not erase an explicit caller deadline.
		base, deadlineCancel = context.WithDeadline(base, budget.callerDeadline)
	}
	ctx, cancelCause := context.WithCancelCause(base)
	cancel := func(err error) { cancelCause(err); deadlineCancel() }
	g := &openAIHTTPPhaseGuard{ctx: ctx, cancel: cancel, uploaded: make(chan struct{}), headers: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	// Reject an already expired budget before another upstream submission.
	if (!uploadDeadline.IsZero() && !time.Now().Before(uploadDeadline)) || (!totalDeadline.IsZero() && !time.Now().Before(totalDeadline)) {
		phase := "pre_output_budget"
		if !uploadDeadline.IsZero() && !time.Now().Before(uploadDeadline) {
			phase = "upload_timeout"
		}
		cancel(&openAIHTTPPhaseTimeout{phase: phase})
	}
	if !startupDeadline.IsZero() && !time.Now().Before(startupDeadline) {
		cancel(&openAIHTTPPhaseTimeout{phase: "recovery_deadline_exhausted"})
	}
	trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil {
			g.uploadComplete()
		}
	}}
	go g.watch(uploadDeadline, totalDeadline, startupDeadline, budget.progress)
	return req.Clone(httptrace.WithClientTrace(ctx, trace)), g
}

func (g *openAIHTTPPhaseGuard) uploadComplete() { g.uploadOnce.Do(func() { close(g.uploaded) }) }

func (g *openAIHTTPPhaseGuard) watch(uploadDeadline, totalDeadline, startupDeadline time.Time, progress <-chan struct{}) {
	defer close(g.done)
	newTimer := func(deadline time.Time) (*time.Timer, <-chan time.Time) {
		if deadline.IsZero() {
			return nil, nil
		}
		timer := time.NewTimer(time.Until(deadline))
		return timer, timer.C
	}
	uploadTimer, uploadCh := newTimer(uploadDeadline)
	totalTimer, totalCh := newTimer(totalDeadline)
	startupTimer, startupCh := newTimer(startupDeadline)
	if startupTimer != nil {
		defer startupTimer.Stop()
	}
	if uploadTimer != nil {
		defer uploadTimer.Stop()
	}
	if totalTimer != nil {
		defer totalTimer.Stop()
	}
	uploaded := g.uploaded
	headers := g.headers
	for uploadCh != nil || totalCh != nil || startupCh != nil {
		select {
		case <-g.stop:
			return
		case <-g.ctx.Done():
			return
		case <-headers:
			if startupTimer != nil {
				startupTimer.Stop()
			}
			startupCh, headers = nil, nil
		case <-startupCh:
			select {
			case <-g.headers:
				startupCh, headers = nil, nil
				continue
			default:
			}
			g.cancel(&openAIHTTPPhaseTimeout{phase: "recovery_deadline_exhausted"})
			return
		case <-uploaded:
			if uploadTimer != nil {
				uploadTimer.Stop()
			}
			uploadCh, uploaded = nil, nil
		case <-progress:
			if totalTimer != nil {
				totalTimer.Stop()
			}
			if startupTimer != nil {
				startupTimer.Stop()
			}
			startupCh, headers = nil, nil
			totalCh, progress = nil, nil
		case <-uploadCh:
			select {
			case <-g.uploaded:
				uploadCh, uploaded = nil, nil
				continue
			default:
			}
			g.cancel(&openAIHTTPPhaseTimeout{phase: "upload_timeout"})
			return
		case <-totalCh:
			select {
			case <-progress:
				totalCh, progress = nil, nil
				continue
			default:
			}
			g.cancel(&openAIHTTPPhaseTimeout{phase: "pre_output_budget"})
			return
		}
	}
}

func (g *openAIHTTPPhaseGuard) close() {
	if g == nil {
		return
	}
	g.stopOnce.Do(func() { close(g.stop); <-g.done; g.cancel(context.Canceled) })
}

func (g *openAIHTTPPhaseGuard) finish(resp *http.Response, err error) (*http.Response, error) {
	if g == nil {
		return resp, err
	}
	if resp != nil {
		g.uploadComplete()
		g.headersOnce.Do(func() { close(g.headers) })
	} // Early response headers also end upload waiting.
	var phaseErr *openAIHTTPPhaseTimeout
	if errors.As(context.Cause(g.ctx), &phaseErr) {
		g.close()
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, phaseErr
	}
	if err != nil || resp == nil || resp.Body == nil {
		g.close()
		return resp, err
	}
	resp.Body = &openAIHTTPPhaseBody{ReadCloser: resp.Body, guard: g}
	return resp, nil
}

type openAIHTTPPhaseBody struct {
	io.ReadCloser
	guard *openAIHTTPPhaseGuard
}

func (b *openAIHTTPPhaseBody) Close() error {
	b.guard.close()
	return b.ReadCloser.Close()
}

func openAIHTTPPhaseError(resp *http.Response) error {
	if resp == nil || resp.Request == nil {
		return nil
	}
	var err *openAIHTTPPhaseTimeout
	if errors.As(context.Cause(resp.Request.Context()), &err) {
		return err
	}
	return nil
}

// A timeout after submission cannot prove execution stopped. Paying a potential
// surcharge does not make replay of tools or other side effects idempotent.
func handleOpenAIHTTPPhaseError(c *gin.Context, account *Account, err error) error {
	var phaseErr *openAIHTTPPhaseTimeout
	if !errors.As(err, &phaseErr) {
		return err
	}
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{Platform: account.Platform, AccountID: account.ID,
		UpstreamStatusCode: http.StatusGatewayTimeout, Kind: phaseErr.phase, Message: phaseErr.Error()})
	setOpsUpstreamError(c, http.StatusGatewayTimeout, phaseErr.Error(), "")
	if c == nil {
		return err
	}
	StopOpenAICompactSSEKeepaliveCommitted(c)
	if c.Writer.Written() {
		MarkOpsStreamFailure(c, phaseErr.phase, phaseErr.phase, phaseErr.Error(), http.StatusGatewayTimeout)
	}
	if !IsResponseCommitted(c) {
		if c.Writer.Written() {
			if strings.Contains(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				writeOpenAICompactSSEFailureMessage(c, http.StatusGatewayTimeout, phaseErr.phase, phaseErr.Error())
			}
		} else {
			c.JSON(http.StatusGatewayTimeout, gin.H{"error": gin.H{"type": phaseErr.phase, "code": phaseErr.phase, "message": phaseErr.Error()}})
		}
		MarkResponseCommitted(c)
	}
	return err
}
