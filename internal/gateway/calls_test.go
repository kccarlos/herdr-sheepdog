package gateway

import (
	"context"
	"strings"
	"testing"
	"time"
)

func (p *peer) ask(connection, body string) sent {
	p.t.Helper()
	p.say(msg{"type": "call", "id": "c", "connection": connection, "headers": msg{"mcp-protocol-version": "2025-11-25", "mcp-session-id": "x"}, "body": body})
	return p.next()
}

// cut waits until the gateway is told to end a connection.
func (w *world) cut(p *peer, id string) {
	w.t.Helper()
	if f := p.next(); f.Do != "disconnect" || f.Connection != id {
		w.t.Fatalf("want %s ended at the gateway, got %+v", id, f)
	}
}

// has checks our own list.
func (w *world) has(want string) {
	w.t.Helper()
	got := ""
	for _, c := range w.l.State().Connections {
		got += c.ID
	}
	if got != want {
		w.t.Errorf("our list is %q, want %q", got, want)
	}
}

func TestCallsReachOnlyTheToolsOfAListedConnection(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		if f := p.ask(one, status); f.Type != "answer" || f.ID != "c" || f.Status != 200 || !strings.Contains(f.Body, canary) {
			t.Fatalf("status answered %+v", f)
		}
		if f := p.ask(two, status); f.Status != 403 || strings.Contains(f.Body, canary) {
			t.Errorf("a connection that is not on our list got %+v", f)
		}
		if f := p.ask(one, strings.Replace(status, "status", "start", 1)); strings.Contains(f.Body, canary) || !strings.Contains(f.Body, "error") {
			t.Errorf("another tool answered %+v", f)
		}
		p.say(msg{"type": "call", "id": "c", "connection": one, "headers": msg{"mcp-protocol-version": "2099-01-01"}, "body": status})
		if f := p.next(); f.Status != 400 {
			t.Errorf("an unknown protocol version answered %+v", f)
		}
		if f := p.ask(one, status+strings.Repeat("\x01", maxFrame/8)); f.Status != 413 {
			t.Errorf("a question over 64 KB: %d", f.Status)
		}
		w.big = true
		if f := p.ask(one, status); f.Status != 413 || len(f.Body) > 100 {
			t.Errorf("an answer over 32 KB: %d, %d bytes", f.Status, len(f.Body))
		}
	})
}

func TestOwnLimits(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		good := 0
		for range maxCalls + 5 {
			if f := p.ask(one, status); strings.Contains(f.Body, canary) {
				good++
			}
		}
		if good != maxCalls {
			t.Errorf("%d calls passed in a minute", good)
		}
		time.Sleep(time.Minute)
		w.hold = make(chan struct{})
		for range maxAtOnce {
			p.say(msg{"type": "call", "id": "slow", "connection": one, "body": status})
		}
		if f := p.ask(one, status); f.Status != 429 || f.ID != "c" {
			t.Errorf("one more at once: %+v", f)
		}
		close(w.hold)
	})
}

// The gateway may be broken into: it can take a connection away, never add one.
func TestTheGatewayAddsNoConnection(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one, two)
		w.cut(p, two)
		p.say(msg{"type": "connections", "connections": list(one, two)}) // told already
		w.has(one)
		if f := p.ask(two, status); f.Status != 403 {
			t.Errorf("a connection nobody asked for got %+v", f)
		}
		p.say(msg{"type": "connections", "connections": list()}) // ours is gone there
		w.has("")
		w.stop()
		w.start()
		w.has("")
	})
}

func TestDisconnectCutsHereFirst(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		w.refuse.Store(503)
		if err := w.l.Disconnect(context.Background(), one); err != nil {
			t.Fatal(err)
		}
		w.cut(p, one)
		if f := p.ask(one, status); f.Status != 403 {
			t.Errorf("after Disconnect: %+v", f)
		}
		_ = p.CloseNow() // before it confirmed
		w.has("")
		w.stop()
		w.start() // the daemon starts again, and still tells the gateway
		w.quiet(time.Hour)
		w.refuse.Store(0)
		for range 2 { // until it confirms
			p = w.link(one)
			w.cut(p, one)
			_ = p.CloseNow()
		}
		p = w.link(one)
		w.cut(p, one)
		if f := p.ask(one, status); f.Status != 403 {
			t.Errorf("after Disconnect: %+v", f)
		}
		p.say(msg{"type": "reply", "id": "cut", "done": true})
		if f := p.next(); f.Do != "connections" {
			t.Fatalf("does not check: %+v", f)
		}
		p.say(msg{"type": "reply", "id": "list", "connections": list()})
		time.Sleep(time.Minute)
		if s := w.l.State(); s.Linked || s.Problem != "" {
			t.Errorf("nothing needs a link: %+v", s)
		}
		w.quiet(24 * time.Hour)
	})
}
