package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// projectSample reads one of the daemon's own samples.
func projectSample[T any](t *testing.T, name string) T {
	t.Helper()
	b, err := os.ReadFile("../../internal/projects/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func projectHead(id, name, kind, line, say string) projects.Head {
	return projects.Head{ID: id, Name: name, LineKind: kind, Line: line, Say: say}
}

func asking(id, name, question string) projects.Head {
	h := projectHead(id, name, projects.LineNeedsYou, "The lead needs you · 2 working", "The theme is in.")
	h.Asks, h.OpenDecision = &projects.Asks{Run: "l1", Role: projects.RoleLead}, &projects.OpenDecision{N: 1, Text: question}
	return h
}

var today = time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)

// drawn is what a view prints in a window of that width.
func drawn(width int, utf8 bool, draw func(projectsView)) string {
	var b bytes.Buffer
	draw(projectsView{o: style.On(&b, width, false, utf8), out: &b, flags: "", now: today})
	return b.String()
}

// The sentence under a project must not differ from the web page's, which
// view.test.mjs holds to the same file.
func TestProjectSentence(t *testing.T) {
	for _, c := range projectSample[[]struct {
		Name     string
		Sentence string
		projects.Head
	}](t, "sentences.json") {
		if got := projectSentence(c.Head); got != c.Sentence {
			t.Errorf("%s: %q, want %q", c.Name, got, c.Sentence)
		}
	}
}

// What needs the person must stand first whatever the daemon's order, with the
// title and the one next step that go with it.
func TestProjectsListNeedsFirst(t *testing.T) {
	l := projects.List{Projects: []projects.Head{
		projectHead("p1", "Invoice import", projects.LineReady, "Ready · 2 results", "All invoices are in."),
		projectHead("p2", "家庭相册整理", projects.LineWorking, "2 working · 1 returned", "已经分好。"),
		projectHead("p3", "Price list", projects.LineHeld, "Waiting since a restart", "The sheet has all 40 prices."),
		projectHead("p4", "Holiday rota", projects.LineFailed, "New plan stopped with an error", ""),
		asking("p5", "Garden site", "Keep the old blog, or drop it?"),
		projectHead("p6", "Team handbook", projects.LineGone, "The lead is not running", ""),
		projectHead("p8", "Old shop", projects.LineStopped, "Stopped by you", ""),
		projectHead("p9", "Flyer", projects.LineReady, "Ready", ""),
	}}
	l.Projects[0].LastAt = today
	l.Projects[3].LastAt = today.Add(-time.Hour)
	l.Projects[6].LastAt = today.AddDate(0, 0, -2)
	l.Projects[7].LastAt = today.AddDate(0, 0, -9)
	want := `▐•▾•▌ One project needs you, 2 wait for you

  !  Garden site     The lead needs you · 2 working
     Keep the old blog, or drop it?

  ‖  Price list      Waiting since a restart
     The sheet has all 40 prices.

  ✗  Team handbook   The lead is not running
  ●  家庭相册整理    2 working · 1 returned
     已经分好。

  ✓  Invoice import  Ready · 2 results
     All invoices are in.

  ✗  Holiday rota    New plan stopped with an error
  -  Old shop        Stopped by you · Thursday
  -  Flyer           Ready · 2026-12-24

  → sheepdog projects open garden
`
	if got := drawn(80, true, func(v projectsView) { v.list(l) }); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	narrow := drawn(44, false, func(v projectsView) { v.list(l) })
	for _, line := range strings.Split(narrow, "\n") {
		if style.Cells(line) > 44 {
			t.Errorf("wider than the window: %q", line)
		}
	}
	if strings.ContainsAny(narrow, "·●✓✗‖→") || !strings.Contains(narrow, "  *   家庭相册整理\n      2 working - 1 returned\n") {
		t.Errorf("without UTF-8, 44 columns:\n%s", narrow)
	}
	l.Projects = append(l.Projects, asking("p7", "Shop", "Which one?"))
	if got := drawn(80, true, func(v projectsView) { v.list(l) }); !strings.Contains(got, " 2 projects need you, 2 wait for you\n") || strings.Count(got, "→") != 1 {
		t.Errorf("two need the person:\n%s", got)
	}
	l.Projects = l.Projects[:2]
	if got := drawn(80, true, func(v projectsView) { v.list(l) }); !strings.Contains(got, " No project needs you\n") || strings.Contains(got, "→") {
		t.Errorf("none needs the person:\n%s", got)
	}
}

// One project must show every open question with all its answers, and say
// that it is answered elsewhere.
func TestProjectsOne(t *testing.T) {
	p := projects.View{Head: asking("p5", "Garden site", "Keep the old blog, or drop it?")}
	p.Folder, p.Threads = "/Users/me/code/garden", projects.HeadThreads{Working: 2, Returned: 1}
	p.Decisions = []projects.OpenDecision{
		{N: 1, Text: p.OpenDecision.Text, Reason: "Nothing links to it but the menu.", Options: []string{"Keep it", "Drop it"}},
		{N: 2, Text: "Already answered?", Options: []string{"Yes"}, Answer: "Yes"},
	}
	want := `▐•▾•▌ Garden site needs you

  !  Keep the old blog, or drop it?
     Nothing links to it but the menu.

  answers     Keep it
              Drop it

  threads     2 working · 1 returned
  folder      /Users/me/code/garden

  Answer on its page, on your phone or in the lead’s terminal:
  → sheepdog projects open garden
`
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// A question on a thread's screen is not the lead's to answer.
	p = projectSample[projects.View](t, "view.json")
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); !strings.Contains(got, "!  New header waits for your answer.") ||
		!strings.Contains(got, "!  Keep the blog?") || !strings.Contains(got, "or in the terminal that asks:") {
		t.Errorf("a thread asks too:\n%s", got)
	}
	p = projectSample[projects.View](t, "view-stopped.json")
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); strings.Contains(got, "nswer") || !strings.Contains(got, "-  Stopped by you\n     Theme is in.\n") {
		t.Errorf("nothing is asked:\n%s", got)
	}
	p = projectSample[projects.View](t, "view-suggested.json")
	want = `▐•▾•▌ Garden site

  ✓  Ready · 3 threads suggested
     Theme is in.

  -  Redirect the old addresses
     Links from other sites go on working after the move.
  -  Repair the two dead links
     The old shop and the old map lead nowhere now.
  -  Make the pictures smaller
     The home page opens in half the time.

  folder      /Users/me/garden

  Read and start them on its page:
  → sheepdog projects open garden
`
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// suggesting is a project with an old card and the card of now.
func suggesting() projects.View {
	p := projects.View{Head: projectHead("p5", "Garden site", projects.LineReady, "Ready · 3 threads suggested", "All 11 pages use the new theme.")}
	p.Folder, p.Suggested, p.LastAt = "/Users/me/garden", 3, today
	p.Suggestions = []projects.CardView{
		{N: 1, Old: true, Items: []projects.SuggestionView{{ID: "s1", Title: "Check the links", Line: "Lists dead links."}}},
		{N: 2, Items: []projects.SuggestionView{
			{ID: "s4", Title: "Redirect the old addresses", Line: "14 blog addresses changed."},
			{ID: "s5", Title: "Repair the two dead links", Line: "Two links are dead.",
				Failed: &projects.StartFailed{Why: "The folder has no commit yet."}},
			{ID: "s6", Title: "Make the pictures smaller", Line: "The start page loads 9 MB."},
		}},
	}
	return p
}

// The open suggestions must be named, with why one did not start, and none of
// an old card, whose rows can no longer be started.
func TestProjectsSuggestions(t *testing.T) {
	p := suggesting()
	want := `▐•▾•▌ Garden site

  ✓  Ready · 3 threads suggested
     All 11 pages use the new theme.

  -  Redirect the old addresses
     14 blog addresses changed.
  -  Repair the two dead links
     Did not start. The folder has no commit yet.
  -  Make the pictures smaller
     The start page loads 9 MB.

  folder      /Users/me/garden

  Read and start them on its page:
  → sheepdog projects open garden
`
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	plain := "ready\tGarden site\tReady · 3 threads suggested\tAll 11 pages use the new theme.\n" +
		"folder\t/Users/me/garden\n" +
		"suggested\tRedirect the old addresses\t14 blog addresses changed.\n" +
		"suggested\tRepair the two dead links\tDid not start. The folder has no commit yet.\n" +
		"suggested\tMake the pictures smaller\tThe start page loads 9 MB.\n"
	var b bytes.Buffer
	projectsView{out: &b, now: today}.one(p, "garden")
	if got := b.String(); got != plain {
		t.Errorf("plain:\n%q\nwant\n%q", got, plain)
	}
	// Without colours no code is sent; without UTF-8 the signs are ASCII.
	if got := drawn(80, false, func(v projectsView) { v.one(p, "garden") }); strings.Contains(got, "\x1b") ||
		!strings.Contains(got, "  -   Redirect the old addresses\n      14 blog addresses changed.\n") {
		t.Errorf("without colours and UTF-8:\n%q", got)
	}
	// An old card alone offers nothing.
	p.Suggestions, p.Suggested = p.Suggestions[:1], 0
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); strings.Contains(got, "Check the links") || strings.Contains(got, "Read and start") {
		t.Errorf("an old card:\n%s", got)
	}
}

// While two of three work, the project counts no suggestion, yet the third can
// still be started.
func TestProjectsSuggestionsPartlyStarted(t *testing.T) {
	p := suggesting()
	p.Suggested, p.LineKind, p.Line = 0, projects.LineWorking, "2 working · 1 returned"
	p.Suggestions[1].Items[0].Run, p.Suggestions[1].Items[1].Run = "t3", "t4"
	got := drawn(80, true, func(v projectsView) { v.one(p, "garden") })
	if !strings.Contains(got, "\n\n  -  Make the pictures smaller\n     The start page loads 9 MB.\n\n  folder") ||
		strings.Contains(got, "Redirect") || strings.Contains(got, "Repair") ||
		!strings.HasSuffix(got, "  Read and start them on its page:\n  → sheepdog projects open garden\n") {
		t.Errorf("two of three started:\n%s", got)
	}
}

// A question must not hide what can be started.
func TestProjectsSuggestionsBelowAQuestion(t *testing.T) {
	p := suggesting()
	p.Head = asking("p5", "Garden site", "Keep the old blog, or drop it?")
	p.Folder = "/Users/me/garden"
	p.Decisions = []projects.OpenDecision{{N: 1, Text: p.OpenDecision.Text, Options: []string{"Keep it"}}}
	got := drawn(80, true, func(v projectsView) { v.one(p, "garden") })
	const end = `  answers     Keep it

  -  Redirect the old addresses
     14 blog addresses changed.
  -  Repair the two dead links
     Did not start. The folder has no commit yet.
  -  Make the pictures smaller
     The start page loads 9 MB.

  threads     none
  folder      /Users/me/garden

  Answer on its page, on your phone or in the lead’s terminal:
  → sheepdog projects open garden

  Read and start them on its page:
  → sheepdog projects open garden
`
	if !strings.HasSuffix(got, end) {
		t.Errorf("got\n%s\nwant it to end\n%s", got, end)
	}
	var b bytes.Buffer
	projectsView{out: &b, now: today}.one(p, "garden")
	if got := b.String(); !strings.Contains(got, "folder\t/Users/me/garden\nsuggested\tRedirect") {
		t.Errorf("plain:\n%q", got)
	}
}

// Wide characters take two columns: a title must wrap by columns, not letters,
// and go on below its own start.
func TestProjectsSuggestionsWideTitles(t *testing.T) {
	p := suggesting()
	long := strings.TrimSpace(strings.Repeat("整理家庭相册 ", 8)) // 55 letters, 103 columns
	p.Suggestions[1].Items = []projects.SuggestionView{{ID: "s4", Title: long, Line: long}}
	got := drawn(80, true, func(v projectsView) { v.one(p, "garden") })
	const a, b = "整理家庭相册 整理家庭相册 整理家庭相册 整理家庭相册 整理家庭相册", "整理家庭相册 整理家庭相册 整理家庭相册"
	if want := "  -  " + a + "\n     " + b + "\n     " + a + "\n     " + b + "\n"; !strings.Contains(got, want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, line := range strings.Split(got, "\n") {
		if style.Cells(line) > 80 {
			t.Errorf("wider than the window: %q", line)
		}
	}
}

// An older daemon sends the number only: what was printed then stays.
func TestProjectsSuggestionsOlderDaemon(t *testing.T) {
	p := suggesting()
	p.Suggestions = nil
	want := `▐•▾•▌ Garden site

  ✓  Ready · 3 threads suggested
     All 11 pages use the new theme.

  folder      /Users/me/garden

  Read and start them on its page:
  → sheepdog projects open garden
`
	if got := drawn(80, true, func(v projectsView) { v.one(p, "garden") }); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Each state must have the sign every client draws for it, and an older daemon,
// which names no group, the same place in the list.
func TestProjectSigns(t *testing.T) {
	signs := map[string]style.Sign{"question": style.Warn, "pause": style.Pause, "gone": style.Bad, "failed": style.Bad,
		"working": style.Busy, "still": style.Busy, "dashed": style.Skip, "stopped": style.Skip, "new": style.OK}
	for _, c := range projectSample[[]struct {
		Name, Sign string
		Head       projects.Head
	}](t, "states.json") {
		if got := projectSign(c.Head, today); got != signs[c.Sign] {
			t.Errorf("%s has the sign %v, want %s", c.Name, got, c.Sign)
		}
		old := c.Head
		old.Group = ""
		unsent := strings.Contains(c.Head.Line, "a message of yours")
		if got := projectGroup(old); got != c.Head.Group && !unsent && c.Head.Hold != projects.HoldQuota && !strings.Contains(c.Head.Line, " until ") {
			t.Errorf("%s: from an older daemon it is in %q, want %q", c.Name, got, c.Head.Group)
		}
	}
}

// A name and an agent's words come from outside: no escape code may reach the
// terminal, and in a pipe none may add a field or a line.
func TestProjectsCleanWhatAgentsWrote(t *testing.T) {
	const evil = "a\x1b[2J\tb\nc\x07"
	h := asking("p1", "家庭"+evil, evil)
	h.Line = evil
	p := projects.View{Head: h, Decisions: []projects.OpenDecision{{Text: evil, Reason: evil, Options: []string{evil}}}}
	p.Folder = evil
	p.Suggestions = []projects.CardView{{Items: []projects.SuggestionView{
		{Title: "T" + evil + "\u202e", Line: evil},
		{Title: "F" + evil, Failed: &projects.StartFailed{Why: "W" + evil}},
	}}}
	l := projects.List{Projects: []projects.Head{h}}
	show := func(v projectsView) { v.list(l); v.one(p, "p1"); v.which(evil, nil, l.Projects); v.failed(evil, "") }
	var b, e bytes.Buffer
	show(projectsView{o: style.On(&b, 80, false, true), e: style.On(&e, 80, false, true), out: &b, errw: &e})
	if got := b.String() + e.String(); strings.ContainsAny(got, "\x1b\x07\t\u202e") || !strings.Contains(got, "家庭a[2J b c") ||
		!strings.Contains(got, "-  Ta[2J b c\n") || !strings.Contains(got, "Did not start. Wa[2J b c\n") {
		t.Errorf("styled: %q", got)
	}
	b.Reset()
	show(projectsView{out: &b, errw: &b})
	if got := b.String(); strings.ContainsAny(got, "\x1b\x07\u202e") || !strings.Contains(got, "\nsuggested\tTa[2J b c\ta[2J b c\n") || !strings.HasPrefix(got, "needs_you\t家庭a[2J b c\ta[2J b c\ta[2J b c\nneeds_you\t") {
		t.Errorf("plain: %q", got)
	}
}

// The command to copy must find its own project and hold nothing that a shell
// reads, whatever the project is called.
func TestCallIt(t *testing.T) {
	var heads []projects.Head
	for i, name := range []string{"Garden site", "Garden shop", "$(reboot) `x`", "家庭相册整理", "Garden"} {
		heads = append(heads, projectHead(fmt.Sprintf("p%d", i), name, "", "", ""))
	}
	for i, want := range []string{"site", "shop", "p2", "家庭相册整理", "garden"} {
		got := callIt(heads[i], heads)
		if found := findProject(heads, got); got != want || len(found) != 1 || found[0].ID != heads[i].ID {
			t.Errorf("%s is called %q and that finds %v, want %q", heads[i].Name, got, found, want)
		}
	}
}

// Guards against a project that waits for its first message and is ticked off as done.
func TestNotStartedIsNotDone(t *testing.T) {
	empty := projectHead("p1", "Orchard", projects.LineReady, "Not started", "")
	empty.NotStarted = true
	done := projectHead("p2", "Garden", projects.LineReady, "Ready", "")
	done.LastAt = today
	if got := projectSign(empty, today); got == projectSign(done, today) {
		t.Errorf("both have the sign %v", got)
	}
	if got := byNeed([]projects.Head{empty, done}); got[0].ID != "p2" {
		t.Errorf("first is %s", got[0].Name)
	}
}

// The command against a daemon: a part of the name, the page, the plain and
// the JSON form, and every way it can fail, each on stderr and not exit 0.
func TestProjectsCommand(t *testing.T) {
	cfg, data, port := lifeSetup(t, "")
	const off = "sheepdog is not running, so its projects cannot be read.\nsheepdog start --config "
	if code, out, errs := runCLI("projects", "--config", cfg); code != 3 || out != "" || !strings.HasPrefix(errs, off) {
		t.Errorf("not running: exit %d %q %q", code, out, errs)
	}

	view := projectSample[projects.View](t, "view.json")
	list := projects.List{Projects: []projects.Head{view.Head, projectHead("p2", "Garden shop", projects.LineReady, "Ready", "All <b>done</b>.")}}
	status := http.StatusOK
	mux := http.NewServeMux()
	answer := func(v any) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			if status != http.StatusOK {
				v = map[string]string{"error": "projects are not available"}
			}
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) { answer(list)(w, r) })
	mux.HandleFunc("GET /api/projects/p3k9", func(w http.ResponseWriter, r *http.Request) { answer(view)(w, r) })
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(mux)
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	lock, _ := daemon.Acquire(data)
	defer lock.Release()
	_ = lock.Write(daemon.Info{PID: os.Getpid(), URL: srv.URL, Version: version})

	var opened []string
	origOpen, origDisplay := openBrowser, hasDisplay
	openBrowser = func(u string) error { opened = append(opened, u); return nil }
	hasDisplay = func() bool { return true }
	defer func() { openBrowser, hasDisplay = origOpen, origDisplay }()
	page := srv.URL + "/projects#p3k9"

	for _, tc := range []struct {
		args string
		code int
		out  string // exactly
		errs string
	}{
		{"", 0, "needs_you\tGarden site\t2 things need you · 1 working\tNew header waits for your answer.\nready\tGarden shop\tReady\tAll <b>done</b>.\n", ""},
		{"GARDEN SIT", 0, "needs_you\tGarden site\t2 things need you · 1 working\tNew header waits for your answer.\n" +
			"question\tKeep the blog?\nreason\tThe blog has no new posts since 2024. Keep means two more templates to move.\nanswer\tKeep\nanswer\tDrop\n" +
			"threads\t1 working · 2 waiting · 2 returned\nfolder\t/Users/me/garden\n", ""},
		{"gardn", 1, "", "There is no project “gardn”. Your projects:\nGarden site\nGarden shop\n"},
		{"garden", 1, "", "2 projects match “garden”. Type more of the name, or the id behind it:\nGarden site\tp3k9\nGarden shop\tp2\n"},
		{"open site", 0, "Your browser should show this page now:\n" + page + "\n", ""},
	} {
		code, out, errs := runCLI(append(append([]string{"projects"}, strings.Fields(tc.args)...), "--plain", "--config", cfg)...)
		if code != tc.code || out != tc.out || errs != tc.errs {
			t.Errorf("projects %s: exit %d\n%s%s\nwant %d\n%s%s", tc.args, code, out, errs, tc.code, tc.out, tc.errs)
		}
	}
	if strings.Join(opened, " ") != page {
		t.Errorf("opened %q", opened)
	}
	hasDisplay = func() bool { return false }
	if code, out, _ := runCLI("projects", "open", "site", "--config", cfg); code != 0 || len(opened) != 1 || !strings.Contains(out, "\nssh -N -L ") || !strings.HasSuffix(out, "\n"+page+"\n") {
		t.Errorf("over SSH: exit %d %q, opened %q", code, out, opened)
	}

	var all projects.List
	if code, out, _ := runCLI("projects", "--json", "--config", cfg); code != 0 || json.Unmarshal([]byte(out), &all) != nil || len(all.Projects) != 2 {
		t.Errorf("--json: exit %d\n%s", code, out)
	}
	var one projects.View
	view = projectSample[projects.View](t, "view-suggested.json") // with suggestions
	sent, _ := json.MarshalIndent(view, "", "  ")
	if code, out, _ := runCLI("projects", "site", "--json", "--config", cfg); code != 0 || out != string(sent)+"\n" || json.Unmarshal([]byte(out), &one) != nil || one.Goal != view.Goal {
		t.Errorf("one --json: exit %d\n%s", code, out)
	}

	list = projects.List{}
	if code, out, errs := runCLI("projects", "--config", cfg); code != 0 || out != "" || !strings.HasPrefix(errs, "No project yet\nGive a goal to one agent") || !strings.Contains(errs, "\nsheepdog open --config ") {
		t.Errorf("none: exit %d %q %q", code, out, errs)
	}
	status = http.StatusServiceUnavailable
	if code, out, errs := runCLI("projects", "--config", cfg); code != 1 || out != "" || errs != "projects are not available\n" {
		t.Errorf("switched off: exit %d %q %q", code, out, errs)
	}
}

// The agents' command must print for them what it always did; only a person at
// a terminal is told about the other one.
func TestProjectAloneStaysForAgents(t *testing.T) {
	var usage bytes.Buffer
	printProjectUsage(&usage)
	if code, out, errs := runCLI("project"); code != 2 || out != "" || errs != usage.String() {
		t.Errorf("exit %d %q\n%s", code, out, errs)
	}
	if got := shown(showProjectsHint); got != "Looking for your projects? → sheepdog projects" {
		t.Errorf("the hint: %q", got)
	}
}
