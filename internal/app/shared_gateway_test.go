package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
)

// noGateway lets a request to the shared gateway out nowhere, and notes it.
type noGateway struct {
	http.RoundTripper
	mu    sync.Mutex
	asked []string
}

func (n *noGateway) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != config.GatewayHost(config.DefaultGatewayURL) {
		return n.RoundTripper.RoundTrip(r)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked = append(n.asked, r.URL.Path)
	return nil, errors.New("not in a test")
}

func (n *noGateway) paths() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return strings.Join(n.asked, " ")
}

// Who updates has no line for the gateway, so it is the shared one. The setup page then offers the
// three assistants, and nothing asks or dials the gateway until the person presses Continue.
func TestNothingDialsTheSharedGatewayBeforeContinue(t *testing.T) {
	net := &noGateway{RoundTripper: http.DefaultTransport}
	http.DefaultTransport = net
	defer func() { http.DefaultTransport = net.RoundTripper }()
	cfg := testConfig(t)
	cfg.Push.Mode = config.PushModeOff
	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrMock, CLI: CLIOff, Brain: BrainOff, Stderr: io.Discard, Drain: time.Second,
		Setup: &SetupOptions{ConfigPath: filepath.Join(cfg.DataDir, "config.toml"), EnvPath: filepath.Join(cfg.DataDir, ".env")}})
	if err != nil || a.Listen() != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	defer func() {
		if cancel(); <-done != nil {
			t.Error("the daemon did not stop cleanly")
		}
	}()
	for _, page := range []string{"/", "/setup", "/api/state", "/api/setup/state", "/api/setup/checks", "/api/assistants"} { // what the pages load
		resp, err := http.Get(a.URL() + page)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d %s", page, resp.StatusCode, body)
		}
		if page == "/api/assistants" {
			var s gateway.State
			if err := json.Unmarshal(body, &s); err != nil || s.Host != "gateway.sheepdog.top" || s.Linked || !slices.Equal(s.Offers, []string{"claude", "chatgpt", "grok", "gemini", "muse"}) {
				t.Errorf("the row shows %s, %v", body, err)
			}
		}
	}
	if p := net.paths(); p != "" {
		t.Fatalf("before Continue the gateway was asked for %s", p)
	}
	press, stop := context.WithCancel(ctx)
	req, _ := http.NewRequestWithContext(press, http.MethodPost, a.URL()+"/api/assistants/open", strings.NewReader(`{"assistant":"muse"}`))
	req.Header.Set("Content-Type", "application/json")
	pressed := make(chan struct{})
	go func() {
		defer close(pressed)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	waitFor(t, 5*time.Second, func() bool { return strings.HasPrefix(net.paths(), "/v1/link/") }, "Continue did not dial")
	stop()
	<-pressed
}
