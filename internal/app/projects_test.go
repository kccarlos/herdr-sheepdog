package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// restScreen is Claude Code at rest, with an empty input line.
const restScreen = "────────\n❯ \n────────\n  status"

// projectWorld is a herdr whose agents start at once and begin a turn with each
// text, and a daemon over it that can be started again.
type projectWorld struct {
	*testing.T
	srv    *herdrtest.Server
	cfg    config.Config
	folder string
	app    *App
	stop   func()
	ticket string
	voice  string // VoiceOff unless it is set
	// session is the conversation that the program reports at its start; nil: none.
	session func(pane string) *herdr.AgentSession

	mu    sync.Mutex
	panes int
	args  [][]string
	texts map[string][]string // pane -> what was typed there
}

func newProjectWorld(t *testing.T) *projectWorld {
	w := &projectWorld{T: t, cfg: testConfig(t), texts: map[string][]string{}}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.folder = filepath.Join(root, "garden")
	bin := filepath.Join(root, ".bin")
	for _, d := range []string{w.folder, bin} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Claude Code counts as installed; the fake herdr never runs it.
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	w.cfg.Supervisor.Chattiness = "chatty" // it would tell of every agent that finishes
	w.cfg.DebounceMS, w.cfg.SnapshotIntervalS = 20, 1
	w.cfg.Supervisor.ProjectRoots = []string{root}
	w.cfg.Web.Advertise = []string{"127.0.0.1:1"} // a pairing link wants an address, and the daemon stays on loopback

	w.srv = herdrtest.New(t)
	if err := os.Symlink(w.srv.Path, w.cfg.Herdr.Socket); err != nil {
		t.Fatal(err)
	}
	newPane := func(json.RawMessage) herdr.PaneInfo {
		w.mu.Lock()
		w.panes++
		pane := herdr.PaneInfo{PaneID: fmt.Sprintf("w20:p%d", w.panes), WorkspaceID: "w20", Cwd: w.folder, Status: herdr.StateUnknown}
		w.mu.Unlock()
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "garden ❯ ")
		return pane
	}
	w.srv.Handle("workspace.create", func(p json.RawMessage) (any, error) {
		return map[string]any{"type": "workspace_created", "root_pane": newPane(p)}, nil
	})
	w.srv.Handle("tab.create", func(p json.RawMessage) (any, error) {
		return map[string]any{"type": "tab_created", "root_pane": newPane(p)}, nil
	})
	w.srv.Handle("server.agent_manifests", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "agent_manifests", "manifests": []map[string]any{{"agent": "claude"}}}, nil
	})
	w.srv.Handle("pane.process_info", func(json.RawMessage) (any, error) { // the shell is at its prompt
		return map[string]any{"type": "pane_process_info", "process_info": map[string]any{"shell_pid": 100, "foreground_process_group_id": 100,
			"foreground_processes": []map[string]any{{"pid": 100, "name": "zsh"}}}}, nil
	})
	w.srv.Handle("agent.rename", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "agent_info", "agent": map[string]any{}}, nil
	})
	w.srv.Handle("agent.start", func(p json.RawMessage) (any, error) {
		var in struct {
			Name   string   `json:"name"`
			Kind   string   `json:"kind"`
			PaneID string   `json:"pane_id"`
			Args   []string `json:"args"`
		}
		_ = json.Unmarshal(p, &in)
		w.mu.Lock()
		w.args = append(w.args, in.Args)
		w.mu.Unlock()
		w.srv.SetScreen(in.PaneID, restScreen)
		agent := herdr.AgentInfo{PaneID: in.PaneID, WorkspaceID: "w20", Agent: in.Kind, Name: in.Name, Status: herdr.StateIdle}
		if w.session != nil {
			agent.Session, agent.Cwd = w.session(in.PaneID), w.folder
		}
		w.srv.SetAgent(agent)
		return map[string]any{"type": "agent_started", "agent": map[string]any{"pane_id": in.PaneID}, "argv": []string{in.Kind}}, nil
	})
	w.srv.Handle("agent.prompt", func(p json.RawMessage) (any, error) {
		var in struct {
			Target string `json:"target"`
			Text   string `json:"text"`
		}
		_ = json.Unmarshal(p, &in)
		w.mu.Lock()
		w.texts[in.Target] = append(w.texts[in.Target], in.Text)
		w.mu.Unlock()
		w.srv.SetStatus(in.Target, herdr.StateWorking)
		return map[string]any{"type": "agent_prompted", "agent": herdr.AgentInfo{PaneID: in.Target, Agent: "claude", Status: herdr.StateWorking}}, nil
	})
	w.srv.Handle("pane.send_keys", func(p json.RawMessage) (any, error) { // Ctrl-C ends a turn
		var in struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.Unmarshal(p, &in)
		w.srv.SetStatus(in.PaneID, herdr.StateIdle)
		return map[string]any{"type": "ok"}, nil
	})
	return w
}

// start runs a daemon over the world, a new one each time.
func (w *projectWorld) start() {
	w.Helper()
	a, err := Build(w.cfg, Options{Voice: cmp.Or(w.voice, VoiceOff), Dev: w.voice == VoiceFake, Herdr: HerdrSocket, CLI: CLIOff, Brain: BrainOff, Drain: 5 * time.Second, WatcherRetry: 50 * time.Millisecond})
	if err != nil {
		w.Fatal(err)
	}
	if err := a.Listen(); err != nil {
		w.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	var once sync.Once
	w.app, w.stop = a, func() {
		once.Do(func() {
			cancel()
			if err := <-done; err != nil {
				w.Errorf("Run: %v", err)
			}
		})
	}
	w.Cleanup(w.stop)
}

// pair pairs a phone and signs it in, as the app does.
func (w *projectWorld) pair() {
	w.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		w.Fatal(err)
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		w.Fatal(err)
	}
	id, err := web.LoadTLSIdentity(w.cfg.DataDir, nil)
	if err != nil {
		w.Fatal(err)
	}
	var code web.PairResponse
	w.must(http.StatusOK, http.MethodGet, "/api/pair", nil, &code)
	link, err := pair.ParseLink(code.Link)
	if err != nil {
		w.Fatalf("%+v: %v", code, err)
	}
	var dev struct {
		ID     string `json:"device_id"`
		Daemon string `json:"daemon_id"`
	}
	w.must(http.StatusOK, http.MethodPost, "/api/devices/enroll", map[string]any{"code": link.Code, "public_key": base64.RawURLEncoding.EncodeToString(pub), "name": "Phone", "kind": web.DeviceIOS}, &dev)
	var ch web.ChallengeResponse
	w.must(http.StatusOK, http.MethodGet, "/api/auth/challenge", nil, &ch)
	now := time.Now().Unix()
	sum := sha256.Sum256([]byte(web.SignedText(dev.Daemon, id.Pin(), dev.ID, ch.Nonce, now)))
	sig, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		w.Fatal(err)
	}
	var sess web.SessionResponse
	w.must(http.StatusOK, http.MethodPost, "/api/auth/session", map[string]any{"device_id": dev.ID, "nonce": ch.Nonce, "time": now, "signature": base64.StdEncoding.EncodeToString(sig), "client": "app"}, &sess)
	w.ticket = sess.Ticket
}

// call is a request from this computer, or of the phone once it has a ticket.
func (w *projectWorld) call(method, path string, in, out any) (int, string) {
	w.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		w.Fatal(err)
	}
	req, err := http.NewRequest(method, w.app.URL()+path, bytes.NewReader(body))
	if err != nil {
		w.Fatal(err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if w.ticket != "" && path != "/api/projects/report" {
		req.Header.Set("Authorization", "Bearer sds_"+w.ticket)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	if out != nil {
		_ = json.Unmarshal(b.Bytes(), out)
	}
	return resp.StatusCode, b.String()
}

func (w *projectWorld) must(want int, method, path string, in, out any) {
	w.Helper()
	if code, body := w.call(method, path, in, out); code != want {
		w.Fatalf("%s %s = %d %s", method, path, code, body)
	}
}

func (w *projectWorld) typed(pane string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.texts[pane]...)
}

var reKey = regexp.MustCompile(`--run (p[a-z2-9]{4}\.[lt]\d+\.[a-z2-9]+)`)

// agent is the command of the agent in pane, with the key it was told.
func (w *projectWorld) agent(pane, verb, text string, flags map[string][]string) projects.Reply {
	w.Helper()
	all := w.typed(pane)
	m := reKey.FindStringSubmatch(all[len(all)-1])
	if m == nil {
		w.Fatalf("no key in what %s got: %q", pane, all)
	}
	w.mu.Lock()
	w.panes += 100 // only a number for the id
	id := fmt.Sprintf("c-%d", w.panes)
	w.panes -= 100
	w.mu.Unlock()
	var r projects.Reply
	w.must(http.StatusOK, http.MethodPost, "/api/projects/report", projects.Command{ID: id + verb, Key: m[1], Verb: verb, Text: text, Flags: flags}, &r)
	return r
}

// Guards against a first message that starts no agent through the real host and
// routes, or a new app that is not told that it may leave the goal out.
// slow: one agent starts, with the real pauses of a start.
func TestProjectWithoutAGoalStartsWithItsFirstMessage(t *testing.T) {
	w := newProjectWorld(t)
	w.start()
	w.pair()
	var hello struct {
		Features []string `json:"features"`
	}
	w.must(http.StatusOK, http.MethodGet, "/api/hello", nil, &hello)
	if !slices.Contains(hello.Features, "project-goal-optional") || !slices.Contains(hello.Features, "project-suggest") || !slices.Contains(hello.Features, "project-thread-say") {
		t.Errorf("hello lists %q", hello.Features)
	}
	var head projects.Head
	w.must(http.StatusCreated, http.MethodPost, "/api/projects", map[string]any{"folder": w.folder}, &head)
	path := "/api/projects/" + head.ID
	w.must(http.StatusOK, http.MethodGet, path+"/chat", nil, nil)
	w.mu.Lock()
	panes := w.panes
	w.mu.Unlock()
	if !head.NotStarted || panes != 0 {
		t.Fatalf("without a goal: %+v, %d terminals", head, panes)
	}
	var said projects.Said
	w.must(http.StatusOK, http.MethodPost, path+"/say", map[string]any{"text": "Move the garden site."}, &said)
	var v projects.View
	w.must(http.StatusOK, http.MethodGet, path, nil, &v)
	if !said.Started || v.NotStarted || v.Goal != "Move the garden site." {
		t.Fatalf("said %+v, view %+v", said, v)
	}
	waitFor(t, 10*time.Second, func() bool { return len(w.typed(v.Lead.PaneID)) == 1 }, "the lead's first text")
	if got := w.typed(v.Lead.PaneID)[0]; !strings.Contains(got, "> Move the garden site.") {
		t.Errorf("the lead got %q", got)
	}
}

// Guards against parts that work alone and not together: the engine, its host
// in the supervisor, the routes and what the app joins. Nothing of it is a fake
// but herdr itself, and the clock of the rules, which is moved on once.
// slow: four agents start one after the other, and each waits out the real pauses of a start.
func TestProjectFromTheFirstWordToARestart(t *testing.T) {
	var ahead atomic.Int64
	projectsClock = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	t.Cleanup(func() { projectsClock = time.Now })
	w := newProjectWorld(t)
	w.start()
	if code, body := w.call(http.MethodPost, "/api/projects", map[string]any{"folder": w.folder, "goal": "x"}, nil); code != http.StatusForbidden {
		t.Fatalf("a program on this computer made a project: %d %s", code, body)
	}
	w.pair()

	var head projects.Head
	w.must(http.StatusCreated, http.MethodPost, "/api/projects", map[string]any{"folder": w.folder, "goal": "Move the garden site."}, &head)
	lead, path := head.Lead.PaneID, "/api/projects/"+head.ID
	waitFor(t, 10*time.Second, func() bool { return len(w.typed(lead)) == 1 }, "the lead's first text")
	w.mu.Lock()
	args := w.args[0]
	w.mu.Unlock()
	if len(args) != 1 || !strings.HasPrefix(args[0], "--allowedTools=Bash(") || !strings.HasSuffix(args[0], " project:*)") {
		t.Fatalf("the lead's arguments are %q", args)
	}

	if r := w.agent(lead, projects.VerbStart, "Check the links", map[string][]string{"brief": {"Check every link."}}); !r.OK {
		t.Fatalf("start = %+v", r)
	}
	var v projects.View
	waitFor(t, 10*time.Second, func() bool {
		w.must(http.StatusOK, http.MethodGet, path, nil, &v)
		return len(v.Runs) == 1 && v.Runs[0].Status == projects.PhaseWorking && len(w.typed(v.Runs[0].PaneID)) == 1
	}, "the thread's task")
	thread := v.Runs[0].PaneID
	if r := w.agent(thread, projects.VerbResult, "I found two dead links.", nil); !r.OK {
		t.Fatalf("result = %+v", r)
	}
	w.srv.SetStatus(thread, herdr.StateIdle)
	w.srv.SetStatus(lead, herdr.StateIdle)
	ahead.Store(int64(projects.WakeDelay))
	waitFor(t, 15*time.Second, func() bool { return len(w.typed(lead)) > 1 }, "the wake")
	if got := w.typed(lead); !strings.Contains(got[1], "returned: I found two dead links.") {
		t.Fatalf("the wake is %q", got[1])
	}

	if r := w.agent(lead, projects.VerbStart, "Check the pictures", map[string][]string{"brief": {"Find large ones."}}); !r.OK {
		t.Fatalf("start = %+v", r)
	}
	waitFor(t, 10*time.Second, func() bool {
		w.must(http.StatusOK, http.MethodGet, path, nil, &v)
		return len(v.Runs) == 2 && v.Runs[1].Status == projects.PhaseWorking
	}, "the second thread")
	w.must(http.StatusOK, http.MethodPost, path+"/stop", map[string]any{}, &v)
	if v.Hold != projects.HoldStopped || v.Stop == nil || len(v.Stop.NotStopped) != 0 || v.Stop.Of != 2 || v.Runs[1].Status != projects.PhaseStopped {
		t.Fatalf("Stop all: hold %q, %+v, %s", v.Hold, v.Stop, v.Runs[1].Status)
	}
	if r := w.agent(lead, projects.VerbStart, "More", map[string][]string{"brief": {"More."}}); r.Code != projects.CodeHeld {
		t.Fatalf("start after Stop all = %+v", r)
	}

	for _, ev := range w.app.elog.Tail(0) { // the supervisor knows whose agents these are
		if ev.Type == "voice.push" && strings.Contains(string(ev.Payload), "finished") {
			t.Errorf("a finish inside the project was announced: %s", ev.Payload)
		}
	}

	// Work is open again when the daemon ends.
	w.must(http.StatusOK, http.MethodPost, path+"/continue", map[string]any{}, &v)
	if r := w.agent(lead, projects.VerbStart, "Check the forms", map[string][]string{"brief": {"Send each once."}}); !r.OK {
		t.Fatalf("start = %+v", r)
	}
	waitFor(t, 10*time.Second, func() bool {
		w.must(http.StatusOK, http.MethodGet, path, nil, &v)
		return len(v.Runs) == 3 && v.Runs[2].Status == projects.PhaseWorking
	}, "the third thread")
	w.stop()
	before := len(w.typed(lead))
	w.ticket = ""
	w.start()
	w.pair()
	var state struct {
		Projects []projects.Head `json:"projects"`
		Agents   []struct {
			Pane    string        `json:"pane_id"`
			Project *projects.Tag `json:"project"`
		} `json:"agents"`
	}
	w.must(http.StatusOK, http.MethodGet, "/api/state", nil, &state)
	if len(state.Projects) != 1 || state.Projects[0].Hold != projects.HoldRestart || state.Projects[0].Lead.State == projects.LeadGone {
		t.Fatalf("after a restart: %+v", state.Projects)
	}
	tagged := 0
	for _, a := range state.Agents {
		if a.Project != nil && a.Project.ID == head.ID {
			tagged++
		}
	}
	if tagged != 4 {
		t.Errorf("%d of 4 agents are marked as the project's: %+v", tagged, state.Agents)
	}
	if got := w.typed(lead); len(got) != before {
		t.Fatalf("the lead went on by itself: %q", got[before:])
	}
}

// Guards against a closed thread that the owner cannot write to through the real
// route and host, one that opens without its conversation or in another folder,
// and a message that is typed twice when it is sent twice.
// slow: three agents start one after the other, with the real pauses of a start.
func TestWriteToAClosedThread(t *testing.T) {
	const session, leads = "5f0c1d3e-7a52-4c1b-9d41-0c8e7b2a6f01", "5f0c1d3e-7a52-4c1b-9d41-0c8e7b2a6f02"
	claude := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	w := newProjectWorld(t)
	records := filepath.Join(claude, "projects", workerlog.ClaudeSlug(w.folder))
	if err := os.MkdirAll(records, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{session, leads} {
		line := fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"role":"user","content":"Check every link."}}`+"\n", w.folder)
		if err := os.WriteFile(filepath.Join(records, id+".jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w.session = func(pane string) *herdr.AgentSession {
		id := session // of the thread, also when it is opened again
		if pane == "w20:p1" {
			id = leads
		}
		return &herdr.AgentSession{Source: "herdr:claude", Agent: "claude", Kind: herdr.SessionKindID, Value: id}
	}
	w.start()
	w.pair()
	var head projects.Head
	w.must(http.StatusCreated, http.MethodPost, "/api/projects", map[string]any{"folder": w.folder, "goal": "Move the garden site."}, &head)
	lead, path := head.Lead.PaneID, "/api/projects/"+head.ID
	waitFor(t, 10*time.Second, func() bool { return len(w.typed(lead)) == 1 }, "the lead's first text")
	if r := w.agent(lead, projects.VerbStart, "Check the links", map[string][]string{"brief": {"Check every link."}, "model": {"sonnet"}}); !r.OK {
		t.Fatalf("start = %+v", r)
	}
	var v projects.View
	view := func() projects.RunView {
		v = projects.View{}
		w.must(http.StatusOK, http.MethodGet, path, nil, &v)
		if len(v.Runs) == 0 {
			return projects.RunView{}
		}
		return v.Runs[0]
	}
	waitFor(t, 10*time.Second, func() bool { return view().Status == projects.PhaseWorking && len(w.typed(v.Runs[0].PaneID)) == 1 }, "the thread's task")
	old := v.Runs[0].PaneID
	if r := w.agent(old, projects.VerbResult, "I found two dead links.", nil); !r.OK {
		t.Fatalf("result = %+v", r)
	}
	w.srv.SetStatus(old, herdr.StateIdle)
	w.srv.SetStatus(lead, herdr.StateIdle)
	var code int
	var body string
	waitFor(t, 15*time.Second, func() bool {
		code, body = w.call(http.MethodPost, path+"/threads/t1/close", map[string]any{}, nil)
		return code == http.StatusOK
	}, "the close")
	if r := view(); r.Status != projects.PhaseClosed || r.Say == nil || *r.Say != (projects.SayView{Can: true}) {
		t.Fatalf("closed (%s): %+v, say %+v", body, r, r.Say)
	}

	// Until the watcher has seen it go, the closed agent still counts as there.
	waitFor(t, 15*time.Second, func() bool {
		_, state := w.call(http.MethodGet, "/api/state", nil, nil)
		return !strings.Contains(state, `"`+old+`"`)
	}, "the closed agent to leave the list")

	in := map[string]any{"id": "m-1", "text": "Take them out.\nLeave the shop."}
	for range 2 {
		if code, body := w.call(http.MethodPost, path+"/threads/t1/say", in, nil); code != http.StatusOK {
			t.Fatalf("say = %d %s", code, body)
		}
	}
	waitFor(t, 20*time.Second, func() bool {
		r := view()
		return r.Said != nil && r.Said.State != projects.WordsWaits
	}, "the words to go")
	r := v.Runs[0]
	if r.Said.State != projects.WordsSent || r.Said.Device != "Phone" || r.Status != projects.PhaseWorking || !r.Earlier || r.PaneID == old {
		t.Fatalf("after the words: %+v, said %+v", r, r.Said)
	}
	got := w.typed(r.PaneID)
	if len(got) != 1 || !strings.Contains(got[0], "The user says:\n> Take them out.\n> Leave the shop.\n") || strings.Contains(got[0], "You are one thread") {
		t.Errorf("the thread got %q", got)
	}
	w.mu.Lock()
	args := w.args[len(w.args)-1]
	starts := len(w.args)
	w.mu.Unlock()
	if starts != 3 || len(args) != 5 || !slices.Equal(args[:4], []string{"--resume", session, "--model", "sonnet"}) || !strings.HasPrefix(args[4], "--allowedTools=Bash(") {
		t.Errorf("start %d has the arguments %q", starts, args)
	}
}

// Guards against a daemon that does not start, or that offers what it cannot
// do, when the records of projects cannot be read.
func TestProjectsThatCannotBeRead(t *testing.T) {
	w := newProjectWorld(t)
	if err := os.WriteFile(filepath.Join(w.cfg.DataDir, "projects"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.start()
	w.pair()
	if code, _ := w.call(http.MethodGet, "/api/projects", nil, nil); code != http.StatusServiceUnavailable {
		t.Errorf("GET /api/projects = %d", code)
	}
	var hello struct {
		Features []string `json:"features"`
	}
	w.must(http.StatusOK, http.MethodGet, "/api/hello", nil, &hello)
	if len(hello.Features) == 0 || strings.Contains(strings.Join(hello.Features, " "), "projects") {
		t.Errorf("features %q", hello.Features)
	}
	told := 0
	for _, ev := range w.app.elog.Tail(0) {
		if ev.Type == "daemon.projects_error" {
			told++
		}
	}
	if told != 1 {
		t.Errorf("it is said %d times in the log", told)
	}
}
