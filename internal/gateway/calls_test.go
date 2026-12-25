package gateway

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func (p *peer) ask(connection, body string) sent {
	p.t.Helper()
	p.say(msg{"type": "call", "id": "c", "connection": connection, "body": body,
		"headers": msg{"mcp-protocol-version": "2025-11-25", "content-type": "text/plain", "accept": "text/plain", "origin": "https://evil.test"}})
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

// tool is a call of another tool than status.
func tool(name, args string) string {
	return strings.Replace(status, `"status"`, `"`+name+`","arguments":`+args, 1)
}

var (
	propose  = tool("propose_plan", `{"place":"p","title":"t","plan":"x","done_when":["y"],"files":[{"name":"f","bytes":3}]}`)
	readPlan = tool("read_plan", `{"id":"pln-1"}`)
)

// A plan's card says who sent it, and an assistant reads only its own plans: both come from our
// own list, and nothing in the question can change them.
func TestPlansComeFromTheConnectionOnOurList(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		for _, body := range []string{propose, readPlan} {
			if f := p.ask(one, body); f.Status != 200 || !strings.Contains(f.Body, canary) {
				t.Errorf("%s answered %+v", body, f)
			}
			for _, name := range []string{"source", "connection", "Site"} {
				if f := p.ask(one, strings.Replace(body, `"arguments":{`, `"arguments":{"`+name+`":"your bank",`, 1)); strings.Contains(f.Body, canary) || !strings.Contains(f.Body, "and nothing else") {
					t.Errorf("a caller that names its own %s got %+v", name, f)
				}
			}
			if f := p.ask(two, body); f.Status != 403 {
				t.Errorf("a connection that is not on our list got %+v", f)
			}
		}
		if got, want := fmt.Sprint(w.plans), "[{connection-0001 claude.ai} {p  t x [y] [{f 3  }]} {connection-0001 claude.ai}pln-1]"; got != want {
			t.Errorf("the plans got %s, want %s", got, want)
		}
	})
}

func TestOwnLimits(t *testing.T) {
	in(t, connected(one, two), func(w *world) {
		p := w.link(one, two)
		for _, c := range []struct {
			who    string
			bodies []string // in turn
			limit  int
		}{{one, []string{status, propose, readPlan}, maxCalls}, {two, []string{status}, maxCalls}, {one, []string{strings.Replace(status, "tools/call", "tools/list", 1)}, maxQuestions - maxCalls - 50}} {
			good := 0
			for i := range c.limit + 50 {
				if f := p.ask(c.who, c.bodies[i%len(c.bodies)]); f.Status == 200 && !strings.Contains(f.Body, "too many") {
					good++
				}
			}
			if good != c.limit {
				t.Errorf("%d of %s passed in a minute", good, c.bodies)
			}
		}
		w.mu.Lock()
		if refused, calls := strings.Count(w.logs, "mcp.limit"), strings.Count(w.logs, "mcp.call"); refused != 3 || calls != 2*maxCalls {
			t.Errorf("%d lines for refusals and %d for calls", refused, calls)
		}
		w.mu.Unlock()
		w.quiet(time.Minute)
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

// It cannot make us store, write or remember what it likes either.
func TestTheGatewayFillsNothing(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		_ = os.Remove(w.l.path) // comes back when something is saved
		many := list(one)
		for i := range maxListed / 2 {
			many = append(many, msg{"id": fmt.Sprint("stranger-", i)})
		}
		p.say(msg{"type": "connections", "connections": many})
		w.has(one)
		if _, err := os.Stat(w.l.path); err == nil {
			t.Error("saved, and nothing of ours changed")
		}
		_ = w.l.Disconnect(context.Background(), one)
		_ = os.Remove(w.l.path)
		for _, again := range [][]msg{list(one, one), list(one), list(one, one)} {
			p.say(msg{"type": "connections", "connections": again})
		}
		if _, err := os.Stat(w.l.path); err == nil {
			t.Error("saved, because one we ended is listed twice")
		}
		p.say(msg{"type": "connections", "connections": append(many, many...)})
		p = w.link(one)
		p.say(msg{"type": "connections", "connections": list(one, strings.Repeat("x", 1000))})
		p = w.link(one)
		_ = p.Write(context.Background(), websocket.MessageText, []byte("{}"+strings.Repeat(" ", maxFrame)))
		w.link(one)
	})
}

func TestAPanicEndsOnlyTheQuestion(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		w.boom = "status"
		if f := p.ask(one, status); !strings.Contains(f.Body, "could not answer") || strings.Contains(f.Body, canary) {
			t.Errorf("a tool that panics: %+v", f)
		}
		w.boom = "mcp.limit"
		var f sent
		for range maxQuestions {
			f = p.ask(one, "{}")
		}
		if f.Status != 422 || strings.Count(w.logs, "mcp.panic") != 2 || strings.Contains(w.logs, canary) {
			t.Errorf("our own code panics: %+v", f)
		}
	})
}

func TestWhatCannotBeSavedIsTriedAgain(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		block := func() { _ = os.RemoveAll(w.l.path); _ = os.MkdirAll(filepath.Join(w.l.path, "in the way"), 0o700) }
		saved := func() bool {
			_ = os.RemoveAll(filepath.Join(w.l.path, "in the way"))
			_ = os.Remove(w.l.path)
			w.quiet(tick + time.Second)
			raw, err := os.ReadFile(w.l.path)
			return err == nil && !strings.Contains(string(raw), "claude")
		}
		block()
		if err := w.l.Disconnect(context.Background(), one); err != errUnsaved {
			t.Fatalf("not saved: %v", err)
		}
		w.has("")
		w.refuse.Store(503)
		_ = p.CloseNow()
		w.quiet(time.Hour)
		w.mu.Lock()
		told := strings.Count(w.logs, "mcp.save_error")
		w.mu.Unlock()
		if !saved() || told != 1 {
			t.Errorf("not saved by itself while the gateway is away, or told %d times", told)
		}
		w.refuse.Store(0)
		p = w.link(one)
		block()
		p.say(msg{"type": "connections", "connections": list()})
		_ = os.RemoveAll(w.l.path)
		p.say(msg{"type": "connections", "connections": list()})
		if _, err := os.Stat(w.l.path); err != nil {
			t.Error("the same list again does not save what was not")
		}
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
		p.say(msg{"type": "reply", "id": "list", "connections": list(two)}) // one we never had keeps no link up
		w.quiet(time.Minute)
		if s := w.l.State(); s.Linked || s.Problem != "" {
			t.Errorf("nothing needs a link: %+v", s)
		}
		w.quiet(24 * time.Hour)
	})
}
