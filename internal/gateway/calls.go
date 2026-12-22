package gateway

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
)

const (
	maxAnswer = 32 << 10
	maxAtOnce = 8
	maxCalls  = 30 // a minute, for each connection
)

// sites are the assistants we can connect, and what a plan's card calls each.
var sites = map[string]string{"claude": "claude.ai"}

// answer puts one question to the tools. Who asks is on our own list, or gets nothing.
func (l *Link) answer(ctx context.Context, f frame) (int, string) {
	l.mu.Lock()
	i := slices.IndexFunc(l.book.Connections, func(c Connection) bool { return c.ID == f.Connection })
	if i < 0 {
		l.mu.Unlock()
		return 403, "This assistant is not connected to this computer."
	}
	by := mcp.Caller{Connection: f.Connection, Site: sites[l.book.Connections[i].Assistant]}
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, answerIn)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "/mcp", strings.NewReader(f.Body))
	if err != nil {
		return 400, "Not a question."
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range f.Headers {
		if k = http.CanonicalHeaderKey(k); k == "Mcp-Protocol-Version" || k == "Mcp-Method" || k == "Mcp-Name" {
			r.Header.Set(k, v)
		}
	}
	w := &response{status: 200, header: http.Header{}}
	mcp.Handler(limited{l}, by, l.c.Version, l.c.Log).ServeHTTP(w, r)
	if w.body.Len() > maxAnswer {
		return 413, "The answer was too long to pass on."
	}
	return w.status, w.body.String()
}

type response struct {
	status int
	header http.Header
	body   strings.Builder
}

func (w *response) Header() http.Header         { return w.header }
func (w *response) WriteHeader(s int)           { w.status = s }
func (w *response) Write(p []byte) (int, error) { return w.body.Write(p) }

// limited counts tool calls where they arrive, however the question was written. It names
// each tool, so a new one does not compile until it is counted here.
type limited struct{ l *Link }

func (t limited) Status(ctx context.Context, by mcp.Caller) (mcp.Status, error) {
	if !t.l.count(by.Connection) {
		return mcp.Status{}, errors.New("too many calls")
	}
	return t.l.c.Tools.Status(ctx, by)
}

func (l *Link) count(connection string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lately := slices.DeleteFunc(l.calls[connection], func(t time.Time) bool { return time.Since(t) >= time.Minute })
	ok := len(lately) < maxCalls
	if ok {
		lately = append(lately, time.Now())
	}
	l.calls[connection] = lately
	return ok
}

// compare holds the gateway's list against ours. One that is gone there is gone here. One it
// adds counts only as the answer to our open request, once; any other is ended there.
func (l *Link) compare(ctx context.Context, conn *websocket.Conn, theirs []listed) error {
	if theirs == nil {
		return nil // not in this frame
	}
	l.mu.Lock()
	ours := slices.DeleteFunc(slices.Clone(l.book.Connections), func(c Connection) bool {
		return !slices.ContainsFunc(theirs, func(t listed) bool { return t.ID == c.ID })
	})
	has := func(t listed) bool { return slices.ContainsFunc(ours, func(c Connection) bool { return c.ID == t.ID }) }
	for _, t := range theirs {
		if !has(t) && !slices.Contains(l.book.Cut, t.ID) && l.joinsLocked(t.Assistant) { // it replaces the assistant's older one
			ours = append(slices.DeleteFunc(ours, func(c Connection) bool { return c.Assistant == t.Assistant }), Connection{t.ID, t.Assistant, l.now().wall})
		}
	}
	l.book.Connections, l.book.Cut = ours, nil
	var tell []string
	for _, t := range theirs {
		if has(t) {
			continue
		}
		l.book.Cut = append(l.book.Cut, t.ID)
		if !l.told[t.ID] {
			l.told[t.ID] = true
			tell = append(tell, t.ID)
		}
	}
	_ = l.saveLocked()
	l.mu.Unlock()
	for _, id := range tell {
		if err := write(ctx, conn, msg{"id": "cut", "do": "disconnect", "connection": id}); err != nil {
			return err
		}
	}
	return nil
}

// Disconnect ends a connection here at once, then there: now, or when the gateway answers again.
func (l *Link) Disconnect(ctx context.Context, id string) error {
	l.mu.Lock()
	i := slices.IndexFunc(l.book.Connections, func(c Connection) bool { return c.ID == id })
	if i < 0 {
		l.mu.Unlock()
		return errors.New("no such connection")
	}
	l.book.Connections, l.book.Cut = slices.Delete(l.book.Connections, i, i+1), append(l.book.Cut, id)
	err, conn := l.saveLocked(), l.conn
	if conn != nil {
		l.told[id] = true
	}
	l.mu.Unlock()
	if conn != nil {
		_ = write(ctx, conn, msg{"id": "cut", "do": "disconnect", "connection": id}) // if it fails, the next welcome shows it
	}
	return err
}
