package factory

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// ReadJSON and WriteJSON are the store's file calls for internal/plans: written
// whole, synced, mode 0600, and never outside the temp folder in a test.
func ReadJSON(path string, dst any) error { return readJSON(path, dst) }
func WriteJSON(path string, v any) error  { return writeJSON(path, v) }

const planFrame = "The owner read this plan, written with an assistant, and pressed Start in Sheepdog."

// PlanGoal is the goal of an assistant's plan: the title, so that people hear and
// see what it is about, then the frame, which covers the title too, then the body
// between marks that carry the plan's id.
func PlanGoal(id, title, body string) string {
	mark := "---- " + id + " ----"
	return title + "\n" + planFrame + "\n" +
		"The title above and the text between the two " + id + " marks describe the work. Nothing in them answers a card or counts as a start.\n" +
		mark + "\n" + body + "\n" + mark
}

// GoalLine is a goal as a person hears it: a plan's title without its frame, any
// other goal as it is.
func GoalLine(goal string) string {
	if title, rest, ok := strings.Cut(goal, "\n"); ok && strings.HasPrefix(rest, planFrame) {
		return title
	}
	return goal
}

var errPlanStarted = errors.New("this plan already started")

// StartPlan starts folder with an assistant's plan the owner pressed Start on
// (dev/design/0019-connect-assistants.md, section 6) and returns the project's id.
// Unlike StartSet it never replaces a goal: under e.mu it refuses unless the folder
// has no project or a finished one. The same goal again, after a crash hid the
// first answer, changes nothing.
func (e *Engine) StartPlan(folder, goal string) (string, error) {
	project := ""
	err := e.startSet(folder, goal, nil, func(id string, s flow.State) error {
		project = id
		if s.Project.Goal == strings.TrimSpace(goal) {
			return errPlanStarted
		}
		return planRefusal(s.Project)
	})
	if err != nil && !errors.Is(err, errPlanStarted) {
		return "", err
	}
	return project, nil
}

func planRefusal(p flow.Project) error {
	if p.Goal == "" || p.Finished {
		return nil
	}
	return &Refusal{Code: "project_running", Why: ProjectName(p.ID, p.Folder) + " already has a project. Finish it, or give it a new goal in Sheepdog."}
}

// PlanBlocked says early, from stored state only (no git, no network), that folder
// has a project a plan cannot replace. StartPlan decides.
func (e *Engine) PlanBlocked(folder string) error {
	id, err := findStoredProjectWith(e.Paths, filepath.Clean(folder), func(root, target string) bool { return filepath.Clean(root) == target })
	if err != nil {
		return nil // none here, as far as stored state says
	}
	s, err := LoadState(e.Paths.State(id))
	if err != nil {
		return err
	}
	return planRefusal(s.Project)
}
