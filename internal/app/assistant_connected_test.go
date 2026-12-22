package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// A new connection reaches the open apps as an event and a paired phone as a push. The words are
// ours, and the relay gets none of them, nor the connection's id: only the kind.
func TestANewAssistantReachesThePhone(t *testing.T) {
	type sent struct {
		Payload struct {
			Ciphertext, Nonce []byte
			Kind              string
			CollapseID        string `json:"collapse_id"`
		}
	}
	pushes := make(chan sent, 10)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // the gateway and the relay
		id, isLink := strings.CutPrefix(r.URL.Path, "/v1/link/")
		if !isLink {
			var s sent
			if b, _ := io.ReadAll(r.Body); json.Unmarshal(b, &s) == nil && r.URL.Path == "/v1/send" {
				pushes <- s
			}
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		var f map[string]any
		_ = wsjson.Write(r.Context(), c, map[string]any{"type": "challenge", "nonce": "n"})
		_ = wsjson.Read(r.Context(), c, &f)
		_ = wsjson.Write(r.Context(), c, map[string]any{"type": "welcome", "connections": []any{}})
		_ = wsjson.Read(r.Context(), c, &f)
		_ = wsjson.Write(r.Context(), c, map[string]any{"type": "reply", "id": f["id"], "link": srv.URL + "/start/" + id + "/x"})
		_ = wsjson.Write(r.Context(), c, map[string]any{"type": "connections", "connections": []any{map[string]any{"id": "CANARY", "assistant": "claude", "computer": "CANARY"}}})
		_, _, _ = c.Read(r.Context())
	})
	srv.StartTLS()
	defer srv.Close()
	real := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport // the daemon trusts the test's certificate
	defer func() { http.DefaultTransport = real }()
	cfg := testConfig(t)
	cfg.Computer.Name = "Studio"
	cfg.Assistants.GatewayURL, cfg.Push.Mode, cfg.Push.Relay.URL = srv.URL, push.ModeRelay, srv.URL
	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrMock, Drain: time.Second})
	if err != nil || a.Listen() != nil {
		t.Fatal(err)
	}
	phone, err := a.push.RegisterDevice(push.Registration{RelayToken: "rt-relaytoken-0000000000-a", Environment: push.EnvSandbox, DeviceID: "dev-1"})
	if err != nil {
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
	if _, err := a.assistants.Open(ctx, "claude"); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-pushes:
		text, err := push.Open(phone.ContentKey, s.Payload.Ciphertext, s.Payload.Nonce)
		if err != nil || !strings.Contains(string(text), `"Claude is now connected to Studio. If you did not just do this in Claude, disconnect it on the computer's setup page."`) || strings.Contains(string(text), "CANARY") {
			t.Errorf("the phone shows %s, %v", text, err)
		}
		if !strings.Contains(string(text), `"time-sensitive"`) { // Apple reads it when the push is sent with the owner's own key
			t.Errorf("not urgent: %s", text)
		}
		if s.Payload.Kind != push.KindAssistantConnected || s.Payload.CollapseID != "" {
			t.Errorf("the relay sees %q %q", s.Payload.Kind, s.Payload.CollapseID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no push")
	}
	if !slices.ContainsFunc(a.elog.Tail(0), func(ev eventlog.Event) bool {
		return ev.Type == "web.assistants" && string(ev.Payload) == `{"action":"connected","assistant":"claude"}`
	}) {
		t.Error("no event for the open apps")
	}
}
