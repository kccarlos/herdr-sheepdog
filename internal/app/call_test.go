package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

// caller is a phone that holds the voice and knows calls.
type caller struct {
	t    *testing.T
	conn *websocket.Conn

	mu    sync.Mutex
	calls []voicecall.Call
	sound int
	flush bool // since the last sound
}

func (w *projectWorld) dial() *caller {
	w.Helper()
	conn, _, err := websocket.Dial(w.Context(), strings.Replace(w.app.URL(), "http", "ws", 1)+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer sds_" + w.ticket}}})
	if err != nil {
		w.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	w.Cleanup(func() { _ = conn.CloseNow() })
	c := &caller{t: w.T, conn: conn}
	ready := wsproto.ClientReady(wsproto.ProtocolVersion, wsproto.ClientInfo{Name: "test", Platform: "go"})
	ready.Features = []string{wsproto.FeatureVoiceCall}
	b, err := ready.Encode()
	if err != nil {
		w.Fatal(err)
	}
	if err := conn.Write(w.Context(), websocket.MessageText, b); err != nil {
		w.Fatal(err)
	}
	go func() {
		for {
			typ, data, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			c.mu.Lock()
			if typ == websocket.MessageBinary {
				c.sound += len(data)
				c.flush = false
			} else if m, err := wsproto.Parse(data); err == nil {
				switch m.Type {
				case wsproto.TypeCall:
					c.calls = append(c.calls, *m.Call)
				case wsproto.TypeFlush:
					c.flush = true
				}
			}
			c.mu.Unlock()
		}
	}()
	return c
}

// waits returns the newest call once it has this state.
func (c *caller) waits(state string) (last voicecall.Call) {
	c.t.Helper()
	waitFor(c.t, 15*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		if len(c.calls) == 0 {
			return false
		}
		last = c.calls[len(c.calls)-1]
		return last.State == state
	}, "call in state "+state)
	return last
}

// agentSays is what the agent's program prints.
type agentSays struct {
	mu   sync.Mutex
	text strings.Builder
}

func (a *agentSays) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.text.Write(p)
}

func (a *agentSays) times(words string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.Count(a.text.String(), words)
}

// Guards against parts that work alone and not together: the agreement, the
// variable of a new agent, the routes, the key, the process check, the sound both
// ways, and every way back, over the phone's own connection. Only herdr, the
// voice and agy are fakes, and agy is a process of its own.
// slow: two starts of the daemon, and the start of an agent and three calls each wait out their real pauses.
func TestCallFromTheAgreementToARestart(t *testing.T) {
	w := newProjectWorld(t)
	bin := filepath.Join(t.TempDir(), "agy")
	if out, err := exec.Command("go", "build", "-o", bin, "../voicecall/fakeagy").CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	idle, err := os.ReadFile("../../testdata/herdr/agy-1.6.4-idle.screen.txt")
	if err != nil {
		t.Fatal(err)
	}

	// herdr gives the pane the variables it is asked for, and starts agy in it.
	var mu sync.Mutex
	env := map[string]string{}
	agents := map[string]io.Writer{}
	var said agentSays
	w.srv.Handle("workspace.create", func(p json.RawMessage) (any, error) {
		var in struct{ Env map[string]string }
		_ = json.Unmarshal(p, &in)
		mu.Lock()
		env = in.Env
		mu.Unlock()
		pane := herdr.PaneInfo{PaneID: "w20:p1", WorkspaceID: "w20", Cwd: w.folder, Status: herdr.StateUnknown}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "garden ❯ ")
		return map[string]any{"type": "workspace_created", "root_pane": pane}, nil
	})
	w.srv.Handle("server.agent_manifests", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "agent_manifests", "manifests": []map[string]any{{"agent": "agy"}}}, nil
	})
	procs := map[string]any{"shell_pid": 100, "foreground_process_group_id": 100, "foreground_processes": []map[string]any{{"pid": 100, "name": "zsh"}}}
	w.srv.Handle("pane.process_info", func(json.RawMessage) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		return map[string]any{"type": "pane_process_info", "process_info": procs}, nil
	})
	w.srv.Handle("agent.start", func(json.RawMessage) (any, error) {
		cmd := exec.Command(bin)
		mu.Lock()
		cmd.Env = append(os.Environ(), voicecall.EnvMic+"="+env[voicecall.EnvMic])
		cmd.Stdout = &said
		keys, err := cmd.StdinPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			mu.Unlock()
			return nil, err
		}
		agents["w20:p1"] = keys
		procs = map[string]any{"shell_pid": 1, "foreground_process_group_id": cmd.Process.Pid, "foreground_processes": []map[string]any{{"pid": cmd.Process.Pid, "name": "agy"}}}
		mu.Unlock()
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		w.srv.SetScreen("w20:p1", string(idle))
		w.srv.SetAgent(herdr.AgentInfo{PaneID: "w20:p1", WorkspaceID: "w20", Agent: "agy", Status: herdr.StateIdle})
		return map[string]any{"type": "agent_started", "agent": map[string]any{"pane_id": "w20:p1"}, "argv": []string{"agy"}}, nil
	})
	w.srv.Handle("pane.send_keys", func(p json.RawMessage) (any, error) {
		if strings.Contains(string(p), `"f6"`) {
			mu.Lock()
			_, _ = io.WriteString(agents["w20:p1"], "\x1b[17~")
			mu.Unlock()
		}
		return map[string]any{"type": "ok"}, nil
	})

	w.voice = VoiceFake
	w.start()
	w.pair()
	phone := w.dial()
	phone.waits(voicecall.StateDesk)
	var set web.SettingsResponse
	w.must(http.StatusOK, http.MethodPut, "/api/settings", map[string]any{"voice_calls": true}, &set)
	if set.VoiceCalls == nil || !set.VoiceCalls.On {
		t.Fatalf("settings %+v", set.VoiceCalls)
	}
	w.must(http.StatusOK, http.MethodPost, "/api/agents", map[string]any{"kind": "agy", "dir": w.folder, "new_space": true}, nil)
	var st web.StateResponse
	waitFor(t, 10*time.Second, func() bool {
		w.must(http.StatusOK, http.MethodGet, "/api/state", nil, &st)
		return len(st.Agents) == 1 && st.Agents[0].Call != nil && st.Agents[0].Call.Can
	}, "agent that can be called") // a look at a busy computer may come too late, and is made again

	calls := 0
	ring := func() voicecall.Call {
		t.Helper()
		// To an agent that has not seen yet that the last call is over, the key means
		// mute: nobody would answer.
		waitFor(t, 10*time.Second, func() bool { return said.times("Stopped voice chat") == calls }, "the agent out of the last call")
		calls++
		var call voicecall.Call
		w.must(http.StatusAccepted, http.MethodPost, "/api/agents/w20:p1/call", nil, &call)
		phone.waits(voicecall.StateOn)
		return call
	}
	call := ring()
	if code, _ := w.call(http.MethodPost, "/api/agents/w20:p1/call", nil, nil); code != http.StatusConflict {
		t.Errorf("a second call: %d", code)
	}
	if err := phone.conn.Write(t.Context(), websocket.MessageBinary, bytes.Repeat([]byte{1, 2}, 1600)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool { phone.mu.Lock(); defer phone.mu.Unlock(); return phone.sound > 0 }, "answer of the agent")
	w.must(http.StatusOK, http.MethodPost, "/api/call/end", voicecall.EndRequest{ID: call.ID}, nil)
	if end := phone.waits(voicecall.StateDesk); end.ID != call.ID || end.Reason != voicecall.ReasonBack || end.Text != "" {
		t.Errorf("end %+v", end)
	}
	phone.mu.Lock()
	if !phone.flush {
		t.Error("the phone goes on playing the agent")
	}
	phone.mu.Unlock()

	// The daemon stops in a call: the phone is told, and agy's line still works
	// after the next start.
	ring()
	w.stop()
	if end := phone.waits(voicecall.StateDesk); end.Reason != voicecall.ReasonRestarted {
		t.Errorf("the daemon stops: %+v", end)
	}
	w.start()
	phone = w.dialAgain()
	phone.waits(voicecall.StateDesk)
	waitFor(t, 10*time.Second, func() bool {
		w.must(http.StatusOK, http.MethodGet, "/api/state", nil, &st)
		return len(st.Agents) == 1 && st.Agents[0].Call != nil && st.Agents[0].Call.Can
	}, "line after the restart")
	ring()
}

// dialAgain pairs anew: a restart forgets every ticket.
func (w *projectWorld) dialAgain() *caller {
	w.Helper()
	w.ticket = ""
	w.pair()
	return w.dial()
}
