package supervisor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

func TestPlanStepsFollowTheAgentsState(t *testing.T) {
	secret := "hunter2-not-a-real-secret"
	recorded, err := os.ReadFile("../workerlog/testdata/claudeplan/main.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(recorded), "\n")
	h := newBrainHarness(t, braintest.NewModel(), withWorkerLog(t.TempDir()), func(c *Config) { c.Redactor = redact.New(secret) })
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	path := filepath.Join(t.TempDir(), "record.jsonl")
	write := func(n int) {
		t.Helper()
		text := strings.ReplaceAll(strings.Join(lines[:n], ""), "Update the docs", `Use `+secret+`\n in the docs`)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	be := func(st herdr.State) {
		t.Helper()
		if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
			a.SessionSource, a.SessionKind, a.SessionValue, a.State = "herdr:claude", herdr.SessionKindPath, path, st
		}); err != nil {
			t.Fatal(err)
		}
	}
	plan := func(now string) []workerlog.PlanStep {
		return []workerlog.PlanStep{{Text: "Read the webhook code", State: now}, {Text: "Write the tests", State: "open"}, {Text: "Use " + redact.Mask + " in the docs", State: "open"}}
	}
	write(9) // the first of three begun
	for _, c := range []struct {
		state   herdr.State
		want    []workerlog.PlanStep
		stopped bool
	}{
		{herdr.StateWorking, plan("now"), false},
		{herdr.StateBlocked, nil, false},
		{herdr.StateDone, plan("open"), true},
		{herdr.StateIdle, plan("open"), true},
		{herdr.StateUnknown, nil, false},
	} {
		be(c.state)
		if got, stopped := h.sup.PlanSteps("w5:p1"); !reflect.DeepEqual(got, c.want) || stopped != c.stopped {
			t.Errorf("%s: %+v, stopped %v", c.state, got, stopped)
		}
	}
	be(herdr.StateWorking)
	write(26) // every step done
	if got, _ := h.sup.PlanSteps("w5:p1"); got != nil {
		t.Errorf("all done: %+v", got)
	}
	if got, _ := h.sup.PlanSteps("w9:p9"); got != nil {
		t.Errorf("no such agent: %+v", got)
	}
}
