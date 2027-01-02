package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// `sheepdog projects` shows a person the projects (dev/design/0026-projects.md)
// and opens their page. It only reads: answers are given on the page, on a phone
// or in the lead's terminal. The line and the sentence are the daemon's.
// `sheepdog project` (project.go) is the agents' command.

func printProjectsUsage(w io.Writer) {
	fprintln(w, `usage: sheepdog projects [name] [--json] [--plain] [--config PATH]
       sheepdog projects open [name]

Says which of your projects needs you, and where each stands. With a name, or a
part of it (sheepdog projects garden), it shows one: its open question, its
threads and its folder. open shows its page in your browser, where you can answer.

--plain prints one line for each, as in a pipe, with tabs between: the kind
(needs_you, gone, failed, stopped, held, working, ready), the name, the line,
and the question or the sentence. --json prints the whole record.
Exit status: 0 shown, 3 sheepdog is not running, 1 error.`)
}

// projectsView is where and how `sheepdog projects` prints. flags are the
// --config and --env-file its next commands need.
type projectsView struct {
	o, e        style.Out
	out, errw   io.Writer
	flags, base string
}

// runProjects implements `sheepdog projects`.
func runProjects(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("projects", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printProjectsUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	asJSON := fs.Bool("json", false, "JSON output")
	plain := fs.Bool("plain", false, "plain text")
	var words []string
	for rest := args; ; { // a name may stand before the flags
		if err := fs.Parse(rest); err != nil {
			return flagExit(err)
		}
		if fs.NArg() == 0 {
			break
		}
		words, rest = append(words, fs.Arg(0)), fs.Args()[1:]
	}
	open := len(words) > 0 && words[0] == "open"
	if open {
		words = words[1:]
	}
	if open && *asJSON {
		printProjectsUsage(stderr)
		return 2
	}
	l, code, ok := loadLifecycle(ctx, "projects", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	v := projectsView{out: stdout, errw: stderr, flags: l.flags()}
	if !*plain {
		v.o, v.e = style.For(stdout), style.For(stderr)
	}
	info, _, running := l.running(ctx)
	if !running {
		v.failed("sheepdog is not running, so its projects cannot be read.", "sheepdog start"+v.flags)
		return 3
	}
	v.base = info.URL
	// get reads a record, as it came and as the types have it.
	get := func(path string, to any) (json.RawMessage, bool) {
		var raw json.RawMessage
		err := getJSON(ctx, v.base, path, &raw)
		if err == nil {
			err = json.Unmarshal(raw, to)
		}
		if err == nil {
			return raw, true
		}
		next := ""
		if said := (*daemonError)(nil); !errors.As(err, &said) && info.Version != "" && info.Version != version {
			next = "sheepdog restart" + v.flags // an older one has no projects
		}
		v.failed(err.Error(), next)
		return nil, false
	}
	var list projects.List
	raw, ok := get("/api/projects", &list)
	if !ok {
		return 1
	}
	name := strings.Join(words, " ")
	if name == "" {
		switch {
		case open:
			return v.open("Projects", "/projects", l.cfg.Web.Port)
		case *asJSON:
			return printJSON(stdout, raw)
		}
		v.list(list)
		return 0
	}
	found := findProject(list.Projects, name)
	if len(found) == 0 {
		found = findProject(list.Archived, name)
	}
	if len(found) != 1 {
		v.which(name, found, list.Projects)
		return 1
	}
	head := found[0]
	if open {
		return v.open(head.Name, "/projects#"+url.PathEscape(head.ID), l.cfg.Web.Port)
	}
	one := projects.View{Head: head}
	if !head.Unreadable || *asJSON {
		if raw, ok = get("/api/projects/"+url.PathEscape(head.ID), &one); !ok {
			return 1
		}
	}
	if *asJSON {
		return printJSON(stdout, raw)
	}
	v.one(one, callIt(head, list.Projects))
	return 0
}

func printJSON(w io.Writer, raw json.RawMessage) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(raw)
	return 0
}

// findProject is the project with that name or id, else all with words in
// their name.
func findProject(heads []projects.Head, words string) []projects.Head {
	return findNamed(heads, projectName, words)
}

// callIt is the shortest way to name h in a command.
func callIt(h projects.Head, heads []projects.Head) string {
	return callNamed(h, heads, projectName)
}

func projectName(h projects.Head) (name, id string) { return h.Name, h.ID }

// findNamed is what has that name or id, else all with words in their name.
func findNamed[T any](all []T, called func(T) (name, id string), words string) []T {
	words = strings.ToLower(words)
	var same, part []T
	for _, v := range all {
		name, id := called(v)
		if strings.ToLower(name) == words || strings.ToLower(id) == words {
			same = append(same, v)
		}
		if strings.Contains(strings.ToLower(name), words) {
			part = append(part, v)
		}
	}
	if len(same) > 0 {
		return same
	}
	return part
}

// callNamed is a word of v's name that no other one has, else its id. A name is
// not the person's own words, so nothing a shell would read goes into a command.
func callNamed[T any](v T, all []T, called func(T) (name, id string)) string {
	name, id := called(v)
	for _, w := range strings.Fields(strings.ToLower(name)) {
		odd := strings.ContainsFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if odd || style.Cells(w) <= 2 {
			continue
		}
		if found := findNamed(all, called, w); len(found) == 1 {
			if _, its := called(found[0]); its == id {
				return w
			}
		}
	}
	return id
}

// projectOrder is which kind of line comes first, and its sign.
var projectOrder = []struct {
	kind string
	sign style.Sign
}{
	{projects.LineNeedsYou, style.Warn},
	{projects.LineGone, style.Bad},
	{projects.LineFailed, style.Bad},
	{projects.LineStopped, style.Skip},
	{projects.LineHeld, style.Skip},
	{projects.LineWorking, style.Busy},
	{projects.LineReady, style.OK},
}

func projectSign(h projects.Head) style.Sign {
	if h.NotStarted {
		return style.Skip // nothing is done yet
	}
	for _, k := range projectOrder {
		if k.kind == h.LineKind {
			return k.sign
		}
	}
	return style.Skip
}

// byNeed sorts by projectOrder; the newest stays first within a sign.
func byNeed(heads []projects.Head) []projects.Head {
	rank := func(h projects.Head) int {
		for i, k := range projectOrder {
			if !h.NotStarted && k.sign == projectSign(h) { // one that has not started comes last
				return i
			}
		}
		return len(projectOrder)
	}
	out := slices.Clone(heads)
	slices.SortStableFunc(out, func(a, b projects.Head) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

// asksOnScreen: the oldest thing that needs the owner is a question on an
// agent's screen, whose words are not in the record.
func asksOnScreen(h projects.Head) bool { return h.Asks != nil && h.Asks.QuestionID != "" }

// projectSentence is what stands under a project's line: its question when it
// needs the owner, else where it stands. web/projects/view.js says the same
// (internal/projects/testdata/sentences.json).
func projectSentence(h projects.Head) string {
	switch {
	case h.LineKind != projects.LineNeedsYou:
		return h.Say
	case h.OpenDecision != nil && !asksOnScreen(h):
		return h.OpenDecision.Text
	case h.Asks != nil && h.Asks.Title != "":
		return h.Asks.Title + " waits for your answer."
	}
	return "The lead waits for your answer."
}

// tabs prints one plain line, its values without tabs and line breaks.
func (v projectsView) tabs(values ...string) {
	for i, s := range values {
		values[i] = style.Clean(s)
	}
	fprintln(v.out, strings.Join(values, "\t"))
}

func (v projectsView) row(h projects.Head) {
	v.tabs(h.LineKind, h.Name, h.Line, projectSentence(h))
}

// failed says on stderr what went wrong, and the command that helps.
func (v projectsView) failed(what, command string) {
	if v.e.Styled {
		v.e.Line(style.Bad, what)
		if command != "" {
			v.e.Gap()
			v.e.Next(command)
		}
		return
	}
	fprintln(v.errw, style.Clean(what))
	if command != "" {
		fprintln(v.errw, command)
	}
}

func (v projectsView) list(l projects.List) {
	heads := byNeed(l.Projects)
	if len(heads) == 0 {
		v.none(len(l.Archived) > 0)
		return
	}
	if !v.o.Styled {
		for _, h := range heads {
			v.row(h)
		}
		return
	}
	var rows []style.Row
	need := 0
	for _, h := range heads {
		if h.LineKind == projects.LineNeedsYou {
			need++
		}
		rows = append(rows, style.Row{Sign: projectSign(h), Name: h.Name, Text: h.Line, More: projectSentence(h)})
	}
	switch need {
	case 0:
		v.o.Title("No project needs you")
	case 1:
		v.o.Title("One project needs you")
	default:
		v.o.Title(fmt.Sprintf("%d projects need you", need))
	}
	v.o.Rows(rows)
	if need > 0 {
		v.o.Gap()
		v.o.Next("sheepdog projects open " + callIt(heads[0], heads) + v.flags)
	}
}

// none says how to start one. Plain, it goes to stderr: no project is no line.
func (v projectsView) none(archived bool) {
	title := "No project yet"
	if archived {
		title = "No project now, only archived ones"
	}
	const how = "Give a goal to one agent: it splits the work and brings the results back. Start one on your phone, or here in the browser:"
	if v.o.Styled {
		v.o.Title(title)
		v.o.Say(how)
		v.o.Next("sheepdog open" + v.flags)
		return
	}
	fprintln(v.errw, title)
	fprintln(v.errw, how)
	fprintln(v.errw, "sheepdog open"+v.flags)
}

// which answers a name that no project has, or several.
func (v projectsView) which(words string, found, all []projects.Head) {
	what := fmt.Sprintf("There is no project “%s”.", words)
	switch {
	case len(found) > 1:
		what, all = fmt.Sprintf("%d projects match “%s”. Type more of the name, or the id behind it:", len(found), words), found
	case len(all) > 0:
		what += " Your projects:"
	}
	var names [][2]string
	for _, h := range all {
		id := ""
		if len(found) > 1 {
			id = h.ID
		}
		names = append(names, [2]string{h.Name, id})
	}
	v.failed(what, "")
	if v.e.Styled {
		v.e.Gap()
		for _, n := range names {
			v.e.Say(strings.TrimSpace(n[0] + "  " + n[1]))
		}
		return
	}
	for _, n := range names {
		fprintln(v.errw, strings.TrimRight(style.Clean(n[0])+"\t"+n[1], "\t"))
	}
}

// one shows a project: its questions, or its line and where it stands. called is
// its name in a command.
func (v projectsView) one(p projects.View, called string) {
	need := p.LineKind == projects.LineNeedsYou
	var open []projects.OpenDecision
	for _, d := range p.Decisions {
		if need && d.Answer == "" {
			open = append(open, d)
		}
	}
	var threads []string
	for _, t := range []struct {
		n    int
		what string
	}{{p.Threads.Working, "working"}, {p.Threads.Waiting, "waiting"}, {p.Threads.Returned, "returned"}} {
		if t.n > 0 {
			threads = append(threads, fmt.Sprintf("%d %s", t.n, t.what))
		}
	}
	facts := [][2]string{{"threads", cmp.Or(strings.Join(threads, " · "), "none")}, {"folder", p.Folder}}
	if p.Unreadable {
		facts = nil
	}
	if !v.o.Styled {
		v.row(p.Head)
		for _, d := range open {
			v.tabs("question", d.Text)
			if d.Reason != "" {
				v.tabs("reason", d.Reason)
			}
			for _, a := range d.Options {
				v.tabs("answer", a)
			}
		}
		for _, f := range facts {
			v.tabs(f[0], f[1])
		}
		return
	}
	v.o.Column = 14
	if !need {
		v.o.Title(p.Name)
		v.o.Rows([]style.Row{{Sign: projectSign(p.Head), Name: p.Line, More: projectSentence(p.Head)}})
		v.o.Gap()
		v.o.Pairs(facts)
		if p.NotStarted && !p.Archived {
			v.o.Gap()
			v.o.Say("Nothing runs yet. Your first message on its page starts the lead:")
			v.o.Next("sheepdog projects open " + called + v.flags)
		}
		return
	}
	v.o.Title(p.Name + " needs you")
	where := "in the lead’s terminal"
	if asksOnScreen(p.Head) || len(open) == 0 {
		v.o.Rows([]style.Row{{Sign: style.Warn, Name: projectSentence(p.Head)}})
		v.o.Gap()
		if p.Asks != nil && p.Asks.Role == projects.RoleThread {
			where = "in the terminal that asks"
		}
	}
	for _, d := range open {
		v.o.Rows([]style.Row{{Sign: style.Warn, Name: d.Text, More: d.Reason}})
		v.o.Gap()
		var answers [][2]string
		for i, a := range d.Options {
			label := ""
			if i == 0 {
				label = "answers"
			}
			answers = append(answers, [2]string{label, a})
		}
		if len(answers) > 0 {
			v.o.Pairs(answers)
			v.o.Gap()
		}
	}
	v.o.Pairs(facts)
	v.o.Gap()
	v.o.Say("Answer on its page, on your phone or " + where + ":")
	v.o.Next("sheepdog projects open " + called + v.flags)
}

// open shows a page in the browser as `sheepdog open` does. The address stands
// alone on its line, so that it can be copied.
func (v projectsView) open(title, path string, port int) int {
	address := v.base + path
	what, tunnel := "Your browser should show this page now:", ""
	code := 0
	if !hasDisplay() {
		what = "No browser here (SSH?). The page is on this computer. From your own computer, run this, then open the address below it there:"
		tunnel = fmt.Sprintf("ssh -N -L %[1]d:127.0.0.1:%[1]d <this host>", port)
	} else if err := openBrowser(address); err != nil {
		what, code = fmt.Sprintf("Could not start a browser (%v). Open this yourself:", err), 1
	}
	if !v.o.Styled {
		fprintln(v.out, what)
		if tunnel != "" {
			fprintln(v.out, tunnel)
		}
		fprintln(v.out, address)
		return code
	}
	v.o.Title(title)
	v.o.Say(what)
	if tunnel != "" {
		v.o.Next(tunnel)
	}
	v.o.Say(address)
	return code
}
