package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/prompts"
)

func TestReloadPrompts(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var got int
	if code := postNoBody(t, h.http.URL+"/api/prompts/reload"); code != http.StatusServiceUnavailable {
		t.Fatalf("reload with no callback = %d, want 503", code)
	}

	h2 := newHarness(t, harnessOpts{reloadPrompts: func() []prompts.File {
		got++
		return []prompts.File{{Name: prompts.Assistant, Source: prompts.SourceEmbedded, Chars: 10, SHA8: "abcd1234"}}
	}})
	var resp ReloadPromptsResponse
	code, body := h2.postJSON("/api/prompts/reload", map[string]any{}, &resp)
	if code != http.StatusOK {
		t.Fatalf("reload = %d %s", code, body)
	}
	if got != 1 || len(resp.Files) != 1 || resp.Files[0].Name != prompts.Assistant {
		t.Fatalf("reload response = %+v (called %d times)", resp, got)
	}
	found := false
	for _, ev := range h2.log.Tail(0) {
		if ev.Type == "prompts.reloaded" {
			found = true
		}
	}
	if !found {
		t.Error("prompts.reloaded not logged")
	}
}

// postNoBody posts an empty body (the reload endpoint takes none).
func postNoBody(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func TestStaticPages(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	for _, path := range []string{"/debug", "/debug/", "/debug/app.js", "/debug/style.css", "/debug/presets.js", "/voice", "/voice/"} {
		resp, err := http.Get(h.http.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d", path, resp.StatusCode)
		}
	}
	resp, err := http.Get(h.http.URL + "/debug/nope.js")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing static file = %d", resp.StatusCode)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = client.Get(h.http.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/voice" {
		t.Errorf("/ = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestInjectBlockedChainAndConfirm(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var res injectResponse
	code, body := h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "screen": codexScreen(t)}, &res)
	if code != http.StatusOK || !res.OK || res.Agent.Alias != "auth" || res.Agent.State != herdr.StateBlocked || !res.Agent.Synthetic {
		t.Fatalf("inject blocked = %d %s", code, body)
	}
	want := []string{"herdr.state", "herdr.read", "pending.created", "voice.push"}
	if got := h.types(); !subsequence(got, want) {
		t.Fatalf("chain %v not in %v", want, got)
	}
	// The push is the skipped no-op.
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "voice.push" {
			var p map[string]any
			_ = json.Unmarshal(ev.Payload, &p)
			if p["skipped"] != true || !strings.Contains(p["text"].(string), "auth asks to run") {
				t.Fatalf("voice.push payload = %s", ev.Payload)
			}
		}
	}

	var st StateResponse
	if code := h.getJSON("/api/state", &st); code != http.StatusOK {
		t.Fatalf("/api/state = %d", code)
	}
	if len(st.Agents) != 1 || st.PendingAction == nil || st.PendingAction.Kind != state.PendingAnswerPrompt || st.PendingAction.PaneID != "fake:1" {
		t.Fatalf("state = %+v", st)
	}
	if len(st.Questions) != 1 || st.Questions[0].ID != st.PendingAction.ID || len(st.Questions[0].Options) == 0 {
		t.Fatalf("questions = %+v", st.Questions)
	}
	if st.Voice.Mode != "off" || st.Voice.Status != "closed" || st.Herdr != "mock" || st.Version != "test" {
		t.Fatalf("state meta = %+v", st.Voice)
	}
	var agents []state.Agent
	if h.getJSON("/api/agents", &agents); len(agents) != 1 || agents[0].PaneID != "fake:1" {
		t.Fatalf("agents = %+v", agents)
	}
	var sp SystemPromptResponse
	if code := h.getJSON("/api/voice/system_prompt", &sp); code != http.StatusOK || sp.Text != "You are the voice. Aliases: auth." || len(sp.Aliases) != 1 || sp.Mode != "off" {
		t.Fatalf("/api/voice/system_prompt = %d %+v", code, sp)
	}

	// "yes" → to_supervisor → the bare-answer fast path → send_keys →
	// pending.confirmed (no model involved at all).
	var tr ToolResponse
	code, body = h.postJSON("/api/utterance", map[string]any{"text": "yes"}, &tr)
	if code != http.StatusOK || tr.Tool != supervisor.ToolToSupervisor || tr.Via != "text_router" || !strings.Contains(tr.Spoken, "Told auth yes") {
		t.Fatalf("utterance yes = %d %s", code, body)
	}
	want = []string{"voice.tool_call", "herdr.send", "pending.confirmed", "voice.tool_result"}
	if got := h.types(); !subsequence(got, want) {
		t.Fatalf("confirm chain %v not in %v", want, got)
	}
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "herdr.send" {
			var p map[string]any
			_ = json.Unmarshal(ev.Payload, &p)
			if p["kind"] != "keys" || p["synthetic"] != true {
				t.Fatalf("herdr.send payload = %s", ev.Payload)
			}
		}
	}
	if h.getJSON("/api/state", &st); st.PendingAction != nil || len(st.Questions) != 0 {
		t.Fatalf("pending not cleared: %+v %+v", st.PendingAction, st.Questions)
	}

	// Anything else is relayed verbatim: the router classifies nothing,
	// so only empty text is rejected.
	code, body = h.postJSON("/api/utterance", map[string]any{"text": "please reticulate splines"}, &tr)
	if code != http.StatusOK || tr.Tool != supervisor.ToolToSupervisor || tr.Args["text"] != "please reticulate splines" {
		t.Fatalf("relay = %d %s", code, body)
	}
	code, _ = h.postJSON("/api/utterance", map[string]any{"text": ""}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("empty text = %d", code)
	}

	// working, then done with the "after" screen: with no orchestrator the
	// daemon speaks its own code sentence, and the record keeps that the
	// agent finished.
	code, body = h.postJSON("/api/inject/state", map[string]any{"pane_id": "fake:1", "state": "working"}, &res)
	if code != http.StatusOK || res.Agent.State != herdr.StateWorking {
		t.Fatalf("working = %d %s", code, body)
	}
	code, body = h.postJSON("/api/inject/done", map[string]any{"pane_id": "fake:1", "screen": screenFixture(t, "codex-after-approval.screen.txt")}, &res)
	if code != http.StatusOK || res.Agent.State != herdr.StateDone {
		t.Fatalf("done = %d %s", code, body)
	}
	if res.Agent.LastResult == nil || res.Agent.LastResult.Spoken != "finished" {
		t.Fatalf("last_result = %+v", res.Agent.LastResult)
	}
	if !subsequence(h.types(), []string{"web.inject", "herdr.read", "voice.push"}) {
		t.Fatalf("done chain missing in %v", h.types())
	}
	donePushed := false
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "voice.push" && strings.Contains(string(ev.Payload), "auth finished.") {
			donePushed = true
		}
	}
	if !donePushed {
		t.Fatal("no voice.push with the finish result")
	}
	code, body = h.postJSON("/api/inject/state", map[string]any{"pane_id": "fake:1", "state": "weird"}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("weird state = %d %s", code, body)
	}
	code, body = h.postJSON("/api/inject/done", map[string]any{"pane_id": "nope"}, nil)
	if code != http.StatusConflict {
		t.Fatalf("done unknown = %d %s", code, body)
	}
	code, body = h.postJSON("/api/inject/remove", map[string]any{"pane_id": "fake:1"}, nil)
	if code != http.StatusOK {
		t.Fatalf("remove = %d %s", code, body)
	}
	if h.getJSON("/api/agents", &agents); len(agents) != 0 {
		t.Fatalf("agents after remove = %+v", agents)
	}
	code, _ = h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "x"}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("missing screen = %d", code)
	}
}

// TestInjectScreenEndpoint: /api/inject/screen swaps a synthetic pane's
// text without a transition — no new pending action, no push — the mock
// counterpart of a worker showing a new prompt with herdr's own status
// report unchanged (dev/reference/roles.md "blocked -> blocked is a block").
func TestInjectScreenEndpoint(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "screen": codexScreen(t)}, nil)
	before := len(h.types())

	var res injectResponse
	code, body := h.postJSON("/api/inject/screen", map[string]any{"pane_id": "fake:1", "screen": "a different screen entirely"}, &res)
	if code != http.StatusOK || !res.OK || res.Agent.State != herdr.StateBlocked {
		t.Fatalf("inject screen = %d %s", code, body)
	}
	if got := h.types(); len(got) != before+1 || got[len(got)-1] != "web.inject" {
		t.Fatalf("screen swap logged more than web.inject: %v", got[before:])
	}
	var st StateResponse
	if code := h.getJSON("/api/state", &st); code != http.StatusOK || st.PendingAction == nil {
		t.Fatalf("the earlier pending action was dropped: %+v", st)
	}
	code, _ = h.postJSON("/api/inject/screen", map[string]any{"pane_id": "fake:1"}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("missing screen = %d", code)
	}
	code, _ = h.postJSON("/api/inject/screen", map[string]any{"pane_id": "nope", "screen": "x"}, nil)
	if code != http.StatusConflict {
		t.Fatalf("unknown pane = %d", code)
	}
}

func TestPendingCancelAndProposeStop(t *testing.T) {
	// With an orchestrator (the reflex fake): an instruction is the orchestrator's
	// call, so the propose half of this chain needs one.
	h := newHarness(t, harnessOpts{brain: true})
	h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "screen": codexScreen(t)}, nil)
	// The Cancel button runs the stop tool. Stop is not "no": a worker's
	// question is left open for the user to answer.
	var tr ToolResponse
	code, body := h.postJSON("/api/pending/cancel", map[string]any{}, &tr)
	if code != http.StatusOK || tr.Tool != supervisor.ToolStop || !strings.Contains(tr.Spoken, "still waiting for your answer") {
		t.Fatalf("cancel = %d %s", code, body)
	}
	if !subsequence(h.types(), []string{"pending.created", "voice.tool_call", "supervisor.stopped", "voice.tool_result"}) {
		t.Fatalf("stop chain missing in %v", h.types())
	}
	var st StateResponse
	if h.getJSON("/api/state", &st); st.PendingAction == nil {
		t.Fatal("stop dropped the open question")
	}

	// propose through the router → send_instruction pending → stop → ctrl+c.
	h.postJSON("/api/inject/state", map[string]any{"pane_id": "fake:1", "state": "working"}, nil)
	// The prompt has left the screen: an instruction is never typed into
	// a menu that is still on it (supervisor.menuOnScreen).
	h.postJSON("/api/inject/screen", map[string]any{"pane_id": "fake:1", "screen": "• Working (3s • esc to interrupt)\n"}, nil)
	code, body = h.postJSON("/api/utterance", map[string]any{"text": "tell auth to skip the flaky test and rerun"}, &tr)
	if code != http.StatusOK || tr.Tool != supervisor.ToolToSupervisor || !strings.HasSuffix(tr.Spoken, "Sent.") {
		t.Fatalf("propose = %d %s", code, body)
	}
	if h.getJSON("/api/state", &st); st.PendingAction == nil || st.PendingAction.Kind != state.PendingSendInstruction {
		t.Fatalf("no send_instruction pending: %+v", st.PendingAction)
	}
	code, body = h.postJSON("/api/utterance", map[string]any{"text": "stop"}, &tr)
	if code != http.StatusOK || tr.Tool != supervisor.ToolStop {
		t.Fatalf("stop = %d %s", code, body)
	}
	sawCtrlC := false
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "herdr.send" && strings.Contains(string(ev.Payload), `"ctrl+c"`) {
			sawCtrlC = true
		}
	}
	if !sawCtrlC {
		t.Fatalf("no ctrl+c send in %v", h.types())
	}
}

// sseClient reads one SSE stream and delivers parsed `log` events.
type sseClient struct {
	events chan eventlog.Event
	lines  chan string
	cancel context.CancelFunc
}

// openSSE opens url as an SSE stream; kv are header name/value pairs
// (Last-Event-ID).
func openSSE(t *testing.T, url string, kv ...string) *sseClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		cancel()
		t.Fatalf("SSE = %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	c := &sseClient{events: make(chan eventlog.Event, 256), lines: make(chan string, 256), cancel: cancel}
	t.Cleanup(cancel)
	go func() {
		defer func() { _ = resp.Body.Close() }()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		event := ""
		var id uint64
		for sc.Scan() {
			line := sc.Text()
			select {
			case c.lines <- line:
			default:
			}
			switch {
			case strings.HasPrefix(line, "id: "):
				id, _ = strconv.ParseUint(strings.TrimPrefix(line, "id: "), 10, 64)
			case strings.HasPrefix(line, "event: "):
				event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: ") && event == "log":
				var ev eventlog.Event
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err == nil {
					ev.Seq = id
					c.events <- ev
				}
			case line == "":
				event, id = "", 0
			}
		}
	}()
	return c
}

func (c *sseClient) next(t *testing.T, d time.Duration) (eventlog.Event, bool) {
	t.Helper()
	select {
	case ev := <-c.events:
		return ev, true
	case <-time.After(d):
		return eventlog.Event{}, false
	}
}

func TestSSEStreamsFilteredEvents(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	// Replay: two events already logged.
	h.log.Log("herdr", "herdr.state", "w1:p1", map[string]any{"state": "working"})
	h.log.Log("supervisor", "supervisor.note", "", nil)

	all := openSSE(t, h.http.URL+"/events?since=10")
	first, ok := all.next(t, time.Second)
	if !ok || first.Type != "herdr.state" {
		t.Fatalf("replay first = %+v ok=%v", first, ok)
	}
	if second, ok := all.next(t, time.Second); !ok || second.Type != "supervisor.note" || second.Seq <= first.Seq || second.ID != int64(second.Seq) {
		t.Fatalf("replay second = %+v", second)
	}

	sup := openSSE(t, h.http.URL+"/events?source=supervisor")
	pane := openSSE(t, h.http.URL+"/events?pane=fake:1&type=pending.")

	h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "screen": codexScreen(t)}, nil)

	// Supervisor-only stream sees pending.created and nothing from herdr.
	var seen []string
	deadline := time.After(3 * time.Second)
loop:
	for {
		select {
		case ev := <-sup.events:
			if ev.Source != "supervisor" {
				t.Fatalf("source filter leaked %s", ev.Source)
			}
			seen = append(seen, ev.Type)
			if ev.Type == "pending.created" {
				break loop
			}
		case <-deadline:
			t.Fatalf("no pending.created on supervisor stream; saw %v", seen)
		}
	}
	ev, ok := pane.next(t, 2*time.Second)
	if !ok || ev.Type != "pending.created" || ev.PaneID != "fake:1" {
		t.Fatalf("pane+type filter = %+v ok=%v", ev, ok)
	}
	// The unfiltered live stream got the whole chain without duplicates.
	var live []eventlog.Event
	for {
		ev, ok := all.next(t, 500*time.Millisecond)
		if !ok {
			break
		}
		live = append(live, ev)
	}
	types := make([]string, 0, len(live))
	for i, ev := range live {
		types = append(types, ev.Type)
		if i > 0 && ev.Seq <= live[i-1].Seq {
			t.Fatalf("out of order / duplicate seq at %d: %v", i, live)
		}
	}
	if !subsequence(types, []string{"herdr.state", "pending.created", "voice.push"}) {
		t.Fatalf("live chain = %v", types)
	}

	// Heartbeat comments arrive.
	waitFor(t, 2*time.Second, func() bool {
		for {
			select {
			case l := <-all.lines:
				if strings.HasPrefix(l, ": keepalive") {
					return true
				}
			default:
				return false
			}
		}
	}, "keepalive")

	// JSON tail endpoint shares the filters.
	var tail []eventlog.Event
	if code := h.getJSON("/api/events?source=supervisor&n=2", &tail); code != http.StatusOK || len(tail) != 2 || tail[1].Type != "pending.created" {
		t.Fatalf("tail = %d %+v", code, tail)
	}
}

func TestHerdrEventEndpoint(t *testing.T) {
	h := newHarness(t, harnessOpts{watcher: true})
	body := `{"event":"pane_agent_status_changed","data":{"type":"pane_agent_status_changed","pane_id":"w7:p1","workspace_id":"w7","agent_status":"blocked","agent":"codex"}}`
	resp, err := http.Post(h.http.URL+"/api/herdr/event", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status event = %d", resp.StatusCode)
	}
	h.watcher.mu.Lock()
	n := len(h.watcher.events)
	var ev herdr.StatusEvent
	if n > 0 {
		ev = h.watcher.events[0]
	}
	h.watcher.mu.Unlock()
	if n != 1 || ev.PaneID != "w7:p1" || ev.State != herdr.StateBlocked || ev.Source != "http" || ev.At.IsZero() {
		t.Fatalf("injected = %d %+v", n, ev)
	}
	// Lifecycle events are acknowledged and logged, not injected.
	resp, err = http.Post(h.http.URL+"/api/herdr/event", "application/json", strings.NewReader(`{"event":"pane_agent_detected","data":{"pane_id":"w7:p1","workspace_id":"w7","agent":"codex"}}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("fleet event = %d", resp.StatusCode)
	}
	if !subsequence(h.types(), []string{"web.herdr_event"}) {
		t.Fatalf("fleet event not logged: %v", h.types())
	}
	resp, _ = http.Post(h.http.URL+"/api/herdr/event", "application/json", strings.NewReader(`nope`))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad body = %d", resp.StatusCode)
	}

	// Mock mode: 503.
	m := newHarness(t, harnessOpts{})
	resp, _ = http.Post(m.http.URL+"/api/herdr/event", "application/json", strings.NewReader(body))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("mock mode = %d", resp.StatusCode)
	}
}

// TestSettingsEndpoint: GET reports the level and the choices, PUT
// changes it (validated, logged as supervisor.settings, visible in
// /api/state), and a bad level is a 400.
func TestSettingsEndpoint(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var got SettingsResponse
	if code := h.getJSON("/api/settings", &got); code != http.StatusOK {
		t.Fatalf("GET = %d", code)
	}
	if got.Chattiness != "chatty" || len(got.Levels) != 3 || got.Levels[0] != "quiet" || got.Levels[2] != "chatty" {
		t.Fatalf("GET body = %+v", got)
	}
	put := func(body string) (int, SettingsResponse) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, h.http.URL+"/api/settings", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out SettingsResponse
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, out := put(`{"chattiness":"quiet"}`); code != http.StatusOK || out.Chattiness != "quiet" {
		t.Fatalf("PUT quiet = %d %+v", code, out)
	}
	if code, _ := put(`{"chattiness":"loud"}`); code != http.StatusBadRequest {
		t.Fatalf("PUT loud = %d", code)
	}
	if code, _ := put(`not json`); code != http.StatusBadRequest {
		t.Fatalf("PUT garbage = %d", code)
	}
	var st StateResponse
	if code := h.getJSON("/api/state", &st); code != http.StatusOK || st.Settings == nil || st.Settings.Chattiness != "quiet" || st.Session.Chattiness != "quiet" {
		t.Fatalf("state after PUT = %d %+v", code, st.Settings)
	}
	if !subsequence(h.types(), []string{"supervisor.settings"}) {
		t.Fatalf("supervisor.settings not logged: %v", h.types())
	}
}

// TestSettingsLanguages: GET lists no languages and the catalog; a PUT
// with only languages sets them (normalised) and keeps the chattiness, a
// chattiness-only PUT keeps them, an unknown code is a 400 that changes
// nothing, and /api/state shows them in settings and the session.
func TestSettingsLanguages(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var got SettingsResponse
	if code := h.getJSON("/api/settings", &got); code != http.StatusOK {
		t.Fatalf("GET = %d", code)
	}
	if got.Languages == nil || len(got.Languages) != 0 || len(got.LanguageOptions) < 3 || got.LanguageOptions[1].Code != "zh-Hans" || got.LanguageOptions[2].Native != "繁體中文" || len(got.LanguageOptions[0].Providers) != 2 {
		t.Fatalf("GET body = %+v", got)
	}
	put := func(body string) (int, SettingsResponse) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, h.http.URL+"/api/settings", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out SettingsResponse
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, out := put(`{"chattiness":"chatty"}`); code != http.StatusOK || out.Chattiness != "chatty" {
		t.Fatalf("PUT chatty = %d %+v", code, out)
	}
	if code, out := put(`{"languages":["zh-hant","en"]}`); code != http.StatusOK || strings.Join(out.Languages, ",") != "zh-Hant,en" || out.Chattiness != "chatty" {
		t.Fatalf("PUT languages = %d %+v", code, out)
	}
	if code, out := put(`{"chattiness":"quiet"}`); code != http.StatusOK || strings.Join(out.Languages, ",") != "zh-Hant,en" {
		t.Fatalf("PUT quiet = %d %+v", code, out)
	}
	if code, _ := put(`{"languages":["en","xx"]}`); code != http.StatusBadRequest {
		t.Fatalf("PUT unknown = %d", code)
	}
	var st StateResponse
	if code := h.getJSON("/api/state", &st); code != http.StatusOK || st.Settings == nil || strings.Join(st.Settings.Languages, ",") != "zh-Hant,en" || strings.Join(st.Session.Languages, ",") != "zh-Hant,en" {
		t.Fatalf("state = %d %+v", code, st.Settings)
	}
}

// A computer that cannot be kept awake says why and refuses to turn the
// setting on; one that can is off until it is turned on, and the choice
// leaves the other settings alone.
func TestSettingsKeepAwake(t *testing.T) {
	const missing = "systemd-inhibit is not there"
	var problem atomic.Value
	problem.Store(missing)
	h := newHarness(t, harnessOpts{awake: func() (bool, string) { return false, problem.Load().(string) }})
	put := func(body string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, h.http.URL+"/api/settings", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	check := func(on bool, problem string) {
		t.Helper()
		var got SettingsResponse
		h.getJSON("/api/settings", &got)
		if got.KeepAwake == nil || *got.KeepAwake != on || got.KeepAwakeProblem != problem || got.Chattiness != "chatty" {
			t.Fatalf("settings = %+v, want keep_awake %v, problem %q", got, on, problem)
		}
	}
	if code := put(`{"keep_awake":true}`); code != http.StatusBadRequest {
		t.Fatalf("PUT on a computer that cannot = %d", code)
	}
	check(false, missing)
	problem.Store("")
	if code := put(`{"keep_awake":true}`); code != http.StatusOK {
		t.Fatalf("PUT = %d", code)
	}
	check(true, "")
}

// GET /api/voice/system_prompt lists the agents' current spoken names
// (Deps.Names) rather than the static start-up alias list, and falls
// back to the aliases while no agent has a spoken name.
func TestSystemPromptListsCurrentSpokenNames(t *testing.T) {
	l, err := eventlog.Open(t.TempDir(), eventlog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	store, err := state.Open("", state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"README Claude", "docs"}
	srv, err := New(Deps{Log: l, Store: store, Version: "test", VoiceMode: "gemini",
		SystemPrompt: func() string { return "prompt" }, Aliases: []string{"w5-claude"},
		Names: func() []string { return names }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	get := func() SystemPromptResponse {
		t.Helper()
		resp, err := http.Get(hs.URL + "/api/voice/system_prompt")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var sp SystemPromptResponse
		if err := json.NewDecoder(resp.Body).Decode(&sp); err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("system_prompt = %d %v", resp.StatusCode, err)
		}
		return sp
	}
	if sp := get(); strings.Join(sp.Aliases, ",") != "README Claude,docs" {
		t.Errorf("aliases = %v, want the current spoken names", sp.Aliases)
	}
	names = []string{"sheepdog Claude"} // a rename: the next request follows it
	if sp := get(); strings.Join(sp.Aliases, ",") != "sheepdog Claude" {
		t.Errorf("aliases after rename = %v", sp.Aliases)
	}
	names = nil
	if sp := get(); strings.Join(sp.Aliases, ",") != "w5-claude" {
		t.Errorf("aliases with no spoken names = %v, want the configured aliases", sp.Aliases)
	}
}

// TestInjectPaneEndpoint: /api/inject/pane registers a synthetic pane in
// any state (no block, no pending action, no finish announcement for a
// new idle or working pane), updates it, and refuses bad states.
func TestInjectPaneEndpoint(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var res injectResponse
	code, body := h.postJSON("/api/inject/pane", map[string]any{"pane_id": "fake:1", "alias": "docs", "kind": "claude", "state": "working", "screen": "● Writing the README…"}, &res)
	if code != http.StatusOK || !res.OK || res.Agent.Alias != "docs" || res.Agent.State != herdr.StateWorking || !res.Agent.Synthetic {
		t.Fatalf("inject pane = %d %s", code, body)
	}
	var st StateResponse
	if code := h.getJSON("/api/state", &st); code != http.StatusOK || st.PendingAction != nil {
		t.Fatalf("a working pane made a pending action: %+v", st)
	}
	code, body = h.postJSON("/api/inject/pane", map[string]any{"pane_id": "fake:2", "screen": "› Ask Codex to do anything"}, &res)
	if code != http.StatusOK || res.Agent.State != herdr.StateIdle || res.Agent.Kind != "codex" {
		t.Fatalf("default idle codex = %d %s", code, body)
	}
	code, body = h.postJSON("/api/inject/pane", map[string]any{"pane_id": "fake:1", "state": "blocked", "kind": "codex", "screen": codexScreen(t)}, &res)
	if code != http.StatusOK || res.Agent.State != herdr.StateBlocked {
		t.Fatalf("pane to blocked = %d %s", code, body)
	}
	if code := h.getJSON("/api/state", &st); code != http.StatusOK || st.PendingAction == nil {
		t.Fatalf("blocked through /api/inject/pane made no pending action: %+v", st)
	}
	for _, bad := range []map[string]any{
		{"pane_id": "fake:3", "state": "sleeping", "screen": "x"},
		{"pane_id": "fake:3", "state": "unknown", "screen": "x"},
		{"pane_id": "fake:3", "state": "idle"},
		{"screen": "x"},
	} {
		if code, body := h.postJSON("/api/inject/pane", bad, nil); code != http.StatusBadRequest {
			t.Errorf("inject pane %v = %d %s, want 400", bad, code, body)
		}
	}
}
