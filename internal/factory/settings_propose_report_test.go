package factory

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
)

// proposeVia sends what a run's terminal sends: verb "setting", args {name, value, why}.
func proposeVia(r *askRig, token string, args map[string]string) error {
	raw, _ := json.Marshal(args)
	return r.eng.Report(token, "setting", raw)
}

// TestSettingProposeFromCommandLineSavesOnlyAfterOwnerYes (PR 6): a coordinator
// opens the same read-back card the app's Change opens, and nothing is saved
// until the owner's Save with proof. The 2026-12-08 bug was an owner's answer
// that changed nothing; so the Save is checked to change it. A second proposal
// for the same setting replaces the first. The coordinator cannot answer it.
func TestSettingProposeFromCommandLineSavesOnlyAfterOwnerYes(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	if err := proposeVia(r, r.coordTok, map[string]string{"name": "max_running", "value": "3", "why": "the repo is small"}); err != nil {
		t.Fatalf("coordinator propose: %v", err)
	}
	st := r.state()
	if st.Settings.MaxRunning == 3 || len(st.Asks) != 1 {
		t.Fatalf("after propose: max_running=%d asks=%+v, want unchanged and one card", st.Settings.MaxRunning, st.Asks)
	}
	first := st.Asks[0]
	was := fmt.Sprint(st.Settings.MaxRunning)
	if first.Kind != flow.KindRule || !first.Gated || first.Status != flow.AskStatusOpen || first.Recommend != flow.RuleOptionSave ||
		first.Set == nil || *first.Set != (flow.SettingChange{Name: "max_running", Value: "3", Was: was}) ||
		first.Question != flow.RuleQuestion(*first.Set) {
		t.Fatalf("card = %+v, want the app's read-back ask for max_running 3", first)
	}
	lines := readRawLogLines(t, r.paths.Log(r.id))
	var in struct{ Name, Why string }
	l := lines[len(lines)-1]
	raw, _ := json.Marshal(l.Input)
	if _ = json.Unmarshal(raw, &in); l.By != "coordinator" || in.Why != "the repo is small" || in.Name != "max_running" {
		t.Fatalf("log line = %+v, want by=coordinator with the name and the why", l)
	}

	// The coordinator cannot save its own proposal.
	if err := r.eng.Report(r.coordTok, "answer", json.RawMessage(fmt.Sprintf(`{"ask":%q,"option":"Save"}`, first.ID))); err == nil {
		t.Fatal("coordinator answered a setting card")
	}
	if r.state().Settings.MaxRunning == 3 {
		t.Fatal("the coordinator's answer saved the setting")
	}

	// A second proposal for the same setting replaces the first card.
	if err := proposeVia(r, r.coordTok, map[string]string{"name": "max_running", "value": "4", "why": "more room"}); err != nil {
		t.Fatalf("second propose: %v", err)
	}
	st = r.state()
	if len(st.Asks) != 2 || st.Asks[0].Status != flow.AskStatusCancelled || st.Asks[1].Status != flow.AskStatusOpen || st.Asks[1].Set.Value != "4" {
		t.Fatalf("asks after a second proposal = %+v, want the first cancelled and the second open", st.Asks)
	}

	// The owner's Save, with proof, changes the setting.
	prf, err := r.eng.MintProof(st.Asks[1].ID, flow.RuleOptionSave, ProofInputTap, "dev-browser-1")
	if err != nil || r.eng.Answer(st.Asks[1].ID, flow.RuleOptionSave, prf) != nil {
		t.Fatalf("owner Save: mint=%v", err)
	}
	if got := r.state().Settings.MaxRunning; got != 4 {
		t.Fatalf("max_running after the owner's Save = %d, want 4", got)
	}
}

// TestSettingProposeWhoAndRefusals (PR 6): only the coordinator and the owner's
// own terminal propose; a worker, a reviewer and an unknown token are refused;
// the coordinator gets the same refusals as ProposeSetting; nothing is opened.
func TestSettingProposeWhoAndRefusals(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	revAddr, err := startRun(r.ctx, r.client, world.RunSpec{Name: "rev-t1-1", Cwd: r.worktree, Argv: []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	r.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[0].Review = &flow.ReviewRun{RunID: revAddr, RunTokenHash: tokenHash("tok-reviewer"), Round: 1, Head: r.commits[0], Code: "code1"}
	})
	good := map[string]string{"name": "max_running", "value": "3", "why": "x"}
	for _, tc := range []struct{ who, tok, want string }{
		{"worker", r.workTok, "kind_not_allowed"},
		{"reviewer", "tok-reviewer", "kind_not_allowed"},
		{"unknown token", "tok-nobody", "invalid_token"},
	} {
		if err := proposeVia(r, tc.tok, good); refusalCode(err) != tc.want {
			t.Errorf("%s propose = %v, want %s", tc.who, err, tc.want)
		}
	}
	for _, tc := range []struct{ name, value, want string }{
		{"review_rounds", "2", "unchanged"},
		{"review_rounds", "0", "out_of_range"},
		{"no_such_setting", "1", "unknown_setting"},
	} {
		if err := proposeVia(r, r.coordTok, map[string]string{"name": tc.name, "value": tc.value, "why": "x"}); refusalCode(err) != tc.want {
			t.Errorf("coordinator propose %s=%s = %v, want %s", tc.name, tc.value, err, tc.want)
		}
	}
	if len(r.state().Asks) != 0 {
		t.Fatalf("refused proposals opened asks: %+v", r.state().Asks)
	}

	// The owner's terminal has no run token and names the project; it opens the same card.
	// Like start and stop it reaches its own method; a report without a token stays refused.
	raw := json.RawMessage(`{"name":"max_running","value":"3","why":"x"}`)
	if err := r.eng.ProposeSettingFromTerminal("no-such-project", raw); refusalCode(err) != "not_found" {
		t.Errorf("owner CLI unknown project = %v, want not_found", err)
	}
	if err := r.eng.ProposeSettingFromTerminal("", raw); refusalCode(err) != "not_found" {
		t.Errorf("no token and no project = %v, want not_found", err)
	}
	if err := proposeVia(r, "", good); refusalCode(err) != "invalid_token" {
		t.Errorf("report without a token = %v, want invalid_token", err)
	}
	for _, why := range []string{"", "  "} {
		if err := proposeVia(r, r.coordTok, map[string]string{"name": "max_running", "value": "3", "why": why}); refusalCode(err) != "why_missing" {
			t.Errorf("propose with why %q = %v, want why_missing", why, err)
		}
	}
	if len(r.state().Asks) != 0 {
		t.Fatalf("refused proposals opened asks: %+v", r.state().Asks)
	}
	was := r.state().Settings.MaxRunning
	if err := r.eng.ProposeSettingFromTerminal(r.id, raw); err != nil {
		t.Fatalf("owner CLI propose: %v", err)
	}
	if asks := r.state().Asks; len(asks) != 1 || asks[0].Set == nil || asks[0].Status != flow.AskStatusOpen || r.state().Settings.MaxRunning != was {
		t.Fatalf("owner CLI asks = %+v, want one open setting card and nothing saved", asks)
	}
	lines := readRawLogLines(t, r.paths.Log(r.id))
	if l := lines[len(lines)-1]; l.By != "terminal" || !strings.Contains(l.Why, "(terminal: x)") || logKind(l) != "asked_you" {
		t.Errorf("terminal's log line = %+v (%s), want by=terminal, the why and asked_you: a run that drops its token looks the same", l, logKind(l))
	}
}

// TestAskKindRuleByCoordinatorRefusedNamesNewCommand (PR 6): a rule card the
// coordinator opens itself carries no setting, so an owner's answer changed
// nothing (2026-12-08). It is refused, and the refusal names the command.
func TestAskKindRuleByCoordinatorRefusedNamesNewCommand(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	err := r.eng.Report(r.coordTok, "ask", json.RawMessage(`{"kind":"rule","question":"Tasks at once 5?","options":["Yes","No"],"recommend":"Yes"}`))
	if err == nil || !strings.Contains(err.Error(), "settings propose") {
		t.Fatalf("coordinator ask --kind rule = %v, want a refusal naming `settings propose`", err)
	}
	if len(r.state().Asks) != 0 {
		t.Fatalf("refused rule ask opened a card: %+v", r.state().Asks)
	}
}

// TestSettingProposeRefusesWhatTheCardCannotShow (review 6-a): a read-back cut
// at the card's limit would let the owner save a value they never saw. Nothing
// opens, from any door, and an open card for the setting stays.
func TestSettingProposeRefusesWhatTheCardCannotShow(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	long := strings.Repeat("claude/opus/high, ", 18) + "claude/sonnet/low"
	if err := proposeVia(r, r.coordTok, map[string]string{"name": "models.worker", "value": "claude/sonnet/low", "why": "x"}); err != nil {
		t.Fatal(err)
	}
	for who, err := range map[string]error{
		"coordinator": proposeVia(r, r.coordTok, map[string]string{"name": "models.worker", "value": long, "why": "x"}),
		"app":         func() error { _, err := r.eng.ProposeSetting(r.id, "models.worker", long, "dev-browser-1"); return err }(),
	} {
		if refusalCode(err) != "out_of_range" || !strings.Contains(err.Error(), "Worker models") || !strings.Contains(err.Error(), "card") {
			t.Errorf("%s: too long = %v, want out_of_range naming Worker models and the card", who, err)
		}
	}
	if asks := r.state().Asks; len(asks) != 1 || asks[0].Status != flow.AskStatusOpen || asks[0].Set.Value != "claude/sonnet/low" {
		t.Fatalf("asks = %+v, want only the first card, still open", asks)
	}
}

// TestSettingProposeSameAgainKeepsTheCard (review 6-a): the same proposal again
// opens no new card and sends no new push, so a looping coordinator cannot
// take the card from under the owner's finger.
func TestSettingProposeSameAgainKeepsTheCard(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	same := map[string]string{"name": "max_running", "value": "3", "why": "x"}
	if err := proposeVia(r, r.coordTok, same); err != nil {
		t.Fatal(err)
	}
	if err := proposeVia(r, r.coordTok, same); refusalCode(err) != "unchanged" || !strings.Contains(err.Error(), "waiting") {
		t.Errorf("same proposal again = %v, want unchanged and that it is waiting", err)
	}
	if asks := r.state().Asks; len(asks) != 1 || asks[0].Status != flow.AskStatusOpen {
		t.Fatalf("asks = %+v, want the one open card", asks)
	}
	// Once answered, it can be proposed again.
	prf, err := r.eng.MintProof(r.state().Asks[0].ID, flow.RuleOptionKeep, ProofInputTap, "dev-browser-1")
	if err != nil || r.eng.Answer(r.state().Asks[0].ID, flow.RuleOptionKeep, prf) != nil {
		t.Fatalf("Keep current: mint=%v", err)
	}
	if err := proposeVia(r, r.coordTok, same); err != nil {
		t.Errorf("proposal after the answer = %v, want a new card", err)
	}
}
