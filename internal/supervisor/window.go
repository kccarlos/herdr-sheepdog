package supervisor

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// The agent window: the user looking at an agent's terminal and operating
// it himself from the app (GET /api/agents/{pane}/screen, POST
// /api/agents/{pane}/input; dev/reference/ws-contract.md "Agent window"). The
// authority for an input is his own tap, so it does not pass the one
// rail; the orchestrator is told what he did so its picture stays right.

// Window screen limits: the default and the cap of lines one read asks
// for, and the most text or keys one input carries.
const (
	WindowDefaultLines = 120
	WindowMaxLines     = 500
	WindowMaxText      = 64 << 10
	// WindowNoteText is how much of a window prompt becomes the agent's
	// current task and the orchestrator's note: a long paste (a log, a
	// file) reaches the agent whole, the orchestrator its start.
	WindowNoteText = 600
	WindowMaxKeys  = 8
)

// ErrNoSuchAgent is a pane the daemon does not track: the window never
// reaches the user's other herdr panes.
var ErrNoSuchAgent = errors.New("no such agent")

// ErrWindowInput is an input the window refuses before anything is sent
// (a key off the allow-list, empty text, both or neither).
var ErrWindowInput = errors.New("bad input")

// ErrWindowRefused is keys that matched the open question's option but
// that the tap path refused.
var ErrWindowRefused = errors.New("refused")

// ErrOtherAgent is a prompt for an agent that is not in its pane any more:
// another one is, and nothing was typed.
var ErrOtherAgent = errors.New("another agent is in this terminal now, so nothing was typed")

// sameFirstSeen compares two FirstSeen: the app keeps milliseconds of it.
func sameFirstSeen(a, b time.Time) bool { return a.Sub(b).Abs() < 2*time.Millisecond }

// stillThere says whether row's agent is still the one in its pane. herdr types
// by pane id, pane ids are used again, and a send waits (for the pane's lock, for
// herdr, for a look at the screen): so it is asked last, with the lock held,
// directly before text or a key goes out.
func (s *Supervisor) stillThere(row state.Agent) error {
	switch now, ok := s.store.Get(row.PaneID); {
	case !ok:
		return ErrNoSuchAgent
	case !now.FirstSeen.Equal(row.FirstSeen):
		return ErrOtherAgent
	}
	return nil
}

// stillInWindow is stillThere for what windowAgent returned. A factory's
// coordinator is the one of its project, whether the table has it or not.
func (s *Supervisor) stillInWindow(row state.Agent, coordinator bool) error {
	now, c, ok := s.windowAgent(row.PaneID, true)
	switch {
	case !ok:
		return ErrNoSuchAgent
	case c != coordinator, c && now.Alias != row.Alias, !c && !now.FirstSeen.Equal(row.FirstSeen):
		return ErrOtherAgent
	}
	return nil
}

// windowKeys is the key allow-list of the window's key bar.
var windowKeys = map[string]bool{"enter": true, "esc": true, "ctrl+c": true, "up": true, "down": true, "tab": true,
	"1": true, "2": true, "3": true, "4": true, "5": true, "6": true, "7": true, "8": true, "9": true}

// reANSI matches the escape sequences herdr's strip_ansi should already
// have removed (CSI, OSC, two-byte escapes): belt and braces for a client
// that renders the text verbatim.
var reANSI = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])`)

// Screen is one read of an agent's window.
type Screen struct {
	PaneID     string      `json:"pane_id"`
	Alias      string      `json:"alias"`
	Spoken     string      `json:"spoken,omitempty"`
	Kind       string      `json:"kind,omitempty"`
	State      herdr.State `json:"state"`
	StateSince time.Time   `json:"state_since,omitzero"`
	Text       string      `json:"text"`
	Lines      int         `json:"lines"`
	Truncated  bool        `json:"truncated"`
	// ANSI marks Text as SGR-coloured lines (ScreenANSI), not plain text.
	ANSI bool `json:"ansi,omitempty"`
	// Hash fingerprints State and Text, so a polling client can skip a
	// frame that did not change.
	Hash string `json:"hash"`
}

// WindowAvailable checks whether the pane may be opened on /term.
func (s *Supervisor) WindowAvailable(paneID string) bool {
	_, _, ok := s.windowAgent(paneID, false)
	return ok
}

// windowAgent projects window metadata without adding a coordinator to the table.
func (s *Supervisor) windowAgent(paneID string, allowDialog bool) (row state.Agent, coordinator, ok bool) {
	row, tracked := s.store.Get(paneID)
	if p, named := s.factoryPane(paneID); named {
		if !p.CurrentCoordinator {
			return state.Agent{}, false, false
		}
		name := p.Name + " coordinator"
		if !tracked || row.State != herdr.StateBlocked {
			row.State, row.StateSince = herdr.State(p.State), p.StateSince
		}
		row.PaneID, row.Alias, row.Spoken, row.Kind = paneID, name, name, p.CLI
		return row, true, true
	}
	if row.Labels["sheepdog.project"] != "" {
		// The watcher can report a coordinator's dialog before the engine
		// has recorded the pane. Keep its existing dialog access.
		coordinator = allowDialog && row.Labels["sheepdog.role"] == flow.RoleCoordinator && row.State == herdr.StateBlocked
		return row, coordinator, coordinator
	}
	return row, false, tracked
}

// Screen reads the tracked agent in paneID's window: the herdr read the
// orchestrator's read_screen makes, without making the agent the subject
// (looking is not talking). lines <= 0 is WindowDefaultLines; it is
// capped at WindowMaxLines.
func (s *Supervisor) Screen(ctx context.Context, paneID string, lines int) (Screen, error) {
	row, _, ok := s.windowAgent(paneID, true)
	if !ok {
		return Screen{}, ErrNoSuchAgent
	}
	if lines <= 0 {
		lines = WindowDefaultLines
	}
	lines = min(lines, WindowMaxLines)
	read, err := s.herdr.Read(ctx, paneID, herdr.SourceRecentUnwrapped, lines)
	if err != nil {
		return Screen{}, err
	}
	text := reANSI.ReplaceAllString(read.Text, "")
	h := fnv.New64a()
	_, _ = h.Write([]byte(row.State))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(text))
	return Screen{
		PaneID: paneID, Alias: row.Alias, Spoken: state.Say(row), Kind: row.Kind,
		State: row.State, StateSince: row.StateSince,
		Text: text, Lines: lines, Truncated: read.Truncated,
		Hash: strconv.FormatUint(h.Sum64(), 16),
	}, nil
}

var ErrANSIUnavailable = errors.New("ANSI read unavailable")

// ANSIReader is a Herdr that can read a pane with its colours kept
// (herdr.Client, inject.Herdr).
type ANSIReader interface {
	ReadANSI(ctx context.Context, paneID string, source herdr.ReadSource, lines int) (herdr.ReadResult, error)
}

// ScreenANSI is Screen with colours: the pane's visible screen as
// SGR-coloured lines at the pane's width (herdr's format ansi), for the
// app's snapshot window when the live terminal is not available (old
// herdr). ANSI is set. A Herdr without ANSIReader gives the plain screen.
func (s *Supervisor) ScreenANSI(ctx context.Context, paneID string) (Screen, error) {
	r, ok := s.herdr.(ANSIReader)
	if !ok {
		return s.Screen(ctx, paneID, 0)
	}
	row, _, ok := s.windowAgent(paneID, true)
	if !ok {
		return Screen{}, ErrNoSuchAgent
	}
	read, err := r.ReadANSI(ctx, paneID, herdr.SourceVisible, 0)
	if errors.Is(err, ErrANSIUnavailable) {
		return s.Screen(ctx, paneID, 0)
	}
	if err != nil {
		return Screen{}, err
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(row.State))
	_, _ = h.Write([]byte{1})
	_, _ = h.Write([]byte(read.Text))
	return Screen{
		PaneID: paneID, Alias: row.Alias, Spoken: state.Say(row), Kind: row.Kind,
		State: row.State, StateSince: row.StateSince,
		Text: read.Text, Lines: strings.Count(read.Text, "\n") + 1, Truncated: read.Truncated, ANSI: true,
		Hash: strconv.FormatUint(h.Sum64(), 16),
	}, nil
}

// WindowResult is what an input did: Kind is "prompt", "keys", or
// "answer" (the keys answered the agent's open question by the tap path).
type WindowResult struct {
	Kind   string
	Spoken string
}

// WindowPrompt submits text to the tracked agent in paneID as the user's
// own prompt (agent.prompt): its current task becomes the text, and the
// orchestrator is told. herdr.ErrAgentBlocked comes back as is (the agent is at
// a prompt; answer that first), ErrMenuOnScreen when only its screen shows one.
func (s *Supervisor) WindowPrompt(ctx context.Context, paneID, text string) (WindowResult, error) {
	return s.windowPrompt(ctx, paneID, text, func(state.Agent) error { return nil })
}

// WindowPromptTo is WindowPrompt for the agent first seen at firstSeen, as a
// client knew it when the words were written: pane ids are used again, and
// these words may have waited. ErrOtherAgent when it is another one by now.
func (s *Supervisor) WindowPromptTo(ctx context.Context, paneID, text string, firstSeen time.Time) (WindowResult, error) {
	return s.windowPrompt(ctx, paneID, text, func(a state.Agent) error {
		if !sameFirstSeen(a.FirstSeen, firstSeen) {
			return ErrOtherAgent
		}
		return nil
	})
}

// windowPrompt is WindowPrompt once may, asked when no one else can type to
// the agent any more, has nothing against it. The text is for the agent that is
// in the pane now: waiting for the others and reading the screen take a moment in
// which it can end, and one that came in its place gets nothing.
func (s *Supervisor) windowPrompt(ctx context.Context, paneID, text string, may func(state.Agent) error) (WindowResult, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > WindowMaxText {
		return WindowResult{}, fmt.Errorf("%w: the text must be 1 to %d bytes", ErrWindowInput, WindowMaxText)
	}
	first, was, ok := s.windowAgent(paneID, true)
	if !ok {
		return WindowResult{}, ErrNoSuchAgent
	}
	ps := s.paneSend(paneID)
	ps.Lock()
	row, coordinator, ok := s.windowAgent(paneID, true)
	if !ok {
		ps.Unlock()
		return WindowResult{}, ErrNoSuchAgent
	}
	err := may(row)
	if err == nil {
		err = s.stillInWindow(first, was)
	}
	if err != nil {
		ps.Unlock()
		return WindowResult{}, err
	}
	name := aliasOr(state.Say(row))
	blocked := func(err error) error {
		where := ""
		if row.LastBlock != nil && row.LastBlock.Question == terminalQuestion {
			where = " in its terminal"
		}
		return fmt.Errorf("%s is waiting at a prompt; answer it%s first (%w)", name, where, err)
	}
	if row.State == herdr.StateBlocked {
		ps.Unlock()
		return WindowResult{}, blocked(herdr.ErrAgentBlocked)
	}
	if _, _, err := s.openMenu(ctx, row); err != nil {
		ps.Unlock()
		s.log.Log(logSource, "supervisor.window_prompt_refused", paneID, map[string]any{"agent": aliasOr(row.Alias), "state": string(row.State), "reason": err.Error()})
		if errors.Is(err, ErrNoInputLine) {
			return WindowResult{Spoken: noInputLine(name)}, err
		}
		return WindowResult{Spoken: name + " is waiting at a prompt, so nothing was typed. Answer it in its terminal, then send again."}, err
	}
	if err := s.checkTypedInput(ctx, paneID); err != nil {
		ps.Unlock()
		return WindowResult{}, err
	}
	if err := s.stillInWindow(row, coordinator); err != nil {
		ps.Unlock()
		return WindowResult{}, err
	}
	if coordinator {
		_, err := s.herdr.Prompt(ctx, paneID, text) // checked just now
		ps.Unlock()
		if err != nil {
			if errors.Is(err, herdr.ErrAgentBlocked) {
				err = blocked(err)
			}
			return WindowResult{}, err
		}
		return WindowResult{Kind: "prompt", Spoken: "Sent to " + name + "."}, nil
	}
	note := clipNote(s.cfg.Redactor.String(text))
	err = s.typePrompt(ctx, row, text, note)
	ps.Unlock()
	if err != nil {
		if errors.Is(err, herdr.ErrAgentBlocked) {
			return WindowResult{}, blocked(err)
		}
		return WindowResult{}, err
	}
	s.tellTyped(name, note)
	return WindowResult{Kind: "prompt", Spoken: "Sent to " + name + "."}, nil
}

// tellTyped tells the orchestrator what the user wrote to an agent themselves.
func (s *Supervisor) tellTyped(name, note string) {
	if s.brain != nil {
		s.brain.Daemon(fmt.Sprintf("the user typed a prompt in %s's window: %q", name, note))
	}
}

// typePrompt sends text to row's agent, with note as its current task. An empty
// note: these are not the user's words, so the row does not say that an
// instruction of theirs runs, and its end is not owed to them. The caller holds the pane's send lock and has made the checks.
func (s *Supervisor) typePrompt(ctx context.Context, row state.Agent, text, note string) error {
	// The row records the prompt before the RPC (see sendInstruction): a
	// quick turn's transitions can land before Prompt returns.
	s.mu.Lock()
	now := s.cfg.Now()
	prev, _ := s.store.Get(row.PaneID)
	if note != "" {
		if _, err := s.store.Update(row.PaneID, func(a *state.Agent) { a.CurrentTask, a.LastInteraction = note, &now }); err != nil {
			s.log.Log(logSource, "supervisor.state_error", row.PaneID, map[string]any{"error": err.Error()})
		}
	}
	s.invalidateBriefingLocked()
	sctx, flight := s.beginSendLocked(ctx, row.PaneID)
	s.mu.Unlock()

	slash := isSlashCommand(text)
	if slash {
		s.cfg.WorkerLog.Invalidate(row.PaneID)
	}
	err := s.prompt(sctx, row, text)
	if slash {
		s.cfg.WorkerLog.Invalidate(row.PaneID)
	}

	s.mu.Lock()
	s.endSendLocked(row.PaneID, flight)
	if err != nil && note != "" {
		_, _ = s.store.Update(row.PaneID, func(a *state.Agent) {
			if a.CurrentTask == note && a.LastInteraction != nil && a.LastInteraction.Equal(now) {
				a.CurrentTask, a.LastInteraction = prev.CurrentTask, prev.LastInteraction
			}
		})
		s.invalidateBriefingLocked()
	}
	s.mu.Unlock()
	return err
}

// WindowKeys sends allow-listed keys to the tracked agent in paneID.
// When they are exactly one option of the agent's open approval
// question, they answer it through the tap path (AnswerTap), so the
// pending action is confirmed and cleared the way a card tap does;
// otherwise they go to the pane as they are and the orchestrator is told.
func (s *Supervisor) WindowKeys(ctx context.Context, paneID string, keys []string) (WindowResult, error) {
	if len(keys) == 0 || len(keys) > WindowMaxKeys {
		return WindowResult{}, fmt.Errorf("%w: send 1 to %d keys", ErrWindowInput, WindowMaxKeys)
	}
	for _, k := range keys {
		if !windowKeys[k] {
			return WindowResult{}, fmt.Errorf("%w: key %q is not allowed", ErrWindowInput, k)
		}
	}
	row, coordinator, ok := s.windowAgent(paneID, true)
	if !ok {
		return WindowResult{}, ErrNoSuchAgent
	}
	if id, option, ok := s.windowAnswer(paneID, keys); ok && !coordinator {
		res, err := s.AnswerTap(ctx, id, option)
		if err == nil {
			return WindowResult{Kind: "answer", Spoken: res.Spoken}, nil
		}
		switch {
		case errors.Is(err, ErrNotSent):
			return WindowResult{Kind: "answer", Spoken: res.Spoken}, err
		case errors.Is(err, ErrPendingGone):
			return WindowResult{Kind: "answer"}, err
		case !errors.Is(err, ErrPendingGone):
			return WindowResult{Kind: "answer"}, fmt.Errorf("%w: %v", ErrWindowRefused, err)
		}
	}
	ps := s.paneSend(paneID)
	ps.Lock()
	if err := s.stillInWindow(row, coordinator); err != nil {
		ps.Unlock()
		return WindowResult{}, err
	}
	if slices.Contains(keys, "ctrl+c") || slices.Contains(keys, "esc") {
		s.noteUserStop(paneID)
	}
	err := s.herdr.SendKeys(ctx, paneID, keys...)
	ps.Unlock()
	if err != nil {
		return WindowResult{}, err
	}
	if row.State == herdr.StateBlocked {
		s.startReprompt(paneID)
	}
	name := aliasOr(state.Say(row))
	if !coordinator && s.brain != nil {
		s.brain.Daemon(fmt.Sprintf("the user pressed %s in %s's window", strings.Join(keys, " "), name))
	}
	return WindowResult{Kind: "keys", Spoken: "Pressed " + strings.Join(keys, " ") + " in " + name + "'s window."}, nil
}

// windowAnswer finds the option of the open approval question for paneID
// that keys select: its pending id and 1-based index. Keys select an
// option when they are its own keys or the digit it is listed under
// (both TUIs take the digit even where the option's key is "y"). Enter
// selects nothing here: the user may have moved the TUI's cursor with
// up/down since the question was recorded, so enter goes to the pane as
// a plain key, and the transition off blocked closes the question
// (transitions.go).
func (s *Supervisor) windowAnswer(paneID string, keys []string) (string, int, bool) {
	if len(keys) == 1 && keys[0] == "enter" {
		return "", 0, false
	}
	p, has := s.store.Pending()
	if !has || p.Kind != state.PendingAnswerPrompt || p.PaneID != paneID {
		has = false
		for _, q := range s.store.Questions() {
			if q.PaneID == paneID && q.Kind == state.PendingAnswerPrompt {
				p, has = q, true
				break
			}
		}
		if !has {
			return "", 0, false
		}
	}
	for i, o := range p.Options {
		if o.Meta || p.Button != "" { // there a digit only ticks a box
			continue
		}
		if slices.Equal(o.Keys, keys) || (len(keys) == 1 && keys[0] == strconv.Itoa(p.Num(i))) {
			return p.ID, p.Num(i), true
		}
	}
	return "", 0, false
}

// clipNote cuts a window prompt to WindowNoteText bytes (on a rune
// boundary) for the current task and the orchestrator's note, saying how
// long the whole was.
func clipNote(text string) string {
	if len(text) <= WindowNoteText {
		return text
	}
	cut := WindowNoteText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return fmt.Sprintf("%s… (%d bytes in all)", text[:cut], len(text))
}

// ErrTerminalTyping prevents a prompt from being appended to desktop input.
var ErrTerminalTyping = errors.New("terminal has unsent input")

// checkTypedInput checks an ANSIReader backend's visible screen for unsent
// desktop input so a prompt is not appended to what the user is typing. When
// the backend is not an ANSIReader or ReadANSI returns ErrANSIUnavailable, it
// returns nil without reading the screen: the person is speaking, and
// herdr-core's hc send waits for typing to pause rather than guessing from
// unstyled text that cannot distinguish dim prompt suggestions from typed text.
func (s *Supervisor) checkTypedInput(ctx context.Context, paneID string) error {
	r, ok := s.herdr.(ANSIReader)
	if !ok {
		return nil
	}
	read, err := r.ReadANSI(ctx, paneID, herdr.SourceVisible, 0)
	if errors.Is(err, ErrANSIUnavailable) {
		return nil
	}
	if err != nil {
		s.log.Log(logSource, "supervisor.typing_check_unavailable", paneID, map[string]any{"reason": "read_failed", "error": err.Error()})
		return nil
	}
	clean := reANSI.ReplaceAllString(read.Text, "")
	row, _ := s.store.Get(paneID)
	if _, menu := herdr.Screens(row.Kind).OpenMenu(clean); menu {
		return nil
	}
	typed, known := herdr.TypedInput(read.Text)
	if !known || read.Truncated {
		s.log.Log(logSource, "supervisor.typing_check_unavailable", paneID, map[string]any{"reason": "unclear_screen"})
		return nil
	}
	// The user can type between this read and Prompt; the backend has no atomic check-and-send.
	if typed {
		return ErrTerminalTyping
	}
	return nil
}
