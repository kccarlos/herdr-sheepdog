package supervisor

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

const studioPane = "studio~t1"

// studioAsks has two agents on the computer studio, one with a question,
// and then loses the connection to studio.
func studioAsks(t *testing.T) (*harness, state.PendingAction) {
	t.Helper()
	h := newHarness(t)
	h.addAgent(studioPane, "shop", "codex", herdr.StateWorking)
	h.addAgent("studio~t2", "shop", "claude", herdr.StateWorking)
	h.block(studioPane, "codex-approval-prompt.screen.txt")
	q, has := h.pending()
	if !has {
		t.Fatal("no question")
	}
	lost := &herdr.UnreachableError{Computer: "studio"}
	h.sup.herdr = &interceptHerdr{
		Herdr:      h.client,
		onPrompt:   func(context.Context, string, string) (herdr.AgentInfo, error) { return herdr.AgentInfo{}, lost },
		onSendKeys: func(context.Context, string, ...string) error { return lost },
		onRead: func(context.Context, string, herdr.ReadSource, int) (herdr.ReadResult, error) {
			return herdr.ReadResult{}, lost
		},
	}
	return h, q
}

func (h *harness) computer(unreachable bool) []string {
	before := len(h.pushTexts())
	h.sup.HandleTransition(context.Background(), herdr.Transition{Computer: "studio", Unreachable: unreachable, At: h.clock.Now()})
	return h.pushTexts()[before:]
}

func TestLostComputerIsSaidOnceAndItsQuestionStays(t *testing.T) {
	h, q := studioAsks(t)
	h.addAgent("w5:p1", "auth", "codex", herdr.StateIdle)
	if got := h.computer(true); !reflect.DeepEqual(got, []string{"I can't reach studio right now."}) {
		t.Errorf("said %q", got)
	}
	for _, a := range h.store.List() {
		if a.Unreachable != (a.Computer == "studio") {
			t.Errorf("%s: computer %q, unreachable %v", a.PaneID, a.Computer, a.Unreachable)
		}
	}
	if r := h.roster(); strings.Count(r, "on studio can't be reached right now") != 2 {
		t.Errorf("briefing = %q", r)
	}
	const refused = "I can't reach studio right now, so nothing was sent."
	if res, err := h.sup.AnswerTap(context.Background(), q.ID, 1); !errors.Is(err, ErrNotSent) || res.Spoken != refused {
		t.Errorf("tap = %q, %v", res.Spoken, err)
	}
	if res := h.say("yes"); res.Spoken != refused {
		t.Errorf("voice answer = %q", res.Spoken)
	}
	if res := h.send("studio~t2", "run the tests"); res.Spoken != refused {
		t.Errorf("instruction = %q", res.Spoken)
	}
	if now, has := h.store.Question(q.ID); !has || now.ID != q.ID {
		t.Error("the question was dropped")
	}

	h.sup.herdr = h.client
	if got := h.computer(false); !reflect.DeepEqual(got, []string{"studio is back. Still waiting for your answer: Codex on studio."}) {
		t.Errorf("on the return said %q", got)
	}
	if a, _ := h.store.Get(studioPane); a.Unreachable {
		t.Error("still marked unreachable")
	}
}

func TestComputerIsBackWithNothingWaiting(t *testing.T) {
	h, _ := studioAsks(t)
	h.computer(true)
	h.sup.herdr = h.client
	h.srv.SetScreen(studioPane, "> \n") // answered over there meanwhile
	if got := h.computer(false); len(got) != 0 {
		t.Errorf("said %q, want nothing", got)
	}
}

func TestLostComputerWithoutAgentsIsNotNews(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "codex", herdr.StateIdle)
	if got := h.computer(true); len(got) != 0 {
		t.Errorf("said %q, want nothing", got)
	}
}

// "Tell Codex to run the tests" went to the agent on studio whose hidden
// alias was codex, not to the one here that is called Codex (review of
// #1190). The daemon and the voice look names up in the same way.
func TestNameIsNeverGuessedAcrossComputers(t *testing.T) {
	row := func(pane, alias, spoken, title string) state.Agent {
		return state.Agent{PaneID: pane, Computer: hc.Computer(pane), Alias: alias, Spoken: spoken, Title: title}
	}
	hidden := row("studio~t1", "codex", "Codex on studio", "")
	one, two := row("t1", "shop-claude", "shop Claude 1", "README"), row("t2", "shop-claude-2", "shop Claude 2", "Cart")
	for _, c := range []struct {
		why, name, want string
		rows            []state.Agent
	}{
		{"the spoken name wins over a hidden alias", "Codex", "t1", []state.Agent{hidden, row("t1", "shop-codex", "Codex", "")}},
		{"the one elsewhere by its full name", "codex on studio", "studio~t1", []state.Agent{row("t1", "shop-codex", "Codex", ""), hidden}},
		{"an alias from the roster", "shop-claude", "t1", []state.Agent{one, two, row("studio~t1", "studio-shop-claude", "Claude on studio", "")}},
		{"an alias from the roster, elsewhere", "studio-claude", "studio~t1", []state.Agent{one, two, row("studio~t1", "studio-claude", "Claude on studio", "")}},
		{"the same title on both", "readme", "", []state.Agent{one, row("studio~t1", "studio-codex", "Codex on studio", "README")}},
		{"an alias there, a title here", "readme", "", []state.Agent{one, row("studio~t1", "readme", "readme on studio", "")}},
		{"a part of names on both", "claude", "", []state.Agent{row("t1", "auth", "the big Claude", ""), row("studio~t1", "studio-claude", "Claude on studio", "")}},
		{"a part of names on two others", "claude", "", []state.Agent{row("box~t1", "box-claude", "Claude on box", ""), row("studio~t1", "studio-claude", "Claude on studio", "")}},
		{"one computer: the alias first, as before", "claude", "t1", []state.Agent{row("t1", "claude", "shop Claude", ""), row("t2", "docs-claude", "Claude", "")}},
		{"one computer: a part of one alias, as before", "auth", "t1", []state.Agent{row("t1", "auth-codex", "Codex", ""), row("t2", "web-claude", "the auth Claude", "")}},
	} {
		if got, ok := findAlias(c.rows, c.name); got.PaneID != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q = %q, %v, want %q", c.why, c.name, got.PaneID, ok, c.want)
		}
	}
}

func TestToolsAndVoiceTakeTheAgentHere(t *testing.T) {
	h := newHarness(t)
	h.addAgent("studio~t1", "", "claude", herdr.StateIdle)
	h.addAgent("t1", "shop", "claude", herdr.StateIdle)
	if err := h.store.SetAlias("studio~t1", "claude"); err != nil {
		t.Fatal(err)
	}
	for name, pane := range map[string]string{"Claude": "t1", "Claude on studio": "studio~t1"} {
		if got, ok := (brainHost{h.sup}).Resolve(name); !ok || got.PaneID != pane {
			t.Errorf("Resolve(%s) = %q, %v, want %s", name, got.PaneID, ok, pane)
		}
	}
	if said, _, ok := h.sup.AgentNow("Claude"); !ok || said != "Claude" {
		t.Errorf("AgentNow(Claude) = %q, %v", said, ok)
	}
}
