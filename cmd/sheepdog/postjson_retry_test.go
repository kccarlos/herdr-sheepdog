package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestPostJSONWaitsForARestartingDaemon is the VM finding of 2026-12-11: a
// worker's or coordinator's sheepdog factory call during the daemon's
// restart for an update failed at once with connection refused. A refused
// connection means the daemon never got the request, so the call waits for
// the daemon to listen again and is sent once. A request the daemon may
// have received (here: the connection drops after the request is read) is
// never sent again.
func TestPostJSONWaitsForARestartingDaemon(t *testing.T) {
	old, dial := daemonRestartWait, netDial
	daemonRestartWait = time.Minute // a bound the test never reaches
	t.Cleanup(func() { daemonRestartWait, netDial = old, dial })
	serve := func(h http.HandlerFunc) string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: h}
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(func() { _ = srv.Close() })
		return "http://" + ln.Addr().String()
	}

	t.Run("refused until the daemon listens, then sent once", func(t *testing.T) {
		var got, dials atomic.Int32
		url := serve(func(w http.ResponseWriter, r *http.Request) { got.Add(1); _, _ = w.Write([]byte("{}")) })
		netDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if dials.Add(1) <= 3 { // the daemon is between processes
				return nil, &net.OpError{Op: "dial", Net: network, Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
			}
			return dial(ctx, network, addr)
		}
		if err := postJSON(context.Background(), url, "/api/test", map[string]string{"verb": "ready"}); err != nil {
			t.Fatalf("postJSON = %v, want it to wait for the daemon", err)
		}
		if n, d := got.Load(), dials.Load(); n != 1 || d != 4 {
			t.Fatalf("the daemon got %d requests after %d dials, want 1 after 4", n, d)
		}
	})

	t.Run("stopped for good: a plain fix after the wait", func(t *testing.T) {
		daemonRestartWait = 300 * time.Millisecond
		t.Cleanup(func() { daemonRestartWait = time.Minute })
		netDial = func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
		}
		err := postJSON(context.Background(), "http://127.0.0.1:1", "/api/test", map[string]string{"verb": "ready"})
		if err == nil || !strings.Contains(err.Error(), "start it with: sheepdog start") || !strings.Contains(err.Error(), "127.0.0.1:1") {
			t.Fatalf("postJSON = %v, want sheepdog is not running at the URL, with the start command", err)
		}
	})

	t.Run("a dropped connection is not sent again", func(t *testing.T) {
		daemonRestartWait = 2 * time.Second // a resend would fail fast
		t.Cleanup(func() { daemonRestartWait = time.Minute })
		netDial = dial
		var got atomic.Int32
		url := serve(func(w http.ResponseWriter, r *http.Request) {
			got.Add(1)
			if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = c.Close()
			}
		})
		if err := postJSON(context.Background(), url, "/api/test", map[string]string{"verb": "ready"}); err == nil {
			t.Fatal("postJSON = nil, want the dropped connection's error")
		}
		if n := got.Load(); n != 1 {
			t.Fatalf("the daemon got %d requests, want 1 (never resent)", n)
		}
	})
}
