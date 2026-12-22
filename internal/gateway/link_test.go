package gateway

import (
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
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
)

const (
	host = "gateway.test"
	one  = "connection-0001"
)

// world is a gateway in memory with one computer. Its time is synctest's.
type world struct {
	t      *testing.T
	l      *Link
	dir    string
	refuse atomic.Int32 // an HTTP status instead of a link
	links  chan *peer
	stop   func()
	dials  []time.Time
}

// peer is the gateway's side of one link.
type peer struct {
	*websocket.Conn
	t *testing.T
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

func (w *world) Log(string, string, string, any) {}

// in runs f in a bubble.
func in(t *testing.T, f func(*world)) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t, dir: t.TempDir()}
		w.start()
		f(w)
		w.stop()
	})
}

func (w *world) start() {
	pipes, links := make(listener), make(chan *peer, 1000)
	srv := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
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
	l, err := New(Config{URL: "https://" + host, DataDir: w.dir, Log: w, HTTP: &http.Client{Transport: tr}})
	if err != nil {
		w.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { l.Run(ctx); close(over) }()
	w.l, w.links = l, links
	w.stop = func() { cancel(); <-over; close(pipes); _ = srv.Close() }
}

// proven checks the computer's proof as gateway/src/link.ts does, then leaves the welcome to the test.
func (w *world) proven(r *http.Request, c *websocket.Conn, links chan *peer) {
	p := &peer{Conn: c, t: w.t}
	p.say(msg{"type": "challenge", "nonce": "n-1"})
	_, raw, _ := c.Read(context.Background())
	var f struct{ Type, Key, Sig string }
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
		for err == nil {
			_, _, err = c.Read(context.Background())
		}
		_ = c.CloseNow()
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

func TestRedial(t *testing.T) {
	for _, code := range []int{4410, 4408, 4429, 1006, 503} {
		in(t, func(w *world) {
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
	in(t, func(w *world) {
		_ = (<-w.links).Close(4401, "")
		w.quiet(24 * time.Hour)
		if s := w.l.State(); !strings.Contains(s.Problem, "did not accept this computer's key") {
			t.Errorf("%+v", s)
		}
	})
	in(t, func(w *world) { // two copies of one data folder do not chase each other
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
	in(t, func(w *world) {
		w.link(one)
		key := filepath.Join(w.dir, "tls", "gateway_key")
		if st, err := os.Stat(key); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%v %v", st, err)
		}
		again, err := New(Config{URL: "https://GATEWAY.test:443/", DataDir: w.dir})
		if err != nil || again.key.id != w.l.key.id || again.host != host {
			t.Fatalf("opened again: %v", err)
		}
		for _, bad := range []string{"", "http://gateway.test", "https://", "https://gateway.test/path", "https://me@gateway.test"} {
			if _, err := New(Config{URL: bad, DataDir: w.dir}); err == nil {
				t.Errorf("took the address %q", bad)
			}
		}
		for _, damaged := range []string{"damaged", `"AAAA"`} {
			_ = os.WriteFile(key, []byte(damaged), 0o600)
			if _, err := New(Config{URL: "https://" + host, DataDir: w.dir}); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("a damaged key: %v", err)
			}
			if raw, _ := os.ReadFile(key); string(raw) != damaged {
				t.Error("the key was replaced")
			}
		}
	})
}
