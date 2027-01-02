package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

var agentsNow = time.Date(2027, 1, 1, 14, 32, 5, 0, time.UTC)

// sevenAgents is GET /api/state with one agent in each state, in no order.
const sevenAgents = `{"agents":[
 {"pane_id":"w1:p7","alias":"photos","kind":"claude","cwd":"/c/pictures","state":"blocked","state_since":"2027-01-01T13:32:05Z","attention":{"group":"needs_you","later":{"pending_id":"q7"}}},
 {"pane_id":"w1:p8","alias":"old","kind":"codex","cwd":"/c/web","state":"idle","state_since":"2027-01-01T10:32:05Z","attention":{"group":"done","put_away":true}},
 {"pane_id":"w1:p6","alias":"deploy","kind":"claude","cwd":"/c/web","state":"unknown","state_since":"2027-01-01T13:00:00Z","attention":{"group":"not_running"}},
 {"pane_id":"w1:p5","alias":"e2e","kind":"codex","cwd":"/c/api","state":"idle","state_since":"2027-01-01T13:52:05Z","attention":{"group":"done"}},
 {"pane_id":"w1:p4","alias":"migrate","kind":"agy","cwd":"/c/api","state":"done","state_since":"2027-01-01T14:14:05Z","attention":{"group":"done","unread":true}},
 {"pane_id":"w1:p9","alias":"carrier","kind":"claude","cwd":"/c/api","state":"working","state_since":"2027-01-01T14:14:05Z","sessions":2,"attention":{"group":"working"}},
 {"pane_id":"w1:p2","alias":"payments","kind":"claude","cwd":"/Users/me/code/shop","state":"working","state_since":"2027-01-01T14:30:05Z","attention":{"group":"working"},
  "plan":{"step":3,"total":7,"text":"Write the tests"},"journal":[{"last_assistant":"Old."},{"last_assistant":"The wait is in: 2, 4 and 8 seconds. Now I write a test for each of the three tries."}]},
 {"pane_id":"w1:p1","alias":"tests","spoken":"Shop tests","kind":"claude","cwd":"/Users/me/code/shop","state":"blocked","state_since":"2027-01-01T14:28:05Z","attention":{"group":"needs_you"}}],
 "questions":[
 {"pane_id":"w1:p1","agent":"tests","summary":"tests asks to run npm test in shop?","question":"run it","command":"npm test","options":[{"label":"Yes"},{"label":"Yes, and don’t ask again for npm test commands in shop"},{"label":"No"}]},
 {"pane_id":"w1:p7","agent":"photos","summary":"photos is asking delete 214 doubles.","question":"delete 214 doubles","options":[{"label":"Yes"}]}]}`

func agentsOf(t *testing.T, state string) []agentLine {
	t.Helper()
	var s stateAnswer
	if err := json.Unmarshal([]byte(state), &s); err != nil {
		t.Fatal(err)
	}
	return s.lines()
}

// readShown is what a view prints in a window of that width.
func readShown(width int, utf8 bool, draw func(readView)) string {
	return drawn(width, utf8, func(v projectsView) { draw(readView{v}) })
}

func sameText(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got\n%s\nwant\n%s", what, got, want)
	}
}

// What needs the person stands first, whatever the daemon's order; put-off and
// put-away agents come last and are not in the title's count; a terminal that
// only carries sessions is not an agent.
func TestAgentsList(t *testing.T) {
	list := agentsOf(t, sevenAgents)
	draw := func(v readView) { v.agents(list, agentsNow) }
	sameText(t, "80", readShown(80, true, draw), `▐•▾•▌ One agent needs you

  !  Shop tests  Needs you · 4 min · shop
     Run npm test in shop?

  ●  payments    Working · 2 min · shop
     3 of 7 · Write the tests

  ✓  migrate     Done · 18 min · api
  -  e2e         Idle · 40 min · api
  -  deploy      State not known · web
  -  photos      Later · pictures
  -  old         Put away · web

  → sheepdog agents open shop
`)
	sameText(t, "60 is not narrow", readShown(60, true, draw), readShown(80, true, draw))
	sameText(t, "44, no UTF-8", readShown(44, false, draw), `[o.o] One agent needs you

  !   Shop tests
      Needs you - 4 min - shop
      Run npm test in shop?

  *   payments
      Working - 2 min - shop
      3 of 7 - Write the tests

  ok  migrate
      Done - 18 min - api
  -   e2e
      Idle - 40 min - api
  -   deploy
      State not known - web
  -   photos
      Later - pictures
  -   old
      Put away - web

  -> sheepdog agents open shop
`)
	for title, state := range map[string]string{
		"Nobody needs you":      strings.ReplaceAll(sevenAgents, `"group":"needs_you"}`, `"group":"working"}`),
		"2 agents need you":     strings.ReplaceAll(sevenAgents, `"group":"working"}`, `"group":"needs_you"}`),
		"No agents are running": `{"agents":[]}`,
	} {
		if title == "2 agents need you" { // the carrier too, which then has a question of its own
			state = strings.Replace(state, `"sessions":2,"attention":{"group":"needs_you"}`, `"attention":{"group":"working"}`, 1)
		}
		got := readShown(80, true, func(v readView) { v.agents(agentsOf(t, state), agentsNow) })
		if !strings.HasPrefix(got, "▐•▾•▌ "+title+"\n") || strings.Contains(got, "agents open") != (title == "2 agents need you") {
			t.Errorf("%s:\n%s", title, got)
		}
	}
}

// One agent: its whole question with the command and every answer, else its
// last words, and never a way to answer.
func TestAgentsOne(t *testing.T) {
	list := agentsOf(t, sevenAgents)
	sameText(t, "asks", readShown(80, true, func(v readView) { v.agent(list[0], list, agentsNow) }), `▐•▾•▌ Shop tests needs you

  !  Run npm test in shop?

  command     npm test
  answers     Yes
              Yes, and don’t ask again for npm test commands in shop
              No
  agent       Claude Code
  folder      /Users/me/code/shop

  Answer on its page, on your phone or in its terminal:
  → sheepdog agents open shop
`)
	sameText(t, "works", readShown(60, true, func(v readView) { v.agent(list[1], list, agentsNow) }), `▐•▾•▌ payments is working

  ●  Working · 2 min
     The wait is in: 2, 4 and 8 seconds. Now I write a test
     for each of the three tries.

  step        3 of 7 · Write the tests
  agent       Claude Code
  folder      /Users/me/code/shop
`)
}

func TestHowLong(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Minute: "now", 59 * time.Second: "now", time.Minute: "1 min", 59 * time.Minute: "59 min", time.Hour: "1 h",
		65 * time.Minute: "1 h 5 min", 24 * time.Hour: "1 day", 49 * time.Hour: "2 days",
	} {
		if got := howLong(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// A name comes from outside. The command to copy must reach its own agent and
// hold nothing that a shell reads, and "open" is the command's own word.
func TestOpenAgentCommand(t *testing.T) {
	var all []agentLine
	for i, name := range []string{"Shop tests", "shop-docs", "open", "$(reboot)", "payments"} {
		all = append(all, agentLine{ID: fmt.Sprintf("w1:p%d", i), Name: name})
	}
	all = append(all, agentLine{ID: "x;reboot", Name: "`x`"})
	for i, want := range []string{"agents open tests", "agents open w1:p1", "agents open w1:p2", "agents open w1:p3", "agents open payments", "open"} {
		if got := openAgent(all[i], all); got != "sheepdog "+want {
			t.Errorf("%s: %q, want %q", all[i].Name, got, want)
		}
	}
}

// What agents wrote must not move the cursor, colour or hide anything, and in a
// pipe add no field and no line. JSON is clean too.
func TestAgentsCleanWhatAgentsWrote(t *testing.T) {
	evil := `a\u001b[2J\tb\nc\u0007`
	state := `{"agents":[{"pane_id":"w1:p1` + evil + `","spoken":"` + evil + `","kind":"` + evil + `","cwd":"/c/` + evil + `","state":"blocked","state_since":"2027-01-01T14:28:05Z","journal":[{"last_assistant":"` + evil + `"}]},
	{"pane_id":"w1:p2","alias":"` + evil + `","workspace_label":"` + evil + `","state":"working","plan":{"step":1,"total":2,"text":"` + evil + `"},"attention":{"group":"working"}}],
	"questions":[{"pane_id":"w1:p1` + evil + `","agent":"x","summary":"` + evil + `","command":"` + evil + `","options":[{"label":"` + evil + `"}]}]}`
	list := agentsOf(t, state)
	var b, e bytes.Buffer
	show := func(v readView) {
		v.agents(list, agentsNow)
		for _, a := range list {
			v.agent(a, list, agentsNow)
		}
		v.agentNamed("nobody\x1b", list)
	}
	show(readView{projectsView{o: style.On(&b, 80, false, true), e: style.On(&e, 80, false, true), out: &b, errw: &e}})
	if got := b.String() + e.String(); strings.ContainsAny(got, "\x1b\x07\t") || !strings.Contains(got, "a[2J b c") {
		t.Errorf("styled: %q", got)
	}
	b.Reset()
	list[0].Since = nil
	readView{projectsView{out: &b}}.agents(list, agentsNow)
	want := "needs_you\ta[2J b c\ta[2J b c\ta[2J b c\t\ta[2J b c\nworking\ta[2J b c\t\ta[2J b c\t\t1 of 2 · a[2J b c\n"
	if b.String() != want {
		t.Errorf("plain: %q, want %q", b.String(), want)
	}
	if raw, _ := json.Marshal(list); strings.Contains(string(raw), `\u001b`) {
		t.Errorf("JSON: %s", raw)
	}
}

// readDaemon is a daemon that answers what routes has, and remembers every
// request that could change something.
func readDaemon(t *testing.T, routes map[string]func() string) (cfg, base string, wrote func() []string) {
	t.Helper()
	cfg, data, port := lifeSetup(t, "")
	var mu sync.Mutex
	var writes []string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mu.Lock()
			writes = append(writes, r.Method+" "+r.URL.Path)
			mu.Unlock()
		}
		answer, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(answer()))
	})
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(handler)
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	lock, _ := daemon.Acquire(data)
	t.Cleanup(lock.Release)
	_ = lock.Write(daemon.Info{PID: os.Getpid(), URL: srv.URL, Version: version})
	return cfg, srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return writes
	}
}

// The command against a daemon: the pipe's form, one by a part of its name or
// by its id, the page it opens, every error with its exit, and no request that
// could answer, send or stop.
func TestAgentsCommand(t *testing.T) {
	since := func(utc string) string { // as the command says it, in this computer's zone
		v, err := time.Parse(time.RFC3339, "2027-01-01T"+utc+"Z")
		if err != nil {
			t.Fatal(err)
		}
		return v.Local().Format(time.RFC3339)
	}
	off, _, _ := lifeSetup(t, "")
	if code, out, errs := runCLI("agents", "--config", off); code != 3 || out != "" || !strings.HasPrefix(errs, "sheepdog is not running, so its agents cannot be read.\nsheepdog start --config ") {
		t.Errorf("not running: exit %d %q %q", code, out, errs)
	}
	var state atomic.Value
	state.Store(strings.Replace(sevenAgents, `"alias":"e2e"`, `"alias":"open"`, 1))
	cfg, base, wrote := readDaemon(t, map[string]func() string{"GET /api/state": func() string { return state.Load().(string) }})
	var opened []string
	origOpen, origDisplay := openBrowser, hasDisplay
	openBrowser = func(u string) error { opened = append(opened, u); return nil }
	hasDisplay = func() bool { return true }
	defer func() { openBrowser, hasDisplay = origOpen, origDisplay }()

	const names = "Shop tests\npayments\nmigrate\nopen\ndeploy\nold\nphotos\n"
	for _, tc := range []struct {
		args      string
		code      int
		out, errs string // how each begins; "" is nothing
		page      string
	}{
		{"agents", 0, "needs_you\tShop tests\tClaude Code\tshop\t" + since("14:28:05"), "", ""},
		{"agents SHOP", 0, "needs_you\tShop tests\t", "", ""},
		{"agents w1:p5", 0, "idle\topen\tCodex\tapi\t" + since("13:52:05"), "", ""},
		{"agents pay --plain", 0, "working\tpayments\tClaude Code\tshop\t" + since("14:30:05"), "", ""},
		{"agents deploy", 0, "unknown\tdeploy\tClaude Code\tweb\t\t\n", "", ""},
		{"agents open", 0, "Your browser", "", "/voice"},
		{"agents open payments", 0, "Your browser", "", "/voice#agent/w1:p2"},
		{"agents open open", 0, "Your browser", "", "/voice#agent/w1:p5"},
		{"agents gardn", 1, "", "There is no agent “gardn”. Your agents:\n" + names[:len("Shop tests\npayments\n")], ""},
		{"agents open p", 1, "", "5 agents match “p”. Type more of the name:\nShop tests\npayments\nopen\ndeploy\nphotos\n", ""},
		{"agents --watch", 2, "", "--watch needs a terminal.\n", ""},
		{"agents open --json", 2, "", "usage: sheepdog agents", ""},
		{"agents --watch --json", 2, "", "usage: sheepdog agents", ""},
		{"agents --answer", 2, "", "flag provided but not defined", ""},
	} {
		opened = nil
		code, out, errs := runCLI(append(strings.Fields(tc.args), "--config", cfg)...)
		page := strings.TrimPrefix(strings.Join(opened, " "), base)
		if code != tc.code || !strings.HasPrefix(out, tc.out) || (tc.out == "") != (out == "") || !strings.HasPrefix(errs, tc.errs) || (tc.errs == "") != (errs == "") || page != tc.page || strings.Contains(out, "\x1b") {
			t.Errorf("%s: exit %d\nout %q\nerr %q\nopened %q", tc.args, code, out, errs, page)
		}
	}
	var got struct{ Agents []agentLine }
	if code, out, _ := runCLI("agents", "--json", "--config", cfg); code != 0 || json.Unmarshal([]byte(out), &got) != nil || len(got.Agents) != 7 || len(got.Agents[0].Answers) != 3 || got.Agents[0].Command != "npm test" {
		t.Errorf("--json: exit %d %s", code, out)
	}
	state.Store(`{"agents":[]}`)
	if code, out, errs := runCLI("agents", "--config", cfg); code != 0 || out != "" || !strings.HasPrefix(errs, "No agents are running\nStart one") {
		t.Errorf("none: exit %d %q %q", code, out, errs)
	}
	if w := wrote(); len(w) > 0 {
		t.Errorf("it wrote: %v", w)
	}
}

// --watch draws what changed, and nothing while nothing does.
// slow: it draws at most once a second, and two drawings show that it waits.
func TestAgentsWatch(t *testing.T) {
	var mu sync.Mutex
	state := strings.ReplaceAll(sevenAgents, "2027-01-01T14:", time.Now().UTC().Add(-3*time.Hour).Format("2006-01-02T15:")) // "3 h 4 min" does not change soon
	event, read := make(chan struct{}), make(chan struct{}, 10)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte(state))
		read <- struct{}{}
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		for {
			select {
			case <-event:
				_, _ = fmt.Fprint(w, "id: 1\nevent: log\ndata: {}\n\n")
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	screen := &screenBuffer{wrote: make(chan string, 10)}
	c := newReadCommand("agents", "its agents", printAgentsUsage, screen, screen)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan int, 1)
	go func() {
		ended <- c.watch(ctx, readView{projectsView{o: style.On(screen, 80, false, true), out: screen, errw: screen, base: srv.URL}}, "")
	}()
	if first := <-screen.wrote; !strings.Contains(first, "One agent needs you") || !strings.Contains(first, " · Ctrl+C ends it") || !strings.HasPrefix(first, "\x1b[2J") {
		t.Errorf("first: %q", first)
	}
	<-read
	event <- struct{}{} // nothing changed
	<-read
	mu.Lock()
	state = strings.Replace(state, `"alias":"migrate"`, `"alias":"renamed"`, 1)
	mu.Unlock()
	event <- struct{}{}
	if next := <-screen.wrote; !strings.Contains(next, "renamed") || strings.Contains(next, "\x1b[2J") {
		t.Errorf("after a change: %q", next)
	}
	cancel()
	if code := <-ended; code != 0 || len(screen.wrote) != 0 {
		t.Errorf("exit %d, %d drawings more", code, len(screen.wrote))
	}
}

type screenBuffer struct{ wrote chan string }

func (s *screenBuffer) Write(b []byte) (int, error) { s.wrote <- string(b); return len(b), nil }

// A list longer than the window keeps its top, where the agents that need the
// person are, and its last line.
func TestDrawScreenFits(t *testing.T) {
	var b bytes.Buffer
	drawScreen(&b, "1\n2\n3\n4\n5\n", "  foot\n", 6, false)
	if got := strings.ReplaceAll(b.String(), "\x1b[K\n", "|"); got != "\x1b[H1|2|3||  foot|\x1b[J" {
		t.Errorf("%q", got)
	}
}
