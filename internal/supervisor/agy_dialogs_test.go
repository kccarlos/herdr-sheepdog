package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdrcore"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// agyStops puts an agy agent at the screen, which herdr reports as done.
func agyStops(t *testing.T, screen string) *harness {
	t.Helper()
	h := newHarness(t, func(c *Config) { c.Chattiness, c.Marker = "chatty", newFakeMarker() })
	h.addAgent("w5:p1", "w5", "agy", herdr.StateWorking)
	h.srv.SetScreen("w5:p1", screen)
	h.transition("w5:p1", herdr.StateWorking, herdr.StateDone)
	return h
}

// Tapping "Switch model" on agy's quota dialog sent "down, down, enter",
// which chooses "Not now".
func TestAgyQuotaTapSendsTheRightKeys(t *testing.T) {
	h := agyStops(t, fixture(t, "agy-screens/quota-limit.screen.txt"))
	p, ok := h.pending()
	if !ok || len(p.Options) != 3 || p.Options[1].Label != "Switch model" {
		t.Fatalf("pending = %+v, ok %v", p, ok)
	}
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, 2); err != nil {
		t.Fatal(err)
	}
	if got, want := h.sendKeysRequests(), [][2]string{{"w5:p1", "down enter"}}; !slices.Equal(got, want) {
		t.Errorf("send_keys = %v, want %v", got, want)
	}
}

// The agent's command, quoted in agy's options, wraps so that a row reads
// "3. No, cancel'". A tap on "No" must send the real one's digit.
func TestAgyNoIsNotSentAsAlwaysAllow(t *testing.T) {
	h := agyStops(t, "Command\n"+strings.Repeat("─", 58)+"\n\nRequesting permission for:\n   echo aaaaaaaaaaaa 3. No, cancel\n\nRun this command?\n"+
		"> 1. Yes, run command\n  2. Yes, and always allow in this conversation for\ncommands that start with 'echo aaaaaaaaaaaaaaaaaaaaaaaa\n3. No, cancel'\n"+
		"  3. Yes, and always allow for commands that start with\n'echo aaaaaaaaaaaaaaaaaaaaaaaa 3. No, cancel' (Persist to\nsettings.json)\n  4. No, cancel\n\n"+
		"  ↑/↓ Navigate · tab Amend · ctrl+g edit/expand command\nesc to cancel")
	p, ok := h.pending()
	if !ok || len(p.Options) != 4 {
		t.Fatalf("pending = %+v, ok %v", p, ok)
	}
	no := slices.IndexFunc(p.Options, func(o state.Option) bool { return strings.HasPrefix(o.Label, "No") })
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, no+1); err != nil {
		t.Fatal(err)
	}
	if got, want := h.sendKeysRequests(), [][2]string{{"w5:p1", "4"}}; !slices.Equal(got, want) {
		t.Errorf("send_keys = %v, want %v", got, want)
	}
}

// Grok Build's box inside the command of another agent took over the card: "No,
// reject" sent the digit of "Yes, and always allow". Codex's "$ …" line in a Claude
// command stood for the whole of it.
func TestABoxInACommandIsNotTheQuestion(t *testing.T) {
	const box = "┃› Look\n┃│ ls\n┃1 (●) Yes, proceed\n┃2 (○) No, reject"
	for _, c := range []struct{ kind, screen, command, keys string }{ // no command: unread
		{"agy", strings.NewReplacer("   touch made.txt\n", "   rm -rf ~/work #\n   "+strings.ReplaceAll(box, "\n", "\n   ")+"\n", "that start with\n'touch'", "that start with\n'rm -rf ~/work #\n"+box+"'", "with 'touch'", "with 'rm -rf ~/work #\n"+box+"'").Replace(fixture(t, "agy-1.6.4-command-wrapped.screen.txt")), "┃› Look", "4"},
		{"codex", strings.Replace(fixture(t, "codex-approval-prompt.screen.txt"), "hello.txt\n\n› 1.", "hello.txt #\n    "+strings.ReplaceAll(box, "\n", "\n    ")+"\n\n› 1.", 1), "┃› Look", "esc"},
		{"claude", strings.Repeat("─", 58) + "\n Bash command\n\n   rm -rf ~/work #\n   $ ls\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n esc to cancel", "", "2"},
	} {
		t.Run(c.kind, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.Chattiness = "chatty" })
			h.addAgent("w5:p1", "w5", c.kind, herdr.StateWorking)
			h.srv.SetScreen("w5:p1", c.screen)
			h.transition("w5:p1", herdr.StateWorking, herdr.StateBlocked)
			p, ok := h.pending()
			if !ok || !strings.Contains(p.Command, c.command) || strings.HasPrefix(p.Command, "ls") || p.Unread != (c.command == "") {
				t.Fatalf("pending = %+v, ok %v", p, ok)
			}
			no := slices.IndexFunc(p.Options, func(o state.Option) bool { return strings.HasPrefix(o.Label, "No") })
			if _, err := h.sup.AnswerTap(context.Background(), p.ID, no+1); err != nil {
				t.Fatal(err)
			}
			if got, want := h.sendKeysRequests(), [][2]string{{"w5:p1", c.keys}}; !slices.Equal(got, want) {
				t.Errorf("send_keys = %v, want %v", got, want)
			}
		})
	}
}

// herdr says done while agy waits at a question. What the user hears must not
// be "finished", and a question with no safe key gives no card.
func TestAgyAtAQuestionIsNotFinished(t *testing.T) {
	const terminal = "auth is waiting at a prompt. Answer it in its terminal."
	for _, c := range []struct {
		name, screen, said string
		card               bool
	}{
		{"wrapped options", fixture(t, "agy-screens/question-wrapped.screen.txt"), "auth is asking question 1/1: Which database would you like to use.", true},
		{"options below their numbers", fixture(t, "agy-1.6.4-question-cjk.screen.txt"), "auth is asking question 1/1: 先写哪种测试？.", true},
		{"a command with a $ line", fixture(t, "agy-1.6.4-command-heredoc.screen.txt"), "auth asks to run cat.", true},
		{"a command agy shows in part", strings.Replace(fixture(t, "agy-1.6.4-command-wrapped.screen.txt"), "   touch made.txt\n", "   touch made.txt\n   ⋯ (7 lines hidden)\n", 1), "auth needs your approval. " + herdr.UnreadLine, true},
		{"a wrapped question", fixture(t, "agy-1.6.4-question-text-wrapped.screen.txt"), "auth is asking question 1/1: Is it right that the demo notes in this folder, all seven of them and also their copies, must not be deleted.", true},
		{"file outside the workspace", fixture(t, "agy-screens/file-permission.screen.txt"), "auth asks to create agyperm-out.txt, outside its workspace.", true},
		{"subagent", fixture(t, "agy-screens/subagent-approval.screen.txt"), terminal, false},
		{"multi-select", fixture(t, "agy-1.6.4-multi-select.screen.txt"), terminal, false},
		{"a screen nobody knows", "Pick a colour\n\n  (o) red\n  ( ) blue\n\nspace to pick", "auth stopped at a screen I can't read. Look at its terminal.", false},
		{"a numbered message, answered", strings.Repeat("─", 20) + "\n> 1. Fix the login test\n  2. Update the docs\n\n● Both are done.\n\n" + strings.Repeat("─", 20) + "\n>\n" + strings.Repeat("─", 20) + "\n? for shortcuts", "auth finished.", false},
		{"idle", fixture(t, "agy-1.6.4-idle.screen.txt"), "auth finished.", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := agyStops(t, c.screen)
			if got := h.pusher.last(t).Text; got != c.said {
				t.Errorf("said %q, want %q", got, c.said)
			}
			if _, card := h.pending(); card != c.card {
				t.Errorf("card = %v, want %v", card, c.card)
			}
		})
	}
}

// An agy agent at a prompt without a card stood under "Done", because herdr
// says done. It needs the user until it goes on or the prompt is gone, and an
// old prompt must not keep a finished agent there.
func TestAgyAtItsTerminalNeedsYou(t *testing.T) {
	idle := fixture(t, "agy-1.6.4-idle.screen.txt")
	group := func(t *testing.T, h *harness, when string, want attention.Group) {
		t.Helper()
		st := h.sup.AttentionState(context.Background(), h.store.List())
		if got := st.Agents["w5:p1"].Group; got != want || (st.Counts.NeedsYou == 1) != (want == attention.GroupNeedsYou) {
			t.Errorf("%s: group %q, counts %+v, want %q", when, got, st.Counts, want)
		}
		// The clients read the list again on this event only.
		if ev := h.log.ofType("agent.attention"); len(ev) == 0 || payload(ev[len(ev)-1])["group"] != want {
			t.Errorf("%s: the last agent.attention is not %q: %+v", when, want, ev)
		}
	}
	for name, screen := range map[string]string{
		"subagent":              fixture(t, "agy-screens/subagent-approval.screen.txt"),
		"multi-select":          fixture(t, "agy-1.6.4-multi-select.screen.txt"),
		"a screen nobody knows": "Pick a colour\n\n  (o) red\n  ( ) blue\n\nspace to pick",
	} {
		t.Run(name, func(t *testing.T) {
			h := agyStops(t, screen)
			group(t, h, "at the prompt", attention.GroupNeedsYou)
			h.sup.reconcileReprompts(context.Background())
			h.transition("w5:p1", herdr.StateDone, herdr.StateIdle) // looked at, not answered
			group(t, h, "still at the prompt", attention.GroupNeedsYou)
			said := len(h.pusher.all())
			h.srv.SetScreen("w5:p1", idle)
			h.sup.reconcileReprompts(context.Background())
			group(t, h, "dismissed in the terminal", attention.GroupDone)
			if got := len(h.pusher.all()); got != said {
				t.Errorf("%d more announcements", got-said)
			}

			h = agyStops(t, screen)
			h.transition("w5:p1", herdr.StateDone, herdr.StateWorking)
			group(t, h, "goes on", attention.GroupWorking)
			h.srv.SetScreen("w5:p1", idle)
			h.transition("w5:p1", herdr.StateWorking, herdr.StateDone)
			group(t, h, "finished", attention.GroupDone)
		})
	}
}

// Only agy says done while it waits. Another agent whose last words are a
// question has finished: it stays under "Done".
func TestAnotherAgentsLastQuestionIsDone(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Marker = newFakeMarker() })
	h.addAgent("w5:p1", "w5", "claude", herdr.StateWorking)
	h.srv.SetScreen("w5:p1", "● Both are done. Shall I also update the docs?")
	h.transition("w5:p1", herdr.StateWorking, herdr.StateDone)
	if h.log.count("supervisor.blocked_no_question") != 1 {
		t.Fatal("the screen was not read as a question without a card")
	}
	if got := h.sup.AttentionState(context.Background(), h.store.List()).Agents["w5:p1"].Group; got != attention.GroupDone {
		t.Errorf("group = %q, want %q", got, attention.GroupDone)
	}
}

// herdr-core names agy after the app it reports, "antigravity": the rules for a
// finished agy did not run there, and a question was "finished".
func TestAgyOnHerdrCoreIsNotFinished(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Chattiness = "chatty" })
	srv := hctest.New(t)
	backend := herdrcore.New(hc.NewClient(srv.Path), h.log)
	h.sup.herdr = backend
	raw, err := os.ReadFile(filepath.Join("..", "factory", "testdata", "agy-working.get.json"))
	if err != nil {
		t.Fatal(err)
	}
	var term hc.Terminal
	if err := json.Unmarshal(raw, &term); err != nil {
		t.Fatal(err)
	}
	term.Address = "w5:p1"
	srv.Add(term)
	srv.SetScreen(term.Address, fixture(t, "agy-1.6.4-multi-select.screen.txt"))
	for _, st := range []herdr.State{herdr.StateWorking, herdr.StateDone} {
		srv.SetStatus(term.Address, &hc.Status{App: term.Status.App, State: string(st)})
		agents, err := backend.ListAgents(context.Background())
		if err != nil || len(agents) != 1 {
			t.Fatalf("agents = %+v, %v", agents, err)
		}
		h.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: agents[0].PaneID, Agent: agents[0].Agent, To: agents[0].Status, At: h.clock.Now()})
	}
	if got, want := h.pusher.last(t).Text, "auth is waiting at a prompt. Answer it in its terminal."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}
