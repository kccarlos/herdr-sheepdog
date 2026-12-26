// Package gateway is this computer's end of the link to the gateway for assistants on the
// web (dev/design/0019-connect-assistants.md; the frames are in gateway/README.md). It dials
// out, and what comes in reaches the assistants' tools and nothing else. The gateway is not
// trusted: the daemon keeps its own list of connections and its own limits.
package gateway

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
)

const (
	tick      = 15 * time.Second // a ping every second one
	silentFor = 75 * time.Second
	retryMin  = time.Second
	retryMax  = 5 * time.Minute
	answerIn  = 10 * time.Second
	maxFrame  = 512 << 10 // a question of 64 KB, escaped as JSON
)

// Config is what a Link needs. Tools is all that a question can reach.
type Config struct {
	URL, DataDir, Computer, Version string
	Tools                           mcp.Sheepdog
	Log                             logging.Logger
	HTTP                            *http.Client     // nil: a plain one
	Wall                            func() time.Time // nil: time.Now
	// Connected is told of each new connection after it is saved; nil: nobody. No word of the gateway's
	// is in it. It is told once, but again after a restart if the save had failed.
	Connected func(assistant, name string)
}

// Connection is one assistant that may ask.
type Connection struct {
	ID        string    `json:"id"`
	Assistant string    `json:"assistant"`
	Since     time.Time `json:"since"`
}

// Request is the sign-in the person opened. Ended is the gateway's word for how it ended:
// after "used" the assistant comes for its token.
type Request struct {
	Assistant string    `json:"assistant"`
	OpenedAt  time.Time `json:"opened_at"`
	Ended     string    `json:"ended,omitempty"`
}

// book is assistants.json: our own list, which what the gateway says never adds to alone.
type book struct {
	Host        string       `json:"host"` // with another gateway, connect again
	Connections []Connection `json:"connections"`
	Request     *Request     `json:"request,omitempty"`
	Cut         []string     `json:"cut,omitempty"` // ended here, not yet confirmed there: may never come back
	Sent        *sentFiles   `json:"sent,omitempty"`
}

// Link keeps the link while something needs it.
type Link struct {
	// Files takes what assistants send for their plans; nil: they cannot. Set it before Run.
	Files Files

	c          Config
	host, path string
	key        key
	kick       chan struct{} // dial now
	busy       chan struct{}
	filing     chan struct{} // one file at a time

	mu      sync.Mutex
	book    book
	opened  moment          // the open request's age counts from here
	conn    *websocket.Conn // nil while down
	up      chan struct{}   // closed while up
	heard   moment
	slept   bool
	stopped bool
	problem string
	last    int
	asks    map[string]*ask
	told    map[string]bool // connections we ended on this link
	links   map[string]fileLink
	calls   map[string][]time.Time
	scolded map[string]time.Time // when a refusal was last logged
	unsaved bool
}

type msg = map[string]any

// frame is anything the gateway says.
type frame struct {
	Type, ID, Nonce, Connection, Body string
	Link, Error, Ended                string
	Links                             []string
	Headers                           map[string]string
	Connections                       []listed
	Request                           *struct{ Ended string }
}

type listed struct{ ID, Assistant string }

// New reads or makes the key and the list. It does not dial: Run does.
func New(c Config) (*Link, error) {
	host := config.GatewayHost(c.URL)
	if host == "" {
		return nil, errors.New("gateway: the address must be https:// and a host name")
	}
	web := *cmp.Or(c.HTTP, http.DefaultClient) // our own copy: a redirect could lead back to this computer
	web.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.HTTP = &web
	if c.Wall == nil {
		c.Wall = time.Now
	}
	l := &Link{c: c, host: strings.TrimSuffix(host, ":443"), // as the gateway signs it
		path: filepath.Join(c.DataDir, "assistants.json"), kick: make(chan struct{}, 1), busy: make(chan struct{}, maxAtOnce), filing: make(chan struct{}, 1), up: make(chan struct{}),
		asks: map[string]*ask{}, links: map[string]fileLink{}, calls: map[string][]time.Time{}, scolded: map[string]time.Time{}}
	var err error
	if l.key, err = loadKey(filepath.Join(c.DataDir, "tls", "gateway_key")); err != nil {
		return nil, err
	}
	found, err := readJSON(l.path, &l.book)
	if err == nil && l.book.Host != l.host {
		for _, was := range l.book.Connections {
			l.logConnection("daemon.assistant_disconnected", was.Assistant)
		}
		if l.book = (book{Host: l.host}); found { // saved: the old address again must not bring them back
			err = factory.WriteJSON(l.path, l.book)
		}
	}
	l.opened = l.now()
	if r := l.book.Request; r != nil {
		l.opened.wall = r.OpenedAt
	}
	return l, err
}

// State is what the person sees. It holds no key and no sign-in link.
type State struct {
	Computer    string       `json:"computer"` // as the sign-in page names it
	Host        string       `json:"host"`     // the gateway's
	Offers      []string     `json:"offers"`   // the assistants a page may show
	Linked      bool         `json:"linked"`
	Problem     string       `json:"problem,omitempty"`
	Connections []Connection `json:"connections"`
	Request     *Request     `json:"request,omitempty"`
}

// offers are those of sites that a page shows and Open takes. Add one when its sign-in has been tried for real.
var offers = []string{"claude", "chatgpt", "grok", "gemini", "muse"}

// State is how things stand now.
func (l *Link) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := State{Computer: shortName(l.c.Computer), Host: l.host, Offers: offers, Linked: l.conn != nil, Connections: append([]Connection{}, l.book.Connections...)}
	if l.stopped || l.wantedLocked() { // else nobody dials, and nothing is wrong
		s.Problem = l.problem
	}
	if r := l.book.Request; r != nil && !l.oldLocked() {
		s.Request = new(*r)
	}
	return s
}

func (l *Link) saveLocked() error {
	err := factory.WriteJSON(l.path, l.book)
	if err != nil && !l.unsaved {
		l.c.Log.Log("mcp", "mcp.save_error", "", msg{"error": err.Error()})
	}
	l.unsaved = err != nil
	return err
}

// saveAgain tries what could not be saved until it is, whatever the link does.
func (l *Link) saveAgain(ctx context.Context) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-t.C:
			l.mu.Lock()
			if l.unsaved {
				_ = l.saveLocked()
			}
			l.mu.Unlock()
		}
	}
}

// moment is one instant on two clocks: the first stops while the computer sleeps, the
// second can be set.
type moment struct{ run, wall time.Time }

func (l *Link) now() moment { return moment{time.Now(), l.c.Wall().Round(0)} }

// since is the longer of the two, so that neither sleep nor a clock set back buys time.
func (l *Link) since(m moment) time.Duration {
	return max(time.Since(m.run), l.c.Wall().Round(0).Sub(m.wall))
}

// wanted: no link without a request, a connection, or a Disconnect to pass on.
func (l *Link) wanted() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.wantedLocked()
}

func (l *Link) wantedLocked() bool {
	return !l.stopped && (l.openingLocked() || len(l.book.Connections) > 0 || len(l.book.Cut) > 0 || l.liveLocked() != nil)
}

// Run dials while the link is wanted, until ctx ends.
func (l *Link) Run(ctx context.Context) {
	go l.saveAgain(ctx)
	wait := retryMin
	for ctx.Err() == nil {
		if !l.wanted() {
			select {
			case <-ctx.Done():
			case <-l.kick:
			}
			continue
		}
		start := l.now()
		code := websocket.CloseStatus(l.once(ctx))
		if ctx.Err() != nil || !l.wanted() {
			continue
		}
		if l.since(start) >= time.Minute {
			wait = retryMin
		}
		l.mu.Lock()
		slept := l.slept
		l.slept, l.stopped, l.problem = false, code == 4401, "The gateway is not answering."
		if l.stopped {
			l.problem = "The gateway did not accept Sheepdog's key. Connect again."
			l.endAsksLocked(false)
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

// pause waits for d on either clock, or until someone presses a button.
func (l *Link) pause(ctx context.Context, d time.Duration) {
	for start := l.now(); l.since(start) < d; {
		select {
		case <-ctx.Done():
			return
		case <-l.kick:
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
	conn.SetReadLimit(maxFrame)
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
	l.conn, l.heard, l.problem, l.told = conn, l.now(), "", map[string]bool{}
	close(l.up)
	l.mu.Unlock()
	l.c.Log.Log("mcp", "mcp.link_up", "", nil)
	defer l.down()
	go l.keep(ctx, conn)
	for {
		if err := l.handle(ctx, conn, f); err != nil {
			return err
		}
		if f, err = read(ctx, conn); err != nil {
			return err
		}
		l.mu.Lock()
		l.heard = l.now()
		l.mu.Unlock()
	}
}

func (l *Link) down() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conn, l.up = nil, make(chan struct{})
	l.endAsksLocked(true)
}

// keep pings, and ends a link that is silent, as after sleep, or that nothing needs.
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
		if over || !l.wanted() {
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

func (l *Link) handle(ctx context.Context, conn *websocket.Conn, f frame) error {
	switch f.Type {
	case "welcome", "connections":
		if f.Request != nil {
			l.noteRequest(f.Request.Ended)
		}
		return l.compare(ctx, conn, f.Connections)
	case "request":
		l.noteRequest(f.Ended)
	case "reply":
		if l.replied(f); f.ID == "cut" {
			return write(ctx, conn, msg{"id": "list", "do": "connections"})
		}
		return l.compare(ctx, conn, f.Connections)
	case "call":
		select {
		case l.busy <- struct{}{}:
			go func() {
				defer func() { <-l.busy }()
				status, body := l.answer(ctx, f)
				_ = write(ctx, conn, msg{"type": "answer", "id": f.ID, "status": status, "body": body})
			}()
		default:
			return write(ctx, conn, msg{"type": "answer", "id": f.ID, "status": 429, "body": "Too many questions at once."})
		}
	case "file":
		select {
		case l.filing <- struct{}{}:
			go func() {
				defer func() { <-l.filing }()
				status, body := l.file(ctx, f)
				_ = write(ctx, conn, msg{"type": "answer", "id": f.ID, "status": status, "body": body})
			}()
		default:
			return write(ctx, conn, msg{"type": "answer", "id": f.ID, "status": 429, "body": "Another file is on its way to this computer."})
		}
	}
	return nil
}
