package gemini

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

// speakServer is a fake Live endpoint for one speak check: it answers
// setupComplete (or refuses the setup), records the setup and the client
// turn, then answers the turn with reply (nil: says nothing). heard gets
// the client turn's text once it arrived.
func speakServer(t *testing.T, refuse bool, reply []string) (*httptest.Server, <-chan map[string]any, <-chan string) {
	t.Helper()
	setups := make(chan map[string]any, 1)
	heard := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		var body struct {
			Setup map[string]any `json:"setup"`
		}
		_ = json.Unmarshal(msg, &body)
		setups <- body.Setup
		if refuse {
			_ = c.Close(websocket.StatusPolicyViolation, "Publisher model was not found")
			return
		}
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"setupComplete":{}}`))
		_, msg, err = c.Read(ctx)
		if err != nil {
			return
		}
		var turn struct {
			ClientContent struct {
				Turns []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"turns"`
				TurnComplete bool `json:"turnComplete"`
			} `json:"clientContent"`
		}
		_ = json.Unmarshal(msg, &turn)
		text := ""
		if cc := turn.ClientContent; len(cc.Turns) == 1 && len(cc.Turns[0].Parts) == 1 && cc.TurnComplete {
			text = cc.Turns[0].Parts[0].Text
		}
		heard <- text
		for _, m := range reply {
			_ = c.Write(ctx, websocket.MessageText, []byte(m))
		}
		_, _, _ = c.Read(ctx) // until the client closes
	}))
	t.Cleanup(srv.Close)
	return srv, setups, heard
}

func speakCheckOn(ctx context.Context, srv *httptest.Server, model string) error {
	d := newSDKDialer(nil)
	d.baseURL = "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	return speakCheck(ctx, d, Config{APIKeys: []string{"test-key"}, Model: model, SystemPrompt: "You are the voice."}.withDefaults())
}

// TestSpeakCheck: the check passes only once the model speaks. A model
// that confirms its setup but finishes its turn without audio, or never
// answers, fails, and so does a refused setup. Catches a check that
// stops at setupComplete, which a model that cannot run this voice
// passes.
func TestSpeakCheck(t *testing.T) {
	const audio = `{"serverContent":{"modelTurn":{"parts":[{"inlineData":{"mimeType":"audio/pcm;rate=24000","data":"AAAA"}}]}}}`
	const done = `{"serverContent":{"turnComplete":true}}`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv, setups, heard := speakServer(t, false, []string{`{"serverContent":{"outputTranscription":{"text":"Voice"}}}`, audio})
	if err := speakCheckOn(ctx, srv, "gemini-4-live"); err != nil {
		t.Errorf("speaks: %v", err)
	}
	if s := recv(ctx, t, setups); s["model"] != "models/gemini-4-live" || s["tools"] == nil || s["systemInstruction"] == nil {
		t.Errorf("setup is not the voice's own: %v", s)
	}
	if got := recv(ctx, t, heard); got != CheckSentence {
		t.Errorf("client turn = %q", got)
	}

	srv, _, _ = speakServer(t, false, []string{done})
	if err := speakCheckOn(ctx, srv, "gemini-x"); err == nil || !strings.Contains(err.Error(), "without audio") {
		t.Errorf("no audio: %v", err)
	}

	srv, _, _ = speakServer(t, true, nil)
	if err := speakCheckOn(ctx, srv, "gemini-x"); err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Errorf("refused setup: %v", err)
	}

	// Silent after the turn: the caller's deadline ends the check. The
	// context is cancelled once the server has the turn, not after a
	// wait.
	srv, _, heard = speakServer(t, false, nil)
	sctx, scancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-heard:
		case <-ctx.Done():
		}
		scancel()
	}()
	if err := speakCheckOn(sctx, srv, "gemini-x"); !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "did not speak") {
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
