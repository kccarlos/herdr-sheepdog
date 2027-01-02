package state

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Options configures Open.
type Options struct {
	// Aliases maps pane_id -> alias from the config file. It wins over a
	// derived alias, both for new agents and for rows loaded from disk.
	Aliases map[string]string
	// Warn receives one line per recoverable problem (corrupt file, alias
	// collision); nil discards.
	Warn io.Writer
	// FullFsync turns on the hardware-durable fsync pass (state.full_fsync
	// in config), debounced to at most one per fsyncDebounce window (plus
	// a final one on Close). Off by default: the plain per-write fsync
	// (see sync_unix.go) is already crash-consistent and orders of
	// magnitude cheaper on macOS, where the durable path is F_FULLFSYNC.
	FullFsync bool
}

// fsyncDebounce is how long a burst of Apply/Update calls coalesces into
// a single hardware-durable fsync pass when Options.FullFsync is set. A
// var (not a const) only so tests can shorten/lengthen it; production
// code never changes it.
var fsyncDebounce = 100 * time.Millisecond

// afterFunc starts the debounce timer; tests swap it for a timer they fire.
var afterFunc = time.AfterFunc

// Store is the state table with atomic JSON persistence: every mutation
// writes a temp file next to path, syncs it and renames it over path —
// synchronously, so the file on disk is always current. Store is safe
// for concurrent use.
type Store struct {
	mu    sync.Mutex
	path  string
	table Table
	opts  Options
	now   func() time.Time
	// left is the FirstSeen of the last agent that left each pane (firstSeen).
	left map[string]time.Time

	fsMu    sync.Mutex
	fsTimer *time.Timer
	fsDirty bool
	fsDone  bool

	// onFullSync, when set, is called every time fullSync runs (tests
	// only, to count/observe debounce coalescing without racing on I/O
	// timing).
	onFullSync func()
}

// Open loads the table from path (an absent file starts empty; a corrupt
// one is renamed aside, logged to Warn, and the store starts empty) and
// applies configured aliases to the loaded rows. An empty path keeps the
// table in memory only.
func Open(path string, opts Options) (*Store, error) {
	s := &Store{path: path, table: newTable(), opts: opts, now: time.Now, left: map[string]time.Time{}}
	if opts.Aliases == nil {
		s.opts.Aliases = map[string]string{}
	}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, fmt.Errorf("state: read %s: %w", path, err)
	}
	var t Table
	if err := json.Unmarshal(data, &t); err != nil {
		aside := path + ".corrupt"
		_ = os.Rename(path, aside)
		s.warn("state: %s is corrupt (%v); moved to %s and starting empty", path, err, aside)
		return s, nil
	}
	if t.Agents == nil {
		t.Agents = map[string]*Agent{}
	}
	for id, a := range t.Agents {
		if a.PaneID == "" {
			a.PaneID = id
		}
		a.Cwd = hc.LocalCwd(a.PaneID, a.Cwd)
		a.Unreachable = false // the watcher finds out again
	}
	s.table = t
	s.pinConfigured()
	for id, a := range t.Agents {
		if a.AliasAuto && (!strings.HasSuffix(a.Alias, onComputerAlias(id)) || s.taken(id, a.Alias, true)) {
			a.Alias, a.AliasAuto = s.defaultAlias(a)
		}
	}
	s.refreshSpokenLocked()
	return s, nil
}

func (s *Store) warn(format string, args ...any) {
	if s.opts.Warn != nil {
		_, _ = fmt.Fprintf(s.opts.Warn, format+"\n", args...)
	}
}

// Path returns the file the store persists to ("" for in-memory).
func (s *Store) Path() string { return s.path }

// agentGap is how far apart the FirstSeen of two agents in one pane are at
// least. Clients keep milliseconds of it, so less would read as the same agent.
const agentGap = 3 * time.Millisecond

// firstSeen is the FirstSeen of an agent that comes after the one first seen at
// before. It is what tells the two apart, so the clock alone does not decide it:
// changes that waited are applied within one millisecond.
func (s *Store) firstSeen(before time.Time) time.Time {
	now := s.now()
	if next := before.Add(agentGap); now.Before(next) {
		return next
	}
	return now
}

// Apply folds a herdr Transition into the table and persists it. It
// returns the resulting row (zero Agent when the pane was removed) and
// whether anything changed. A new pane gets its alias here; state_since is
// only touched when the state actually changes.
func (s *Store) Apply(t herdr.Transition) (Agent, bool, error) {
	return s.ApplyWithProjectName(t, "")
}

// ApplyWithProjectName applies the transition and sets the coordinator's display name.
func (s *Store) ApplyWithProjectName(t herdr.Transition, projectName string) (Agent, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if t.Computer != "" {
		return Agent{}, false, nil // about no pane: SetUnreachable
	}
	if t.Closed || t.Released {
		a, ok := s.table.Agents[t.PaneID]
		if !ok {
			return Agent{}, false, nil
		}
		if a.Synthetic && t.Source != SourceInject {
			return a.clone(), false, nil
		}
		s.left[t.PaneID] = a.FirstSeen
		delete(s.table.Agents, t.PaneID)
		delete(s.table.Questions, t.PaneID)
		delete(s.table.HeldMessages, t.PaneID)
		if s.table.PendingAction != nil && s.table.PendingAction.PaneID == t.PaneID {
			s.table.PendingAction = nil
		}
		s.refreshSpokenLocked()
		return Agent{}, true, s.persist()
	}

	a, ok := s.table.Agents[t.PaneID]
	changed, identity := false, false
	if !ok {
		a = &Agent{PaneID: t.PaneID, FirstSeen: s.firstSeen(s.left[t.PaneID])}
		s.table.Agents[t.PaneID] = a
		changed, identity = true, true
	}
	if t.Agent != "" && a.Kind != t.Agent {
		if a.Kind != "" {
			a.SessionSource, a.SessionKind, a.SessionValue, a.ReportedSession = "", "", "", ""
			a.FirstSeen = s.firstSeen(a.FirstSeen)
			delete(s.table.HeldMessages, t.PaneID)
			if a.LastBlock != nil {
				a.LastBlock.Unread = false // another agent's screen
			}
		}
		a.Kind, identity = t.Agent, true
	}
	if t.WorkspaceID != "" && a.Workspace != t.WorkspaceID {
		a.Workspace, changed = t.WorkspaceID, true
	}
	if t.WorkspaceLabel != "" && a.WorkspaceLabel != t.WorkspaceLabel {
		a.WorkspaceLabel, identity = t.WorkspaceLabel, true
	}
	if t.Name != "" && !IsLaunchName(t.Name) && a.Name != t.Name && !herdrSpelling(a.Name, t.Name) {
		a.Name, identity = t.Name, true
	}
	if sess := t.Session; sess != nil && sess.Value != "" {
		fromPID := strings.HasPrefix(sess.Source, "pid:")
		prevReported := a.ReportedSession
		if prevReported == "" && !strings.HasPrefix(a.SessionSource, "pid:") {
			prevReported = a.SessionValue
		}
		keepPID := !fromPID && pidSessionForKind(a.SessionSource, a.Kind) && (prevReported == "" || sess.Value == prevReported)
		if !fromPID && a.ReportedSession != sess.Value {
			a.ReportedSession, changed = sess.Value, true
		}
		if !keepPID && (a.SessionValue != sess.Value || a.SessionKind != sess.Kind || a.SessionSource != sess.Source) {
			a.SessionSource, a.SessionKind, a.SessionValue, changed = sess.Source, sess.Kind, sess.Value, true
		}
	}
	if cwd := hc.LocalCwd(t.PaneID, t.Cwd); cwd != "" && a.Cwd != cwd {
		a.Cwd, changed = cwd, true
	}
	if len(t.Labels) > 0 && !maps.Equal(a.Labels, t.Labels) {
		a.Labels, changed = maps.Clone(t.Labels), true
	}
	if a.ProjectName != projectName {
		a.ProjectName = projectName
		a.Alias, a.AliasAuto = s.defaultAlias(a)
		changed = true
	}
	if identity {
		changed = true
		if a.Alias == "" || a.AliasAuto {
			a.Alias, a.AliasAuto = s.defaultAlias(a)
		}
	}
	if t.To != "" && a.State != t.To {
		at := t.At
		if at.IsZero() {
			at = s.now()
		}
		looked := a.State == herdr.StateDone && t.To == herdr.StateIdle
		a.State, a.StateSince, changed = t.To, at, true
		if h := s.table.HeldMessages[t.PaneID]; h != nil && !looked {
			h.Ready, h.Next = false, time.Time{}
		}
		if t.To == herdr.StateBlocked {
			a.LastBlock = &Block{SeenAt: at}
		} else {
			// Off blocked: no question of this pane is open any more. A
			// finished pane the user looked at (done -> idle) still shows
			// the prompt it finished at.
			if !looked {
				delete(s.table.Questions, t.PaneID)
				if a.LastBlock != nil {
					a.LastBlock.Unread = false
				}
			}
			if a.LastBlock != nil && !a.LastBlock.Answered && t.From == herdr.StateBlocked {
				// Left the prompt by any route (answered, cancelled, exited).
				a.LastBlock.Answered = true
			}
		}
	}
	if !changed {
		return a.clone(), false, nil
	}
	s.yieldDerived()
	s.refreshSpokenLocked()
	return a.clone(), true, s.persist()
}

// herdrSpelling reports whether reported is how herdr spells name
// (HerdrName): a voice rename to "kvoice explainer" comes back from herdr
// as "kvoice-explainer", and the spoken form the user gave is kept.
func herdrSpelling(name, reported string) bool {
	h, ok := HerdrName(name)
	return ok && name != "" && h == reported
}

// pidSessionForKind reports whether source is a live-PID session discovery
// ("pid:claude", "pid:codex") matching agent kind.
func pidSessionForKind(source, kind string) bool {
	rest, ok := strings.CutPrefix(source, "pid:")
	if !ok || rest == "" {
		return false
	}
	if kind == "" {
		return true
	}
	return strings.Contains(strings.ToLower(kind), strings.ToLower(rest))
}

// defaultAlias returns the config alias for the pane (pinned) or a derived
// one (auto).
func (s *Store) defaultAlias(a *Agent) (alias string, auto bool) {
	if a.ProjectName != "" {
		return s.uniqueFor(a.PaneID, cmp.Or(Slug(a.ProjectName), "factory")), false
	}
	if alias, ok := s.opts.Aliases[a.PaneID]; ok && alias != "" {
		// A derived alias does not stand in its way (yieldDerived).
		return s.unique(a.PaneID, alias, true), false
	}
	return s.uniqueFor(a.PaneID, deriveAlias(a.WorkspaceLabel, a.Name, a.Kind)+onComputerAlias(a.PaneID)), true
}

// onComputerAlias ends the alias of an agent on another computer, "-on-studio"
// like its spoken name, so that it is no name of an agent here.
func onComputerAlias(paneID string) string {
	return strings.TrimPrefix(Slug("x"+onComputer(hc.Computer(paneID))), "x")
}

// pinConfigured gives the loaded rows their configured aliases. A saved one
// stays where it can, numbered ones too while another pane is configured alike,
// so that no name moves to the other pane at a restart. Of the rest the first
// pane keeps the name.
func (s *Store) pinConfigured() {
	saved := map[string]string{}
	var ids []string
	for id, a := range s.table.Agents {
		if a.ProjectName == "" && s.opts.Aliases[id] != "" {
			ids = append(ids, id)
			saved[id] = a.Alias
			a.Alias, a.AliasAuto = "", false
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		want, was := s.opts.Aliases[id], saved[id]
		n, numbered := strings.CutPrefix(was, want+"-")
		if _, err := strconv.Atoi(n); err != nil {
			numbered = false
		}
		shared := slices.ContainsFunc(ids, func(other string) bool { return other != id && alike(s.opts.Aliases[other], want) })
		if (was == want || numbered && shared) && !s.taken(id, was, true) {
			s.table.Agents[id].Alias = was
		}
	}
	for _, id := range ids {
		if a := s.table.Agents[id]; a.Alias == "" {
			a.Alias = s.unique(id, s.opts.Aliases[id], true)
		}
	}
}

// yieldDerived renames the derived aliases that a kept one now answers to.
func (s *Store) yieldDerived() {
	for id, a := range s.table.Agents {
		if a.AliasAuto && s.taken(id, a.Alias, true) {
			a.Alias, a.AliasAuto = s.defaultAlias(a)
		}
	}
}

// alike reports whether one name would answer for the other: names are matched
// without regard to case, and a name also as its slug (matchAlias).
func alike(a, b string) bool { return strings.EqualFold(a, b) || a == Slug(b) || b == Slug(a) }

// taken reports whether another pane answers to alias. With kept, derived
// aliases do not count.
func (s *Store) taken(paneID, alias string, kept bool) bool {
	for id, other := range s.table.Agents {
		if id == paneID || other.Alias == "" || kept && other.AliasAuto {
			continue
		}
		if alike(other.Alias, alias) {
			return true
		}
	}
	return false
}

// uniqueFor returns alias or alias-N so that no other pane uses it.
func (s *Store) uniqueFor(paneID, alias string) string { return s.unique(paneID, alias, false) }

func (s *Store) unique(paneID, alias string, kept bool) string {
	u := uniqueAlias(alias, func(c string) bool { return s.taken(paneID, c, kept) })
	if u != alias {
		s.warn("state: alias %q for %s already used; using %q", alias, paneID, u)
	}
	return u
}

// SetAlias renames an agent. The alias is slugged; an empty result or a
// collision with another pane is an error.
func (s *Store) SetAlias(paneID, alias string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return fmt.Errorf("state: no agent in pane %s", paneID)
	}
	slug := Slug(alias)
	if slug == "" {
		return fmt.Errorf("state: alias %q has no usable characters", alias)
	}
	for id, other := range s.table.Agents {
		if id != paneID && (other.Alias == slug || Slug(other.Alias) == slug) {
			return fmt.Errorf("state: alias %q already used by %s", slug, id)
		}
	}
	if a.Alias == slug {
		return nil
	}
	a.Alias, a.AliasAuto = slug, false
	s.refreshSpokenLocked()
	return s.persist()
}

// SetName records a name the user gave the agent (a voice rename through
// the orchestrator; herdr agent rename arrives through Apply). It wins over the
// computed spoken name; a derived alias follows it ("sheepdog-docs").
// An empty name, or one another running agent is already called, is an
// error.
func (s *Store) SetName(paneID, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return fmt.Errorf("state: no agent in pane %s", paneID)
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return fmt.Errorf("state: empty name")
	}
	for id, other := range s.table.Agents {
		if id != paneID && running(*other) && (strings.EqualFold(Say(*other), name) || strings.EqualFold(other.Alias, Slug(name))) {
			return fmt.Errorf("state: another agent is already called %q", name)
		}
	}
	if a.Name == name {
		return nil
	}
	a.Name = name
	if a.AliasAuto || a.Alias == "" {
		a.Alias, a.AliasAuto = s.defaultAlias(a)
	}
	s.refreshSpokenLocked()
	return s.persist()
}

// SetTitle records the worker's session title (CleanTitle applied) and
// reports whether it changed.
func (s *Store) SetTitle(paneID, title string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return false, fmt.Errorf("state: no agent in pane %s", paneID)
	}
	title = CleanTitle(title)
	if title == "" || a.Title == title {
		return false, nil
	}
	a.Title = title
	s.refreshSpokenLocked()
	return true, s.persist()
}

// Update mutates the row for paneID under the lock and persists. It is
// how the supervisor records the block question, the current task and
// the answered flag. A missing pane is an error; fn must not change
// PaneID or Alias.
func (s *Store) Update(paneID string, fn func(*Agent)) (Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return Agent{}, fmt.Errorf("state: no agent in pane %s", paneID)
	}
	fn(a)
	s.refreshSpokenLocked()
	return a.clone(), s.persist()
}

// SetUnreachable marks every agent of another computer and returns them.
func (s *Store) SetUnreachable(computer string, lost bool) ([]Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Agent
	for _, a := range s.table.Agents {
		if a.Computer == computer {
			a.Unreachable = lost
			out = append(out, a.clone())
		}
	}
	return out, s.persist()
}

// AppendJournal adds e to the agent's work journal, dropping the oldest
// entries past MaxJournal, and persists (dev/archive/iteration-2.md WP4).
func (s *Store) AppendJournal(paneID string, e JournalEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return fmt.Errorf("state: no agent in pane %s", paneID)
	}
	a.Journal = append(a.Journal, e.clone())
	if over := len(a.Journal) - MaxJournal; over > 0 {
		a.Journal = append([]JournalEntry(nil), a.Journal[over:]...)
	}
	return s.persist()
}

// MarkSynthetic flags the row for paneID as injected by the debug page
// (see Agent.Synthetic) and persists.
func (s *Store) MarkSynthetic(paneID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return fmt.Errorf("state: no agent in pane %s", paneID)
	}
	if a.Synthetic {
		return nil
	}
	a.Synthetic = true
	return s.persist()
}

// Get returns the row for paneID.
func (s *Store) Get(paneID string) (Agent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return Agent{}, false
	}
	return a.clone(), true
}

// List returns every row sorted by pane id.
func (s *Store) List() []Agent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Agent, 0, len(s.table.Agents))
	for _, a := range s.table.Agents {
		out = append(out, a.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PaneID < out[j].PaneID })
	return out
}

// Pending returns the current pending action, if any.
func (s *Store) Pending() (PendingAction, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.table.PendingAction == nil {
		return PendingAction{}, false
	}
	return s.table.PendingAction.clone(), true
}

// SetPending replaces the pending action (one at a time) and persists.
func (s *Store) SetPending(p PendingAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p = p.clone()
	s.table.PendingAction = &p
	return s.persist()
}

// ClearPending removes the pending action and persists.
func (s *Store) ClearPending() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.table.PendingAction == nil {
		return nil
	}
	s.table.PendingAction = nil
	return s.persist()
}

// SetQuestion records p, an answer_prompt, as its pane's open question
// (replacing an older one of the pane) and persists.
func (s *Store) SetQuestion(p PendingAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.table.Agents[p.PaneID]; !ok {
		return nil
	}
	if s.table.Questions == nil {
		s.table.Questions = map[string]*PendingAction{}
	}
	p = p.clone()
	s.table.Questions[p.PaneID] = &p
	return s.persist()
}

// DropQuestion removes paneID's open question, if any, and persists.
func (s *Store) DropQuestion(paneID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.table.Questions[paneID]; !ok {
		return nil
	}
	delete(s.table.Questions, paneID)
	return s.persist()
}

// Question finds an open question by its id.
func (s *Store) Question(id string) (PendingAction, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range s.table.Questions {
		if q.ID == id {
			return q.clone(), true
		}
	}
	return PendingAction{}, false
}

// Questions lists the open questions, oldest first.
func (s *Store) Questions() []PendingAction {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PendingAction, 0, len(s.table.Questions))
	for _, q := range s.table.Questions {
		out = append(out, q.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].PaneID < out[j].PaneID
	})
	return out
}

// UpdateHeld puts what fn makes of the agent's held message (nil: none) in
// its place, in one step, and persists when that changed it. fn gets a copy. A
// missing pane is an error.
func (s *Store) UpdateHeld(paneID string, fn func(Agent, *HeldMessage) *HeldMessage) (changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.table.Agents[paneID]
	if !ok {
		return false, fmt.Errorf("state: no agent in pane %s", paneID)
	}
	was := s.table.HeldMessages[paneID]
	var held *HeldMessage
	if was != nil {
		c := *was
		held = &c
	}
	now := fn(a.clone(), held)
	if now == nil && was == nil || now != nil && was != nil && *now == *was {
		return false, nil
	}
	if now == nil {
		delete(s.table.HeldMessages, paneID)
	} else {
		if s.table.HeldMessages == nil {
			s.table.HeldMessages = map[string]*HeldMessage{}
		}
		c := *now
		s.table.HeldMessages[paneID] = &c
	}
	return true, s.persist()
}

// HeldMessages returns the held messages by pane.
func (s *Store) HeldMessages() map[string]HeldMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]HeldMessage, len(s.table.HeldMessages))
	for id, h := range s.table.HeldMessages {
		out[id] = *h
	}
	return out
}

// UpdateSession mutates the session bookkeeping under the lock and
// persists.
func (s *Store) UpdateSession(fn func(*Session)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.table.Session)
	return s.persist()
}

// Snapshot returns a deep copy of the whole table.
func (s *Store) Snapshot() Table {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.table.clone()
}

// persist writes the table atomically: temp file in the same directory,
// (plain, cheap) fsync, rename — always synchronous, so the file on disk
// reflects this call by the time it returns. Caller holds s.mu. When
// Options.FullFsync is set, it also schedules the debounced
// hardware-durable pass (scheduleFullSync); that part, and only that
// part, is coalesced across a burst of calls.
func (s *Store) persist() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.table, "", "  ")
	if err != nil {
		return fmt.Errorf("state: encode: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("state: mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json.tmp")
	if err != nil {
		return fmt.Errorf("state: temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("state: write: %w", err)
	}
	if err := syncFile(tmp); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("state: fsync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("state: close: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		cleanup()
		return fmt.Errorf("state: chmod: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		cleanup()
		return fmt.Errorf("state: rename: %w", err)
	}
	if s.opts.FullFsync {
		s.scheduleFullSync()
	}
	return nil
}

// scheduleFullSync coalesces the hardware-durable fsync pass into at
// most one per fsyncDebounce window: a burst of persist() calls pays for
// it once, not once per call. It never blocks persist(); the actual sync
// runs later on its own goroutine (fireFullSync), or synchronously from
// Close.
func (s *Store) scheduleFullSync() {
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	if s.fsDone {
		return
	}
	s.fsDirty = true
	if s.fsTimer == nil {
		s.fsTimer = afterFunc(fsyncDebounce, s.fireFullSync)
	}
}

// fireFullSync is the debounce timer's callback: it performs the durable
// sync (fullSync) once, for whatever is on disk at that moment — always
// the latest table, since persist()'s write+rename is never itself
// debounced.
func (s *Store) fireFullSync() {
	s.fsMu.Lock()
	if !s.fsDirty {
		s.fsMu.Unlock()
		return
	}
	s.fsDirty = false
	s.fsTimer = nil
	s.fsMu.Unlock()
	s.fullSync()
}

// fullSync fsyncs the state file and its directory for hardware
// durability (F_FULLFSYNC on Darwin). Best-effort: errors are not
// actionable here (the file itself is already correct; this only affects
// how durable it is against a power loss).
func (s *Store) fullSync() {
	if s.onFullSync != nil {
		s.onFullSync()
	}
	if f, err := os.Open(s.path); err == nil {
		_ = fullSyncFile(f)
		_ = f.Close()
	}
	if dir, err := os.Open(filepath.Dir(s.path)); err == nil {
		_ = fullSyncFile(dir)
		_ = dir.Close()
	}
}

// Close flushes any pending debounced hardware-durable fsync
// (Options.FullFsync) and stops the debounce timer. A no-op when
// FullFsync is off or nothing is pending. Safe to call more than once
// and from any goroutine; the daemon calls it during shutdown so a
// full_fsync=true state file is durable even if the process is about to
// exit right after the last mutation.
func (s *Store) Close() error {
	s.fsMu.Lock()
	if s.fsDone {
		s.fsMu.Unlock()
		return nil
	}
	s.fsDone = true
	timer, dirty := s.fsTimer, s.fsDirty
	s.fsTimer, s.fsDirty = nil, false
	s.fsMu.Unlock()
	if timer != nil {
		timer.Stop()
	}
	if dirty {
		s.fullSync()
	}
	return nil
}
