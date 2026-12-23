package gateway

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// requestFor is 15 minutes for the request, and 10 for the page opened last.
const requestFor = 25 * time.Minute

// Why the gateway did not do what the person asked.
var (
	ErrAway    = errors.New("the gateway is not answering")
	ErrRefused = errors.New("the gateway answers, but refused this")
	ErrKey     = errors.New("the gateway did not accept Sheepdog's key")
	ErrUnknown = errors.New("no such assistant or connection")
	ErrTooMany = errors.New("10 sign-ins were opened in 15 minutes: wait 15 minutes")
)

var aWord = regexp.MustCompile(`^[a-z ]{1,20}$`)

func (l *Link) oldLocked() bool {
	return l.since(l.opened) >= requestFor || l.c.Wall().Before(l.opened.wall.Add(-time.Minute))
}

// liveLocked is the request whose assistant may still connect.
func (l *Link) liveLocked() *Request {
	if r := l.book.Request; r != nil && (r.Ended == "" || r.Ended == "used") && !l.oldLocked() {
		return r
	}
	return nil
}

// joinsLocked uses the open request up for one new connection of its assistant.
func (l *Link) joinsLocked(assistant string) bool {
	r := l.liveLocked()
	if r == nil || r.Assistant != assistant {
		return false
	}
	l.book.Request = nil
	l.c.Log.Log("mcp", "mcp.connected", "", msg{"assistant": assistant})
	return true
}

// noteRequest notes how the open request stands.
func (l *Link) noteRequest(w waits) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.liveLocked() == nil {
		return
	}
	r := *l.book.Request
	if !w.Waiting {
		r.WaitingSince = time.Time{}
	} else if r.WaitingSince.IsZero() {
		r.WaitingSince = l.now().wall
	}
	if aWord.MatchString(w.Ended) {
		r.Ended = w.Ended
	}
	if r == *l.book.Request {
		return
	}
	l.book.Request = &r
	if l.noted++; l.noted < 50 { // more changes than a sign-in has: the gateway only makes us write
		_ = l.saveLocked()
	}
}

// shortName is as much of the computer's name as the gateway takes: 60 UTF-16 units.
func shortName(name string) string {
	name = cmp.Or(strings.TrimSpace(name), "Computer")
	n := 0
	for i, r := range name {
		if n += utf16.RuneLen(r); n > 60 {
			return name[:i]
		}
	}
	return name
}

// Open asks for a new sign-in, dialing first if need be, and returns its one-time link.
func (l *Link) Open(ctx context.Context, assistant string) (string, error) {
	if !slices.Contains(offers, assistant) {
		return "", ErrUnknown
	}
	f, err := l.ask(ctx, assistant, msg{"do": "open", "assistant": assistant, "computer": shortName(l.c.Computer)})
	return f.Link, err
}

// Numbers lets a sign-in from another browser show a number. False: no sign-in is open.
func (l *Link) Numbers(ctx context.Context) (bool, error) {
	f, err := l.ask(ctx, "", msg{"do": "numbers"})
	return f.Done, err
}

// Number passes on what the person typed. The answer is allowed, wrong, ended, nothing waits or empty.
func (l *Link) Number(ctx context.Context, number string) (string, error) {
	f, err := l.ask(ctx, "", msg{"do": "number", "number": number})
	if f.Result == "allowed" {
		l.noteRequest(waits{})
	}
	return f.Result, err
}

// ask is a question to the gateway. The one that opens a request names its assistant.
type ask struct {
	opens string
	sent  bool
	done  chan frame // closed when the link goes, or cannot come
}

// endAsksLocked ends those that were sent, or those that still wait for a link.
func (l *Link) endAsksLocked(sent bool) {
	for id, a := range l.asks {
		if a.sent == sent {
			delete(l.asks, id)
			close(a.done)
		}
	}
}

func (l *Link) openingLocked() bool {
	for _, a := range l.asks {
		if a.opens != "" {
			return true
		}
	}
	return false
}

// ask sends m and waits for the reply. Only one that opens a request waits for a link.
func (l *Link) ask(ctx context.Context, opens string, m msg) (frame, error) {
	a := &ask{opens: opens, done: make(chan frame, 1)}
	l.mu.Lock()
	l.last++
	id := strconv.Itoa(l.last)
	m["id"], l.asks[id] = id, a
	conn, up := l.conn, l.up
	l.stopped = l.stopped && opens == ""
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.asks, id)
		l.mu.Unlock()
	}()
	if conn == nil && opens != "" {
		select {
		case l.kick <- struct{}{}:
		default:
		}
		select {
		case <-up:
		case <-a.done:
			return frame{}, ErrKey
		case <-ctx.Done():
		}
	}
	l.mu.Lock()
	conn, a.sent = l.conn, true
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, answerIn)
	defer cancel()
	if conn == nil || write(ctx, conn, m) != nil {
		return frame{}, ErrAway
	}
	select {
	case f, ok := <-a.done:
		if ok && f.Error == "" {
			return f, nil
		} else if ok && f.Error == "too many" {
			return frame{}, ErrTooMany
		} else if ok {
			return frame{}, ErrRefused
		}
	case <-ctx.Done():
		if ctx.Err() == context.DeadlineExceeded {
			_ = conn.CloseNow() // dead, as after sleep: the next one gets a new link
		}
	}
	return frame{}, ErrAway
}

// replied hands a reply to whoever asked. A new request is noted here, in the order the frames
// came, and its link must be this gateway's own: a person will open it.
func (l *Link) replied(f frame) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.asks[f.ID]
	if a == nil {
		return
	}
	delete(l.asks, f.ID)
	if a.opens != "" && f.Error == "" {
		if strings.HasPrefix(f.Link, "https://"+l.host+"/start/"+l.key.id+"/") {
			l.opened, l.noted = l.now(), 0
			l.book.Request = &Request{Assistant: a.opens, OpenedAt: l.opened.wall}
			_ = l.saveLocked()
		} else {
			f.Error = "not our link"
		}
	}
	a.done <- f
}
