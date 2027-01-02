package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// `sheepdog agents` shows a person which agent needs them and what the others
// do. It only reads, and must stay so: an agent that runs in a shell here could
// answer its own question with a command that answers.

func printAgentsUsage(w io.Writer) {
	fprintln(w, `usage: sheepdog agents [name] [--watch] [--json] [--plain] [--config PATH]
       sheepdog agents open [name]

Says which agent needs you, and what the others do. With a name, or a part of it
(sheepdog agents shop), it shows one: its whole question, or its last words. open
shows its page in your browser, where you can answer. An agent called "open" is
reached by its id.

--watch draws it again on every change, until Ctrl+C.
--plain prints one line for each, as in a pipe, with tabs between: the state
(needs_you, working, done, idle, unknown, later, put_away), the name, the
program, the folder, since when, the question or the step, how many things it started
run, and until when its usage limit holds ("unknown" without a time). --json prints
the same as a record.
Exit status: 0 shown, 1 error, 2 wrong flag, 3 sheepdog is not running.`)
}

// readView prints what a command read, as `sheepdog projects` does.
type readView struct{ projectsView }

// readCommand is what the commands that only read have in common: the flags,
// which may stand after the words, and a daemon that runs. noun is for "so its
// agents cannot be read".
type readCommand struct {
	name, noun string
	usage      func(io.Writer)
	flags      *flag.FlagSet
	json       *bool
	plain      *bool
	configPath *string
	envFile    *string
	out, errw  io.Writer
	life       *lifecycle
	version    string // the daemon's
}

func newReadCommand(name, noun string, usage func(io.Writer), stdout, stderr io.Writer) *readCommand {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr) }
	c := &readCommand{name: name, noun: noun, usage: usage, flags: fs, out: stdout, errw: stderr}
	c.configPath, c.envFile = lifecycleFlags(fs)
	c.json = fs.Bool("json", false, "JSON output")
	c.plain = fs.Bool("plain", false, "plain text")
	return c
}

func (c *readCommand) parse(args []string) (words []string, err error) {
	for {
		if err := c.flags.Parse(args); err != nil {
			return nil, err
		}
		if c.flags.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, c.flags.Arg(0)), c.flags.Args()[1:]
	}
}

func (c *readCommand) view() readView {
	v := readView{projectsView{out: c.out, errw: c.errw}}
	if !*c.plain {
		v.o, v.e = style.For(c.out), style.For(c.errw)
	}
	return v
}

// connect finds the running daemon; the code is for when there is none.
func (c *readCommand) connect(ctx context.Context) (v readView, code int, ok bool) {
	l, code, ok := loadLifecycle(ctx, c.name, *c.configPath, *c.envFile, c.out, c.errw)
	if !ok {
		return v, code, false
	}
	v = c.view()
	c.life, v.flags = l, l.flags()
	info, _, running := l.running(ctx)
	if !running {
		v.failed("sheepdog is not running, so "+c.noun+" cannot be read.", "sheepdog start"+v.flags)
		return v, 3, false
	}
	v.base, c.version = info.URL, info.Version
	return v, 0, true
}

// unread says why a route gave nothing. A daemon of another version may not
// know it yet.
func (c *readCommand) unread(v readView, err error) {
	next := ""
	if said := (*daemonError)(nil); !errors.As(err, &said) && c.version != "" && c.version != version {
		next = "sheepdog restart" + v.flags
	}
	v.failed(err.Error(), next)
}

func runAgents(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c := newReadCommand("agents", "its agents", printAgentsUsage, stdout, stderr)
	watch := c.flags.Bool("watch", false, "draw it again on every change")
	words, err := c.parse(args)
	if err != nil {
		return flagExit(err)
	}
	open := len(words) > 0 && words[0] == "open"
	if open {
		words = words[1:]
	}
	if (open && (*c.json || *watch)) || (*c.json && *watch) {
		printAgentsUsage(stderr)
		return 2
	}
	if v := c.view(); *watch && !v.o.Styled {
		v.failed("--watch needs a terminal.", "")
		return 2
	}
	v, code, ok := c.connect(ctx)
	if !ok {
		return code
	}
	name := strings.Join(words, " ")
	if open && name == "" {
		return v.open("Agents", "/voice", c.life.cfg.Web.Port)
	}
	if *watch {
		return c.watch(ctx, v, name)
	}
	list, err := readAgents(ctx, v.base)
	if err != nil {
		c.unread(v, err)
		return 1
	}
	if name == "" {
		if *c.json {
			return printAny(stdout, map[string]any{"agents": list})
		}
		v.agents(list, time.Now())
		return 0
	}
	one, ok := v.agentNamed(name, list)
	switch {
	case !ok:
		return 1
	case open:
		return v.open(one.Name, "/voice#agent/"+url.PathEscape(one.ID), c.life.cfg.Web.Port)
	case *c.json:
		return printAny(stdout, one)
	}
	one.jobs = readJobs(ctx, v.base, one)
	v.agent(one, list, time.Now())
	return 0
}

func printAny(w io.Writer, v any) int {
	raw, err := json.Marshal(v)
	if err != nil {
		return 1
	}
	return printJSON(w, raw)
}

// The states of an agentLine, in the order the list shows them. What the person
// put off or away comes last and needs nobody.
const (
	agentNeedsYou = "needs_you"
	agentWorking  = "working"
	agentDone     = "done"
	agentIdle     = "idle"
	agentUnknown  = "unknown"
	agentLater    = "later"
	agentPutAway  = "put_away"
)

var agentStates = []struct {
	state, word string
	sign        style.Sign
}{
	{agentNeedsYou, "Needs you", style.Warn},
	{agentWorking, "Working", style.Busy},
	{agentDone, "Done", style.OK},
	{agentIdle, "Idle", style.Skip},
	{agentUnknown, "State not known", style.Skip},
	{agentLater, "Later", style.Skip},
	{agentPutAway, "Put away", style.Skip},
}

// agentLine is one agent as the command shows it, and its JSON
// (docs/commands.md). Every text in it is clean.
type agentLine struct {
	State    string     `json:"state"`
	Name     string     `json:"name"`
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Program  string     `json:"program"`
	Folder   string     `json:"folder"`
	Path     string     `json:"path"`
	Since    *time.Time `json:"since"` // null when the state is not known
	Question string     `json:"question,omitempty"`
	Command  string     `json:"command,omitempty"`
	Answers  []string   `json:"answers,omitempty"`
	Step     string     `json:"step,omitempty"`
	Words    string     `json:"last_words,omitempty"`
	// Running is what it started that runs, Failed what of it failed after its
	// turn; Limit, that the turn stopped at the usage limit of its plan.
	Running *agentRuns  `json:"running,omitempty"`
	Failed  *agentRuns  `json:"failed,omitempty"`
	Limit   *agentLimit `json:"usage_limit,omitempty"`

	jobs           []agentJob // only for the one that is shown (readJobs)
	pinned, unread bool
}

// stateAnswer is what the command needs of GET /api/state.
type stateAnswer struct {
	Agents []struct {
		PaneID         string    `json:"pane_id"`
		Alias          string    `json:"alias"`
		Spoken         string    `json:"spoken"`
		Kind           string    `json:"kind"`
		WorkspaceLabel string    `json:"workspace_label"`
		Cwd            string    `json:"cwd"`
		State          string    `json:"state"`
		StateSince     time.Time `json:"state_since"`
		Sessions       int       `json:"sessions"`
		LastBlock      *struct {
			Unread   bool `json:"unread"`
			Answered bool `json:"answered"`
		} `json:"last_block"`
		Journal []struct {
			LastAssistant string `json:"last_assistant"`
		} `json:"journal"`
		Attention *struct {
			Group   string          `json:"group"`
			Unread  bool            `json:"unread"`
			Pinned  bool            `json:"pinned"`
			PutAway bool            `json:"put_away"`
			Later   json.RawMessage `json:"later"`
		} `json:"attention"`
		Plan *struct {
			Step  int    `json:"step"`
			Total int    `json:"total"`
			Text  string `json:"text"`
		} `json:"plan"`
		Running    *agentRuns  `json:"running"`
		Failed     *agentRuns  `json:"failed"`
		UsageLimit *agentLimit `json:"usage_limit"`
	} `json:"agents"`
	Questions     []stateQuestion `json:"questions"`
	TickQuestions []stateQuestion `json:"tick_questions"`
}

type stateQuestion struct {
	PaneID   string `json:"pane_id"`
	Agent    string `json:"agent"`
	Summary  string `json:"summary"`
	Question string `json:"question"`
	Command  string `json:"command"`
	Options  []struct {
		Label string `json:"label"`
		Title string `json:"title"`
	} `json:"options"`
}

// ask is what it asks, under a line that says who: askOf of
// web/voice/approvals.js, "Run npm test."
func (q stateQuestion) ask() string {
	upper := func(s string) string {
		first, n := utf8.DecodeRuneInString(s)
		return strings.ToUpper(string(first)) + s[n:]
	}
	text := strings.TrimSpace(cmp.Or(q.Summary, q.Question))
	if rest, ok := strings.CutPrefix(text, q.Agent+" asks to "); ok && rest != "" {
		return upper(rest)
	}
	if rest, ok := strings.CutPrefix(text, q.Agent+" is asking "); ok && q.Question != "" && strings.HasPrefix(rest, q.Question) {
		if short, ok := strings.CutSuffix(rest, "."); ok {
			rest = short + "?"
		}
		return upper(rest)
	}
	return text
}

var programNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "agy": "Antigravity"}

func readAgents(ctx context.Context, base string) ([]agentLine, error) {
	var got stateAnswer
	if err := getJSON(ctx, base, "/api/state", &got); err != nil {
		return nil, err
	}
	return got.lines(), nil
}

// lines are the agents in the order of the list, every word from outside clean.
func (s stateAnswer) lines() []agentLine {
	asked := map[string]stateQuestion{}
	for _, q := range append(slices.Clone(s.TickQuestions), s.Questions...) {
		if q.PaneID != "" {
			asked[q.PaneID] = q
		}
	}
	out := []agentLine{}
	for _, a := range s.Agents {
		l := agentLine{
			Name: cmp.Or(style.Clean(strings.TrimSpace(a.Spoken)), style.Clean(strings.TrimSpace(a.Alias)), "An agent"),
			ID:   style.Clean(a.PaneID), Kind: style.Clean(a.Kind), Path: style.Clean(a.Cwd), Folder: style.Clean(a.WorkspaceLabel),
		}
		l.Program = cmp.Or(programNames[l.Kind], l.Kind)
		if l.Path != "" {
			l.Folder = filepath.Base(l.Path)
		}
		switch a.State {
		case "blocked":
			l.State = agentNeedsYou
		case "working", "done", "idle":
			l.State = a.State
		default:
			l.State = agentUnknown
		}
		if at := a.Attention; at != nil {
			l.pinned, l.unread = at.Pinned, at.Unread
			switch {
			case len(at.Later) > 0 && string(at.Later) != "null":
				l.State = agentLater
			case at.PutAway:
				l.State = agentPutAway
			case at.Group == "needs_you" || at.Group == "working":
				l.State = at.Group
			case at.Group == "done" && at.Unread:
				l.State = agentDone
			case at.Group != "done":
				l.State = agentUnknown
			}
		}
		if a.Sessions > 0 && l.State != agentNeedsYou {
			continue // its sessions are in the list themselves
		}
		if !a.StateSince.IsZero() && l.State != agentUnknown {
			since := a.StateSince.Local()
			l.Since = &since
		}
		if q, ok := asked[a.PaneID]; ok && (l.State == agentNeedsYou || l.State == agentLater) {
			l.Question, l.Command = style.Clean(q.ask()), style.Clean(q.Command)
			for _, o := range q.Options {
				if answer := style.Clean(strings.ReplaceAll(cmp.Or(strings.TrimSpace(o.Title), o.Label), "`", "")); answer != "" {
					l.Answers = append(l.Answers, answer)
				}
			}
		} else if l.State == agentNeedsYou && a.LastBlock != nil && a.LastBlock.Unread && !a.LastBlock.Answered {
			l.Question = "It waits at a screen Sheepdog can't read."
		}
		if p := a.Plan; p != nil && l.State == agentWorking {
			l.Step = style.Clean(fmt.Sprintf("%d of %d · %s", p.Step, p.Total, p.Text))
		}
		if !a.Running.none() {
			l.Running = a.Running
		}
		if !a.Failed.none() {
			l.Failed = a.Failed
		}
		if u := a.UsageLimit; u != nil {
			l.Limit = &agentLimit{Which: style.Clean(u.Which), Resets: style.Clean(u.Resets), ResetsAt: u.ResetsAt}
		}
		if n := len(a.Journal); n > 0 {
			l.Words = style.Clean(a.Journal[n-1].LastAssistant)
		}
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b agentLine) int {
		first := func(a, b bool) int {
			switch {
			case a == b:
				return 0
			case a:
				return -1
			}
			return 1
		}
		return cmp.Or(a.rank()-b.rank(), first(a.pinned, b.pinned), first(a.unread && !a.stillRuns(), b.unread && !b.stillRuns()), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return out
}

func (a agentLine) rank() int {
	state := a.State
	if a.stillRuns() {
		state = agentWorking
	}
	return stateRank(state)
}

func (a agentLine) sign() style.Sign {
	if a.limited() {
		return style.Skip
	}
	return agentStates[a.rank()].sign
}

func stateRank(state string) int {
	for i, s := range agentStates {
		if s.state == state {
			return i
		}
	}
	return len(agentStates)
}

// stands is "Working · 2 min". A state that is not known, or that the person
// chose, has no time.
func (a agentLine) stands(now time.Time) string {
	word := agentStates[stateRank(a.State)].word
	switch { // without a time, which would be read as that of the command or the limit
	case a.limited():
		word = a.Limit.words(now)
		return strings.ToUpper(word[:1]) + word[1:]
	case a.stillRuns():
		return "Done, " + a.Running.run(true)
	}
	if a.Since == nil || a.State == agentLater || a.State == agentPutAway {
		return word
	}
	return word + " · " + howLong(now.Sub(*a.Since))
}

func howLong(d time.Duration) string {
	minutes := int(d / time.Minute)
	switch {
	case minutes < 1:
		return "now"
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	case minutes < 24*60 && minutes%60 == 0:
		return fmt.Sprintf("%d h", minutes/60)
	case minutes < 24*60:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	case minutes < 48*60:
		return "1 day"
	}
	return fmt.Sprintf("%d days", minutes/(24*60))
}

func agentName(a agentLine) (name, id string) { return a.Name, a.ID }

// openAgent is the command that opens a's page. "open" itself is the command's
// own word, and an id that a shell could read as more is left out.
func openAgent(a agentLine, all []agentLine) string {
	called := callNamed(a, all, agentName)
	if called == "open" {
		called = a.ID
	}
	if called == a.ID && strings.ContainsFunc(called, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && !strings.ContainsRune(":._/-", r)
	}) {
		return "sheepdog open"
	}
	return "sheepdog agents open " + called
}

func (v readView) agentRow(a agentLine) {
	since := ""
	if a.Since != nil {
		since = a.Since.Format(time.RFC3339)
	}
	runs, until := a.columns()
	v.tabs(a.State, a.Name, a.Program, a.Folder, since, cmp.Or(a.Question, a.Step), runs, until)
}

func (v readView) agents(list []agentLine, now time.Time) {
	if len(list) == 0 {
		const title, how = "No agents are running", "Start one on your phone, or here in the browser:"
		if !v.o.Styled { // no agent is no line
			fprintln(v.errw, title)
			fprintln(v.errw, how)
			fprintln(v.errw, "sheepdog open"+v.flags)
			return
		}
		v.o.Title(title)
		v.o.Say(how)
		v.o.Next("sheepdog open" + v.flags)
		return
	}
	if !v.o.Styled {
		for _, a := range list {
			v.agentRow(a)
		}
		return
	}
	need := 0
	var rows []style.Row
	for _, a := range list {
		r := style.Row{Sign: a.sign(), Name: a.Name, Text: a.stands(now), Strong: true}
		if a.Folder != "" {
			r.Text += " · " + a.Folder
		}
		if r.More = a.more(); a.State == agentNeedsYou {
			need++
			r.More = a.Question
		}
		rows = append(rows, r)
	}
	switch need {
	case 0:
		v.o.Title("Nobody needs you")
	case 1:
		v.o.Title("One agent needs you")
	default:
		v.o.Title(fmt.Sprintf("%d agents need you", need))
	}
	v.o.Rows(rows)
	if need > 0 {
		v.o.Gap()
		v.o.Next(openAgent(list[0], list) + v.flags)
	}
}

// agentNamed is the one agent that words name. For none or several it says so.
func (v readView) agentNamed(words string, list []agentLine) (agentLine, bool) {
	found := findNamed(list, agentName, words)
	if len(found) == 1 {
		return found[0], true
	}
	what, names := fmt.Sprintf("There is no agent “%s”.", words), list
	switch {
	case len(found) > 1:
		what, names = fmt.Sprintf("%d agents match “%s”. Type more of the name:", len(found), words), found
	case len(list) > 0:
		what += " Your agents:"
	}
	v.failed(what, "")
	if v.e.Styled && len(names) > 0 {
		v.e.Gap()
	}
	for _, a := range names {
		line := a.Name
		if slices.ContainsFunc(names, func(b agentLine) bool { return b.ID != a.ID && strings.EqualFold(b.Name, a.Name) }) {
			line += "  " + a.ID // more of the name does not help
		}
		if v.e.Styled {
			v.e.Say(line)
		} else {
			fprintln(v.errw, line)
		}
	}
	return agentLine{}, false
}

// agent shows one: its question with the answers, else its last words.
func (v readView) agent(a agentLine, all []agentLine, now time.Time) {
	if !v.o.Styled {
		v.agentRow(a)
		if a.Command != "" {
			v.tabs("command", a.Command)
		}
		for _, answer := range a.Answers {
			v.tabs("answer", answer)
		}
		return
	}
	v.o.Column = 14
	about := [][2]string{{"agent", a.Program}, {"folder", cmp.Or(a.Path, a.Folder)}}
	switch {
	case a.limited():
		v.limit(a, all, about, now)
		return
	case a.atRest() && len(a.jobs) > 0:
		v.background(a, now)
		v.o.Pairs(filled(about))
		return
	}
	if a.State != agentNeedsYou {
		title := a.Name + " is " + strings.ReplaceAll(a.State, "_", " ")
		if a.State == agentUnknown || a.State == agentLater {
			title = a.Name // the row says it
		}
		v.o.Title(title)
		v.o.Rows([]style.Row{{Sign: a.sign(), Name: a.stands(now), More: cmp.Or(a.Question, a.Words), Strong: true}})
		v.o.Gap()
		if a.Step != "" {
			about = slices.Insert(about, 0, [2]string{"step", a.Step})
		}
		v.o.Pairs(filled(about))
		return
	}
	v.o.Title(a.Name + " needs you")
	v.o.Rows([]style.Row{{Sign: style.Warn, Name: cmp.Or(a.Question, a.stands(now))}})
	v.o.Gap()
	asked := [][2]string{{"command", a.Command}}
	for i, answer := range a.Answers {
		label := ""
		if i == 0 {
			label = "answers"
		}
		asked = append(asked, [2]string{label, answer})
	}
	v.o.Pairs(filled(append(asked, about...)))
	v.o.Gap()
	v.o.Say("Answer on its page, on your phone or in its terminal:")
	v.o.Next(openAgent(a, all) + v.flags)
}

// filled leaves out the facts that are not known.
func filled(kv [][2]string) [][2]string {
	return slices.DeleteFunc(kv, func(p [2]string) bool { return p[1] == "" })
}

// watchGone is how long --watch waits for a daemon that restarts.
const watchGone = 15 * time.Second

// watch draws the agents again when something changed, at most once a second.
func (c *readCommand) watch(ctx context.Context, v readView, name string) int {
	changed := make(chan struct{}, 1)
	go followEvents(ctx, v.base, changed)
	beat := time.NewTicker(time.Second)
	defer beat.Stop()
	var list []agentLine
	var last string
	var jobs []agentJob
	var gone time.Time // since when it does not answer
	for read := true; ; {
		now, fresh := time.Now(), read
		if read {
			got, err := readAgents(ctx, v.base)
			switch {
			case ctx.Err() != nil:
				return 0
			case err == nil:
				list, gone, read = got, time.Time{}, false
			case gone.IsZero():
				gone = now
			case now.Sub(gone) > watchGone:
				v.failed("sheepdog is not running, so "+c.noun+" cannot be read.", "sheepdog start"+v.flags)
				return 3
			}
		}
		if gone.IsZero() {
			if term := style.For(c.out); term.Styled {
				v.o = term // its window may have another size now
			}
			var b bytes.Buffer
			page := v
			page.out, page.o = &b, style.On(&b, v.o.Width, v.o.Color, v.o.UTF8)
			if name == "" {
				page.agents(list, now)
			} else {
				one, ok := v.agentNamed(name, list)
				if !ok {
					return 1
				}
				if fresh {
					jobs = readJobs(ctx, v.base, one)
				}
				one.jobs = jobs
				page.agent(one, list, now)
			}
			if text := b.String(); text != last {
				drawScreen(c.out, text, watchFoot(v.o, now), terminalRows(c.out), last == "")
				last = text
			}
		}
		select {
		case <-ctx.Done():
			return 0
		case <-beat.C:
		}
		select {
		case <-changed:
			read = true
		default:
		}
	}
}

func watchFoot(o style.Out, now time.Time) string {
	var b bytes.Buffer
	o = style.On(&b, o.Width, o.Color, o.UTF8)
	o.Section(now.Format("15:04:05") + " · Ctrl+C ends it")
	return b.String()
}

// drawScreen draws text over the one before without clearing it first, so that
// nothing flickers. What does not fit in rows lines is cut: the agents that need
// the person stand first. foot is the last line.
func drawScreen(w io.Writer, text, foot string, rows int, first bool) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if room := rows - 3; room > 0 && len(lines) > room {
		lines = lines[:room]
	}
	lines = append(lines, "", strings.TrimRight(foot, "\n"))
	var b strings.Builder
	if first {
		b.WriteString("\x1b[2J")
	}
	b.WriteString("\x1b[H")
	for _, line := range lines {
		b.WriteString(line + "\x1b[K\n")
	}
	b.WriteString("\x1b[J")
	_, _ = io.WriteString(w, b.String())
}

// terminalRows is the height of the window, 0 when it is not known.
func terminalRows(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok {
		return 0
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return int(ws.Row)
}

// followEvents puts a mark into changed for everything the daemon says
// happened, and when the stream begins again, until ctx ends.
func followEvents(ctx context.Context, base string, changed chan<- struct{}) {
	mark := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	for ctx.Err() == nil {
		if req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/events", nil); err == nil {
			if resp, err := http.DefaultClient.Do(req); err == nil {
				if resp.StatusCode == http.StatusOK {
					lines := bufio.NewReader(resp.Body)
					for {
						line, err := lines.ReadString('\n')
						if err != nil {
							break
						}
						if strings.HasPrefix(line, "id:") {
							mark()
						}
					}
				}
				_ = resp.Body.Close()
			}
		}
		mark()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}
