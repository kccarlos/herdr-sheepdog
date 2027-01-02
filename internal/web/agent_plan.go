package web

import (
	"net/http"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// An agent's own list of steps (dev/reference/ws-contract.md "An agent's
// plan", feature agent-plan).

const (
	planText     = 120 // letters of AgentPlan.Text
	planStepText = 500 // letters of a step on the agent's page
	planSteps    = 100
)

// AgentPlan is the step an agent is at, on an agent of /api/state.
type AgentPlan struct {
	Step  int    `json:"step"` // done + 1, never over Total
	Total int    `json:"total"`
	Text  string `json:"text"`
}

// States of an AgentPlanFull and of an AgentPlanStep.
const (
	PlanLive    = "live"
	PlanStopped = "stopped"
	PlanNone    = "none"

	StepDone = "done"
	StepNow  = "now"
	StepOpen = "open"
)

// AgentPlanFull is the body of GET /api/agents/{pane_id}/plan.
type AgentPlanFull struct {
	State string          `json:"state"`
	Steps []AgentPlanStep `json:"steps"`
}

// AgentPlanStep is one step, in the agent's own words.
type AgentPlanStep struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

// PlanSource is the half of Supervisor that reads the agents' plans.
type PlanSource interface {
	PlanSteps(paneID string) (steps []workerlog.PlanStep, stopped bool)
}

// agentPlan is a working agent's "plan" in /api/state, nil for none.
func (s *Server) agentPlan(a state.Agent) *AgentPlan {
	src, ok := s.deps.Supervisor.(PlanSource)
	if !ok || a.State != herdr.StateWorking || s.shellShut(a.PaneID) {
		return nil
	}
	steps, stopped := src.PlanSteps(a.PaneID)
	if len(steps) == 0 || stopped {
		return nil
	}
	return planLine(steps)
}

// planLine is the line for a plan with a step that is not done: the first one
// the agent is at, else the first open one.
func planLine(steps []workerlog.PlanStep) *AgentPlan {
	line := AgentPlan{Step: 1, Total: len(steps)}
	now := false
	for _, st := range steps {
		switch {
		case st.State == workerlog.StepDone:
			line.Step++
		case line.Text == "", st.State == workerlog.StepNow && !now:
			line.Text = st.Text
			now = st.State == workerlog.StepNow
		}
	}
	line.Step = min(line.Step, line.Total)
	line.Text = cutPlan(line.Text, planText)
	return &line
}

// cutPlan is text with at most n letters, "…" the last of them when it is cut.
func cutPlan(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return text
}

// handleAgentPlan is GET /api/agents/{pane_id}/plan: all steps, for the
// agent's page. Like its messages they are neither logged nor kept.
func (s *Server) handleAgentPlan(w http.ResponseWriter, r *http.Request) {
	src, ok := s.deps.Supervisor.(PlanSource)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	pane := r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return
	}
	full := AgentPlanFull{State: PlanNone, Steps: []AgentPlanStep{}}
	steps, stopped := src.PlanSteps(pane)
	switch {
	case stopped && len(steps) <= planSteps: // the page counts a stopped one
		full.State = PlanStopped
	case stopped, len(steps) == 0:
		steps = nil
	default:
		full.State = PlanLive
	}
	for _, st := range steps[:min(len(steps), planSteps)] {
		full.Steps = append(full.Steps, AgentPlanStep{Text: cutPlan(st.Text, planStepText), State: st.State})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, full)
}
