package pq

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

const cancelCleanupTimeout = 2 * time.Second

func connectionContext(ctx context.Context, opts values) (context.Context, context.CancelFunc, error) {
	seconds, err := strconv.ParseInt(opts["connect_timeout"], 10, 32)
	if err != nil || seconds < 0 {
		return nil, nil, fmt.Errorf("invalid connect_timeout")
	}
	if seconds == 0 {
		next, cancel := context.WithCancel(ctx)
		return next, cancel, nil
	}
	next, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	return next, cancel, nil
}

// Join the watcher before returning a successful connection to the pool.
func closeOnContext(ctx context.Context, raw net.Conn) func() {
	if ctx.Done() == nil {
		return func() {}
	}
	stop, exited := make(chan struct{}), make(chan struct{})
	var once sync.Once
	go func() {
		defer close(exited)
		select {
		case <-stop:
		case <-ctx.Done():
			select {
			case <-stop:
				return
			default:
			}
			_ = raw.Close()
		}
	}()
	return func() { once.Do(func() { close(stop); <-exited }) }
}

// Close TCP directly: TLS close-notify must not extend the cancellation budget.
func (cn *conn) abort() {
	if cn.raw != nil {
		_ = cn.raw.Close()
	} else if cn.c != nil {
		_ = cn.c.Close()
	}
}

func (cn *conn) watchCancellation(ctx context.Context, discard bool) func() {
	if ctx.Done() == nil {
		return nil
	}
	stop, exited := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var timer *time.Timer
	var timerDone chan struct{}
	var canceled bool
	var cancelErr error
	go func() {
		defer close(exited)
		select {
		case <-stop:
			return
		case <-ctx.Done():
		}
		select {
		case <-stop:
			return
		default:
		}
		canceled = true
		if discard {
			cn.err.set(ctx.Err())
		}
		timerDone = make(chan struct{})
		timer = time.AfterFunc(cancelCleanupTimeout, func() {
			defer close(timerDone)
			cn.err.set(ctx.Err())
			cn.abort()
		})
		cancelCtx, cancel := context.WithTimeout(context.Background(), cancelCleanupTimeout)
		defer cancel()
		cancelErr = cn.cancel(cancelCtx)
		if cancelErr != nil {
			cn.err.set(ctx.Err())
			cn.abort()
		}
	}()
	return func() {
		once.Do(func() {
			close(stop)
			<-exited
			if !canceled {
				return
			}
			if !timer.Stop() {
				<-timerDone
			}
			if discard || cancelErr != nil || cn.err.get() != nil {
				cn.abort()
			}
		})
	}
}
