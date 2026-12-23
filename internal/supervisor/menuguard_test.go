package supervisor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// Tier-3 bench 2026-10-03, finding 4 (safety): herdr reported Codex's
// "update available" menu as idle, the user's instruction was typed into
// it, and its trailing Enter chose "Update now": Codex ran its
// installer. The screen (codex-update-menu.screen.txt, the real Codex
// menu as an orchestrator read_screen captured it on 2026-09-23) is now read
// first: nothing is typed, and the orchestrator gets the fact.
func TestInstructionNotTypedIntoAMenu(t *testing.T) {
	for _, c := range []struct{ name, kind, screen, option string }{
		{"codex update menu", "codex", "codex-update-menu.screen.txt", `"Skip"`},
		{"unnumbered menu on an idle pane", "claude", "claude-trust-dialog.screen.txt", `"Yes, I trust this folder"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", c.kind, herdr.StateIdle)
			h.srv.SetScreen("w5:p1", fixture(t, c.screen))
			_, err := brainHost{s: h.sup}.Prompt(context.Background(), "w5:p1", "Please run the shop tests and report what fails.")
			if !errors.Is(err, ErrMenuOnScreen) {
				t.Fatalf("err = %v, want ErrMenuOnScreen", err)
			}
			if msg := err.Error(); !strings.Contains(msg, "auth is showing a menu") || !strings.Contains(msg, c.option) || !strings.Contains(msg, "nothing was typed") {
				t.Errorf("fact = %q", msg)
			}
			if got := h.promptRequests(); len(got) != 0 {
				t.Errorf("agent.prompt = %v, want nothing typed", got)
			}
			if got := h.sendKeysRequests(); len(got) != 0 {
				t.Errorf("send_keys = %v", got)
			}
			if h.log.count("supervisor.instruction_blocked_by_menu") != 1 {
				t.Error("supervisor.instruction_blocked_by_menu not logged")
			}
			if _, ok := h.pending(); ok {
				t.Error("a pending action was left behind")
			}
		})
	}
}

// An idle pane at its input line is no menu: the instruction is typed.
func TestInstructionTypedAtTheInputLine(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "claude", herdr.StateIdle)
	h.srv.SetScreen("w5:p1", fixture(t, "claude-idle.screen.txt"))
	if _, err := (brainHost{s: h.sup}).Prompt(context.Background(), "w5:p1", "Run the tests."); err != nil {
		t.Fatal(err)
	}
	if got := h.promptRequests(); len(got) != 1 {
		t.Errorf("agent.prompt = %v, want the instruction", got)
	}
	if h.log.count("supervisor.instruction_blocked_by_menu") != 0 {
		t.Error("blocked at an input line")
	}
}

// #107's known limit: a menu on an idle pane got no pending, so "skip"
// by voice hit "no pending approval prompt". The send_keys path now
// revives a menu shown on an idle pane when the user's newest words
// are about it — they name an option or a word of its question — and the
// rail checks those words as for any prompt. Words about something else,
// or a working pane, still get nothing.
func TestIdleMenuAnswerableByVoice(t *testing.T) {
	screen := fixture(t, "codex-update-menu.screen.txt")
	prompt, ok := herdr.ParsePrompt(screen)
	if !ok || len(prompt.Options) < 2 {
		t.Fatalf("fixture does not parse: %+v", prompt)
	}
	skip := prompt.Options[1].Keys
	for _, c := range []struct {
		name   string
		state  herdr.State
		words  string
		sent   bool
		reason string
	}{
		{"skip by voice", herdr.StateIdle, "Skip it.", true, ""},
		{"by number", herdr.StateIdle, "option two", true, ""},
		{"words about something else", herdr.StateIdle, "Tell codex to run the tests.", false, "auth is showing a menu, but the user's last words are not about it"},
		{"working pane", herdr.StateWorking, "Skip it.", false, "has no pending approval prompt now"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", "codex", c.state)
			h.srv.SetScreen("w5:p1", screen)
			h.clock.Advance(time.Second)
			h.hear(c.words)
			_, err := brainHost{s: h.sup}.AnswerPrompt(context.Background(), "w5:p1", skip)
			sent := len(h.sendKeysRequests()) == 1
			if sent != c.sent {
				t.Fatalf("sent = %v (err %v), want %v", sent, err, c.sent)
			}
			if c.sent {
				if err != nil {
					t.Fatal(err)
				}
				ev := h.log.ofType("pending.revived")
				if len(ev) != 1 || payload(ev[0])["state"] != string(herdr.StateIdle) {
					t.Errorf("pending.revived = %v", ev)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Errorf("err = %v, want %q", err, c.reason)
			}
			if _, ok := h.pending(); ok {
				t.Error("a pending action was left behind")
			}
		})
	}
}

// Campaign D N6 (j2-deny, all 5 tier-1 runs): the user declined Codex's
// force push, then asked for a follow-up; the sim's decline screen kept
// the old menu, and the guard refused the instruction three times. Right
// after a decline the screen is read once more: a menu that is gone lets
// the instruction through, and one still there goes back to the orchestrator
// as the declined menu, possibly stale.
func TestMenuGuardAfterADecline(t *testing.T) {
	for _, c := range []struct {
		name    string
		redraw  bool
		blocked bool
	}{
		{"the screen redraws a moment later", true, false},
		{"the declined menu stays on screen", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
			h.block("w5:p1", "codex-approval-prompt.screen.txt")
			p, ok := h.pending()
			if !ok || len(p.NoKeys) == 0 {
				t.Fatalf("pending = %+v", p)
			}
			h.hear("No, don't do that.")
			if _, err := (brainHost{s: h.sup}).AnswerPrompt(context.Background(), "w5:p1", p.NoKeys); err != nil {
				t.Fatal(err)
			}
			h.transition("w5:p1", herdr.StateBlocked, herdr.StateIdle)
			h.clock.Advance(3 * time.Second)
			if c.redraw {
				base := h.sup.herdr
				var reads int
				h.sup.herdr = &interceptHerdr{
					Herdr: base,
					onRead: func(ctx context.Context, paneID string, source herdr.ReadSource, lines int) (herdr.ReadResult, error) {
						res, err := base.Read(ctx, paneID, source, lines)
						if paneID == "w5:p1" {
							reads++
							if reads == 1 {
								h.srv.SetScreen("w5:p1", fixture(t, "codex-declined-esc.screen.txt"))
							}
						}
						return res, err
					},
				}
			}
			_, err := brainHost{s: h.sup}.Prompt(context.Background(), "w5:p1", "Push to a new branch instead.")
			if blocked := errors.Is(err, ErrMenuOnScreen); blocked != c.blocked {
				t.Fatalf("err = %v, want blocked %v", err, c.blocked)
			}
			if c.blocked {
				if msg := err.Error(); !strings.Contains(msg, "the menu the user declined 3 s ago") || !strings.Contains(msg, "may be a stale picture") {
					t.Errorf("fact = %q", msg)
				}
				return
			}
			if got := h.promptRequests(); len(got) != 1 {
				t.Errorf("agent.prompt = %v, want the instruction", got)
			}
			if h.log.count("supervisor.menu_gone_after_decline") != 1 {
				t.Error("supervisor.menu_gone_after_decline not logged")
			}
		})
	}
}

// Words typed in the agent window get the same look at the screen as words
// from the voice: with a menu open that herdr does not report as blocked
// nothing is typed, and the answer names one next step.
func TestWindowPromptNotTypedIntoAMenu(t *testing.T) {
	for _, c := range []struct {
		name, kind, screen string
		state              herdr.State
	}{
		{"codex update menu", "codex", "codex-update-menu.screen.txt", herdr.StateIdle},
		{"claude permission while working", "claude", "claude-permission-prompt.screen.txt", herdr.StateWorking},
		{"unnumbered dialog", "claude", "claude-trust-dialog.screen.txt", herdr.StateIdle},
		{"agy approval", "agy", "agy-approval-prompt.screen.txt", herdr.StateWorking},
		{"an agent Sheepdog does not know", "newcomer", "codex-approval-prompt.screen.txt", herdr.StateIdle},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", c.kind, c.state)
			h.srv.SetScreen("w5:p1", fixture(t, c.screen))
			res, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "Run the shop tests.")
			if !errors.Is(err, ErrMenuOnScreen) {
				t.Fatalf("err = %v, want ErrMenuOnScreen", err)
			}
			if want := "auth is waiting at a prompt, so nothing was typed. Answer it in its terminal, then send again."; res.Spoken != want {
				t.Errorf("spoken = %q, want %q", res.Spoken, want)
			}
			if got := h.promptRequests(); len(got) != 0 {
				t.Errorf("agent.prompt = %v, want nothing typed", got)
			}
			if row, _ := h.store.Get("w5:p1"); row.CurrentTask != "" {
				t.Errorf("current task = %q, want none for words that were not sent", row.CurrentTask)
			}
		})
	}
}

// No false refusal: with no menu open, or a screen that cannot be read, the
// words go through.
func TestWindowPromptTypedWithoutAMenu(t *testing.T) {
	const unreadable = "unreadable"
	for _, c := range []struct{ name, kind, screen string }{
		{"claude idle", "claude", fixture(t, "claude-idle.screen.txt")},
		{"claude after an approval", "claude", fixture(t, "claude-after-approval.screen.txt")},
		{"codex working", "codex", fixture(t, "codex-working.screen.txt")},
		{"codex after a decline", "codex", fixture(t, "codex-declined-esc.screen.txt")},
		{"agy idle", "agy", "Done.\n\n────────\n>\n────────\n? for shortcuts"},
		{"a list the user sent", "codex", "› 1. Fix the test\n  2. Update the docs\n\n• Done.\n\n› Ask Codex to do anything\n"},
		{"an agent Sheepdog does not know", "newcomer", "1. Built\n2. Tested\n\nnewcomer> "},
		{"a screen that cannot be read", "claude", unreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", c.kind, herdr.StateIdle)
			h.srv.SetScreen("w5:p1", c.screen)
			if c.screen == unreadable {
				h.sup.herdr = &interceptHerdr{Herdr: h.sup.herdr, onRead: func(context.Context, string, herdr.ReadSource, int) (herdr.ReadResult, error) {
					return herdr.ReadResult{}, errors.New("no screen")
				}}
			}
			if _, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "Run the shop tests."); err != nil {
				t.Fatal(err)
			}
			if got := h.promptRequests(); len(got) != 1 {
				t.Errorf("agent.prompt = %v, want the words once", got)
			}
		})
	}
}

// OpenCode, 2026-12-22: herdr reports it as unknown, so "no, do not run
// that" was typed under its permission box and Enter chose "Allow once".
// With the state unknown, words go in only at an input line, from the
// window and from the voice alike.
func TestUnknownStateNeedsAnInputLine(t *testing.T) {
	for _, c := range []struct {
		name, screen string
		typed        bool
	}{
		{"dialog over the input", "opencode-dialog.screen.txt", false},
		{"unreadable", "", false},
		{"done", "opencode-done.screen.txt", true},
		{"working", "opencode-working.screen.txt", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent("w5:p1", "auth", "opencode", herdr.StateIdle)
			if _, err := h.store.Update("w5:p1", func(a *state.Agent) { a.State = herdr.StateUnknown }); err != nil {
				t.Fatal(err)
			}
			if c.screen != "" {
				h.srv.SetScreen("w5:p1", fixture(t, c.screen))
			} else {
				h.sup.herdr = &interceptHerdr{Herdr: h.sup.herdr, onRead: func(context.Context, string, herdr.ReadSource, int) (herdr.ReadResult, error) {
					return herdr.ReadResult{}, errors.New("no screen")
				}}
			}
			res, werr := h.sup.WindowPrompt(context.Background(), "w5:p1", "No, do not run that.")
			_, verr := brainHost{s: h.sup}.Prompt(context.Background(), "w5:p1", "No, do not run that.")
			if c.typed {
				if werr != nil || verr != nil || len(h.promptRequests()) != 2 {
					t.Fatalf("window err = %v, voice err = %v, sent %v; want both sent", werr, verr, h.promptRequests())
				}
				return
			}
			if !errors.Is(werr, ErrNoInputLine) || !errors.Is(verr, ErrNoInputLine) {
				t.Fatalf("window err = %v, voice err = %v, want ErrNoInputLine", werr, verr)
			}
			want := "I can't tell whether auth is ready for words, so nothing was typed. Answer it in its terminal."
			if res.Spoken != want || !strings.Contains(verr.Error(), strings.TrimSuffix(want, ".")) {
				t.Errorf("window = %q, voice = %q, want %q", res.Spoken, verr, want)
			}
			if got := h.promptRequests(); len(got) != 0 {
				t.Errorf("agent.prompt = %v, want nothing typed", got)
			}
		})
	}
}

// Unsent words in the terminal are seen under an old numbered list too: the
// list is not an open menu, which would end the check.
func TestTypedInputSeenUnderAList(t *testing.T) {
	h := twoAgents(t)
	h.srv.SetScreen("w5:p1", "❯ 1. Fix the login test\n  2. Update the docs\n\n⏺ Done.\n\n────────\n❯ \x1b[0munfinished words\n────────")
	if _, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "run tests"); !errors.Is(err, ErrTerminalTyping) {
		t.Errorf("err = %v, want ErrTerminalTyping", err)
	}
	if got := h.promptRequests(); len(got) != 0 {
		t.Errorf("agent.prompt = %v, want nothing typed", got)
	}
}

// Another send can hold the pane for as long as somebody types there: the
// voice looks at the screen after that wait, not before it.
func TestInstructionLooksAfterWaitingForThePane(t *testing.T) {
	h := twoAgents(t)
	h.srv.SetScreen("w5:p1", fixture(t, "claude-idle.screen.txt"))
	looked := make(chan struct{}, 8)
	h.sup.herdr = &interceptHerdr{Herdr: h.sup.herdr, onRead: func(context.Context, string, herdr.ReadSource, int) (herdr.ReadResult, error) {
		looked <- struct{}{}
		return herdr.ReadResult{Text: fixture(t, "claude-permission-prompt.screen.txt")}, nil
	}}
	ps := h.sup.paneSend("w5:p1")
	ps.Lock()
	row, _ := h.store.Get("w5:p1")
	done := make(chan error, 1)
	go func() {
		_, err := h.sup.sendInstruction(context.Background(), row, "run tests", "")
		done <- err
	}()
	select {
	case <-looked:
		t.Error("looked at the screen while another send held the pane")
	case <-time.After(100 * time.Millisecond):
	}
	ps.Unlock()
	if err := <-done; !errors.Is(err, ErrMenuOnScreen) {
		t.Errorf("err = %v, want ErrMenuOnScreen", err)
	}
}

// OpenCode's question has no options here, and herdr's own refusal needs a
// state the agent reported: nothing is typed, whatever state is known.
func TestInstructionNotTypedAtABoxWithoutOptions(t *testing.T) {
	for _, st := range []herdr.State{herdr.StateBlocked, herdr.StateWorking, herdr.StateIdle, herdr.StateUnknown} {
		h := newHarness(t)
		h.addAgent("w5:p1", "auth", "opencode", herdr.StateWorking)
		h.block("w5:p1", "opencode-permission.screen.txt")
		if _, err := h.store.Update("w5:p1", func(a *state.Agent) { a.State = st }); err != nil {
			t.Fatal(err)
		}
		_, err := brainHost{s: h.sup}.Prompt(context.Background(), "w5:p1", "No, do not run that.")
		if !errors.Is(err, herdr.ErrAgentBlocked) || !strings.Contains(err.Error(), "waiting at a prompt") {
			t.Errorf("%s: voice err = %v, want blocked, waiting at a prompt", st, err)
		}
		if _, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "No, do not run that."); !errors.Is(err, herdr.ErrAgentBlocked) {
			t.Errorf("%s: window err = %v, want blocked", st, err)
		}
		if got := h.promptRequests(); len(got) != 0 {
			t.Errorf("%s: agent.prompt = %v, want nothing typed", st, got)
		}
	}
}

// OpenCode's box closes to an unknown state, since it never reports one. It
// still runs, so nobody may hear that it exited.
func TestOpenCodeBoxIsSaidAndItsEndIsNot(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "opencode", herdr.StateUnknown)
	h.block("w5:p1", "opencode-permission.screen.txt")
	said := []string{"auth is waiting at a prompt. Answer it in its terminal."}
	if got := h.pushTexts(); !slices.Equal(got, said) {
		t.Errorf("at the box: said %q, want %q", got, said)
	}
	if got := h.roster(); got != "One agent: auth is asking a question Sheepdog cannot answer." {
		t.Errorf("at the box: roster = %q", got)
	}
	if _, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "yes"); err == nil || !strings.Contains(err.Error(), "answer it in its terminal first") {
		t.Errorf("window err = %v, want where to answer", err)
	}
	row, _ := h.store.Get("w5:p1")
	if res := h.sup.reportBlocked(context.Background(), row); !strings.Contains(res.Spoken, "answer it in its terminal") {
		t.Errorf("voice = %q, want where to answer", res.Spoken)
	}
	h.srv.SetScreen("w5:p1", fixture(t, "opencode-done.screen.txt"))
	h.transition("w5:p1", herdr.StateBlocked, herdr.StateUnknown)
	if got := h.pushTexts(); !slices.Equal(got, said) {
		t.Errorf("after the box closed: said %q, want nothing new", got)
	}
	if got := h.roster(); strings.Contains(got, "exited") {
		t.Errorf("after the box closed: roster = %q", got)
	}
}

// The shell line that started an agent is not its input line, whatever the
// prompt draws beside it or the program prints below it.
func TestShellLineIsNoInputLine(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "opencode", herdr.StateUnknown)
	for _, s := range []string{
		"~/bench\n\n❯ opencode",
		"~/bench\n\n❯ opencode                                  14:32:07",
		"~/bench\n\n❯ nice -n 10 opencode                     took 3s",
		"~/bench\n\n❯ opencode\n\nPerforming one time database migration, may take a few minutes...",
	} {
		h.srv.SetScreen("w5:p1", s)
		if h.sup.atInputLine(context.Background(), "w5:p1", "opencode") {
			t.Errorf("ready at %q", s)
		}
	}
	h.srv.SetScreen("w5:p1", fixture(t, "opencode-done.screen.txt"))
	if !h.sup.atInputLine(context.Background(), "w5:p1", "opencode") {
		t.Error("not ready at OpenCode's own input line")
	}
}

// Grok Build's digits skip (1 3 4 5): the card, the voice and the window's key
// bar all pick by the digit on its screen, never by the place in the list.
func TestGrokOptionsArePickedByTheirDigit(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "grok", herdr.StateWorking)
	h.block("w5:p1", "grok-permission.screen.txt")
	p, ok := h.store.Pending()
	if !ok {
		t.Fatal("no question")
	}
	var shown []int
	for _, o := range PendingOptions(p) {
		shown = append(shown, o.Index)
	}
	if !slices.Equal(shown, []int{1, 3, 4, 5}) {
		t.Errorf("card numbers = %v", shown)
	}
	if keys, _, err := mapAnswer(p, "option 3"); err != nil || !slices.Equal(keys, []string{"3"}) {
		t.Errorf("option 3 = %v, %v", keys, err)
	}
	for _, said := range []string{"option 2", "the third one"} {
		if keys, _, err := mapAnswer(p, said); err == nil {
			t.Errorf("%q pressed %v", said, keys)
		}
	}
	if _, n, ok := h.sup.windowAnswer("w5:p1", []string{"2"}); ok {
		t.Errorf("key 2, which no row has, answers option %d", n)
	}
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, 4); err != nil {
		t.Fatal(err)
	}
	if got := h.sendKeysRequests(); len(got) != 1 || got[0] != [2]string{"w5:p1", "4"} {
		t.Errorf("tap on 4 sent %v", got)
	}
}

// A spoken yes answers only the question still on the screen: after the screen
// moved to another folder's question nothing is pressed, the new one is read out
// by the folder's name (the card keeps the path), and the next yes answers it.
func TestBareYesNeverAnswersAQuestionThatChanged(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "grok", herdr.StateWorking)
	h.block("w5:p1", "grok-trust.screen.txt")
	first, _ := h.pending()
	if !strings.Contains(first.SpokenSummary, "trust the folder demo") {
		t.Errorf("spoken = %q", first.SpokenSummary)
	}
	if !strings.Contains(first.Question, "/users/demo/Documents/demo") && !strings.Contains(first.Question, "/Users/demo/Documents/demo") {
		t.Errorf("card question = %q", first.Question)
	}
	h.srv.SetScreen("w5:p1", strings.Replace(fixture(t, "grok-trust.screen.txt"), "/Users/demo/Documents/demo", "/Users/demo/Documents/other", 1))
	res := h.say("yes")
	if got := h.sendKeysRequests(); len(got) != 0 {
		t.Errorf("pressed %v", got)
	}
	if !strings.Contains(res.Spoken, "pressed nothing") {
		t.Errorf("reply = %q", res.Spoken)
	}
	h.sup.replies.Wait()
	if said := strings.Join(h.pushTexts(), " | "); !strings.Contains(said, "the folder other") {
		t.Errorf("the new question was not read out: %q", said)
	}
	h.say("yes")
	if got := h.sendKeysRequests(); len(got) != 1 || got[0] != [2]string{"w5:p1", "y"} {
		t.Errorf("the next yes sent %v", got)
	}
}
