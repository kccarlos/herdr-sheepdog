package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// carrierHerdr is a herdr whose every terminal has 200 as its foreground
// process, and which must be asked nothing else.
type carrierHerdr struct {
	supervisor.Spawner
	supervisor.Herdr
}

func (carrierHerdr) ProcessInfo(_ context.Context, pane string) (herdr.ProcessInfo, error) {
	return herdr.ProcessInfo{PaneID: pane, ShellPID: 100, ForegroundProcessGroup: 200, ForegroundProcesses: []herdr.ProcessItem{{PID: 200, Argv: []string{"claude", "remote-control"}}}}, nil
}

func (carrierHerdr) ListAgents(context.Context) ([]herdr.AgentInfo, error) {
	return []herdr.AgentInfo{{PaneID: "t1", Agent: "claude"}}, nil
}

// carrying is a daemon whose agent t1 runs remote-control with one session in
// a repository of its own, which has a new file.
func carrying(t *testing.T, more ...func(*harnessOpts)) (h *harness, id, ticket, file string) {
	t.Helper()
	const sid = "aaaaaaaa-1111-4111-8111-111111111111"
	dir, work := t.TempDir(), t.TempDir()
	gitT(t, work, "init", "-q")
	for path, text := range map[string]string{
		filepath.Join(work, "new.txt"):                       "x\n",
		filepath.Join(dir, "sessions", "201.json"):           fmt.Sprintf(`{"sessionId":%q,"cwd":%q,"entrypoint":"sdk-cli","name":"Fix the login","status":"idle"}`, sid, work),
		filepath.Join(dir, "projects", "-any", sid+".jsonl"): `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"The login works."}]}}` + "\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := harnessOpts{inner: carrierHerdr{}, marks: true, workerLog: workerlog.New(workerlog.Options{
		ClaudeProjects: filepath.Join(dir, "projects"),
		TreePIDs: func(roots workerlog.ProcessRoots) []int {
			if roots.PID == 200 {
				return []int{200, 201}
			}
			return roots.Direct()
		},
	})}
	for _, f := range more {
		f(&o)
	}
	h = newHarness(t, o)
	h.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "t1", To: herdr.StateUnknown, Agent: "claude", WorkspaceID: "w1", WorkspaceLabel: "shop"})
	ticket = h.pairDevice().ticket
	h.asRemote()
	return h, "t1." + sid, ticket, filepath.Join(dir, "sessions", "201.json")
}

func TestStateListsTheSessionsOfATerminal(t *testing.T) {
	h, id, ticket, _ := carrying(t)
	h.sup.LookForSessions(context.Background())
	var st struct {
		Agents []map[string]any           `json:"agents"`
		Counts supervisor.AttentionCounts `json:"attention_counts"`
	}
	if code, _ := h.do(h.authedRequest("GET", "/api/state", ticket, nil, nil), &st); code != http.StatusOK || len(st.Agents) != 2 {
		t.Fatalf("state = %d %v", code, st)
	}
	pick := func(a map[string]any, keys ...string) (out []any) {
		for _, k := range keys {
			out = append(out, a[k])
		}
		return out
	}
	terminal, session := st.Agents[0], st.Agents[1]
	if got := pick(terminal, "pane_id", "state", "sessions", "view_only"); !reflect.DeepEqual(got, []any{"t1", "unknown", 1.0, nil}) {
		t.Errorf("the terminal: %v", got)
	}
	if got := pick(session, "pane_id", "spoken", "state", "view_only", "terminal", "workspace"); !reflect.DeepEqual(got, []any{id, "Fix the login", "idle", true, "t1", "w1"}) {
		t.Errorf("the session: %v", got)
	}
	// A client marks a turn it shows as seen when turn > seen, or without a seen.
	att, _ := session["attention"].(map[string]any)
	if got := pick(att, "group", "unread", "turn", "seen"); !reflect.DeepEqual(got, []any{string(attention.GroupDone), false, 0.0, 0.0}) {
		t.Errorf("its attention: %v", att)
	}
}

// A session shows what it said and changed, whatever way its id is escaped,
// and takes nothing.
func TestSessionIsViewOnly(t *testing.T) {
	h, id, ticket, _ := carrying(t)
	get := func(method, path string, body any) (int, string) {
		t.Helper()
		res, err := http.DefaultClient.Do(h.authedRequest(method, path, ticket, nil, body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	escaped := "/api/agents/" + strings.NewReplacer(".", "%2E", "-", "%2D").Replace(id) + "/"
	for what, want := range map[string]string{"chat": "The login works.", "message": "The login works.", "changes": `new.txt`, "files": `new.txt`, "files/new.txt": `x`} {
		if code, body := get("GET", windowPath(id, what), nil); code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s = %d %s", what, code, body)
		}
		if code, body := get("GET", escaped+what, nil); code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("escaped, %s = %d %s", what, code, body)
		}
	}

	table, err := h.srv.routeTable()
	if err != nil {
		t.Fatal(err)
	}
	refused := 0
	for _, rt := range table {
		if !strings.Contains(rt.pattern, "/api/agents/{pane_id}/") || strings.Contains(strings.Join(viewOnlyRoutes, "\n")+"\n", rt.pattern+"\n") {
			continue
		}
		refused++
		method, path := samplePath(strings.Replace(rt.pattern, "{pane_id}", id, 1))
		code, body := get(method, path, map[string]any{"text": "hello", "name": "x", "pinned": true, "turn": 1})
		var m map[string]string
		_ = json.Unmarshal([]byte(body), &m)
		if code != http.StatusForbidden || m["reason"] != "view_only" || m["error"] != viewOnlySays {
			t.Errorf("%s = %d %s", rt.pattern, code, body)
		}
	}
	if refused < 8 {
		t.Errorf("only %d routes refuse", refused)
	}
	if h.srv.termPaneAvailable(id) {
		t.Error("its terminal opens")
	}
	// The terminal itself is an agent like any other: it takes a name.
	if code, body := get("POST", windowPath("t1", "rename"), map[string]any{"name": "remote"}); strings.Contains(body, "view_only") {
		t.Errorf("rename of the terminal = %d %s", code, body)
	}
}

// With "Shell from your phone" off a session in such a shell keeps what an agent
// there keeps: its changes and files, not what was said.
func TestSessionIsBehindTheGateOfItsTerminal(t *testing.T) {
	h, id, ticket, _ := carrying(t, func(o *harnessOpts) {
		o.term = &TermDeps{Shells: carrierShells{}, Check: func(context.Context) error { return nil }}
	})
	if _, _, err := h.srv.term.shells.Open(context.Background(), carrierShells{}, "/work"); err != nil {
		t.Fatal(err)
	}
	if !h.srv.term.isShell("t1") {
		t.Fatal("t1 is no phone shell")
	}
	for _, on := range []bool{true, false} {
		h.srv.shellOn.Store(on)
		if h.srv.term.shellAllowed() != on {
			t.Fatalf("the switch is %v and does nothing", on)
		}
		for _, what := range []string{"chat", "chat/image?ref=x", "message", "changes", "changes/new.txt", "files", "files/new.txt"} {
			var m map[string]any
			code, _ := h.do(h.authedRequest("GET", windowPath(id, what), ticket, nil, nil), &m)
			said := strings.HasPrefix(what, "chat") || what == "message"
			if refused := code == http.StatusForbidden && m["error"] == "the shell is off on this computer"; refused != (said && !on) {
				t.Errorf("shell %v: %s = %d %v", on, what, code, m)
			}
		}
	}
}

// carrierShells opens t1 as a phone shell.
type carrierShells struct{ ShellHost }

func (carrierShells) Snapshot(context.Context) (herdr.Snapshot, error) { return herdr.Snapshot{}, nil }
func (carrierShells) ShellWorkspace(herdr.Snapshot, string) string     { return "" }
func (carrierShells) IsShellPane(herdr.PaneInfo, string) bool          { return false }
func (carrierShells) OpenShell(context.Context, string, string) (herdr.PaneInfo, error) {
	return herdr.PaneInfo{PaneID: "t1"}, nil
}

// A client that only listens learns that a session came, and that it works:
// herdr says neither.
func TestEventsTellOfSessions(t *testing.T) {
	h, id, ticket, file := carrying(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := http.DefaultClient.Do(h.authedRequest("GET", "/events?kinds=agent", ticket, nil, nil).WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		t.Helper()
		for lines.Scan() {
			var ev struct {
				Type    string         `json:"type"`
				PaneID  string         `json:"pane_id"`
				Payload map[string]any `json:"payload"`
			}
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && json.Unmarshal([]byte(data), &ev) == nil && ev.PaneID == id {
				return fmt.Sprint(ev.Type, " ", ev.Payload["via"], " ", ev.Payload["group"])
			}
		}
		t.Fatalf("no event: %v", lines.Err())
		return ""
	}
	if got := next(); got != "agent.attention session done" {
		t.Errorf("it came: %q", got)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(data), "idle", "busy", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := next(); got != "agent.attention session working" {
		t.Errorf("it works: %q", got)
	}
}

// Only what a list shows is counted, a session that waits is counted as needing
// the user, and a session that runs is not among the
// dead when what it does is not known.
func TestCountsAndGroupsWithSessions(t *testing.T) {
	h, _, ticket, file := carrying(t)
	for status, want := range map[string]struct {
		group   attention.Group
		working int
	}{"busy": {attention.GroupWorking, 1}, "idle": {attention.GroupDone, 0}, "waiting": {attention.GroupNeedsYou, 0}, "?": {attention.GroupRunning, 0}} {
		if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"sessionId":"s1","entrypoint":"sdk-cli","status":%q}`, status)), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, terminal := range []herdr.State{herdr.StateWorking, herdr.StateDone, herdr.StateBlocked} {
			if _, err := h.store.Update("t1", func(a *state.Agent) { a.State = terminal }); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 5*time.Second, func() bool {
				h.sup.LookForSessions(context.Background())
				list := h.sup.Sessions()
				return len(list) == 1 && list[0].Group() == want.group
			}, "the session is not "+string(want.group))
			var st struct {
				Agents []AgentView                `json:"agents"`
				Counts supervisor.AttentionCounts `json:"attention_counts"`
			}
			h.do(h.authedRequest("GET", "/api/state", ticket, nil, nil), &st)
			counts := supervisor.AttentionCounts{Working: want.working}
			if terminal == herdr.StateBlocked {
				counts.NeedsYou++ // listed itself
			}
			if want.group == attention.GroupNeedsYou {
				counts.NeedsYou++
			}
			if len(st.Agents) != 2 || st.Agents[1].Attention.Group != want.group || st.Counts != counts {
				t.Errorf("%s in a terminal that is %s: %+v, want %+v; %+v", status, terminal, st.Counts, counts, st.Agents)
			}
		}
	}
}
