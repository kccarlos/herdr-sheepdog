package supervisor

import (
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// PlanSteps is the plan that the agent in paneID wrote for itself, for the
// user's own screens, its secrets masked and each step on one line. stopped is
// set when it rests with steps still open. There are none when the agent keeps
// no plan that can be read, when the plan is older than the user's last
// message or all done, and while the agent waits for an answer: it neither
// works then nor has it stopped. No model gets the steps and none is logged.
func (s *Supervisor) PlanSteps(paneID string) (steps []workerlog.PlanStep, stopped bool) {
	row, _, ok := s.windowAgent(paneID, false)
	if !ok || hc.IsRemote(paneID) || s.cfg.WorkerLog == nil {
		return nil, false
	}
	switch row.State {
	case herdr.StateWorking:
	case herdr.StateDone, herdr.StateIdle:
		stopped = true
	default:
		return nil, false
	}
	steps, err := s.cfg.WorkerLog.Plan(paneID, workerSessionWithRoots(row, workerlog.ProcessRoots{}))
	if err != nil {
		return nil, false // the journal says why (worker.session_missing)
	}
	open := false
	for i := range steps {
		steps[i].Text = strings.Join(strings.Fields(s.cfg.Redactor.String(steps[i].Text)), " ")
		open = open || steps[i].State != workerlog.StepDone
		if stopped && steps[i].State == workerlog.StepNow {
			steps[i].State = workerlog.StepOpen
		}
	}
	if !open {
		return nil, false
	}
	return steps, stopped
}
