package pq

import (
	"bufio"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func guardServer(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			wg.Add(1)
			go func() { defer wg.Done(); defer c.Close(); serve(c) }()
		}
	}()
	t.Cleanup(func() {
		l.Close()
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return "host=127.0.0.1 port=" + port + " user=fixture dbname=fixture sslmode=disable connect_timeout=1"
}

func guardMessage(c net.Conn, kind byte, body []byte) error {
	b := make([]byte, 5+len(body))
	b[0] = kind
	binary.BigEndian.PutUint32(b[1:5], uint32(4+len(body)))
	copy(b[5:], body)
	_, err := c.Write(b)
	return err
}

func guardStartup(c net.Conn) (uint32, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return 0, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n < 8 || n > 10000 {
		return 0, fmt.Errorf("invalid startup length")
	}
	b := make([]byte, n-4)
	if _, err := io.ReadFull(c, b); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:4]), nil
}

func guardReady(c net.Conn) error {
	if err := guardMessage(c, 'R', []byte{0, 0, 0, 0}); err != nil {
		return err
	}
	if err := guardMessage(c, 'K', []byte{0, 0, 0, 1, 0, 0, 0, 2}); err != nil {
		return err
	}
	return guardMessage(c, 'Z', []byte{'I'})
}

func TestNetworkGuardConnectHonorsParent(t *testing.T) {
	for _, mode := range []string{"ssl", "authentication"} {
		t.Run(mode, func(t *testing.T) {
			dsn := guardServer(t, func(c net.Conn) { _, _ = guardStartup(c); _, _ = io.Copy(io.Discard, c) })
			if mode == "ssl" {
				dsn = strings.Replace(dsn, "sslmode=disable", "sslmode=require", 1)
			}
			dsn = strings.Replace(dsn, "connect_timeout=1", "connect_timeout=0", 1)
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
			defer cancel()
			connector, err := NewConnector(dsn)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			_, err = connector.Connect(ctx)
			if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
				t.Fatalf("elapsed=%s err=%v", time.Since(start), err)
			}
		})
	}
}

func TestNetworkGuardDatabaseSQLConnect(t *testing.T) {
	dsn := guardServer(t, func(c net.Conn) { _, _ = guardStartup(c); _, _ = io.Copy(io.Discard, c) })
	db, err := sql.Open("postgres", strings.Replace(dsn, "connect_timeout=1", "connect_timeout=0", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = db.PingContext(ctx)
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("elapsed=%s err=%v", time.Since(start), err)
	}
}

func TestNetworkGuardConnectDefaults(t *testing.T) {
	t.Setenv("PGCONNECT_TIMEOUT", "")
	c, err := NewConnector("user=fixture")
	if err != nil {
		t.Fatal(err)
	}
	if c.opts["connect_timeout"] != "5" {
		t.Fatalf("default=%q", c.opts["connect_timeout"])
	}
	t.Setenv("PGCONNECT_TIMEOUT", "9")
	c, err = NewConnector("user=fixture")
	if err != nil {
		t.Fatal(err)
	}
	if c.opts["connect_timeout"] != "9" {
		t.Fatal(c.opts["connect_timeout"])
	}
	c, err = NewConnector("user=fixture connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	if c.opts["connect_timeout"] != "2" {
		t.Fatal(c.opts["connect_timeout"])
	}
}

func TestNetworkGuardSQLLazyValidation(t *testing.T) {
	db, err := sql.Open("postgres", "client_encoding=LATIN1")
	if err != nil {
		t.Fatalf("sql.Open must defer DSN validation: %v", err)
	}
	defer db.Close()
	if err = db.Ping(); err == nil || !strings.Contains(err.Error(), "client_encoding") {
		t.Fatalf("first use must reject invalid DSN: %v", err)
	}
}

func TestNetworkGuardCancelBlockedOperation(t *testing.T) {
	for _, operation := range []string{"query", "exec", "begin", "prepare", "ping", "copy"} {
		t.Run(operation, func(t *testing.T) {
			client, server := net.Pipe()
			defer server.Close()
			defer client.Close()
			cn := &conn{c: client, raw: client, buf: bufio.NewReader(client), opts: values{"host": "fixture", "port": "5432", "sslmode": "require", "connect_timeout": "0"}, dialer: guardSilentDialer{t: t}}
			readDone := make(chan struct{})
			go func() { defer close(readDone); _, _ = io.Copy(io.Discard, server) }()
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			start := time.Now()
			var err error
			switch operation {
			case "query":
				_, err = cn.QueryContext(ctx, "SELECT 1", nil)
			case "exec":
				_, err = cn.ExecContext(ctx, "SELECT 1", nil)
			case "begin":
				_, err = cn.BeginTx(ctx, driver.TxOptions{})
			case "prepare":
				_, err = cn.PrepareContext(ctx, "SELECT 1")
			case "ping":
				err = cn.Ping(ctx)
			case "copy":
				ci := &copyin{cn: cn, buffer: []byte{'d', 0, 0, 0, 0}, done: make(chan bool, 1)}
				go ci.resploop()
				_, err = ci.ExecContext(ctx, nil)
			}
			if err == nil || time.Since(start) > 3*time.Second {
				t.Fatalf("elapsed=%s err=%v", time.Since(start), err)
			}
			if cn.IsValid() {
				t.Fatal("failed connection is reusable")
			}
			<-readDone
		})
	}
}

type guardSilentDialer struct{ t *testing.T }

func (d guardSilentDialer) Dial(n, a string) (net.Conn, error) {
	return d.DialContext(context.Background(), n, a)
}
func (d guardSilentDialer) DialTimeout(n, a string, _ time.Duration) (net.Conn, error) {
	return d.Dial(n, a)
}
func (d guardSilentDialer) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	a, b := net.Pipe()
	d.t.Cleanup(func() { a.Close(); b.Close() })
	go func() { defer b.Close(); _, _ = io.Copy(io.Discard, b) }()
	return a, nil
}

func TestNetworkGuardStopDoesNotCloseReusedConnection(t *testing.T) {
	for i := 0; i < 100; i++ {
		a, b := net.Pipe()
		ctx, cancel := context.WithCancel(context.Background())
		cn := &conn{c: a, raw: a}
		stop := cn.watchCancellation(ctx, true)
		stop()
		stop()
		cancel()
		if !cn.IsValid() {
			t.Fatal("successful operation poisoned connection")
		}
		if err := a.SetDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		go b.Write([]byte{1})
		var x [1]byte
		if _, err := io.ReadFull(a, x[:]); err != nil {
			t.Fatal(err)
		}
		a.Close()
		b.Close()
	}
}

func TestNetworkGuardCloseHasBound(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	cn := &conn{c: a, raw: a}
	start := time.Now()
	_ = cn.Close()
	if time.Since(start) > 3*time.Second {
		t.Fatal("Close blocked")
	}
}
