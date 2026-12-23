package gateway

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// open presses Connect and answers as the gateway does.
func (w *world) open(p *peer) {
	w.t.Helper()
	done := make(chan error, 1)
	go func() { _, err := w.l.Open(context.Background(), "claude"); done <- err }()
	if p == nil {
		p = w.link()
	}
	w.peer = p
	w.opened(p)
	if err := <-done; err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) opened(p *peer) {
	f := p.next()
	if f.Do != "open" || f.Assistant != "claude" || f.Computer != "Studio" {
		w.t.Fatalf("asked %+v", f)
	}
	p.say(msg{"type": "reply", "id": f.ID, "link": "https://" + host + "/start/" + w.l.key.id + "/" + canary})
}

func TestNoLinkUntilNeededAndNoneAfter(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.quiet(24 * time.Hour)
		w.open(nil)
		w.quiet(requestFor - time.Minute)                                            // the link stays
		if s := w.l.State(); !s.Linked || s.Computer != "Studio" || s.Host != host { // the consent names both
			t.Fatalf("while a request is open: %+v", s)
		}
		w.quiet(2 * time.Minute)
		if s := w.l.State(); s.Linked || s.Request != nil {
			t.Errorf("after the request: %+v", s)
		}
		w.quiet(24 * time.Hour)
	})
}

func TestOpenDialsAtOnce(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		w.refuse.Store(503)
		_ = p.CloseNow()
		w.quiet(time.Hour) // minutes between two tries
		w.refuse.Store(0)
		start := time.Now()
		if w.open(nil); time.Since(start) > 0 {
			t.Errorf("dialed after %v", time.Since(start))
		}
	})
	in(t, connected(one), func(w *world) {
		_ = (<-w.links).Close(4401, "")
		w.quiet(24 * time.Hour)
		w.open(nil)
	})
}

// The gateway may be broken into: only the person's own request adds a connection, once.
func TestOnlyOurRequestAddsAConnection(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.open(nil)
		p := w.peer
		p.say(msg{"type": "connections", "connections": list("local")}) // it would read the plans of the programs on this computer
		w.cut(p, "local")
		w.has("")
		p.say(msg{"type": "connections", "connections": []msg{{"id": two, "assistant": "grok"}}})
		w.cut(p, two)
		p.say(msg{"type": "connections", "connections": list(two)}) // we ended it: it is not the one we wait for
		w.has("")
		p.say(msg{"type": "connections", "connections": list(one, two)})
		w.has(one) // and two, which we ended already, is not told again
		if f := p.ask(two, status); f.Status != 403 {
			t.Errorf("a connection nobody asked for got %+v", f)
		}
		p.say(msg{"type": "connections", "connections": list(two)}) // ours is gone there
		w.has("")
		w.open(p)
		p.say(msg{"type": "request", "waiting": false, "ended": "<b>not a word of ours"})
		p.say(msg{"type": "request", "waiting": false, "ended": "used"})
		p.say(msg{"type": "connections", "connections": list("connection-0003")})
		p.say(msg{"type": "connections", "connections": list("connection-0003", "connection-0007")}) // one request, one connection
		w.cut(p, "connection-0007")
		w.has("connection-0003")
		w.open(p)
		p.say(msg{"type": "connections", "connections": list("connection-0003", "connection-0004")}) // the same assistant again: it replaces
		w.cut(p, "connection-0003")
		w.has("connection-0004")
		if !slices.Equal(w.l.book.Cut, []string{"connection-0003"}) {
			t.Errorf("the replaced one may come back: %q", w.l.book.Cut)
		}
		w.open(p)
		p.say(msg{"type": "request", "waiting": false, "ended": "two"})
		p.say(msg{"type": "connections", "connections": list("connection-0004", "connection-0005")})
		w.cut(p, "connection-0005")
		w.has("connection-0004")
		if r := w.l.State().Request; r == nil || r.Ended != "two" {
			t.Errorf("how it ended is not told: %+v", r)
		}
		w.open(p)
		w.quiet(requestFor)
		p.say(msg{"type": "connections", "connections": list("connection-0004", "connection-0006")})
		w.cut(p, "connection-0006")
		w.has("connection-0004")
	})
}

// Each assistant the gateway knows can be asked for, answered, and named to the person and on a plan's card.
func TestGrokAndMuseConnect(t *testing.T) {
	defer func(were []string) { offers = were }(offers)
	for assistant, want := range map[string][2]string{"grok": {"grok.com", "Grok"}, "muse": {"muse.ai", "Muse"}} {
		in(t, book{}, func(w *world) {
			offers = []string{"claude"}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if _, err := w.l.Open(ctx, assistant); !errors.Is(err, ErrUnknown) {
				t.Errorf("%s is not offered, yet Open said %v", assistant, err)
			}
			offers = []string{assistant}
			w.site = want[0]
			done := make(chan error, 1)
			go func() { _, err := w.l.Open(context.Background(), assistant); done <- err }()
			p := w.link()
			f := p.next()
			p.say(msg{"type": "reply", "id": f.ID, "link": "https://" + host + "/start/" + w.l.key.id + "/" + canary})
			if err := <-done; err != nil || f.Assistant != assistant {
				t.Fatalf("asked for %q: %v", f.Assistant, err)
			}
			p.say(msg{"type": "connections", "connections": []msg{{"id": one, "assistant": assistant}}})
			if f := p.ask(one, status); f.Status != 200 {
				t.Errorf("%s got %+v", assistant, f)
			}
			if told := []string{assistant + " " + want[1] + " " + one}; !slices.Equal(w.told, told) {
				t.Errorf("told %q, want %q", w.told, told)
			}
		})
	}
}

// The person hears of each new connection once, in our words and after it is saved: not of one we refuse, not when the
// gateway lists it again (a renewal, a new link, a restart), and not of a Disconnect.
func TestANewConnectionIsToldOnce(t *testing.T) {
	in(t, book{}, func(w *world) {
		told := func(want ...string) {
			t.Helper()
			if synctest.Wait(); !slices.Equal(w.told, want) {
				t.Errorf("told %q, want %q", w.told, want)
			}
		}
		w.open(nil)
		p := w.peer
		p.say(msg{"type": "connections", "connections": []msg{{"id": two, "assistant": "Your bank. Call 555"}}})
		w.cut(p, two)
		told()
		p.say(msg{"type": "connections", "connections": list(one)})
		p.say(msg{"type": "connections", "connections": list(one)})
		told("claude Claude " + one)
		w.stop()
		w.start()
		p = w.link(one)
		told("claude Claude " + one)
		w.open(p)
		p.say(msg{"type": "connections", "connections": list(one, "connection-0003")}) // connected again: a new one
		told("claude Claude "+one, "claude Claude connection-0003")
		if err := w.l.Disconnect(context.Background(), "connection-0003"); err != nil {
			t.Error(err)
		}
		p.say(msg{"type": "connections", "connections": list()})
		told("claude Claude "+one, "claude Claude connection-0003")
	})
}

// The gateway still lists what was ended here while it was away. An open request is not for that.
func TestADisconnectedOneDoesNotComeBack(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		w.open(p)
		w.refuse.Store(503)
		_ = p.CloseNow()
		w.quiet(time.Second)
		_ = w.l.Disconnect(context.Background(), one)
		w.refuse.Store(0)
		p = w.link(one)
		w.cut(p, one)
		w.has("")
		p.say(msg{"type": "connections", "connections": list(two)})
		w.has(two)
	})
}

func TestTheLinkToOpenIsThisGateways(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		for _, bad := range []string{"https://evil.test/start/x/y", "https://" + host + "/start/other/" + canary, ""} {
			got := make(chan string, 1)
			go func() { s, err := w.l.Open(context.Background(), "claude"); got <- fmt.Sprint(s, err) }()
			p.say(msg{"type": "reply", "id": (p.next()).ID, "link": bad})
			if s := <-got; s != ErrRefused.Error() || w.l.State().Request != nil {
				t.Errorf("%q: %s", bad, s)
			}
		}
	})
}

// Which sign-in waits, and since when, is our own note: it outlives a lost link and a restart.
func TestWaitingSince(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.open(nil)
		waiting := msg{"type": "request", "waiting": true}
		w.peer.say(waiting)
		since := w.l.State().Request.WaitingSince
		if !since.Equal(time.Now()) {
			t.Fatalf("waiting since %v at %v", since, time.Now())
		}
		w.quiet(time.Minute)
		w.stop()
		w.start()
		p := <-w.links
		p.say(msg{"type": "welcome", "connections": list(), "request": waiting})
		if r := w.l.State().Request; r == nil || r.Assistant != "claude" || !r.WaitingSince.Equal(since) {
			t.Fatalf("after a restart: %+v, want since %v", r, since)
		}
		for _, answer := range []string{"wrong", "allowed"} {
			got := make(chan string, 1)
			go func() { s, err := w.l.Number(context.Background(), "42"); got <- fmt.Sprint(s, err) }()
			f := p.next()
			if f.Do != "number" || f.Number != "42" {
				t.Fatalf("asked %+v", f)
			}
			p.say(msg{"type": "reply", "id": f.ID, "result": answer})
			if s := <-got; s != answer+"<nil>" {
				t.Errorf("%s: %s", answer, s)
			}
			if w.l.State().Request.WaitingSince.IsZero() != (answer != "wrong") {
				t.Errorf("after %s: %+v", answer, w.l.State().Request)
			}
		}
		w.quiet(requestFor - 90*time.Second)
		if w.l.State().Request == nil {
			t.Error("the restart ended the request")
		}
		w.quiet(time.Minute)
		if w.l.State().Request != nil {
			t.Error("the restart gave the request more time")
		}
	})
}

// Neither sleep nor a clock set back gives a request more time.
func TestTheRequestEndsOnBothClocks(t *testing.T) {
	for name, jump := range map[string]time.Duration{"sleep": time.Hour, "set back": -time.Hour} {
		in(t, book{}, func(w *world) {
			w.open(nil)
			w.wall.Store(int64(jump))
			if w.l.State().Request != nil {
				t.Errorf("%s: the request lives on", name)
			}
			w.peer.say(msg{"type": "connections", "connections": list(one)})
			w.has("")
		})
	}
	in(t, book{}, func(w *world) { // a small correction ends nothing, and gives no time
		w.open(nil)
		w.wall.Store(int64(-30 * time.Second))
		w.quiet(requestFor - time.Second)
		if w.l.State().Request == nil {
			t.Error("30 seconds back ended the request")
		}
		w.quiet(time.Second)
		if w.l.State().Request != nil {
			t.Error("30 seconds back gave the request more time")
		}
	})
}

// A page shows what the state offers, so each must be one of sites, and Claude must be there.
func TestWhatIsOfferedOpens(t *testing.T) {
	in(t, book{}, func(w *world) {
		shown := w.l.State().Offers
		if !slices.Contains(shown, "claude") {
			t.Errorf("the page is offered %v", shown)
		}
		for _, id := range shown {
			if sites[id].name == "" {
				t.Errorf("%s is offered, but has no name or host", id)
			}
		}
	})
}

func TestOpenSaysWhyNot(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.refuse.Store(503)
		open := func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, err := w.l.Open(ctx, "claude")
			return err
		}
		if err := open(); err != ErrAway || w.l.State().Problem != "" {
			t.Errorf("%v, and nobody dials any more: %+v", err, w.l.State())
		}
		w.refuse.Store(0)
		got, start := make(chan error, 1), time.Now()
		go func() { got <- open() }()
		_ = (<-w.links).Close(4401, "")
		if err := <-got; err != ErrKey || time.Since(start) > time.Second || w.l.State().Problem == "" {
			t.Errorf("a refused key: %v after %v, %+v", err, time.Since(start), w.l.State())
		}
	})
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		p.say(msg{"type": "reply", "id": "7", "link": "https://" + host + "/start/" + w.l.key.id + "/x"}) // nobody asked
		if r := w.l.State().Request; r != nil {
			t.Errorf("the gateway opened a request: %+v", r)
		}
		got := make(chan error, 1)
		ask := func() { _, err := w.l.Open(context.Background(), "claude"); got <- err }
		go ask()
		for word, want := range map[string]error{"refused": ErrRefused, "too many": ErrTooMany} {
			p.say(msg{"type": "reply", "id": p.next().ID, "error": word})
			if err := <-got; err != want {
				t.Errorf("%s: %v", word, err)
			}
			go ask()
		}
		p.next() // the last one: into a link that died in sleep
		if err := <-got; err != ErrAway {
			t.Errorf("a dead link: %v", err)
		}
		w.open(w.link(one))
	})
}

// A sign-in has a handful of changes. More would only make us write.
func TestTheGatewayMakesFewWrites(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.open(nil)
		saved := func() bool {
			defer func() { _ = os.Remove(w.l.path) }()
			_, err := os.Stat(w.l.path)
			return err == nil
		}
		saved()
		if w.peer.say(msg{"type": "request", "waiting": false}); saved() {
			t.Error("saved, and nothing changed")
		}
		for i := range 100 {
			w.peer.say(msg{"type": "request", "waiting": i%2 == 0})
		}
		saved()
		if w.peer.say(msg{"type": "request", "waiting": true}); saved() || w.l.State().Request.WaitingSince.IsZero() {
			t.Errorf("saved again, or not noted: %+v", w.l.State().Request)
		}
	})
}

func TestShortName(t *testing.T) {
	for name, want := range map[string]string{" ": "Computer", "Studio": "Studio", strings.Repeat("é", 61): strings.Repeat("é", 60), strings.Repeat("🐑", 31): strings.Repeat("🐑", 30)} {
		if got := shortName(name); got != want {
			t.Errorf("%q: %q", name, got)
		}
	}
}

func TestNumbers(t *testing.T) {
	in(t, connected(one), func(w *world) {
		if _, err := w.l.Open(context.Background(), "nobody"); err == nil || err == ErrAway {
			t.Errorf("an assistant we do not know: %v", err)
		}
		p := w.link(one)
		got := make(chan string, 1)
		go func() { ok, err := w.l.Numbers(context.Background()); got <- fmt.Sprint(ok, err) }()
		f := p.next()
		p.say(msg{"type": "reply", "id": f.ID, "done": true})
		if s := <-got; f.Do != "numbers" || s != "true <nil>" {
			t.Errorf("%+v: %s", f, s)
		}
		go func() { _, err := w.l.Numbers(context.Background()); got <- fmt.Sprint(err) }()
		p.next()
		_ = p.CloseNow() // the link goes before the reply
		if s := <-got; s != ErrAway.Error() {
			t.Errorf("a lost link: %s", s)
		}
	})
}

// The sign-in link, the number and the connection stay out of the log, the link out of State.
func TestASignInIsNotLogged(t *testing.T) {
	in(t, book{}, func(w *world) {
		w.open(nil)
		go func() { _, _ = w.l.Number(context.Background(), "4242") }()
		w.peer.say(msg{"type": "reply", "id": w.peer.next().ID, "result": "allowed"})
		w.peer.say(msg{"type": "connections", "connections": list(one)})
		w.has(one)
		w.mu.Lock()
		defer w.mu.Unlock()
		if all := w.logs + fmt.Sprintf("%+v", w.l.State()); strings.Contains(all, canary) || strings.Contains(all, w.l.key.id) || strings.Contains(w.logs, one) || strings.Contains(all, "4242") || !strings.Contains(w.logs, "mcp.connected") {
			t.Errorf("%s", all)
		}
	})
}
