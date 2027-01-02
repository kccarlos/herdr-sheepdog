package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// gapFactory is a factory without a project that runs gap when it is asked
// whose pane this is: the window asks just after it read the agent's row, and
// before it waits for the pane's lock.
type gapFactory struct {
	*fakeFactory
	gap func()
}

func (f gapFactory) Pane(string) (factory.Pane, bool) { f.gap(); return factory.Pane{}, false }

// listHerdr runs gap when it is asked for the list of agents.
type listHerdr struct {
	*herdr.Client
	gap func()
}

func (h listHerdr) ListAgents(ctx context.Context) ([]herdr.AgentInfo, error) {
	agents, err := h.Client.ListAgents(ctx)
	h.gap()
	return agents, err
}

// readHerdr runs gap when a screen was read: one with its colours, when colours.
type readHerdr struct {
	*herdr.Client
	gap     func()
	colours bool
}

func (h readHerdr) Read(ctx context.Context, pane string, source herdr.ReadSource, lines int) (herdr.ReadResult, error) {
	read, err := h.Client.Read(ctx, pane, source, lines)
	if !h.colours {
		h.gap()
	}
	return read, err
}

func (h readHerdr) ReadANSI(ctx context.Context, pane string, source herdr.ReadSource, lines int) (herdr.ReadResult, error) {
	read, err := h.Client.ReadANSI(ctx, pane, source, lines)
	h.gap()
	return read, err
}

// Text and keys are for the agent that was in the pane when the send began.
// Catches each sender that types by pane id after a wait (the pane's lock, a
// look at the screen, a question to herdr) in which that agent left and another
// one came.
func TestNothingIsTypedToAnAgentThatCameMeanwhile(t *testing.T) {
	const pane = projectPane
	ctx := context.Background()
	onLock := func(h *harness, gap func()) { h.sup.cfg.Factory = gapFactory{fakeFactory: &fakeFactory{}, gap: gap} }
	onList := func(h *harness, gap func()) { h.sup.herdr = listHerdr{Client: h.client, gap: gap} }
	onRead := func(h *harness, gap func()) { h.sup.herdr = readHerdr{Client: h.client, gap: gap} }
	window := func(h *harness) error { _, err := h.sup.WindowPrompt(ctx, pane, "run the tests"); return err }
	voice := func(h *harness) error { _, err := brainHost{h.sup}.Prompt(ctx, pane, "run the tests"); return err }
	keys := func(h *harness) error { _, err := h.sup.WindowKeys(ctx, pane, []string{"enter"}); return err }
	interrupt := func(h *harness) error { _, err := h.sup.UserInterrupt(ctx, pane); return err }
	deliver := func(h *harness) error {
		run := projectRun
		row, _ := h.store.Get(pane)
		run.FirstSeen = row.FirstSeen
		return h.deliver(run, oneReport, false)
	}
	for _, c := range []struct {
		name  string
		state herdr.State
		when  func(h *harness, gap func())
		send  func(h *harness) error
		keys  int // that went to the agent they were for
	}{
		{"the window's text, waiting for the lock", herdr.StateIdle, onLock, window, 0},
		{"the window's text, reading the screen", herdr.StateIdle, onRead, window, 0},
		{"the window's keys, waiting for the lock", herdr.StateIdle, onLock, keys, 0},
		{"an instruction by voice, reading the screen", herdr.StateIdle, onRead, voice, 0},
		{"a project's delivery, reading the screen", herdr.StateIdle, onRead, deliver, 0},
		{"an interrupt, asking herdr", herdr.StateWorking, onList, interrupt, 0},
		{"the second Ctrl-C of an interrupt", herdr.StateWorking, onRead, interrupt, 1},
		{"Stop, asking herdr", herdr.StateWorking, func(h *harness, gap func()) {
			if err := voice(h); err != nil {
				h.t.Fatal(err)
			}
			onList(h, gap)
		}, func(h *harness) error { _, err := h.sup.Stop(ctx, "stop"); return err }, 0},
	} {
		for _, comes := range []bool{true, false} {
			name := c.name + ": it left"
			if comes {
				name = c.name + ": another one came"
			}
			t.Run(name, func(t *testing.T) {
				h := ready(newHarness(t))
				if c.state == herdr.StateWorking {
					h.srv.SetScreen(pane, claudeWorkingScreen)
					h.transition(pane, herdr.StateIdle, herdr.StateWorking)
				}
				happened := false
				c.when(h, func() {
					if happened {
						return
					}
					happened = true
					h.sup.HandleTransition(ctx, herdr.Transition{PaneID: pane, Closed: true, At: h.clock.Now()})
					if comes {
						h.addAgent(pane, "garden", "claude", c.state)
						h.clock.Advance(time.Minute)
					}
				})
				typed := len(h.promptRequests())
				err := c.send(h)
				if !happened {
					t.Fatal("the agent did not change: the send never waited")
				}
				if text, pressed := h.promptRequests()[typed:], h.sendKeysRequests(); len(text) != 0 || len(pressed) != c.keys {
					t.Errorf("typed %v and pressed %v to an agent they were not for (error %v)", text, pressed, err)
				}
			})
		}
	}
}
