package app

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// stateVoice reads /api/state's voice object.
type stateVoiceSnapshot struct {
	Status      string `json:"status"`
	Problem     string `json:"problem"`
	SetupNeeded bool   `json:"setup_needed"`
}

func stateVoice(t *testing.T, base string) (v stateVoiceSnapshot) {
	t.Helper()
	resp, err := http.Get(base + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var st struct {
		Voice json.RawMessage `json:"voice"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(st.Voice, &v)
	return v
}

func runApp(t *testing.T, a *App) (cancel func() error) {
	t.Helper()
	if err := a.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	return func() error {
		stop()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("Run did not return")
			return nil
		}
	}
}

// TestVoiceConnectFailureKeepsTheDaemonUp: a voice that cannot connect
// at startup (here: nothing listens where the Gemini API should be)
// does not end Run; the web server answers, /api/state says why the
// voice is off and when it retries, and the retries go on.
func TestVoiceConnectFailureKeepsTheDaemonUp(t *testing.T) {
	cfg := testConfig(t)
	cfg.Gemini.APIKey = "test-key-not-real-0123456789"
	cfg.Brain.Enabled = false
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var attempts atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			attempts.Add(1)
			_ = c.Close()
		}
	}()
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "http://"+ln.Addr().String())
	defer SetVoiceRetry(50*time.Millisecond, 100*time.Millisecond)()

	a, err := Build(cfg, Options{Herdr: HerdrMock, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	stop := runApp(t, a)
	// The issue text is set just before the closed status is reported,
	// and every retry flips the status to connecting again, so wait for
	// the whole condition at once rather than for the first Problem.
	failed := func(v stateVoiceSnapshot) bool {
		return strings.Contains(v.Problem, "The voice cannot connect: Google did not answer.") && !strings.Contains(v.Problem, "://") && strings.Contains(v.Problem, "Retrying in") && !v.SetupNeeded && v.Status == "closed"
	}
	deadline := time.Now().Add(10 * time.Second)
	v := stateVoice(t, a.URL())
	for !failed(v) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond) // sleep-ok: poll interval; the loop ends on the state or the deadline
		v = stateVoice(t, a.URL())
	}
	if !failed(v) {
		t.Fatalf("voice = %+v", v)
	}
	for attempts.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if attempts.Load() < 3 {
		t.Fatalf("voice retry attempts = %d, want >= 3", attempts.Load())
	}
	if err := stop(); err != nil {
		t.Errorf("Run: %v", err)
	}
}

// TestSetupModeWithoutAKey: no key at all builds and runs (setup mode)
// with the reason on /api/state; Close ends cleanly though the voice
// never started (its channels are closed for the consumers).
func TestSetupModeWithoutAKey(t *testing.T) {
	cfg := testConfig(t)
	a, err := Build(cfg, Options{Herdr: HerdrMock, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !a.SetupNeeded() || a.BrainMode() != BrainOff {
		t.Fatalf("setup needed %v, orchestrator %s", a.SetupNeeded(), a.BrainMode())
	}
	stop := runApp(t, a)
	deadline := time.Now().Add(5 * time.Second)
	v := stateVoice(t, a.URL())
	for v.Problem == "" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond) // sleep-ok: poll interval; the loop ends on the state or the deadline
		v = stateVoice(t, a.URL())
	}
	if !v.SetupNeeded || v.Problem != "Setup needed: no Gemini API key yet. Run `sheepdog setup`." {
		t.Fatalf("voice = %+v", v)
	}
	if err := stop(); err != nil {
		t.Errorf("Run: %v", err)
	}
}

// TestRequestRestart: Run returns ErrRestart, once, however often it is
// asked.
func TestRequestRestart(t *testing.T) {
	cfg := testConfig(t)
	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrMock, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Listen(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- a.Run(context.Background()) }()
	a.RequestRestart("test")
	a.RequestRestart("again")
	select {
	case err := <-done:
		if err != ErrRestart {
			t.Fatalf("Run = %v, want ErrRestart", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
}

// TestHangingVoiceDialDoesNotBlockThePages: with no network a dial can
// hang (a blackholed route, a DNS timeout); the pages that read the
// voice's provider and status must answer meanwhile.
func TestHangingVoiceDialDoesNotBlockThePages(t *testing.T) {
	cfg := testConfig(t)
	cfg.Gemini.APIKey = "test-key-not-real-0123456789"
	cfg.Brain.Enabled = false
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var held []net.Conn
	dialed := make(chan struct{})
	var dialOnce sync.Once
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, c) // accepted, never answered
			mu.Unlock()
			dialOnce.Do(func() { close(dialed) })
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		for _, c := range held {
			_ = c.Close()
		}
		mu.Unlock()
	})
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "http://"+ln.Addr().String())

	a, err := Build(cfg, Options{Herdr: HerdrMock, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	stop := runApp(t, a)
	select {
	case <-dialed:
	case <-time.After(5 * time.Second):
		t.Fatal("voice never dialed the hanging listener")
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for _, path := range []string{"/api/state", "/api/hello"} {
		resp, err := client.Get(a.URL() + path)
		if err != nil {
			t.Fatalf("%s while the voice dials: %v", path, err)
		}
		_ = resp.Body.Close()
	}
	mu.Lock()
	for _, c := range held {
		_ = c.Close() // let the dial fail so Run can end
	}
	mu.Unlock()
	_ = stop()
}

// TestVoiceLostLaterSaysWhy: a voice that connected and then cannot reconnect
// has its reason in /api/state, which the setup page's checks count, and
// loses it once it is back.
// slow: waits out the real 1 s reconnect
func TestVoiceLostLaterSaysWhy(t *testing.T) {
	cfg := testConfig(t)
	cfg.Gemini.APIKey = "test-key-not-real-0123456789"
	cfg.Brain.Enabled = false
	var refuse atomic.Bool
	drop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		if _, _, err := c.Read(r.Context()); err != nil {
			return
		}
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"setupComplete":{}}`))
		<-drop
	}))
	defer srv.Close()
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "ws"+strings.TrimPrefix(srv.URL, "http"))
	a, err := Build(cfg, Options{Herdr: HerdrMock, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	stop := runApp(t, a)
	is := func(status, problem string) func() bool {
		return func() bool {
			v := stateVoice(t, a.URL())
			return v.Status == status && strings.Contains(v.Problem, problem) && (problem != "" || v.Problem == "")
		}
	}
	waitFor(t, 10*time.Second, is("connected", ""), "connected")
	refuse.Store(true)
	drop <- struct{}{}
	waitFor(t, 10*time.Second, is("reconnecting", "HTTP 503). Retrying."), "the reason of the lost voice")
	refuse.Store(false)
	waitFor(t, 10*time.Second, is("connected", ""), "connected again, no problem left")
	close(drop)
	if err := stop(); err != nil {
		t.Errorf("Run: %v", err)
	}
}
