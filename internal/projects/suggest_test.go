package projects

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// suggest notes threads in the lead's turn and returns their ids.
func (r *rig) suggest(titles ...string) []string {
	r.Helper()
	r.works("l1")
	var ids []string
	for _, title := range titles {
		say := r.ok("l1", VerbSuggest, "", title, "line", "You get "+title+".", "brief", "Do "+title, "point", "Keep the names").Say
		ids = append(ids, strings.Fields(say)[0])
	}
	return ids
}

// works is a turn of an agent that Sheepdog did not begin.
func (r *rig) works(run string) {
	r.set(r.pane(run), func(a *AgentNow) {
		if a.State != herdr.StateWorking {
			a.State, a.Since = herdr.StateWorking, r.now
		}
	})
}

// card is a closed card with these threads.
func (r *rig) card(titles ...string) []string {
	r.Helper()
	ids := r.suggest(titles...)
	r.rest("l1")
	r.tick(0)
	if c := r.newest(); c == nil || c.Old {
		r.Fatalf("no card after the turn: %+v", c)
	}
	return ids
}

func (r *rig) newest() *CardView {
	r.Helper()
	if all := r.view().Suggestions; len(all) > 0 {
		return &all[len(all)-1]
	}
	return nil
}

func (r *rig) tap(items ...string) (View, error) {
	r.Helper()
	v, err := r.e.Act(r.Context(), "phone", r.id, Act{Verb: ActSuggestStart, N: r.newest().N, Items: items})
	r.e.wg.Wait()
	return v, err
}

func (r *rig) started(items ...string) {
	r.Helper()
	if _, err := r.tap(items...); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) item(id string) Suggestion {
	r.Helper()
	_, it := r.project().suggestion(id)
	if it == nil {
		r.Fatalf("no %s", id)
	}
	return *it
}

// Guards against a card that shows before the lead is done, that grows beyond
// three rows, and against the same work twice in it.
func TestCardOfATurn(t *testing.T) {
	r := newRig(t)
	r.thread("New header", "write", "true", "file", "header.html")
	r.suggest("Links")
	r.tick(10 * time.Minute)
	line := []string{"line", "You get it.", "brief", "Do it"}
	r.refused(CodeBadInput, "l1", VerbSuggest, "", "No line", "brief", "Do it")
	r.refused(CodeBadInput, "l1", VerbSuggest, "", "No brief", "line", "You get it.")
	r.refused(CodeBadInput, "l1", VerbSuggest, "", "Long", "line", strings.Repeat("x", MaxLine+1), "brief", "Do it")
	r.refused(CodeNotKind, "l1", VerbSuggest, "", "Other", append(line, "agent", "gemini")...)
	r.refused(CodeNoFiles, "l1", VerbSuggest, "", "Other", append(line, "write", "true")...)
	r.refused(CodeBadInput, "l1", VerbSuggest, "", "Other", append(line, "write", "true", "file", "../x")...)
	r.refused(CodeSuggested, "l1", VerbSuggest, "", " links ", line...)
	r.refused(CodeThreadOpen, "l1", VerbSuggest, "", "new HEADER", line...)
	r.refused(CodeWrongRole, "t1", VerbSuggest, "", "Mine", line...)
	r.ok("l1", VerbSuggest, "", "Pictures", append(line, "write", "true", "file", "pictures", "begin", "true")...)
	r.refused(CodeSameFiles, "l1", VerbSuggest, "", "Icons", append(line, "write", "true", "file", "pictures/icons")...)
	r.ok("l1", VerbSuggest, "", "Forms", line...)
	r.refused(CodeLimitSuggest, "l1", VerbSuggest, "", "Fourth", line...)
	r.tick(time.Minute)
	if v := r.view(); len(v.Suggestions) != 0 || len(r.project().Cards) != 1 {
		t.Fatalf("shown while the lead works: %+v", v.Suggestions)
	}
	r.rest("l1")
	r.tick(0)
	c := r.newest()
	if c == nil || len(c.Items) != 3 || c.N != 1 || c.Items[0].ID != "s1" || c.Items[0].Begin || !c.Items[1].Begin || c.Items[0].Line != "You get Links." {
		t.Fatalf("card %+v", c)
	}
	ev := r.project().Events
	if e := ev[len(ev)-1]; e.Kind != EventSuggested || e.Card != 1 || e.Run != "l1" || e.Say != "The lead suggests: Links; Pictures; Forms." {
		t.Errorf("event %+v", e)
	}
}

// Guards against a card that stays hidden when the turn ends in another way,
// and against one that is cut in two while the lead still works.
func TestWhenACardCloses(t *testing.T) {
	ends := map[string]func(r *rig){
		"stop": func(r *rig) { r.act(Act{Verb: ActStop}) },
		"error": func(r *rig) {
			r.rest("l1")
			r.set(r.pane("l1"), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopServerError} })
		},
		"gone": func(r *rig) {
			pane := r.pane("l1")
			r.tick(0)
			r.mu.Lock()
			delete(r.agents, pane)
			r.mu.Unlock()
			r.tick(0)
			r.tick(goneWait)
		},
		"fresh lead": func(r *rig) { r.rest("l1"); r.act(Act{Verb: ActLead, Target: HowFresh}) },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.suggest("Links")
			r.mu.Lock()
			r.now = r.now.Add(time.Second)
			r.mu.Unlock()
			end(r)
			r.tick(time.Second)
			if c := r.newest(); c == nil || c.Old != (name == "fresh lead") {
				t.Errorf("card %+v", c)
			}
		})
	}
	t.Run("not by an old look", func(t *testing.T) {
		r := newRig(t)
		at := r.e.look(r.project()) // it rests
		r.tick(time.Second)
		r.suggest("Links")
		r.e.observe(r.id, at, r.e.all[r.id].looks)
		r.suggest("Pictures")
		if p := r.project(); len(p.Cards) != 1 || p.Cards[0].Closed != nil {
			t.Errorf("cards %+v", p.Cards)
		}
	})
	t.Run("not by a restart in the turn", func(t *testing.T) {
		r := newRig(t)
		r.suggest("Links")
		r.restart()
		r.tick(time.Minute)
		r.suggest("Pictures")
		if p := r.project(); len(p.Cards) != 1 || p.Hold != "" {
			t.Errorf("cards %+v, hold %q", p.Cards, p.Hold)
		}
		r.rest("l1")
		r.tick(0)
		if c := r.newest(); c == nil || len(c.Items) != 2 {
			t.Errorf("card %+v", c)
		}
	})
}

// Guards against a thread that gets something else than what the owner read,
// and against one way to start that differs from the other.
func TestTapStartsWhatWasRead(t *testing.T) {
	r := newRig(t)
	flags := []string{"brief", "Point the links to their new pages.", "point", "Keep the names", "file", "about.html", "write", "true", "model", "sonnet"}
	r.works("l1")
	r.ok("l1", VerbSuggest, "", "Links", append([]string{"line", "No dead links."}, flags...)...)
	r.ok("l1", VerbSuggest, "", "Pictures", "line", "Small ones.", "brief", "Make them small.")
	r.ok("l1", VerbSuggest, "", "Forms", "line", "They work.", "brief", "Try each form.")
	r.rest("l1")
	r.tick(0)
	r.starts = nil
	r.started("s3", "s1", "s3")
	r.tick(0)
	p := r.project()
	if len(r.starts) != 2 || r.item("s1").Run != "t1" || r.item("s3").Run != "t2" || r.item("s2").Run != "" || r.item("s1").By != ByOwner {
		t.Fatalf("%d starts, items %+v", len(r.starts), p.Cards[0].Items)
	}
	it, run := r.item("s1"), p.run("t1")
	if !reflect.DeepEqual(it.Brief, *run.Brief) || run.Title != it.Title || run.Write != it.Write || run.Model != it.Model || run.Suggestion != "s1" || p.WakesAlone != 0 {
		t.Errorf("the thread has %+v %+v, the card %+v", run, run.Brief, it)
	}
	tapped, tapSpec := r.sent("t1"), r.starts[0]
	if tapSpec.Run != "t1" { // they start side by side
		tapSpec = r.starts[1]
	}

	other := newRig(t)
	other.starts = nil
	other.ok("l1", VerbStart, "", "Links", flags...)
	other.e.wg.Wait()
	other.tick(0)
	same := strings.NewReplacer(p.run("t1").Key, "KEY", r.id, "ID", filepath.Dir(r.dir), "DIR")
	otherSame := strings.NewReplacer(other.project().run("t1").Key, "KEY", other.id, "ID", filepath.Dir(other.dir), "DIR")
	commanded := other.sent("t1")
	if len(tapped) != 1 || len(commanded) != 1 || same.Replace(tapped[0]) != otherSame.Replace(commanded[0]) {
		t.Errorf("by a tap it gets\n%q\nby the lead\n%q", tapped, commanded)
	}
	a, b := same.Replace(fmt.Sprintf("%+v", tapSpec)), otherSame.Replace(fmt.Sprintf("%+v", other.starts[0]))
	if a != b {
		t.Errorf("by a tap it starts with\n%s\nby the lead\n%s", a, b)
	}
}

// Guards against two threads for one row: the same tap twice, two devices, and
// a tap against the lead's own start. All pass the first look, and only the
// write that finds the row without a thread may start it.
func TestOneStartForASuggestion(t *testing.T) {
	for _, lead := range []bool{false, true} {
		t.Run(fmt.Sprintf("lead=%v", lead), func(t *testing.T) {
			r := newRig(t)
			r.card("Links")
			if _, err := r.say("Yes, the links."); err != nil {
				t.Fatal(err)
			}
			r.starts = nil
			var both sync.WaitGroup
			both.Add(2)
			r.onReady = func() { both.Done(); both.Wait() }
			var wg sync.WaitGroup
			key := r.project().run("l1").Key
			for i := range 2 {
				wg.Go(func() {
					if lead && i == 0 {
						out, _ := r.e.Report(t.Context(), Command{ID: "s", Key: key, Verb: VerbStart, Text: "s1"})
						if !out.OK && out.Code != CodeStarted {
							t.Errorf("the lead got %+v", out)
						}
						return
					}
					if _, err := r.e.Act(t.Context(), fmt.Sprintf("phone%d", i), r.id, Act{Verb: ActSuggestStart, N: 1, Items: []string{"s1"}}); err != nil {
						t.Errorf("a tap = %v", err)
					}
				})
			}
			wg.Wait()
			r.e.wg.Wait()
			if p := r.project(); len(r.starts) != 1 || len(p.Runs) != 2 || r.item("s1").Run != "t1" || len(p.Starts) != 1 {
				t.Fatalf("%d starts, runs %+v", len(r.starts), p.Runs)
			}
		})
	}
}

// Guards against a start that failed and is shown as a thread, wakes the lead,
// or cannot be tried again.
func TestStartThatNeverBegan(t *testing.T) {
	r := newRig(t)
	r.card("Links", "Pictures")
	r.onStart = func(s StartSpec) error {
		if s.Run == "t1" {
			return errors.New("the terminal did not open")
		}
		return nil
	}
	r.started("s1", "s2")
	r.tick(WakeDelay)
	v := r.view()
	if len(v.Runs) != 1 || v.Runs[0].ID != "t2" || v.Runs[0].Suggestion != "s2" || v.Line != "1 working" || v.Waiting.Reports != 0 || len(r.sent("l1")) != 0 || len(r.notices) != 0 {
		t.Fatalf("runs %+v, line %q, %+v, notices %+v", v.Runs, v.Line, v.Waiting, r.notices)
	}
	it := r.newest().Items[0]
	if it.Run != "" || it.By != "" || it.Failed == nil || it.Failed.Code != CodeStartFailed || it.Failed.Why != "the terminal did not open." {
		t.Fatalf("row %+v", it)
	}
	if ev := r.project().Events; !slices.ContainsFunc(ev, func(e Event) bool { return e.Kind == EventUnstarted && e.Suggestion == "s1" && e.Run == "t1" }) {
		t.Errorf("events %+v", ev)
	}
	r.started("s1")
	r.tick(0)
	if it := r.item("s1"); it.Run != "t3" || it.Failed != nil || r.project().run("t3").Phase != PhaseWorking || r.view().Limits.Today != 3 {
		t.Errorf("tried again: %+v, %d starts", it, r.view().Limits.Today)
	}
	if out := r.ok("l1", VerbStatus, "", "").Say; strings.Contains(out, "t1 ") {
		t.Errorf("status names a thread that never was:\n%s", out)
	}
}

// Guards against a second thread, or a project that is held, after the daemon
// ended between the write and the start.
func TestRestartWhileASuggestionStarts(t *testing.T) {
	for _, by := range []string{ByOwner, ByLead} {
		t.Run(by, func(t *testing.T) {
			r := newRig(t)
			r.card("Links")
			if by == ByLead {
				if _, err := r.say("Yes."); err != nil {
					t.Fatal(err)
				}
			}
			var disk []byte
			r.onStart = func(StartSpec) error {
				disk, _ = os.ReadFile(r.e.path(r.id, recordFile))
				return errors.New("the daemon ended")
			}
			if by == ByLead {
				r.ok("l1", VerbStart, "", "s1")
				r.e.wg.Wait()
			} else {
				r.started("s1")
			}
			r.onStart = nil
			if err := os.WriteFile(r.e.path(r.id, recordFile), disk, 0o600); err != nil {
				t.Fatal(err)
			}
			r.restart()
			p := r.project()
			if it := r.item("s1"); it.Run != "" || it.Failed == nil || !p.run("t1").Void {
				t.Fatalf("row %+v, run %+v", it, p.run("t1"))
			}
			r.rest("l1")
			r.sent("l1")
			if by == ByOwner {
				r.tick(time.Hour)
				if p := r.project(); p.Hold != "" || len(p.Queue) != 0 || len(r.sent("l1")) != 0 {
					t.Fatalf("hold %q, queue %+v", p.Hold, p.Queue)
				}
				r.started("s1")
				if got := r.item("s1").Run; got != "t2" {
					t.Errorf("it runs as %q", got)
				}
				return
			}
			if p.Hold != HoldRestart || len(p.Queue) != 1 || p.Queue[0].Kind != ItemFailed {
				t.Fatalf("the lead said it runs: hold %q, queue %+v", p.Hold, p.Queue)
			}
			r.act(Act{Verb: ActContinue})
			r.tick(WakeDelay)
			got := r.sent("l1")
			if len(got) != 1 {
				t.Fatalf("woken with %q", got)
			}
			has(t, got[0], `> s1 "Links" did not start: Sheepdog stopped while it was starting.`)
			r.refused(CodeNotAnswered, "l1", VerbStart, "", "s1")
			r.refused(CodeSuggested, "l1", VerbStart, "", "Links", "brief", "Do it")
		})
	}
}

// Guards against a terminal of a thread that is hidden: with an agent in it, it
// is an ordinary thread that failed.
func TestSuggestedThreadThatLosesItsAgent(t *testing.T) {
	r := newRig(t)
	r.card("Links", "Pictures")
	r.onDeliver = func(Run, string) error { return ErrWait{WaitBusy} }
	r.started("s1", "s2")
	r.tick(0)
	pane := r.pane("t1")
	r.mu.Lock()
	delete(r.agents, pane)
	r.mu.Unlock()
	r.tick(0)
	r.tick(goneWait)
	if it := r.item("s1"); it.Run != "" || it.Failed == nil {
		t.Errorf("its agent ended before its task: %+v", it)
	}
	r.tick(BriefWait)
	if it, run := r.item("s2"), r.project().run("t2"); it.Run != "t2" || run.Phase != PhaseFailed || run.Void {
		t.Errorf("not ready in ten minutes: %+v, %s", it, run.Phase)
	}
}

// Guards against a lead that starts what it suggested without the owner: only
// their words after the card, which began this very turn, let it.
func TestWhoMayStartASuggestion(t *testing.T) {
	r := newRig(t)
	no := func(why string) {
		t.Helper()
		t.Log(why)
		r.refused(CodeNotAnswered, "l1", VerbStart, "", "s1")
	}
	say := func(text string) {
		t.Helper()
		if _, err := r.say(text); err != nil {
			t.Fatal(err)
		}
	}
	r.refused(CodeNoSuggestion, "l1", VerbStart, "", "s1")
	r.suggest("Links", "Pictures", "Forms")
	no("in the turn that wrote the card")
	say("Is the header done?") // held, before the owner could see the card
	r.rest("l1")
	r.heldGoes(r.pane("l1"))
	no("after words from before the card")
	r.rest("l1")
	r.tick(0)
	if c := r.newest(); c == nil || len(c.Items) != 3 {
		t.Fatalf("card %+v", c)
	}
	r.works("l1")
	no("in a turn that somebody began in its terminal")
	r.rest("l1")
	r.tick(0)
	r.thread("New header")
	r.ok("t1", VerbResult, "", found)
	r.rest("t1")
	r.tick(WakeDelay)
	if len(r.sent("l1")) != 1 {
		t.Fatal("not woken")
	}
	no("in a wake")
	r.rest("l1")
	r.tick(0)
	say("/clear")
	no("after a command")
	r.rest("l1")
	r.tick(0)

	say("Yes, the links.")
	r.tick(0)
	r.refused(CodeBadInput, "l1", VerbStart, "", "s1", "brief", "Another one")
	if got := r.ok("l1", VerbStart, "", "s1").Say; got != `s1 starts as t2 "Links". Its report comes to you by itself.` {
		t.Errorf("it says %q", got)
	}
	r.refused(CodeStarted, "l1", VerbStart, "", "s1")
	if it := r.item("s1"); it.By != ByLead || it.Told != "t2" {
		t.Errorf("row %+v", it)
	}
	r.rest("l1")
	r.tick(0)
	r.refused(CodeNotAnswered, "l1", VerbStart, "", "s2") // that turn is over

	r.works("l1")
	say("And the pictures.") // held, and the lead is faster than the next look
	r.rest("l1")
	r.heldGoes(r.pane("l1"))
	r.ok("l1", VerbStart, "", "s2")
	r.rest("l1")
	r.tick(0)
	if _, err := r.e.Say(t.Context(), DevVoice, r.id, Words{Text: "The forms too.", Heard: "the forms two"}); err != nil {
		t.Fatal(err)
	}
	r.e.wg.Wait()
	r.restart()
	r.refused(CodeNotAnswered, "l1", VerbStart, "", "s3") // in memory only
}

// Guards against the lead's first command that comes while Deliver still
// waits, and against a look in that time that takes the answer away.
func TestStartBeforeDeliverReturns(t *testing.T) {
	r := newRig(t)
	r.card("Links")
	r.onDeliver = func(run Run, _ string) error {
		if run.ID == "l1" {
			r.tick0()
			r.ok("l1", VerbSuggest, "", "Forms", "line", "They work.", "brief", "Try them.")
			r.ok("l1", VerbStart, "", "s1")
			r.tick0()
		}
		return nil
	}
	if _, err := r.say("Yes."); err != nil {
		t.Fatal(err)
	}
	r.e.wg.Wait()
	if p := r.project(); r.item("s1").Run != "t1" || len(p.Cards) != 2 || p.Cards[1].Closed != nil {
		t.Errorf("cards %+v", p.Cards)
	}
	r.onDeliver = nil
	r.refused(CodeThreadOpen, "l1", VerbStart, "", "Links", "brief", "Do it")
}

// Guards against a second message of the owner, right after their yes, that
// takes the yes away: herdr still lists the lead as at rest, and the host
// makes the message wait.
func TestTheYesOutlivesTheNextMessage(t *testing.T) {
	r := newRig(t)
	r.card("Links")
	rested := r.agents[r.pane("l1")].Since
	if _, err := r.say("Yes, the links."); err != nil {
		t.Fatal(err)
	}
	r.set(r.pane("l1"), func(a *AgentNow) { a.State, a.Since = herdr.StateIdle, rested })
	tried := 0
	r.onDeliver = func(Run, string) error { tried++; return ErrWait{WaitBusy} }
	if _, err := r.say("And keep the names."); err != nil {
		t.Fatal(err)
	}
	if tried != 1 || len(r.holds) != 1 {
		t.Fatalf("%d tries, held %q", tried, r.holds)
	}
	r.onDeliver = nil
	r.works("l1")
	r.ok("l1", VerbStart, "", "s1")
}

// heldLate is the lead's turn that words of the owner began: they were held,
// and are typed now. The host says so only after so many looks.
func (r *rig) heldLate(text string, looks int) {
	r.Helper()
	r.works("l1")
	if _, err := r.say(text); err != nil {
		r.Fatal(err)
	}
	r.rest("l1")
	r.heldGoesLate(r.pane("l1"), looks)
}

// Guards against a lead that is faster than herdr's answer, and hears that
// nobody said yes.
func TestStartBeforeTheHeldYesIsNoted(t *testing.T) {
	r := newRig(t)
	r.card("Links")
	r.heldLate("Yes, the links.", 3)
	r.ok("l1", VerbStart, "", "s1")
}

// Guards against the same haste that cuts the suggestions of one turn into two
// cards, the first of them old at once.
func TestOneCardBeforeTheHeldMessageIsNoted(t *testing.T) {
	r := newRig(t)
	r.heldLate("What is next?", 1)
	r.suggest("Pictures", "Forms")
	r.rest("l1")
	r.tick(0)
	if c := r.newest(); c == nil || len(c.Items) != 2 {
		t.Errorf("one turn, and the card is %+v", c)
	}
}

// tick0 is a look of the loop that waits for nothing it began.
func (r *rig) tick0() {
	p := r.project()
	r.e.observe(r.id, r.e.look(p), r.e.all[r.id].looks)
}

// Guards against suggested work that starts under its own title, without the
// owner or a second time.
func TestStartUnderTheTitleOfASuggestion(t *testing.T) {
	r := newRig(t)
	r.card("Links", "Pictures")
	brief := []string{"brief", "Do it"}
	r.refused(CodeSuggested, "l1", VerbStart, "", " LINKS ", brief...)
	r.started("s1")
	r.refused(CodeThreadOpen, "l1", VerbStart, "", "links", brief...)
	r.tick(0)
	r.ok("t1", VerbResult, "", found)
	r.refused(CodeThreadOpen, "l1", VerbStart, "", "links", brief...)
	r.rest("t1")
	r.act(Act{Verb: ActThreadClose, Target: "t1"})
	r.ok("l1", VerbStart, "", "links", brief...)
	r.tick(CardKept)
	r.ok("l1", VerbStart, "", "Pictures", brief...)
}

// Guards against a lead that does not know of a thread it will get a report
// from, or is told twice, and against a wake for it.
func TestLeadLearnsOfATap(t *testing.T) {
	r := newRig(t)
	r.card("Links", "Pictures", "Forms")
	r.started("s1", "s2")
	r.tick(time.Hour)
	if got := r.sent("l1"); len(got) != 0 {
		t.Fatalf("woken for a tap: %q", got)
	}
	const note = `The user started s1 as t1 "Links" and s2 as t2 "Pictures". Their reports come to you by themselves.`
	if _, err := r.say("/context"); err != nil {
		t.Fatal(err)
	}
	if got := r.sent("l1"); len(got) != 1 || got[0] != "/context" {
		t.Fatalf("a command became %q", got)
	}
	r.rest("l1")
	r.onDeliver = func(Run, string) error { return ErrWait{WaitTyping} }
	if _, err := r.say("How far are we?"); codeOf(err) != CodeTyping {
		t.Fatal(err)
	}
	r.onDeliver = nil
	if _, err := r.say("How far are we?"); err != nil {
		t.Fatal(err)
	}
	got := r.sent("l1")
	if len(got) != 1 || strings.Count(got[0], note) != 1 || !strings.HasPrefix(got[0], "How far are we?\n\n[sheepdog ") || !strings.HasSuffix(got[0], " status") {
		t.Fatalf("sent %q", got)
	}
	it := workerlog.ChatItem{Kind: workerlog.ChatUser, Text: got[0]}
	if r.project().ownWords(&it); it.Text != "How far are we?" || it.Kind != workerlog.ChatUser {
		t.Errorf("the chat shows %+v", it)
	}
	r.rest("l1")
	r.tick(0)
	r.started("s3")
	r.tick(0)
	r.ok("t1", VerbResult, "", found)
	r.tick(WakeDelay)
	got = r.sent("l1")
	if len(got) != 1 || strings.Contains(got[0], note) {
		t.Fatalf("sent %q", got)
	}
	has(t, got[0], "\nThe user started s3 as t3 \"Forms\". Its report comes to you by itself.\n")
	it = workerlog.ChatItem{Kind: workerlog.ChatUser, Text: got[0]}
	if r.project().ownWords(&it); it.Text != "Sheepdog gave the lead 1 result." {
		t.Errorf("the chat shows %+v", it)
	}
	has(t, r.ok("l1", VerbStatus, "", "").Say, "Suggested to the user:\n> s1 \"Links\", started by the user as t1\n")

	r.rest("l1")
	r.tick(0)
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error { // it was told, and then its agent ended before its task
		run := p.run("t3")
		run.Phase, run.Briefed = PhaseStarting, ""
		p.neverBegan(run, "Its agent ended before it got its task.", r.e.now())
		return nil
	})
	if _, err := r.say("And now?"); err != nil {
		t.Fatal(err)
	}
	has(t, r.sent("l1")[0], "\n\n[sheepdog "+r.id+" #", "] t3 did not begin after all. The user sees it and can start it again.\n")
}

// Guards against a Start that will be refused, or is grey for ever.
func TestWhatBlocksACard(t *testing.T) {
	r := newRig(t)
	r.works("l1")
	for i, files := range []string{"header.html", "about.html", "map.html"} {
		r.ok("l1", VerbSuggest, "", fmt.Sprintf("Part %d", i+1), "line", "You get it.", "brief", "Do it", "write", "true", "file", files)
	}
	r.rest("l1")
	r.tick(0)
	look := func(room int, say, blocked string) *CardView {
		t.Helper()
		c := r.newest()
		if c.Room != room || c.RoomSay != say || c.Blocked != blocked {
			t.Errorf("room %d %q, blocked %q, want %d %q %q", c.Room, c.RoomSay, c.Blocked, room, say, blocked)
		}
		return c
	}
	look(3, "", "")
	r.thread("New header", "write", "true", "file", "header.html")
	if c := look(2, "Only 2 more can run now.", ""); c.Items[0].Blocked != "New header works on the same files." || c.Items[1].Blocked != "" {
		t.Errorf("items %+v", c.Items)
	}
	r.started("s1") // a client that did not look
	if it := r.item("s1"); it.Run != "" || it.Failed != nil {
		t.Errorf("refused for now, and kept as %+v", it)
	}
	r.thread("Two")
	r.thread("Three")
	look(0, "", "3 threads are open, the most for this project.")
	r.act(Act{Verb: ActSettings, N: 5})
	look(2, "Only 2 more can run now.", "")
	full := r.create("Second")
	_ = r.e.change(full, 0, func(_ *entry, p *Project) error {
		for i := range MaxOpenThreads - 3 {
			p.Runs = append(p.Runs, Run{ID: fmt.Sprintf("t%d", i+50), Role: RoleThread, Phase: PhaseAsked})
		}
		return nil
	})
	look(0, "", "8 threads are open on this computer, the most for all projects.")
	r.act(Act{Verb: ActStop})
	look(0, "", "Continue first.")
	_ = r.e.change(full, 0, func(_ *entry, p *Project) error { p.Runs = p.Runs[:1]; return nil })
	r.act(Act{Verb: ActContinue})
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error {
		for len(p.Starts) < StartsPerDay {
			p.Starts = append(p.Starts, r.e.now())
		}
		return nil
	})
	look(0, "", "12 threads were started in 24 hours, the most for a project.")
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error { p.Starts = nil; return nil })
	r.windows = []cli.UsageWindow{{Left: 9}}
	r.tick(UsageKept) // what the earlier starts read is too old now
	r.started("s2")
	if c := r.newest(); c.Items[1].Run != "" || c.Items[1].Blocked != "Less than 10 % of the Claude Code subscription is left." {
		t.Errorf("without quota: %+v", c.Items[1])
	}
	r.tick(UsageKept)
	if c := r.newest(); c.Items[1].Blocked != "" {
		t.Errorf("a number of five minutes ago still says %q", c.Items[1].Blocked)
	}
	pane := r.pane("l1")
	r.mu.Lock()
	delete(r.agents, pane)
	r.mu.Unlock()
	look(0, "", "The lead is not running. Open it again first.")
	r.started("s3")
	if got := r.item("s3"); got.Run != "" || got.Failed != nil {
		t.Errorf("without a lead: %+v", got)
	}
}

// Guards against a start from a card the owner has passed, and against a tap
// that nobody with a paired device made.
func TestTapThatIsRefused(t *testing.T) {
	r := newRig(t)
	r.card("Links", "Pictures")
	r.starts = nil
	for name, c := range map[string]struct {
		dev   string
		n     int64
		items []string
		want  string
	}{
		"no device": {"", 1, []string{"s1"}, CodeProofRequired}, "the voice": {DevVoice, 1, []string{"s1"}, CodeProofRequired},
		"nothing": {"phone", 1, nil, CodeBadInput}, "four": {"phone", 1, []string{"s1", "s2", "s3", "s4"}, CodeBadInput},
		"no card": {"phone", 7, []string{"s1"}, CodeUnknownItem}, "not in it": {"phone", 1, []string{"s1", "s9"}, CodeUnknownItem},
	} {
		if _, err := r.e.Act(t.Context(), c.dev, r.id, Act{Verb: ActSuggestStart, N: c.n, Items: c.items}); codeOf(err) != c.want {
			t.Errorf("%s = %v, want %s", name, err, c.want)
		}
	}
	first := func(want string) {
		t.Helper()
		if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActSuggestStart, N: 1, Items: []string{"s1"}}); codeOf(err) != want {
			t.Errorf("= %v, want %s", err, want)
		}
	}
	r.suggest("Forms")
	if v := r.view(); len(v.Suggestions) != 1 || v.Suggestions[0].Old {
		t.Errorf("a card that is not done makes %+v", v.Suggestions)
	}
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActSuggestStart, N: 2, Items: []string{"s3"}}); codeOf(err) != CodeUnknownItem {
		t.Errorf("a card that is not done = %v", err)
	}
	r.rest("l1")
	r.tick(0)
	first(CodeCardOld)
	if _, err := r.say("The links."); err != nil {
		t.Fatal(err)
	}
	r.refused(CodeCardOld, "l1", VerbStart, "", "s1")
	r.rest("l1")
	r.tick(CardKept)
	if _, err := r.tap("s3"); codeOf(err) != CodeCardOld || !r.newest().Old {
		t.Errorf("after a day = %v", err)
	}
	r.card("Redirects")
	r.act(Act{Verb: ActLead, Target: HowFresh})
	if _, err := r.tap("s4"); codeOf(err) != CodeCardOld {
		t.Errorf("of an earlier lead = %v", err)
	}
	if len(r.starts) != 1 { // the fresh lead
		t.Errorf("%d starts", len(r.starts))
	}

	r.unstarted()
	if v := r.view(); v.Suggestions != nil {
		t.Errorf("not started, with cards: %+v", v.Suggestions)
	}
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActSuggestStart, N: 1, Items: []string{"s1"}}); codeOf(err) != CodeNotStarted {
		t.Errorf("not started = %v", err)
	}
}

// Guards against a lead from before this command that never learns of it, or
// hears of it with every message.
func TestOldLeadLearnsToSuggestOnce(t *testing.T) {
	r := newRig(t)
	if !r.project().run("l1").Suggest {
		t.Fatal("its first text had the command")
	}
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error { p.run("l1").Suggest = false; return nil })
	for i, want := range []int{1, 0, 0} {
		if i == 2 {
			r.restart()
		}
		if _, err := r.say("How far are we?"); err != nil {
			t.Fatal(err)
		}
		got := r.sent("l1")
		if len(got) != 1 || strings.Count(got[0], `suggest "title" --line`) != want {
			t.Errorf("message %d is %q", i+1, got)
		}
		r.rest("l1")
		r.tick(0)
	}
}

// Guards against a list that says something else than the samples the clients
// are built with, for each row of the table in the design.
func TestStatesAreTheSamples(t *testing.T) {
	now := time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC)
	at := func(clock string) time.Time {
		d, err := time.Parse(time.RFC3339, "2027-01-02T"+clock+"Z")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	type world struct {
		*Project
		h    *fakeHost
		lead *AgentNow
	}
	add := func(w world, id, title, phase, question string) *Run {
		w.Runs = append(w.Runs, Run{ID: id, Role: RoleThread, Kind: KindClaude, Title: title, Phase: phase, Pane: "p-" + id, Started: at("10:10:00")})
		w.h.agents["p-"+id] = &AgentNow{Kind: KindClaude, State: herdr.StateWorking, Since: at("10:20:00"), Question: question}
		return &w.Runs[len(w.Runs)-1]
	}
	result := func(r *Run, clock string) { r.Result = &Result{At: at(clock), Text: found} }
	until := func(w world, clock string) { u := at(clock); w.Hold, w.HoldUntil = HoldQuota, &u }
	unsent := func(w world) { w.lead.Held, w.lead.HeldStays = "held-1", true }
	report := func(w world) { w.queue("l1", ItemSilent, "t9", "x", now) }
	failed := func(w world, id, title, kind string) {
		add(w, id, title, map[string]string{EventFailed: PhaseFailed, EventSilent: PhaseSilent}[kind], "")
		w.event(kind, id, "x", at("10:40:00"))
	}
	card := func(w world) {
		closed := at("10:57:00")
		w.Cards = []Card{{N: 1, At: closed, Closed: &closed, Lead: "l1", Items: []Suggestion{{ID: "s1", Title: "A"}, {ID: "s2", Title: "B"}}}}
	}
	make := map[string]func(w world){
		"a question of a thread": func(w world) {
			add(w, "t1", "New header", PhaseWorking, "act-1")
			add(w, "t2", "Links", PhaseWorking, "")
			add(w, "t3", "Forms", PhaseStarting, "")
		},
		"a question of the lead": func(w world) { w.lead.Question = "act-1" },
		"a question and a decision": func(w world) {
			add(w, "t1", "New header", PhaseWorking, "act-1")
			add(w, "t2", "Links", PhaseWorking, "")
			w.Decisions = []Decision{{N: 1, At: at("10:50:00"), Text: "Keep the blog?", Options: []string{"Keep", "Drop"}}}
		},
		"stopped, and a message was not sent":       func(w world) { w.Hold = HoldStopped; unsent(w) },
		"the lead is gone after a restart":          func(w world) { w.Hold = HoldRestart; report(w); delete(w.h.agents, "w3:p2") },
		"a restart":                                 func(w world) { w.Hold = HoldRestart; add(w, "t1", "Links", PhaseWorking, "") },
		"the limit is over":                         func(w world) { until(w, "10:30:00") },
		"a usage limit, no time known":              func(w world) { w.Hold = HoldQuota },
		"a usage limit, and a message was not sent": func(w world) { until(w, "14:10:00"); unsent(w) },
		"a message was not sent":                    func(w world) { add(w, "t1", "Links", PhaseWorking, ""); unsent(w) },
		"a message may be lost":                     func(w world) { w.hold(HoldUnsure, sayUnsure, at("10:58:00")) },
		"woken often enough":                        func(w world) { w.WakesAlone = WakesAlone; report(w) },
		"threads work": func(w world) {
			add(w, "t1", "Links", PhaseWorking, "")
			add(w, "t2", "Forms", PhaseStarting, "")
			add(w, "t3", "Icons", PhaseAsked, "")
			result(add(w, "t4", "Theme", PhaseReturned, ""), "10:30:00")
		},
		"a thread failed while another works": func(w world) {
			failed(w, "t1", "New header", EventFailed)
			add(w, "t2", "Links", PhaseWorking, "")
		},
		"the lead starts": func(w world) { w.Runs[0].Phase = PhaseStarting },
		"the lead works":  func(w world) { w.lead.State = herdr.StateWorking },
		"threads wait, and the lead rests": func(w world) {
			add(w, "t1", "Links", PhaseBlocked, "")
			result(add(w, "t2", "Theme", PhaseReturned, ""), "10:30:00")
		},
		"not started": func(w world) {
			w.Goal, w.Words, w.Events, w.Runs[0].Pane, w.Runs[0].Phase = "", nil, nil, "", PhaseStarting
			w.ReadyAt = nil
		},
		"stopped":                    func(w world) { w.Hold = HoldStopped },
		"at the usage limit for now": func(w world) { until(w, "14:10:00") },
		"woken too often in an hour": func(w world) {
			report(w)
			for range WakesPerHour {
				w.Wakes = append(w.Wakes, at("10:20:00"))
			}
		},
		"a thread went quiet": func(w world) { failed(w, "t1", "New header", EventSilent) },
		"a thread failed":     func(w world) { failed(w, "t1", "New header", EventFailed) },
		"two threads failed": func(w world) {
			failed(w, "t1", "New header", EventFailed)
			failed(w, "t2", "Links", EventSilent)
		},
		"ready with new results": func(w world) { result(add(w, "t1", "Theme", PhaseReturned, ""), "10:30:00") },
		"ready with suggestions": card,
		"ready with new results and suggestions": func(w world) {
			result(add(w, "t1", "Theme", PhaseReturned, ""), "10:30:00")
			card(w)
		},
		"ready":    func(world) {},
		"archived": func(w world) { w.Archived = true },
	}
	var cases []stateCase
	sample(t, "states.json", &cases)
	if len(cases) != len(make) {
		t.Errorf("%d samples, %d ways to make them", len(cases), len(make))
	}
	for _, c := range cases {
		ready := at("10:59:00")
		p := &Project{V: RecordVersion, ID: "p3k9", Name: "Garden site", Folder: "/Users/me/garden", Goal: "Move it.", Created: at("09:00:00"), AtOnce: AtOnce, ReadyAt: &ready,
			Words: []Message{{N: 1, At: at("10:00:00"), Text: "Move it."}},
			Runs:  []Run{{ID: "l1", Role: RoleLead, Kind: KindClaude, Phase: PhaseReady, Started: at("09:00:00"), Pane: "w3:p2"}}}
		lead := &AgentNow{Kind: KindClaude, State: herdr.StateIdle, Since: at("10:58:00")}
		h := &fakeHost{now: now, agents: map[string]*AgentNow{"w3:p2": lead}}
		e, err := New(Options{Dir: t.TempDir(), Host: h, Now: h.clock, Zone: time.UTC})
		if err != nil {
			t.Fatal(err)
		}
		fn := make[c.Name]
		if fn == nil {
			t.Errorf("nothing makes %q", c.Name)
			continue
		}
		fn(world{p, h, lead})
		if len(p.Words) > 0 && p.Hold != HoldUnsure {
			p.event(EventNote, "", "You added a note.", at("10:58:00"))
		}
		p.tidy(now)
		e.all[p.ID] = newEntry(p)
		v, _ := e.View(p.ID)
		a, _ := json.Marshal(v.Head)
		b, _ := json.Marshal(c.Head)
		if !bytes.Equal(a, b) {
			t.Errorf("%s comes out as\n%s, want\n%s", c.Name, a, b)
		}
	}
}

// Guards against "Stopped by you" for what the owner did not do.
func TestEndedByOfAThread(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	by := func(want string) {
		t.Helper()
		v := r.view()
		ev := v.Events[len(v.Events)-1]
		if v.Runs[0].EndedBy != want || ev.By != strings.ReplaceAll(want, ByLead, "l1") {
			t.Errorf("%s by %q, the event says %q, want %q", v.Runs[0].Status, v.Runs[0].EndedBy, ev.By, want)
		}
	}
	goOn := func() {
		t.Helper()
		r.ok("l1", VerbTell, id, "Go on.")
		r.tick(0)
		by("")
	}
	r.ok("l1", VerbStop, id, "")
	by(ByLead)
	goOn()
	r.act(Act{Verb: ActThreadStop, Target: id})
	by(ByOwner)
	goOn()
	r.act(Act{Verb: ActStop})
	by(ByOwner)
	r.act(Act{Verb: ActContinue})
	goOn()
	r.rest(id)
	r.set(r.pane(id), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopAborted} })
	r.tick(0)
	by("")
	r.ok("l1", VerbClose, id, "")
	by(ByLead)
}

// Guards against a record that grows without end, or that an older Sheepdog
// cannot read any more.
func TestCardsInTheRecord(t *testing.T) {
	r := newRig(t)
	for i := range MaxCards + 1 {
		r.card(fmt.Sprintf("Part %d", i+1))
	}
	p := r.onDisk()
	if len(p.Cards) != MaxCards || p.Cards[0].N != 2 || p.Last.Suggestion != MaxCards+1 || p.V != 1 {
		t.Fatalf("%d cards, the first is %d, last %+v", len(p.Cards), p.Cards[0].N, p.Last)
	}
	r.started("s6")
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error { p.Cards = nil; return nil }) // the older one dropped what it does not know
	r.restart()
	r.tick(0)
	if p := r.project(); p.run("t1") == nil || p.run("t1").Void || len(r.view().Suggestions) != 0 {
		t.Errorf("without its cards: %+v", p.Runs)
	}
}
