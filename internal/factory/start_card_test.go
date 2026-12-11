package factory

import (
	"encoding/json"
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
	const startQ = "Start with this plan? Add demo.go."
	for _, body := range []string{
		`{"kind":"gate","question":"` + startQ + `","options":["Start","Not yet"],"recommend":"Start"}`,
		`{"kind":"gate","task":"T1","question":"Approve the T1 design?","options":["Yes","No"],"recommend":"Yes"}`,
		`{"kind":"release","question":"Tag v1.0.0 when it is done?","options":["Yes","Hold"],"recommend":"Yes"}`,
	} {
		if err := w.eng.Report(w.coordTok, "ask", json.RawMessage(body)); err != nil {
			t.Fatalf("ask %s: %v", body, err)
		}
	}
	asks := w.state().Asks
	if len(asks) != 3 {
		t.Fatalf("asks = %+v, want 3", asks)
	}
	startID := asks[0].ID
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
	for _, a := range st.Asks[1:] {
		if a.Status != flow.AskStatusOpen {
			t.Fatalf("ask %s (%s, task %q) = %q, want open", a.ID, a.Kind, a.Task, a.Status)
		}
	}
	if !hasCancelChangeForAsk(drainChanges(sub), startID, "") {
		t.Fatalf("no cancel change for %s", startID)
	}
	var logged []LogLine
	for _, l := range logRules(t, w.paths.Log(w.id), "A4") {
		if strings.Contains(l.Decision, startID) && strings.Contains(l.Why, startQ) {
			logged = append(logged, l)
		}
	}
	if len(logged) != 1 {
		t.Fatalf("A4 log lines for %s with its question = %+v, want 1", startID, logged)
	}
	if err := w.eng.Answer(startID, "Start", prf); refusalCode(err) != flow.RefuseClosed {
		t.Fatalf("Answer after the plan = %v, want %s", err, flow.RefuseClosed)
	}
}
