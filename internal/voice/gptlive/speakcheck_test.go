package gptlive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// checkServer is a fake Live endpoint for one speak check: it answers
// session.started, records the start and the next client event, and
// answers that with reply. got gets the start's model and the second
// event; closed is closed when a session.close arrives.
type checkServer struct {
	srv    *httptest.Server
	model  chan string
	second chan appendEvent
	closed chan struct{}
}

func newCheckServer(t *testing.T, reply []string) *checkServer {
	t.Helper()
	cs := &checkServer{model: make(chan string, 1), second: make(chan appendEvent, 1), closed: make(chan struct{})}
	cs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		defer func() { _ = c.CloseNow() }()
		ctx := r.Context()
		_, msg, err := c.Read(ctx)
		if err != nil {
			return
		}
		var start startEvent
		_ = json.Unmarshal(msg, &start)
		cs.model <- start.Session.Model
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"session.started","session":{"id":"s1"}}`))
		_, msg, err = c.Read(ctx)
		if err != nil {
			return
		}
		var ev appendEvent
		_ = json.Unmarshal(msg, &ev)
		cs.second <- ev
		for _, m := range reply {
			_ = c.Write(ctx, websocket.MessageText, []byte(m))
		}
		for {
			_, msg, err := c.Read(ctx)
			if err != nil {
				return
			}
			if strings.Contains(string(msg), `"session.close"`) {
				close(cs.closed)
			}
		}
	}))
	t.Cleanup(cs.srv.Close)
	return cs
}

func (cs *checkServer) check(ctx context.Context, model string) error {
	cfg := Config{APIKey: "test-key", Model: model, URL: "ws" + strings.TrimPrefix(cs.srv.URL, "http")}.withDefaults()
	return speakCheck(ctx, wsDialer{}, cfg)
}

// TestSpeakCheck: the check passes only once the model speaks, and then
// closes the billed session. An error event, a close before speaking or
// a model that never speaks fails it. Catches a check that stops at
// session.started, which a model that cannot run this voice passes
// (GPT-Live otherwise connects only at the next speech).
func TestSpeakCheck(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cs := newCheckServer(t, []string{`{"type":"session.output_transcript.delta","delta":"Voice"}`, `{"type":"session.output_audio.delta","delta":"AAAA"}`})
	if err := cs.check(ctx, "gpt-live-2"); err != nil {
		t.Errorf("speaks: %v", err)
	}
	if m := recv(ctx, t, cs.model); m != "gpt-live-2" {
		t.Errorf("session.start model = %q", m)
	}
	if ev := recv(ctx, t, cs.second); ev.Type != evInstructionsAppend || ev.Content != CheckSentence {
		t.Errorf("second event = %+v", ev)
	}
	select {
	case <-cs.closed:
	case <-ctx.Done():
		t.Error("the billed session was not closed")
	}

	cs = newCheckServer(t, []string{`{"type":"error","error":{"code":"model_not_found","message":"no such model"}}`})
	if err := cs.check(ctx, "gpt-live-x"); err == nil || !strings.Contains(err.Error(), "model_not_found") {
		t.Errorf("error event: %v", err)
	}

	cs = newCheckServer(t, []string{`{"type":"session.closed","reason":"server_error"}`})
	if err := cs.check(ctx, "gpt-live-x"); err == nil || !strings.Contains(err.Error(), "before speaking") {
		t.Errorf("closed: %v", err)
	}

	// Silent: the caller's deadline ends the check. Cancelled once the
	// server has the request to speak, not after a wait.
	cs = newCheckServer(t, nil)
	sctx, scancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-cs.second:
		case <-ctx.Done():
		}
		scancel()
	}()
	if err := cs.check(sctx, "gpt-live-x"); !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "did not speak") {
		t.Errorf("silent: %v", err)
	}
}

// recv is the next value of ch, or a test failure when ctx ends first
// (so a broken check fails the test instead of hanging it).
func recv[T any](ctx context.Context, t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		var zero T
		t.Errorf("the fake server got nothing: %v", ctx.Err())
		return zero
	}
}
