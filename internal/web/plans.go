package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// The plans assistants proposed (dev/reference/ws-contract.md "Plans"). The log
// gets ids and codes only: never a plan's title or text.

// planEngine is the optional half of Factory that plans need.
type planEngine interface {
	CheckStart(folder string, set map[string]string) ([]onboard.Result, error)
	PlanBlocked(folder string) error
	StartPlan(plan, folder, goal string) (string, error)
}

// planView is a plan on the wire; the list leaves out the text and the fingerprint.
type planView struct {
	plans.Plan
	FolderName  string `json:"folder_name"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (s *Server) handlePlanList(w http.ResponseWriter, _ *http.Request) {
	if s.deps.Plans == nil {
		writeError(w, http.StatusServiceUnavailable, "plans are not available")
		return
	}
	out := []planView{}
	for _, p := range s.deps.Plans.List() {
		p.Text, p.DoneWhen = "", nil
		out = append(out, planView{Plan: p, FolderName: filepath.Base(p.Folder)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"protocol": 1, "plans": out})
}

func (s *Server) handlePlan(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, dev := r.PathValue("id"), deviceOf(r)
		if (action == "start" || action == "decline") && (dev == "" || dev == localDevice) {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
			return
		}
		if s.deps.Plans == nil {
			writeError(w, http.StatusServiceUnavailable, "plans are not available")
			return
		}
		var p plans.Plan
		var err error
		switch action {
		case "decline":
			p, err = s.deps.Plans.Decline(id)
		case "start":
			var c plans.Choice
			if jerr := readJSON(r, &c); jerr != nil {
				writeError(w, http.StatusBadRequest, `want {"fingerprint": "…", "as": "factory" or "agent", "kind": "…"}`)
				return
			}
			p, err = s.deps.Plans.Start(id, c, func(p plans.Plan) (plans.Result, error) { return s.runPlan(p, c) })
		default:
			p, err = s.deps.Plans.Get(id)
		}
		if action == "check" && err == nil {
			s.checkPlan(w, p)
			return
		}
		if action != "read" {
			fields := map[string]any{"action": action, "plan": id, "as": p.As, "device_id": dev}
			if err != nil {
				fields["error"] = err.Error()
			}
			s.log.Log(logSource, "web.plan", "", fields)
		}
		if err != nil {
			writePlanError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, planView{p, filepath.Base(p.Folder), p.Fingerprint()})
	}
}

// checkPlan runs the start checks (git fetch, sign-ins) for the card the person
// has open: nothing else may call it, so nobody outside can cause that work.
func (s *Server) checkPlan(w http.ResponseWriter, p plans.Plan) {
	eng, ok := s.deps.Factory.(planEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	var ref *factory.Refusal
	if errors.As(eng.PlanBlocked(p.Folder), &ref) {
		writeJSON(w, http.StatusOK, plans.Advice{Recommend: plans.AsAgent, Reason: homeNote(p.Folder) + ref.Why})
		return
	}
	res, err := eng.CheckStart(p.Folder, nil)
	if err != nil {
		writePlanError(w, err)
		return
	}
	advice := p.Advise(res)
	advice.Reason = homeNote(p.Folder) + advice.Reason
	writeJSON(w, http.StatusOK, struct {
		plans.Advice
		Results []onboard.Check `json:"results"`
	}{advice, checksOf(res)})
}

// atHome says whether folder is the home folder, by symlink too. It is no
// project, so an agent there does not join the space that happens to be open in it.
func atHome(folder string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	a, errA := os.Stat(folder)
	b, errB := os.Stat(home)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// homeNote starts the card's reason for a plan in the home folder.
func homeNote(folder string) string {
	if !atHome(folder) {
		return ""
	}
	return "This is your home folder, not a project. The agent gets a space of its own. "
}

// runPlan is the only way from a plan to an agent, called by Store.Start.
func (s *Server) runPlan(p plans.Plan, c plans.Choice) (plans.Result, error) {
	if c.As == plans.AsFactory {
		eng, ok := s.deps.Factory.(planEngine)
		if !ok {
			return plans.Result{}, errors.New("factory is not available")
		}
		id, err := eng.StartPlan(p.ID, p.Folder, p.Goal())
		return plans.Result{Project: id}, err
	}
	a, ok := s.deps.Supervisor.(AgentActions)
	if !ok {
		return plans.Result{}, errors.New("agent actions are not available here")
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	res, err := a.UserNewAgent(ctx, supervisor.NewAgentRequest{Kind: c.Kind, Dir: p.Folder, NewSpace: atHome(p.Folder), Text: p.Goal()})
	return plans.Result{PaneID: res.PaneID}, err
}

func writePlanError(w http.ResponseWriter, err error) {
	var ref *factory.Refusal
	var failed *factory.StartChecksError
	switch {
	case errors.As(err, &ref):
		writeFactoryRefusal(w, err)
	case errors.As(err, &failed):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": failed.Error(), "results": checksOf(failed.Results)})
	default:
		writeJSON(w, actionStatus(err), actionErrorBody(err))
	}
}
