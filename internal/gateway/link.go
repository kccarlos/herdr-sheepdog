// Package gateway is this computer's end of the link to the gateway for assistants on the
// web (dev/design/0019-connect-assistants.md; the frames are in gateway/README.md). It dials
// out while the daemon's own list has a connection, and answers nothing yet.
package gateway

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

const (
	tick      = 15 * time.Second // a ping every second one
	silentFor = 75 * time.Second
	retryMin  = time.Second
	retryMax  = 5 * time.Minute
	answerIn  = 10 * time.Second
)

// Config is what a Link needs.
type Config struct {
	URL, DataDir string
	Log          logging.Logger
	HTTP         *http.Client     // nil: a plain one
	Wall         func() time.Time // nil: time.Now
}

// Connection is one assistant that may ask.
type Connection struct {
	ID        string    `json:"id"`
	Assistant string    `json:"assistant"`
	Since     time.Time `json:"since"`
}

// book is assistants.json: our own list, which what the gateway says never adds to alone.
type book struct {
	Host        string       `json:"host"` // with another gateway, connect again
	Connections []Connection `json:"connections"`
}

// Link keeps the link while something needs it.
type Link struct {
	c    Config
	host string
	key  key

	mu      sync.Mutex
	book    book
	conn    *websocket.Conn // nil while down
	heard   moment
	slept   bool
	stopped bool
	problem string
}

type msg = map[string]any

// frame is anything the gateway says.
type frame struct{ Type, Nonce string }

// New reads or makes the key and the list. It does not dial: Run does.
func New(c Config) (*Link, error) {
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") != "" || u.User != nil {
		return nil, errors.New("gateway: the address must be https:// and a host name")
	}
	web := *cmp.Or(c.HTTP, http.DefaultClient) // our own copy: a redirect could lead back to this computer
	web.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.HTTP = &web
	if c.Wall == nil {
		c.Wall = time.Now
	}
	l := &Link{c: c, host: strings.TrimSuffix(strings.ToLower(u.Host), ":443")} // as the gateway signs it
	if l.key, err = loadKey(filepath.Join(c.DataDir, "tls", "gateway_key")); err != nil {
		return nil, err
	}
	path := filepath.Join(c.DataDir, "assistants.json")
	found, err := readJSON(path, &l.book)
	if err == nil && l.book.Host != l.host {
		if l.book = (book{Host: l.host}); found { // saved: the old address again must not bring them back
			err = factory.WriteJSON(path, l.book)
		}
	}
	return l, err
}

// State is what the person sees. It holds no key.
type State struct {
	Linked      bool         `json:"linked"`
	Problem     string       `json:"problem,omitempty"`
	Connections []Connection `json:"connections"`
}

// State is how things stand now.
func (l *Link) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return State{Linked: l.conn != nil, Problem: l.problem, Connections: append([]Connection{}, l.book.Connections...)}
}

// moment is one instant on two clocks: the first stops while the computer sleeps, the
// second can be set.
type moment struct{ run, wall time.Time }

func (l *Link) now() moment { return moment{time.Now(), l.c.Wall().Round(0)} }

// since is the longer of the two, so that neither sleep nor a clock set back buys time.
func (l *Link) since(m moment) time.Duration {
	return max(time.Since(m.run), l.c.Wall().Round(0).Sub(m.wall))
}

// wanted: no link without a connection, or with a key that was refused.
func (l *Link) wanted() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.stopped && len(l.book.Connections) > 0
}

// Run dials while the link is wanted, until ctx ends.
func (l *Link) Run(ctx context.Context) {
	wait := retryMin
	for ctx.Err() == nil && l.wanted() {
		start := l.now()
		code := websocket.CloseStatus(l.once(ctx))
		if ctx.Err() != nil {
			return
		}
		if l.since(start) >= time.Minute {
			wait = retryMin
		}
		l.mu.Lock()
		slept := l.slept
		l.slept, l.stopped, l.problem = false, code == 4401, "The gateway is not answering."
		if l.stopped {
			l.problem = "The gateway did not accept this computer's key."
		}
		l.mu.Unlock()
		l.c.Log.Log("mcp", "mcp.link_down", "", msg{"code": int(code)})
		if code == 4409 { // another process has this key: do not chase each other
			wait = retryMax
		}
		if !slept {
			l.pause(ctx, wait/2+rand.N(wait/2))
			wait = min(2*wait, retryMax)
		}
	}
}

// pause waits for d on either clock.
func (l *Link) pause(ctx context.Context, d time.Duration) {
	for start := l.now(); l.since(start) < d; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(tick, d-l.since(start))):
		}
	}
}

// once is one link, from dialing to its end.
func (l *Link) once(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	early, done := context.WithTimeout(ctx, answerIn)
	defer done()
	conn, _, err := websocket.Dial(early, "https://"+l.host+"/v1/link/"+l.key.id, &websocket.DialOptions{HTTPClient: l.c.HTTP})
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseNow() }()
	f, err := read(early, conn)
	if err != nil {
		return err
	}
	sig, err := l.key.sign(strings.Join([]string{"sheepdog-link-1", l.host, l.key.id, f.Nonce}, "\n"))
	if err != nil {
		return err
	}
	b64 := base64.RawURLEncoding.EncodeToString
	if err := write(early, conn, msg{"type": "hello", "key": b64(l.key.public), "sig": b64(sig)}); err != nil {
		return err
	}
	for f.Type != "welcome" { // it repeats what came before it
		if f, err = read(early, conn); err != nil {
			return err
		}
	}
	l.mu.Lock()
	l.conn, l.heard, l.problem = conn, l.now(), ""
	l.mu.Unlock()
	l.c.Log.Log("mcp", "mcp.link_up", "", nil)
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.conn = nil
	}()
	go l.keep(ctx, conn)
	for {
		if _, err = read(ctx, conn); err != nil {
			return err
		}
		l.mu.Lock()
		l.heard = l.now()
		l.mu.Unlock()
	}
}

// keep pings, and ends a link that is silent, as after sleep.
func (l *Link) keep(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for n := 1; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		l.mu.Lock()
		l.slept = l.since(l.heard) >= silentFor
		over := l.slept
		l.mu.Unlock()
		if over {
			_ = conn.CloseNow()
			return
		}
		if n%2 == 0 {
			_ = conn.Write(ctx, websocket.MessageText, []byte("ping")) // an error ends the read too
		}
	}
}

func read(ctx context.Context, conn *websocket.Conn) (f frame, err error) {
	_, raw, err := conn.Read(ctx)
	if err == nil && string(raw) != "pong" && json.Unmarshal(raw, &f) != nil {
		err = errors.New("not a frame") // the parser's own error would quote it
	}
	return f, err
}

func write(ctx context.Context, conn *websocket.Conn, m msg) error {
	ctx, cancel := context.WithTimeout(ctx, answerIn)
	defer cancel()
	raw, _ := json.Marshal(m) // strings and numbers always marshal
	return conn.Write(ctx, websocket.MessageText, raw)
}
