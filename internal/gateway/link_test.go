package gateway

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

const (
	host   = "gateway.test"
	one    = "connection-0001"
	two    = "connection-0002"
	canary = "CANARY"
	status = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status"}}`
)

// world is a gateway in memory with one computer. Its time is synctest's; wall is how far the
// computer's clock is off that, as after sleep.
type world struct {
	t      *testing.T
	l      *Link
	dir    string
	wall   atomic.Int64
	refuse atomic.Int32 // an HTTP status instead of a link
	links  chan *peer
	stop   func()
	hold   chan struct{} // non-nil: status waits for it
	big    bool
	peer   *peer  // the link that open used
	boom   string // panic at this tool or event
	mu     sync.Mutex
	logs   string
	site   string   // whom the calls come from, if not claude.ai
	told   []string // the new connections the person hears of
	plans  []string // what reached the plans, and from whom
	dials  []time.Time
	files  // files_test.go
}

// peer is the gateway's side of one link.
type peer struct {
	*websocket.Conn
	t    *testing.T
	got  chan sent
	mute atomic.Bool
}

// sent is what the computer sent: a frame in either direction, as far as the tests look.
type sent struct {
	Type, ID, Key, Sig, Do, Assistant, Computer, Connection, Body string
	Status                                                        int
	Sizes                                                         []int64
}

// next bounds a failure only: pings would let the test wait for ever.
func (p *peer) next() sent {
	p.t.Helper()
	select {
	case f, ok := <-p.got:
		if !ok {
			p.t.Fatal("the link ended")
		}
		return f
	case <-time.After(time.Minute):
		p.t.Fatal("the computer sent nothing")
		return sent{}
	}
}

type listener chan net.Conn

func (l listener) Accept() (net.Conn, error) {
	c, ok := <-l
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}
func (l listener) Close() error   { return nil }
func (l listener) Addr() net.Addr { return &net.UnixAddr{} }

func (w *world) Log(source, typ, pane string, payload any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.logs += fmt.Sprintln(source, typ, pane, payload)
	if typ == w.boom {
		panic(canary)
	}
}

func (w *world) Status(_ context.Context, by mcp.Caller) (mcp.Status, error) {
	if by.Site != cmp.Or(w.site, "claude.ai") {
		w.t.Errorf("asked by %+v", by) // a plan's card shows it
	}
	if w.hold != nil {
		<-w.hold
	}
	if w.boom == "status" {
		panic(canary)
	}
	if w.big {
		return mcp.Status{Computer: strings.Repeat("x", maxAnswer)}, nil
	}
	return mcp.Status{Computer: canary}, nil
}

func (w *world) ProposePlan(_ context.Context, by mcp.Caller, p mcp.Proposal) (mcp.Proposed, error) {
	w.plans = append(w.plans, fmt.Sprint(by, p))
	return mcp.Proposed{ID: canary}, nil
}

func (w *world) ReadPlan(_ context.Context, by mcp.Caller, id string) (mcp.Progress, error) {
	w.plans = append(w.plans, fmt.Sprint(by, id))
	return mcp.Progress{State: canary}, nil
}

// in runs f in a bubble, on a computer whose assistants.json holds b.
func in(t *testing.T, b book, f func(*world)) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t, dir: t.TempDir()}
		if b.Host == "" {
			b.Host = host
		}
		if err := factory.WriteJSON(filepath.Join(w.dir, "assistants.json"), b); err != nil {
			t.Fatal(err)
		}
		w.start()
		f(w)
		w.stop()
	})
}

func (w *world) start() {
	pipes, links := make(listener), make(chan *peer, 1000)
	srv := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/file/") {
			w.give(rw, r)
			return
		}
		w.dials = append(w.dials, time.Now())
		if s := int(w.refuse.Load()); s != 0 {
			rw.WriteHeader(s)
			return
		}
		if c, err := websocket.Accept(rw, r, nil); err == nil {
			w.proven(r, c, links)
		}
	})}
	go func() { _ = srv.Serve(pipes) }()
	tr := &http.Transport{DisableKeepAlives: true, DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		pipes <- b
		return a, nil
	}}
	l, err := New(Config{URL: "https://" + host, DataDir: w.dir, Computer: " Studio ", Tools: w, Log: w, HTTP: &http.Client{Transport: tr},
		Wall: func() time.Time { return time.Now().Add(time.Duration(w.wall.Load())) },
		Connected: func(assistant, name string) {
			var saved book
			raw, _ := os.ReadFile(w.l.path)
			_ = json.Unmarshal(raw, &saved)
			for _, c := range saved.Connections { // a push for one that a crash forgets would name nothing in the list
				w.told = append(w.told, assistant+" "+name+" "+c.ID)
			}
		}})
	if err != nil {
		w.t.Fatal(err)
	}
	l.Files = w
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { l.Run(ctx); close(over) }()
	w.l, w.links = l, links
	w.stop = func() { cancel(); <-over; close(pipes); _ = srv.Close() }
}

// proven checks the computer's proof as gateway/src/link.ts does, then leaves the welcome to the test.
func (w *world) proven(r *http.Request, c *websocket.Conn, links chan *peer) {
	c.SetReadLimit(1 << 20)
	p := &peer{Conn: c, t: w.t, got: make(chan sent, 1000)}
	p.say(msg{"type": "challenge", "nonce": "n-1"})
	_, raw, _ := c.Read(context.Background())
	var f sent
	_ = json.Unmarshal(raw, &f)
	key, _ := base64.RawURLEncoding.DecodeString(f.Key)
	sig, _ := base64.RawURLEncoding.DecodeString(f.Sig)
	id := strings.TrimPrefix(r.URL.Path, "/v1/link/")
	sum, text := sha256.Sum256(key), sha256.Sum256([]byte("sheepdog-link-1\n"+host+"\n"+id+"\nn-1"))
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key)
	if err != nil || len(sig) != 64 || f.Type != "hello" || r.Host != host || hex.EncodeToString(sum[:16]) != id ||
		!ecdsa.Verify(pub, text[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		w.t.Errorf("no proof: %v %+v at %s", err, f, r.URL)
	}
	go func() {
		defer close(p.got)
		for {
			_, raw, err := c.Read(context.Background())
			if err != nil {
				_ = c.CloseNow()
				return
			}
			var f sent
			if string(raw) != "ping" {
				_ = json.Unmarshal(raw, &f)
				p.got <- f
			} else if !p.mute.Load() {
				go func() { _ = c.Write(context.Background(), websocket.MessageText, []byte("pong")) }() // the pipe has no buffer: whoever writes must not hold up the read
			}
		}
	}()
	links <- p
}

func (p *peer) say(f any) {
	raw, _ := json.Marshal(f)
	if err := p.Write(context.Background(), websocket.MessageText, raw); err != nil {
		p.t.Errorf("say: %v", err)
	}
	synctest.Wait()
}

func list(ids ...string) []msg {
	out := []msg{}
	for _, id := range ids {
		out = append(out, msg{"id": id, "assistant": "claude", "computer": "Studio", "since": 1766400000.5})
	}
	return out
}

// link waits for the next link and welcomes it.
func (w *world) link(ids ...string) *peer {
	w.t.Helper()
	select {
	case p := <-w.links:
		p.say(msg{"type": "welcome", "connections": list(ids...), "request": nil})
		return p
	case <-time.After(time.Hour):
		w.t.Fatal("no link")
		return nil
	}
}

// quiet says that nobody dials for d.
func (w *world) quiet(d time.Duration) {
	w.t.Helper()
	select {
	case <-w.links:
		w.t.Fatal("dialed, and nothing needs a link")
	case <-time.After(d):
	}
}

func connected(ids ...string) book {
	b := book{}
	for _, id := range ids {
		b.Connections = append(b.Connections, Connection{ID: id, Assistant: "claude"})
	}
	return b
}

func TestNoLinkWithoutAConnection(t *testing.T) {
	in(t, book{}, func(w *world) { w.quiet(24 * time.Hour) })
	in(t, book{Host: "other.test", Connections: connected(one).Connections}, func(w *world) {
		w.quiet(24 * time.Hour)
		w.mu.Lock()
		if n := strings.Count(w.logs, "daemon.assistant_disconnected  map[assistant:Claude]"); n != 1 {
			t.Errorf("another gateway: %d lines in\n%s", n, w.logs)
		}
		w.mu.Unlock()
		if l, err := New(Config{URL: "https://other.test", DataDir: w.dir}); err != nil || len(l.book.Connections) > 0 {
			t.Errorf("the first address again: %v, and the old connections are back", err)
		}
	})
}

func TestRedial(t *testing.T) {
	for _, code := range []int{4410, 4408, 4429, 1006, 503} {
		in(t, connected(one), func(w *world) {
			if code == 503 {
				p := <-w.links
				w.refuse.Store(503)
				_ = p.CloseNow()
				w.quiet(time.Hour)
			}
			for range 12 {
				if code == 1006 {
					_ = (<-w.links).CloseNow()
				} else if code > 1006 {
					_ = (<-w.links).Close(websocket.StatusCode(code), "")
				}
			}
			synctest.Wait()
			if s := w.l.State(); s.Problem != "The gateway is not answering." || s.Linked {
				t.Errorf("%d: %+v", code, s)
			}
			for i := range 11 {
				if got, want := w.dials[i+1].Sub(w.dials[i]), min(retryMin<<i, retryMax); got <= want/2 || got >= want { // equal: no jitter
					t.Errorf("%d: dial %d came after %v, want between half of %v and all", code, i+1, got, want)
				}
			}
		})
	}
}

func TestLinkEnds(t *testing.T) {
	in(t, connected(one), func(w *world) {
		_ = (<-w.links).Close(4401, "")
		w.quiet(24 * time.Hour)
		if s := w.l.State(); !strings.Contains(s.Problem, "did not accept Sheepdog's key") {
			t.Errorf("%+v", s)
		}
	})
	in(t, connected(one), func(w *world) { // two copies of one data folder do not chase each other
		_ = w.link(one).Close(4409, "")
		w.quiet(retryMax/2 - time.Second)
		p := w.link(one)
		w.quiet(time.Hour)
		start := time.Now()
		_ = p.CloseNow()
		<-w.links // a gateway that never says welcome
		if d := time.Since(start); d > retryMin {
			t.Errorf("a link that was good for an hour is dialed again after %v", d)
		}
		<-w.links
		if d := time.Since(start); d < answerIn || d > answerIn+3*retryMin {
			t.Errorf("gave up on it after %v", d)
		}
	})
}

// A redirect could make the daemon call its own local routes, such as a new pairing code.
func TestNoRedirectIsFollowed(t *testing.T) {
	var hits atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer local.Close()
	gw := httptest.NewTLSServer(http.RedirectHandler(local.URL+"/api/pair?new=1", http.StatusTemporaryRedirect))
	defer gw.Close()
	l, err := New(Config{URL: gw.URL, DataDir: t.TempDir(), HTTP: gw.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.once(t.Context()); !strings.Contains(fmt.Sprint(err), "307") || hits.Load() != 0 {
		t.Errorf("%v, and %d calls on this computer", err, hits.Load())
	}
}

func TestKeyAndAddress(t *testing.T) {
	in(t, connected(one), func(w *world) {
		w.link(one)
		key := filepath.Join(w.dir, "tls", "gateway_key")
		if st, err := os.Stat(key); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%v %v", st, err)
		}
		again, err := New(Config{URL: "https://GATEWAY.test:443/", DataDir: w.dir})
		if err != nil || again.key.id != w.l.key.id || again.host != host {
			t.Fatalf("opened again: %v", err)
		}
		for _, bad := range []string{"", "http://gateway.test", "https://", "https://gateway.test/path", "https://me@gateway.test", "https://gateway.test?x=1"} {
			if _, err := New(Config{URL: bad, DataDir: w.dir}); err == nil {
				t.Errorf("took the address %q", bad)
			}
		}
		for _, f := range []string{filepath.Join(w.dir, "assistants.json"), key} { // the list first: the key is read before it
			for _, damaged := range []string{"damaged", `"AAAA"`} {
				_ = os.WriteFile(f, []byte(damaged), 0o600)
				if _, err := New(Config{URL: "https://" + host, DataDir: w.dir}); err == nil || !strings.Contains(err.Error(), f) {
					t.Errorf("a damaged %s: %v", f, err)
				}
				if r := Check(config.Config{DataDir: w.dir, Assistants: config.Assistants{GatewayURL: "https://" + host}}); len(r) == 0 || r[0].Status != onboard.Fail || !strings.Contains(r[0].Detail, f) {
					t.Errorf("doctor says %+v of a damaged %s", r, f)
				}
				if raw, _ := os.ReadFile(f); string(raw) != damaged {
					t.Errorf("%s was replaced", f)
				}
			}
		}
	})
}

// The clock that runs stops during sleep, and the wall clock can be set back.
func TestClocksThatJump(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		p.mute.Store(true)
		w.wall.Store(int64(time.Hour)) // asleep, and the link died meanwhile
		start := time.Now()
		p = <-w.links
		if d := time.Since(start); d > tick {
			t.Errorf("awake for %v before it dialed again", d)
		}
		w.refuse.Store(503)
		_ = p.CloseNow()
		w.quiet(time.Hour) // now it waits up to 5 minutes between two tries
		w.refuse.Store(0)
		w.wall.Store(int64(2 * time.Hour))
		start = time.Now()
		p = <-w.links
		if d := time.Since(start); d > tick {
			t.Errorf("awake for %v before it dialed again after a wait", d)
		}
		w.refuse.Store(503)
		_ = p.CloseNow()
		w.quiet(time.Hour)
		w.refuse.Store(0)
		w.wall.Store(int64(-time.Hour)) // set back
		start = time.Now()
		<-w.links
		if d := time.Since(start); d > retryMax {
			t.Errorf("a clock set back made the wait %v", d)
		}
	})
}

func TestSilentLinkIsReplaced(t *testing.T) {
	in(t, connected(one), func(w *world) {
		p := w.link(one)
		w.quiet(time.Hour) // pings are answered
		p.mute.Store(true)
		start := time.Now()
		<-w.links
		if d := time.Since(start); d < silentFor-2*tick || d > silentFor+tick {
			t.Errorf("replaced after %v", d)
		}
	})
}

// No id, key, question, answer or word of the gateway is logged, and State holds no secret.
func TestLogAndStateHoldNoSecrets(t *testing.T) {
	in(t, connected(one), func(w *world) {
		_ = w.link(one).Close(4408, "CANARY")
		p := w.link(one)
		p.ask(one, status)
		p.ask(one, canary)
		_ = p.Write(context.Background(), websocket.MessageText, []byte("CANARY"))
		w.link(one)
		w.mu.Lock()
		defer w.mu.Unlock()
		key, _ := os.ReadFile(filepath.Join(w.dir, "tls", "gateway_key"))
		state, _ := json.Marshal(w.l.State())
		for _, secret := range []string{"CANARY", w.l.key.id, base64.RawURLEncoding.EncodeToString(w.l.key.public), strings.Trim(string(key), "\"\n")} {
			if strings.Contains(w.logs+string(state), secret) {
				t.Errorf("%q is in the log or the state:\n%s%s", secret, w.logs, state)
			}
		}
		if strings.Contains(w.logs, one) || strings.Count(w.logs, "link_up") != 3 || !strings.Contains(w.logs, "mcp.call") {
			t.Errorf("the log:\n%s", w.logs)
		}
	})
}
