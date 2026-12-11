package factory

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestFirstPlanCancelsStartCard: the coordinator's Start card is a gate ask
// with no task (greeting.md). An owner who says start in the terminal or by
// voice never taps it, so the first plan must close it: cancelled (A4), never
// answered, logged with its text. A task's gate ask and other kinds stay open.
func TestFirstPlanCancelsStartCard(t *testing.T) {
	t.Parallel()
	w := newRestartWorld(t, "Close the start card")
	w.pass() // J7 starts the coordinator
	const startQ, againQ = "Start with this plan? Add demo.go.", "Start now? Add demo.go first."
	for _, body := range []string{
		`{"kind":"gate","question":"` + startQ + `","options":["Start","Not yet"],"recommend":"Start"}`,
		`{"kind":"gate","task":"T1","question":"Approve the T1 design?","options":["Yes","No"],"recommend":"Yes"}`,
		`{"kind":"release","question":"Tag v1.0.0 when it is done?","options":["Yes","Hold"],"recommend":"Yes"}`,
		`{"kind":"gate","question":"` + againQ + `","options":["Start","Not yet"],"recommend":"Start"}`, // a restarted coordinator greets again
	} {
		if err := w.eng.Report(w.coordTok, "ask", json.RawMessage(body)); err != nil {
			t.Fatalf("ask %s: %v", body, err)
		}
	}
	asks := w.state().Asks
	if len(asks) != 4 {
		t.Fatalf("asks = %+v, want 4", asks)
	}
	startID, againID := asks[0].ID, asks[3].ID
	prf, err := w.eng.MintProof(startID, "Start", ProofInputTap, "dev-phone-1")
	if err != nil {
		t.Fatalf("MintProof: %v", err)
	}
	if err := w.eng.Report(w.coordTok, "plan apply", json.RawMessage(`{"tasks":[]}`)); refusalCode(err) != "plan_invalid" {
		t.Fatalf("empty plan = %v, want plan_invalid", err)
	}
	if got := w.state().Asks[0].Status; got != flow.AskStatusOpen {
		t.Fatalf("start ask after a refused plan = %q, want open", got)
	}
	sub := w.eng.Changes()
	w.applyPlan()

	st := w.state()
	if a := st.Asks[0]; a.Status != flow.AskStatusCancelled || a.Answer != "" || a.AnsweredBy != "" || a.ProofID != "" || !a.AnsweredAt.IsZero() {
		t.Fatalf("start ask after the first plan = %+v, want cancelled and unanswered", a)
	}
	if a := st.Asks[3]; a.Status != flow.AskStatusCancelled || a.Answer != "" {
		t.Fatalf("second start ask after the first plan = %+v, want cancelled and unanswered", a)
	}
	for _, a := range st.Asks[1:3] {
		if a.Status != flow.AskStatusOpen {
			t.Fatalf("ask %s (%s, task %q) = %q, want open", a.ID, a.Kind, a.Task, a.Status)
		}
	}
	if changes := drainChanges(sub); !hasCancelChangeForAsk(changes, startID, "") || !hasCancelChangeForAsk(changes, againID, "") {
		t.Fatalf("cancel changes = %+v, want one for %s and one for %s", changes, startID, againID)
	}
	if plan := logRules(t, w.paths.Log(w.id), "plan apply"); len(plan) != 1 || !strings.Contains(plan[0].Why, startID+": "+startQ) || !strings.Contains(plan[0].Why, againID+": "+againQ) {
		t.Fatalf("plan apply log lines = %+v, want 1 naming %s and %s with their questions", plan, startID, againID)
	}
	if err := w.eng.Answer(startID, "Start", prf); refusalCode(err) != flow.RefuseClosed {
		t.Fatalf("Answer after the plan = %v, want %s", err, flow.RefuseClosed)
	}
}

// TestFailedPlanSaveKeepsStartCard: the cancel is saved with the plan, so a
// plan that cannot be saved leaves the Start card open and sends no cancel;
// otherwise the owner's card would vanish with no plan behind it.
func TestFailedPlanSaveKeepsStartCard(t *testing.T) {
	t.Parallel()
	w := newRestartWorld(t, "Keep the start card")
	w.pass() // J7 starts the coordinator
	if err := w.eng.Report(w.coordTok, "ask", json.RawMessage(`{"kind":"gate","question":"Start?","options":["Start","Not yet"],"recommend":"Start"}`)); err != nil {
		t.Fatalf("ask: %v", err)
	}
	sub := w.eng.Changes()
	w.eng.writeState = func(path string, s flow.State) error { // only the save that carries the plan fails
		if len(s.Tasks) > 0 {
			return errors.New("state write failed")
		}
		return SaveState(path, s)
	}
	body := `{"tasks":[{"id":"T1","estimate_lines":50,"title":"feat: demo change","brief":"Add demo.go.",` + testScopeJSON + `,"outcomes":[{"text":"demo exists","proved_by":"manual: demo.go"}]}]}`
	if err := w.eng.Report(w.coordTok, "plan apply", json.RawMessage(body)); err == nil {
		t.Fatal("plan apply succeeded with a failing save")
	}
	if changes := drainChanges(sub); len(changes) != 0 {
		t.Fatalf("changes after a failed plan = %+v, want none", changes)
	}
	if st := w.state(); len(st.Tasks) != 0 || st.Asks[0].Status != flow.AskStatusOpen {
		t.Fatalf("after a failed plan: tasks %+v, ask %+v; want no tasks and the card open", st.Tasks, st.Asks[0])
	}
}
