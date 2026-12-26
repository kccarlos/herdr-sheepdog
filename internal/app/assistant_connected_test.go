package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// A new connection reaches the open apps as an event and a paired phone as a push. The words are
// ours, and the relay gets none of them, nor the connection's id: only the kind. A plan it hands
// over then waits for the person, under the name of the site that is on our own list, and reaches
// the phone once: the site and the folder's name, never the plan's words.
func TestANewAssistantReachesThePhone(t *testing.T) {
	type sent struct {
		Payload struct {
			Ciphertext, Nonce []byte
			Kind              string
			CollapseID        string `json:"collapse_id"`
		}
	}
	pushes, planned := make(chan sent, 10), make(chan []string, 1)
	told := make(chan struct{}, 10) // the relay has a push
	home := t.TempDir()
	t.Setenv("HOME", home)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // the gateway and the relay
		id, isLink := strings.CutPrefix(r.URL.Path, "/v1/link/")
		if !isLink {
			var s sent
			if b, _ := io.ReadAll(r.Body); json.Unmarshal(b, &s) == nil && r.URL.Path == "/v1/send" {
				pushes <- s
				told <- struct{}{}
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
		ask := func(tool, args string) string { // as the assistant does, through the gateway
			_ = wsjson.Write(r.Context(), c, map[string]any{"type": "call", "id": "c", "connection": "CANARY", "headers": map[string]any{"mcp-protocol-version": "2025-11-25"},
				"body": `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`})
			for {
				var f struct{ Type, Body string }
				if err := wsjson.Read(r.Context(), c, &f); err != nil || f.Type == "answer" {
					return f.Body
				}
			}
		}
		<-told                        // each push goes on its own: a plan's must not pass the connection's
		places := map[string]string{} // name to id
		for _, m := range regexp.MustCompile(`(place-[0-9a-f]+)\\*",\\*"name\\*":\\*"([^"\\]+)`).FindAllStringSubmatch(ask("status", "{}"), -1) {
			places[m[2]] = m[1]
		}
		propose := func(folder string) string {
			return ask("propose_plan", `{"place":"`+places[folder]+`","title":"SECRET-TITLE","plan":"SECRET-TEXT","done_when":["SECRET-DONE"]}`)
		}
		planned <- []string{propose("notes-app"), propose("notes-app"), propose("home folder"), // the second is the first, sent again
			ask("propose_plan", `{"repo":"SECRET-OWNER/SECRET-REPO","title":"SECRET-TITLE","plan":"SECRET-TEXT","done_when":["SECRET-DONE"]}`)}
		_, _, _ = c.Read(r.Context())
	})
	srv.StartTLS()
	defer srv.Close()
	real := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport // the daemon trusts the test's certificate
	defer func() { http.DefaultTransport = real }()
	cfg := testConfig(t)
	cfg.Computer.Name = "Studio"
	cfg.Supervisor.ProjectRoots = []string{filepath.Join(home, "code"), filepath.Join(home, "work")}
	cfg.Assistants.GatewayURL, cfg.Push.Mode, cfg.Push.Relay.URL = srv.URL, push.ModeRelay, srv.URL
	hs := herdrtest.New(t)
	hs.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w1"})
	hs.SetPane(herdr.PaneInfo{PaneID: "w1:p1", WorkspaceID: "w1", Cwd: "/work/notes-app"})
	hs.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w2"})
	hs.SetPane(herdr.PaneInfo{PaneID: "w2:p1", WorkspaceID: "w2", Cwd: home})
	cfg.Herdr.Socket = hs.Path
	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrSocket, Brain: BrainOff, Drain: time.Second})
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
	select {
	case got := <-planned:
		var list struct{ Plans []plans.Plan }
		getJSON(t, a.URL()+"/api/plans", &list) // newest first: the repository's, the home folder's, then notes-app's
		if len(list.Plans) != 3 || list.Plans[2].Source != "claude.ai" || list.Plans[2].Connection != "CANARY" || list.Plans[2].State != plans.Waiting ||
			list.Plans[0].Repo != "SECRET-OWNER/SECRET-REPO" || list.Plans[0].Folder != filepath.Join(home, "code", "SECRET-REPO") {
			t.Fatalf("the assistant got %s, the app sees %+v", got, list.Plans)
		}
		a.push.Wait() // every Notify came before its answer, so all the sends are in the channel
		if len(pushes) != 3 {
			t.Fatalf("%d pushes for three plans, one of them sent twice", len(pushes))
		}
		want := map[string]string{ // plan id to what the phone shows
			list.Plans[2].ID: "claude.ai sent a plan for notes-app. Nothing runs until you press Start.",
			list.Plans[0].ID: "claude.ai sent a plan for a GitHub repository. Nothing runs until you press Start.",
			list.Plans[1].ID: "claude.ai sent a plan for your home folder. Nothing runs until you press Start.",
		}
		for range 3 {
			s := <-pushes
			text, err := push.Open(phone.ContentKey, s.Payload.Ciphertext, s.Payload.Nonce)
			if err != nil {
				t.Fatal(err)
			}
			var p struct {
				Aps struct {
					Alert struct{ Title, Body string }
					Level string `json:"interruption-level"`
				}
				Sheepdog struct {
					Kind    string
					PlanID  string `json:"plan_id"`
					EventID string `json:"event_id"`
				}
			}
			if err := json.Unmarshal(text, &p); err != nil {
				t.Fatal(err)
			}
			id := p.Sheepdog.PlanID
			body, ok := want[id]
			delete(want, id)
			if !ok || p.Aps.Alert.Body != body || p.Aps.Alert.Title != "Sheepdog" || p.Aps.Level != "active" || p.Sheepdog.Kind != "plan" || p.Sheepdog.EventID != "plan:"+id ||
				strings.Contains(string(text), "SECRET") || strings.Contains(string(text), "CANARY") {
				t.Errorf("the phone shows %s", text)
			}
			if s.Payload.Kind != push.KindPlan || s.Payload.CollapseID != "plan:"+id {
				t.Errorf("the relay sees %q %q", s.Payload.Kind, s.Payload.CollapseID)
			}
		}
		for _, ev := range a.elog.Tail(0) {
			if strings.Contains(string(ev.Payload), "SECRET") {
				t.Errorf("the plan's words are in the event %s %s", ev.Type, ev.Payload)
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no answer to a plan")
	}
}
