package gateway

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
)

const (
	maxAnswer = 32 << 10
	maxAtOnce = 8
	// A minute, for each connection, as in gateway/README.md. A tool call counts as both.
	maxCalls, maxQuestions = 30, 120
	maxListed              = 100 // connections in one list, those we ended included
)

// sites are the assistants we can connect: the host a plan's card shows, and the name a person reads.
var sites = map[string]struct{ host, name string }{
	"claude":  {"claude.ai", "Claude"},
	"grok":    {"grok.com", "Grok"},
	"muse":    {"muse.ai", "Meta Muse"},
	"chatgpt": {"chatgpt.com", "ChatGPT"},
	"gemini":  {"gemini.google.com", "Gemini"},
}

// Name is the name a person reads, or the id of one we do not know.
func Name(assistant string) string { return cmp.Or(sites[assistant].name, assistant) }

// logConnection says who came or went, by our own name for it and nothing else. The daemon.
// prefix shows the line at the default log level.
func (l *Link) logConnection(event, assistant string) {
	l.c.Log.Log("mcp", event, "", msg{"assistant": sites[assistant].name})
}

// answer puts one question to the tools. Who asks is on our own list, or gets nothing.
func (l *Link) answer(ctx context.Context, f frame) (status int, body string) {
	defer func() {
		if v := recover(); v != nil { // must not end the daemon
			l.c.Log.Log("mcp", "mcp.panic", "", msg{"stack": string(debug.Stack())})
			status, body = 422, "Sheepdog could not answer."
		}
	}()
	l.mu.Lock()
	i := slices.IndexFunc(l.book.Connections, func(c Connection) bool { return c.ID == f.Connection })
	if i < 0 {
		l.mu.Unlock()
		return 403, "This AI personal assistant is not connected to this computer."
	}
	by := mcp.Caller{Connection: f.Connection, Site: sites[l.book.Connections[i].Assistant].host}
	l.mu.Unlock()
	if !l.count(f.Connection, maxQuestions) {
		return 429, mcp.ErrTooMany.Error()
	}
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

// limited counts tool calls where they arrive, however the question was written, all tools
// together. It names each tool, so a new one does not compile until it is counted here.
type limited struct{ l *Link }

func (t limited) tooMany(by mcp.Caller) bool { return !t.l.count("tool "+by.Connection, maxCalls) }

func (t limited) Status(ctx context.Context, by mcp.Caller) (mcp.Status, error) {
	if t.tooMany(by) {
		return mcp.Status{}, mcp.ErrTooMany
	}
	return t.l.c.Tools.Status(ctx, by)
}

// ProposePlan leaves the limits on plans to the store, which keeps them for every caller.
func (t limited) ProposePlan(ctx context.Context, by mcp.Caller, p mcp.Proposal) (mcp.Proposed, error) {
	if t.tooMany(by) {
		return mcp.Proposed{}, mcp.ErrTooMany
	}
	got, err := t.l.c.Tools.ProposePlan(ctx, by, p)
	if err == nil {
		got.Uploads, got.HowToSend = t.l.fileLinks(ctx, by.Connection, got.ID)
	}
	return got, err
}

func (t limited) ReadPlan(ctx context.Context, by mcp.Caller, id string) (mcp.Progress, error) {
	if t.tooMany(by) {
		return mcp.Progress{}, mcp.ErrTooMany
	}
	return t.l.c.Tools.ReadPlan(ctx, by, id)
}

// count refuses the one over the limit, and logs that once a minute.
func (l *Link) count(what string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lately := slices.DeleteFunc(l.calls[what], func(t time.Time) bool { return time.Since(t) >= time.Minute })
	ok := len(lately) < limit
	if ok {
		lately = append(lately, time.Now())
	} else if time.Since(l.scolded[what]) >= time.Minute {
		l.scolded[what] = time.Now()
		l.c.Log.Log("mcp", "mcp.limit", "", msg{"a_minute": limit})
	}
	l.calls[what] = lately
	return ok
}

// compare holds the gateway's list against ours. One that is gone there is gone here. One it
// adds counts only as the answer to our open request, once; any other is ended there, and only
// one that was ours is noted, so that the gateway decides nothing we keep.
func (l *Link) compare(ctx context.Context, conn *websocket.Conn, theirs []listed) error {
	if theirs == nil {
		return nil // not in this frame
	}
	l.mu.Lock()
	if len(theirs)+len(l.told) > maxListed || slices.ContainsFunc(theirs, func(t listed) bool { return len(t.ID) > maxListed }) {
		l.mu.Unlock()
		return errors.New("not a list of ours")
	}
	ours := slices.DeleteFunc(slices.Clone(l.book.Connections), func(c Connection) bool {
		return !slices.ContainsFunc(theirs, func(t listed) bool { return t.ID == c.ID })
	})
	in := func(list []Connection, id string) bool {
		return slices.ContainsFunc(list, func(c Connection) bool { return c.ID == id })
	}
	added := ""
	for _, t := range theirs {
		if t.ID != mcp.Local.Connection && !in(ours, t.ID) && !slices.Contains(l.book.Cut, t.ID) && !l.told[t.ID] && l.joinsLocked(t.Assistant) { // it replaces the assistant's older one
			ours = append(slices.DeleteFunc(ours, func(c Connection) bool { return c.Assistant == t.Assistant }), Connection{t.ID, t.Assistant, l.now().wall})
			added = t.Assistant // one of sites: it is the one our request names
		}
	}
	cut := slices.Clone(l.book.Cut)
	for _, c := range l.book.Connections {
		if !in(ours, c.ID) {
			cut = append(cut, c.ID)
			if !slices.ContainsFunc(ours, func(o Connection) bool { return o.Assistant == c.Assistant }) { // not replaced by a newer one
				l.logConnection("daemon.assistant_disconnected", c.Assistant)
			}
		}
	}
	cut = slices.DeleteFunc(cut, func(id string) bool { // our own ids only, in our order
		return !slices.ContainsFunc(theirs, func(t listed) bool { return t.ID == id })
	})
	var tell []string
	for _, t := range theirs {
		if in(ours, t.ID) {
			continue
		}
		if !l.told[t.ID] {
			l.told[t.ID] = true
			tell = append(tell, t.ID)
		}
	}
	if l.unsaved || !slices.Equal(ours, l.book.Connections) || !slices.Equal(cut, l.book.Cut) {
		l.book.Connections, l.book.Cut = ours, cut
		_ = l.saveLocked()
	}
	l.mu.Unlock()
	if added != "" && l.c.Connected != nil {
		l.c.Connected(added, sites[added].name)
	}
	for _, id := range tell {
		if err := write(ctx, conn, msg{"id": "cut", "do": "disconnect", "connection": id}); err != nil {
			return err
		}
	}
	return nil
}

var errUnsaved = errors.New("it is disconnected, but that could not be saved yet: is the disk full? Sheepdog keeps trying")

// Disconnect ends a connection here at once, then there: now, or when the gateway answers again.
func (l *Link) Disconnect(ctx context.Context, id string) error {
	l.mu.Lock()
	i := slices.IndexFunc(l.book.Connections, func(c Connection) bool { return c.ID == id })
	if i < 0 {
		l.mu.Unlock()
		return ErrUnknown
	}
	l.logConnection("daemon.assistant_disconnected", l.book.Connections[i].Assistant)
	l.book.Connections, l.book.Cut = slices.Delete(l.book.Connections, i, i+1), append(l.book.Cut, id)
	err, conn := l.saveLocked(), l.conn
	if conn != nil {
		l.told[id] = true
	}
	l.mu.Unlock()
	if conn != nil {
		_ = write(ctx, conn, msg{"id": "cut", "do": "disconnect", "connection": id}) // if it fails, the next welcome shows it
	}
	if err != nil {
		return errUnsaved
	}
	return nil
}
