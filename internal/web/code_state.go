package web

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// Where the code of a stopped agent stands, in one line for its card
// (dev/reference/ws-contract.md "Code state"). git looks once when an agent
// stops and once when somebody opens it, one folder at a time; nothing polls.
// The rule for the words: no line rather than a false one.

const (
	// codeLookTimeout bounds all git calls of one look.
	codeLookTimeout = 10 * time.Second
	// codeTapBuffer holds the log's events until watchCode reads them.
	codeTapBuffer = 1024
)

// codeState is what the last look at a folder found.
type codeState struct {
	root string // the repository's top level
	line string
	pr   prSeen // pull_request.go
}

// codeStates holds the last look at each folder, and the folders that wait
// for one. In memory only.
type codeStates struct {
	mu    sync.Mutex
	seen  map[string]codeState
	queue []string
	now   string   // the folder git looks at
	moved []string // where agents stopped during that look
	wake  chan struct{}
	clock func() time.Time
	asked map[string]time.Time // when gh was asked last; only lookAtCode's
}

func newCodeStates(clock func() time.Time) *codeStates {
	return &codeStates{seen: map[string]codeState{}, wake: make(chan struct{}, 1), clock: clock, asked: map[string]time.Time{}}
}

// covers reports whether what was seen from dir also tells of cwd ("": of
// any folder).
func (st codeState) covers(dir, cwd string) bool {
	return cwd == "" || cwd == dir || st.root != "" && within(st.root, cwd)
}

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func atRest(s herdr.State) bool { return s == herdr.StateDone || s == herdr.StateIdle }

// of is what was seen for agent a; nothing while any of agents works in the
// same repository.
func (c *codeStates) of(a state.Agent, agents []state.Agent) codeState {
	cwd := hc.LocalCwd(a.PaneID, a.Cwd)
	if cwd == "" || !atRest(a.State) {
		return codeState{}
	}
	c.mu.Lock()
	st := c.seen[cwd]
	c.mu.Unlock()
	if slices.ContainsFunc(agents, func(b state.Agent) bool {
		other := hc.LocalCwd(b.PaneID, b.Cwd)
		return b.State == herdr.StateWorking && other != "" && st.covers(cwd, other)
	}) {
		return codeState{}
	}
	return st
}

// forget drops what is known of the repository that cwd is in: an agent
// worked there. An empty cwd drops everything.
func (c *codeStates) forget(cwd string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.moved = append(c.moved, cwd)
	maps.DeleteFunc(c.seen, func(dir string, st codeState) bool { return st.covers(dir, cwd) })
}

// ask queues a look at cwd. Agents in one folder share the look that waits,
// and an open (not a stop) also the one that runs.
func (c *codeStates) ask(cwd string, stopped bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cwd == "" || slices.Contains(c.queue, cwd) || (c.now == cwd && !stopped) {
		return
	}
	c.queue = append(c.queue, cwd)
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// next takes the folder that waited longest.
func (c *codeStates) next() (cwd string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now, c.moved = "", nil
	if len(c.queue) == 0 {
		return "", false
	}
	c.now, c.queue = c.queue[0], c.queue[1:]
	return c.now, true
}

// keep stores a look and reports whether what cwd shows changed. When an
// agent stopped in that repository meanwhile, the look may be older than its
// work and is not kept; the stop has asked for its own.
func (c *codeStates) keep(cwd string, st codeState) (changed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.moved, func(dir string) bool { return st.covers(cwd, dir) }) {
		return false
	}
	now, old := c.clock(), c.seen[cwd]
	changed = old.line != st.line || old.pr.shown(now) != st.pr.shown(now)
	c.seen[cwd] = st
	return changed
}

// known is what is still known of the pull request at at.
func (c *codeStates) known(cwd string, at prAt) prSeen {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.seen[cwd].pr; old.prAt == at {
		return old
	}
	return prSeen{}
}

// watchCode looks at the folder of each agent that stops, until ctx ends.
// Agents that already rest when the daemon starts are not looked at.
func (s *Server) watchCode(ctx context.Context, tap *eventlog.Tap) {
	defer tap.Close()
	go s.lookAtCode(ctx)
	var dropped uint64
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-tap.C():
			if !ok {
				return
			}
			if n := tap.Dropped(); n != dropped {
				dropped = n
				s.code.forget("") // a stop may be among them
			}
			var t herdr.Transition
			if ev.Type == "herdr.transition" && json.Unmarshal(ev.Payload, &t) == nil {
				s.codeMoved(t)
			}
		}
	}
}

// codeMoved takes in one transition: only the end of a turn is a stop. An
// agent first seen at rest, or looked at (done to idle), did not work.
func (s *Server) codeMoved(t herdr.Transition) {
	if !atRest(t.To) || (t.From != herdr.StateWorking && t.From != herdr.StateBlocked) {
		return
	}
	row, ok := s.deps.Store.Get(t.PaneID)
	cwd := hc.LocalCwd(row.PaneID, row.Cwd)
	if !ok || cwd == "" {
		return
	}
	s.code.forget(cwd)
	s.code.ask(cwd, true)
}

// lookAtCode is the one worker: one folder at a time.
func (s *Server) lookAtCode(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.code.wake:
		}
		for ctx.Err() == nil {
			cwd, ok := s.code.next()
			if !ok {
				break
			}
			s.lookAt(ctx, cwd)
		}
	}
}

// lookAt is one look: git's line first, then GitHub's answer, which may take
// longer.
func (s *Server) lookAt(ctx context.Context, cwd string) {
	start := s.deps.Now()
	keep := func(st codeState) {
		if s.code.keep(cwd, st) {
			// Clients read /api/state again. No path and no line here.
			s.log.Log(logSource, "agent.code_state", "", map[string]any{"dur_ms": s.deps.Now().Sub(start).Milliseconds()})
		}
	}
	st := s.codeAt(ctx, cwd)
	at := st.pr.prAt
	known := s.code.known(cwd, at)
	st.pr = known
	keep(st)
	if at == (prAt{}) {
		return
	}
	seen, wait := s.code.lookAtPR(ctx, at)
	switch {
	case wait == 0:
		st.pr = seen
		keep(st)
	case known == (prSeen{}):
		// An agent worked since GitHub was asked: one more look when it may be.
		time.AfterFunc(wait, func() { s.code.ask(cwd, false) })
	}
}

// handleCodeState is somebody opening the agent: its folder is looked at
// again, and agent.code_state follows when the line changed.
func (s *Server) handleCodeState(w http.ResponseWriter, r *http.Request) {
	row, ok := s.deps.Store.Get(r.PathValue("pane_id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not a tracked agent")
		return
	}
	if atRest(row.State) {
		s.code.ask(hc.LocalCwd(row.PaneID, row.Cwd), false)
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

// codeAt looks at the repository of cwd, by the rules of the changes view.
func (s *Server) codeAt(ctx context.Context, cwd string) codeState {
	ctx, cancel := context.WithTimeout(ctx, codeLookTimeout)
	defer cancel()
	if folderProbe(cwd) != nil {
		return codeState{} // macOS has not let Sheepdog in
	}
	g, none, err := s.repoAt(ctx, cwd)
	if err != nil || none != nil {
		return codeState{}
	}
	st := codeState{root: g.dir, line: codeLine(ctx, g)}
	st.pr.prAt = g.prAt(ctx)
	return st
}

// strict is g with more than the changes view's rules: no hooks, and no fetch
// of the objects a partial clone lacks.
func (g gitRunner) strict() gitRunner {
	g.conf = []string{"core.hooksPath=/dev/null"}
	g.env = []string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none"}
	return g
}

// plainName is a filter or branch name that can stand in an argument and on
// a card as it is.
var plainName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]{0,39}$`)

// inert is g with the strict rules and no filter program either; filtered
// names the files of those filters as pathspecs.
func (g gitRunner) inert(ctx context.Context) (_ gitRunner, filtered, remotes []string, ok bool) {
	g = g.strict()
	filters, remotes, ok := g.configured(ctx)
	for _, f := range filters {
		g.conf = append(g.conf, "filter."+f+".clean=", "filter."+f+".process=", "filter."+f+".required=false")
		filtered = append(filtered, ":(attr:filter="+f+")")
	}
	return g, filtered, remotes, ok
}

// baseRefs is the default branch's name and the refs that hold it, origin's
// first; name "" when there is none to go by.
func (g gitRunner) baseRefs(ctx context.Context, remotes []string) (name string, refs []string) {
	name, there := g.defaultBranch(ctx)
	local, origin := "refs/heads/"+name, "refs/remotes/origin/"+name
	if name == "" || (len(remotes) > 0 && !there[origin]) {
		return "", nil // the remote's default branch is not known here
	}
	for _, ref := range []string{origin, local} {
		if there[ref] {
			refs = append(refs, ref)
		}
	}
	return name, refs
}

// codeLine says where the work in g's repository stands, "" when that is not
// certain.
func codeLine(ctx context.Context, g gitRunner) string {
	g, filtered, remotes, ok := g.inert(ctx)
	if !ok {
		return ""
	}
	// A submodule's own changes are not looked for: git would run in it,
	// with its own settings.
	out, cut, err := g.run(ctx, changesStatusMax, false, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil || cut {
		return ""
	}
	if files, _ := parseStatusV2(out, false); len(files) > 0 {
		if len(filtered) > 0 {
			// Without its filter (Git LFS) an unchanged file can look changed.
			touched, _, err := g.run(ctx, 1<<10, false, append([]string{"ls-files", "-z", "--modified", "--"}, filtered...)...)
			if err != nil || len(touched) > 0 {
				return ""
			}
		}
		return count(len(files), "file") + " not committed"
	}
	head := string(out)
	if strings.Contains(head, "# branch.oid (initial)") {
		return ""
	}
	name, refs := g.baseRefs(ctx, remotes)
	if name == "" {
		return ""
	}
	local := "refs/heads/" + name
	missing, where := -1, "main"
	for _, base := range refs {
		n, ok := g.notOn(ctx, base)
		if !ok {
			return ""
		}
		if n == 0 {
			if base == local && missing > 0 {
				where = "origin/" + name // merged here, not there
				break
			}
			// A change inside a submodule was not looked for.
			if _, err := os.Lstat(filepath.Join(g.dir, ".gitmodules")); err == nil {
				return ""
			}
			return "all on " + name
		}
		if missing < 0 || n < missing {
			missing = n
		}
		where = name
	}
	// Commits that main lacks may still be merged: a squash shows only in the
	// content (notOn), and not at all once main changed the same files. So no
	// line when something points to it: the branch is gone from the remote
	// after a merge, main lives on another remote, or history is cut short.
	gone := strings.Contains(head, "# branch.upstream ") && !strings.Contains(head, "# branch.ab ")
	shallow, _, err := g.run(ctx, 64, false, "rev-parse", "--is-shallow-repository")
	if err != nil || gone || slices.Contains(remotes, "upstream") || strings.TrimSpace(string(shallow)) != "false" {
		return ""
	}
	return count(missing, "commit") + " not on " + where + " yet"
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// configured lists the filters and remotes in git's settings; not ok when
// they cannot be read, or a filter has a name that is not plain.
func (g gitRunner) configured(ctx context.Context) (filters, remotes []string, ok bool) {
	out, cut, err := g.run(ctx, 256<<10, true, "config", "-z", "--name-only", "--get-regexp", `^(filter|remote)\.`)
	if err != nil || cut {
		return nil, nil, false
	}
	for _, key := range strings.Split(string(out), "\x00") {
		section, rest, _ := strings.Cut(key, ".")
		i := strings.LastIndexByte(rest, '.')
		if i < 0 {
			continue // remote.pushDefault
		}
		switch name := rest[:i]; {
		case section == "remote" && !slices.Contains(remotes, name):
			remotes = append(remotes, name)
		case section == "filter" && !plainName.MatchString(name):
			return nil, nil, false
		case section == "filter" && !slices.Contains(filters, name):
			filters = append(filters, name)
		}
	}
	return filters, remotes, true
}

// defaultBranch is the name of the default branch, and which refs of that
// name exist. origin/HEAD says it; without one, main or master when only one
// of them exists.
func (g gitRunner) defaultBranch(ctx context.Context) (name string, there map[string]bool) {
	names := []string{"main", "master"}
	if out, _, err := g.run(ctx, 1<<10, false, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		names = []string{strings.TrimPrefix(strings.TrimSpace(string(out)), "refs/remotes/origin/")}
	}
	there = map[string]bool{}
	for _, n := range names {
		found := false
		for _, ref := range []string{"refs/heads/" + n, "refs/remotes/origin/" + n} {
			if _, _, err := g.run(ctx, 1<<10, false, "rev-parse", "--verify", "--quiet", ref); err == nil {
				there[ref], found = true, true
			}
		}
		if found && (name != "" || !plainName.MatchString(n)) {
			return "", nil
		}
		if found {
			name = n
		}
	}
	return name, there
}

// notOn counts the commits of HEAD whose work base lacks. A commit counts as
// there when base has it, or one with the same change (a rebase, a squash of
// one commit), and all of them do when every file they changed is the same in
// base (a squash).
func (g gitRunner) notOn(ctx context.Context, base string) (int, bool) {
	n, ok := g.number(ctx, "rev-list", "--count", base+"..HEAD")
	if !ok || n == 0 {
		return n, ok
	}
	fork, _, err := g.run(ctx, 1<<10, false, "merge-base", base, "HEAD")
	if err != nil {
		return 0, false // no common history
	}
	if n, ok = g.number(ctx, "rev-list", "--count", "--cherry-pick", "--right-only", base+"...HEAD"); !ok || n == 0 {
		return n, ok
	}
	mine, ok := g.differ(ctx, strings.TrimSpace(string(fork)), "HEAD")
	apart, ok2 := g.differ(ctx, base, "HEAD")
	if !ok || !ok2 {
		return 0, false
	}
	for p := range mine {
		if apart[p] {
			return n, true
		}
	}
	if len(mine) == 0 {
		return n, true // commits that change no file, or undo each other
	}
	return 0, true
}

func (g gitRunner) number(ctx context.Context, args ...string) (int, bool) {
	out, _, err := g.run(ctx, 64, false, args...)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	return n, err == nil
}

// differ is the set of files that differ between two commits.
func (g gitRunner) differ(ctx context.Context, a, b string) (map[string]bool, bool) {
	out, cut, err := g.run(ctx, changesStatusMax, false, "diff-tree", "-r", "-z", "--name-only", "--no-renames", a, b)
	files := map[string]bool{}
	for _, p := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if p != "" {
			files[p] = true
		}
	}
	return files, err == nil && !cut
}
