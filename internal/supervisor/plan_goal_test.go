package supervisor_test

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

// The orchestrator, and so the voice, knows a project started from an assistant's
// plan by the plan's whole title, not by the frame around the plan.
func TestPlanProjectIsNamedByItsTitle(t *testing.T) {
	const title = "Dark mode for every screen of the notes app"
	goal := plans.Plan{ID: "pln-1", Draft: plans.Draft{Title: title, Text: "Add it.", DoneWhen: []string{"it is dark"}}}.Goal()
	fac := inject.NewFactory(nil)
	fac.SetProject(inject.FactoryProject{ProjectHead: factory.ProjectHead{ID: "proj-1a2b3c4d", Folder: "/work/notes", Goal: goal, State: "running"}})
	m := braintest.NewModel()
	e := newPR4Env(t, m, fac)
	board, errText, _ := e.sayTool(m, "how is notes?", braintest.FC(brain.ToolReadScreen, map[string]any{"agent": "the notes factory"}))
	calls := m.Calls()
	if errText != "" || len(calls) == 0 {
		t.Fatalf("read_screen = %q, %d model calls", errText, len(calls))
	}
	for where, text := range map[string]string{"state": calls[0].State(), "board": board} {
		if !strings.Contains(text, title) || strings.Contains(text, "The owner") || strings.Contains(text, "Plan title") {
			t.Errorf("%s should have the title without the frame:\n%s", where, text)
		}
	}
}
