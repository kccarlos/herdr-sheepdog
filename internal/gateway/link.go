// Package gateway is this computer's end of the link to the gateway for assistants on the
// web (dev/design/0019-connect-assistants.md; the frames are in gateway/README.md). It dials
// out, and answers nothing yet.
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

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

const (
	retryMin = time.Second
	retryMax = 5 * time.Minute
	answerIn = 10 * time.Second
)

// Config is what a Link needs.
type Config struct {
	URL, DataDir string
	Log          logging.Logger
	HTTP         *http.Client // nil: a plain one
}

// Link is the link to one gateway.
type Link struct {
	c    Config
	host string
	key  key

	mu      sync.Mutex
	conn    *websocket.Conn // nil while down
	problem string
}

type msg = map[string]any

// frame is anything the gateway says.
type frame struct{ Type, Nonce string }

// New reads or makes the key. It does not dial: Run does.
func New(c Config) (*Link, error) {
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") != "" || u.User != nil {
		return nil, errors.New("gateway: the address must be https:// and a host name")
	}
	web := *cmp.Or(c.HTTP, http.DefaultClient) // our own copy: a redirect could lead back to this computer
	web.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.HTTP = &web
	l := &Link{c: c, host: strings.TrimSuffix(strings.ToLower(u.Host), ":443")} // as the gateway signs it
	if l.key, err = loadKey(filepath.Join(c.DataDir, "tls", "gateway_key")); err != nil {
		return nil, err
	}
	return l, nil
}

// State is what the person sees. It holds no key.
type State struct {
	Linked  bool   `json:"linked"`
	Problem string `json:"problem,omitempty"`
}

// State is how things stand now.
func (l *Link) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return State{Linked: l.conn != nil, Problem: l.problem}
}

// Run keeps the link up until ctx ends or the gateway refuses the key.
func (l *Link) Run(ctx context.Context) {
	wait := retryMin
	for ctx.Err() == nil {
		start := time.Now()
		code := websocket.CloseStatus(l.once(ctx))
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) >= time.Minute {
			wait = retryMin
		}
		problem := "The gateway is not answering."
		if code == 4401 {
			problem = "The gateway did not accept this computer's key."
		}
		l.mu.Lock()
		l.problem = problem
		l.mu.Unlock()
		l.c.Log.Log("mcp", "mcp.link_down", "", msg{"code": int(code)})
		if code == 4401 {
			return
		}
		if code == 4409 { // another process has this key: do not chase each other
			wait = retryMax
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait/2 + rand.N(wait/2)):
		}
		wait = min(2*wait, retryMax)
	}
}

// once is one link, from dialing to its end.
func (l *Link) once(ctx context.Context) error {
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
	l.conn, l.problem = conn, ""
	l.mu.Unlock()
	l.c.Log.Log("mcp", "mcp.link_up", "", nil)
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.conn = nil
	}()
	for {
		if _, err = read(ctx, conn); err != nil {
			return err
		}
	}
}

func read(ctx context.Context, conn *websocket.Conn) (f frame, err error) {
	_, raw, err := conn.Read(ctx)
	if err == nil && json.Unmarshal(raw, &f) != nil {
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
