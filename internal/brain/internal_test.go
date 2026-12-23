package brain

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// recLog records structured events (internal tests).
type recLog struct {
	mu     sync.Mutex
	events []logging.Line
}

func (l *recLog) Log(source, typ, paneID string, payload any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, logging.Line{Source: source, Type: typ, PaneID: paneID, Payload: payload})
}

func (l *recLog) ofType(typ string) []logging.Line {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []logging.Line
	for _, e := range l.events {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func payload(e logging.Line) map[string]any {
	m, _ := e.Payload.(map[string]any)
	return m
}

// The turn lock hands over to user waiters first, survives a cancelled
// waiter, and keeps at most one event waiter per key: a newer event turn
// about the same agent replaces the queued one, which gets ErrCoalesced.
func TestTurnLock(t *testing.T) { synctest.Test(t, testTurnLock) }

func testTurnLock(t *testing.T) {
	var l turnLock
	acquire := func(ctx context.Context, ceo bool, key string) error {
		_, err := l.acquire(ctx, ceo, key)
		return err
	}
	if err := acquire(context.Background(), false, "auth"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- acquire(ctx, true, "") }()
	waitWaiting(t, &l, 1, 1)
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled waiter got %v", err)
	}
	got := make(chan string, 4)
	// next bounds a wait for the next outcome, so a lock that never hands
	// over fails in seconds instead of hanging the package.
	next := func() string {
		t.Helper()
		select {
		case a := <-got:
			return a
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for a turn's outcome")
			return ""
		}
	}
	go func() {
		err := acquire(context.Background(), false, "auth")
		switch {
		case errors.Is(err, ErrCoalesced):
			got <- "event1 coalesced"
		case err == nil:
			got <- "event1"
			l.release()
		}
	}()
	waitWaiting(t, &l, 0, 1)
	go func() {
		if err := acquire(context.Background(), true, ""); err == nil {
			got <- "ceo"
			l.release()
		}
	}()
	waitWaiting(t, &l, 1, 2)
	// A second event about auth replaces the queued first one at once;
	// one about docs queues behind it.
	go func() {
		replaced, err := l.acquire(context.Background(), false, "auth")
		if err == nil {
			if replaced {
				got <- "event2 (replaced one)"
			} else {
				got <- "event2"
			}
			l.release()
		}
	}()
	if a := next(); a != "event1 coalesced" {
		t.Errorf("first = %s", a)
	}
	go func() {
		if err := acquire(context.Background(), false, "docs"); err == nil {
			got <- "docs"
			l.release()
		}
	}()
	waitWaiting(t, &l, 1, 3)
	l.release()
	if a, b, c := next(), next(), next(); a != "ceo" || b != "event2 (replaced one)" || c != "docs" {
		t.Errorf("order = %s, %s, %s", a, b, c)
	}
	if err := acquire(context.Background(), false, ""); err != nil {
		t.Errorf("lock not free: %v", err)
	}
	l.release()
	// A coalesced waiter whose context ends at the same time holds
	// nothing: the lock stays with the holder.
	if err := acquire(context.Background(), false, "x"); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	errc2 := make(chan error, 1)
	go func() { errc2 <- acquire(ctx2, false, "auth") }()
	waitWaiting(t, &l, 0, 1)
	l.mu.Lock()
	w := l.event[0]
	l.mu.Unlock()
	cancel2()
	<-errc2
	if l.remove(w) {
		t.Error("cancelled waiter still queued")
	}
	l.release()
}

// waitWaiting lets every goroutine of the bubble run until it waits, then
// checks that the lock queues ceo user turns and all turns in all, so the
// next step starts from a known queue.
func waitWaiting(t *testing.T, l *turnLock, ceo, all int) {
	t.Helper()
	synctest.Wait()
	if l.ceoWaiting() != ceo || l.waiting() != all {
		t.Fatalf("ceoWaiting=%d waiting=%d, want %d and %d", l.ceoWaiting(), l.waiting(), ceo, all)
	}
}

// cutPoint never splits a tool call from its result.
func TestCutPoint(t *testing.T) {
	w := []entry{
		{msg: Message{Kind: KindCEOUtterance, Tokens: 10}},
		{msg: Message{Kind: KindRequest, Tokens: 10}},
		{msg: Message{Kind: KindToolCall, Tokens: 10}},
		{msg: Message{Kind: KindToolResult, Tokens: 10}},
		{msg: Message{Kind: KindReply, Tokens: 10}},
		{msg: Message{Kind: KindCEOUtterance, Tokens: 10}},
		{msg: Message{Kind: KindRequest, Tokens: 10}},
		{msg: Message{Kind: KindReply, Tokens: 10}},
	}
	if got := cutPoint(w, 25); got != 5 {
		t.Errorf("cut = %d, want 5", got)
	}
	if got := cutPoint(w, 75); got != 0 {
		t.Errorf("cut past the end = %d, want 0", got)
	}
	// A pruned stub replaces the content but keeps the metadata.
	m := Message{Kind: KindToolResult, Content: strings.Repeat("x", 100), ToolResult: &ToolResult{Name: ToolReadScreen, Summary: "screen of auth, 12 lines"}}
	if s := stubFor(m); s != "[screen of auth, 12 lines, pruned]" {
		t.Errorf("stub = %q", s)
	}
	if s := stubFor(Message{Kind: KindToolResult, ToolResult: &ToolResult{Name: ToolRunCLI}}); s != "[run_cli result, pruned]" {
		t.Errorf("stub = %q", s)
	}
}

func TestParseReplyAndHelpers(t *testing.T) {
	r, err := parseReply(`Here you go: {"spoken": "Hi.", "detail": "d", "needs_user": true, "options": ["a", "b"], "clarify": false}`, false)
	if err != nil || r.Spoken != "Hi." || !r.NeedsUser || len(r.Options) != 2 {
		t.Errorf("parse = %+v %v", r, err)
	}
	// The ear contract: the old shape (no ask) parses with an empty Ask;
	// the new one carries the question separately; a bare ask is the line.
	if r, err := parseReply(`{"spoken": "Auth finished.", "detail": "d"}`, false); err != nil || r.Ask != "" || r.Spoken != "Auth finished." {
		t.Errorf("old shape = %+v %v", r, err)
	}
	if r, err := parseReply(`{"spoken": "Auth finished. ", "ask": " Shall I run the tests? ", "detail": "Tests check the code still works."}`, false); err != nil || r.Ask != "Shall I run the tests?" || r.Spoken != "Auth finished." || r.Detail != "Tests check the code still works." {
		t.Errorf("with ask = %+v %v", r, err)
	}
	if r, err := parseReply(`{"spoken": "", "ask": "Which agent do you mean?", "clarify": true}`, false); err != nil || r.Spoken != "Which agent do you mean?" || r.Ask != "" {
		t.Errorf("ask only = %+v %v", r, err)
	}
	if _, err := parseReply(`{"spoken": ""}`, false); err == nil {
		t.Error("empty spoken accepted")
	}
	// An event turn may answer "nothing to add".
	if r, err := parseReply(`{"spoken": "", "detail": "sufficient", "relates_to": "the rerun"}`, true); err != nil || r.Spoken != "" || r.RelatesTo != "the rerun" {
		t.Errorf("empty spoken for an event turn = %+v %v", r, err)
	}
	if got := keysArg([]any{"Down", "enter"}); strings.Join(got, ",") != "down,enter" {
		t.Errorf("keysArg = %v", got)
	}
	if got := keysArg("y enter"); strings.Join(got, ",") != "y,enter" {
		t.Errorf("keysArg string = %v", got)
	}
	if got := ago(90 * time.Second); got != "1 min" {
		t.Errorf("ago = %s", got)
	}
	if slug("The one rail") != "rail" || slug("Answer contract") != "contract" || slug("Tools") != "tools" || slug("For the ear") != "ear" || slug("Explaining") != "explaining" {
		t.Errorf("slug = %s %s %s", slug("The one rail"), slug("Answer contract"), slug("Tools"))
	}
	if d, ok := retryDelay(errors.New(`{"retryDelay": "12s"}`)); !ok || d != 12*time.Second {
		t.Errorf("retryDelay = %v %v", d, ok)
	}
	if !isRateLimited(genai.APIError{Code: 429}) || !isRateLimited(errors.New("RESOURCE_EXHAUSTED")) || isRateLimited(errors.New("nope")) {
		t.Error("isRateLimited")
	}
	// An address that holds the number says nothing about the limit, and an
	// API error's status decides over its words.
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{errors.New("Error 429, Message: slow down"), true},
		{errors.New(`Post "http://127.0.0.1:42987/v1/models/m:generateContent": context deadline exceeded`), false},
		{errors.New(`Post "https://example.com/v1/projects/gen-lang-client-0429/x": context deadline exceeded`), false},
		{errors.New("read tcp 192.0.2.1:54293->192.0.2.2:443: read: connection reset by peer"), false},
		{errors.New("read tcp [2001:db8::1]:429->[2001:db8::2]:443: i/o timeout"), false},
		{genai.APIError{Code: 400, Message: "the input token count 429 exceeds the limit"}, false},
	} {
		if got := isRateLimited(tc.err); got != tc.want {
			t.Errorf("isRateLimited(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

// Only a per-day refusal from Google has a known reset: midnight in
// California, in winter and in summer time.
func TestQuotaReset(t *testing.T) {
	day := errors.New("quota exceeded: requests per day limit exceeded")
	for _, tc := range []struct {
		provider  string
		err       error
		now, want string // UTC; want "" is no known reset
	}{
		{ProviderGemini, day, "2026-12-22T06:06:00Z", "2026-12-22T08:00:00Z"},
		{ProviderGemini, day, "2026-07-01T07:30:00Z", "2026-07-02T07:00:00Z"},
		{ProviderGemini, errors.New("You exceeded your current quota"), "2026-12-22T06:06:00Z", ""},
		{ProviderGemini, errors.New("You exceeded your current quota: per minute, not per day"), "2026-12-22T06:06:00Z", ""},
		{ProviderDeepSeek, day, "2026-12-22T06:06:00Z", ""},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		got, ok := quotaReset(tc.provider, tc.err, now)
		if ok != (tc.want != "") || (ok && got.Format(time.RFC3339) != tc.want) {
			t.Errorf("%s %v at %s = %v, %v; want %q", tc.provider, tc.err, tc.now, got, ok, tc.want)
		}
	}
}
