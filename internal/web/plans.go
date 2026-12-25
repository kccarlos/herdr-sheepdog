package web

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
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
	StartPlan(plan, folder, goal string, repo bool) (string, error)
	ClaudeTrust(folder string) (silent bool, err error)
}

// planRepos is the repository of a plan that names one (plans.Repos).
type planRepos interface {
	There(ctx context.Context, p plans.Plan) (bool, error)
	Get(ctx context.Context, p plans.Plan) error
	Sweep()
}

// planView is a plan on the wire; the list leaves out the text, the files and the fingerprint.
type planView struct {
	plans.Plan
	FolderName  string `json:"folder_name"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func viewOf(p plans.Plan) planView {
	return planView{p, filepath.Base(p.Folder), p.Fingerprint()}
}

func (s *Server) handlePlanList(w http.ResponseWriter, _ *http.Request) {
	if s.deps.Plans == nil {
		writeError(w, http.StatusServiceUnavailable, "plans are not available")
		return
	}
	out := []planView{}
	for _, p := range s.deps.Plans.List() {
		p.Text, p.DoneWhen, p.Files, p.Added = "", nil, nil, nil
		out = append(out, planView{Plan: p, FolderName: filepath.Base(p.Folder)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"protocol": 1, "plans": out})
}

func (s *Server) handlePlan(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, dev := r.PathValue("id"), deviceOf(r)
		if (action == "start" || action == "decline") && !pairedDevice(w, dev) {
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
				fields["error"] = planErrorCode(p, err)
			}
			s.log.Log(logSource, "web.plan", "", fields)
		}
		if err != nil {
			writePlanError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viewOf(p))
	}
}

// planErrorCode is what the log gets of a failed start: a code where the text names an added
// file or a plan's repository, and the text otherwise.
func planErrorCode(p plans.Plan, err error) string {
	var ref *factory.Refusal
	switch {
	case errors.As(err, &ref) && (p.Repo != "" || ref.Code == plans.RefuseFileChanged):
		return ref.Code
	case p.Repo != "":
		return "not started"
	}
	return err.Error()
}

// checkPlan runs the start checks (git fetch, sign-ins) for the card the person
// has open: nothing else may call it, so nobody outside can cause that work.
func (s *Server) checkPlan(w http.ResponseWriter, p plans.Plan) {
	eng, ok := s.deps.Factory.(planEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	note, untrusted := "", error(nil)
	if p.Repo != "" {
		var silent bool
		if silent, untrusted = eng.ClaudeTrust(p.Folder); silent {
			note = " Claude will not ask whether to trust this repository: its folder, or one above it, is trusted already."
			if untrusted == nil {
				note += " With Factory, agents start to work there at once, without another question."
			}
		}
	}
	oneAgent := func(why string) {
		writeJSON(w, http.StatusOK, plans.Advice{Recommend: plans.AsAgent, Reason: why + note})
	}
	var ref *factory.Refusal
	if errors.As(eng.PlanBlocked(p.Folder), &ref) {
		oneAgent(ref.Why)
		return
	}
	if p.Repo != "" {
		there, err := s.deps.Repos.There(context.Background(), p)
		switch {
		case errors.As(err, &ref):
			oneAgent(ref.Why)
			return
		case !there:
			oneAgent("The repository is not on this computer yet, so the factory's checks can run only after Start has cloned it.")
			return
		case errors.As(untrusted, &ref): // so no check runs in it either
			oneAgent(ref.Why)
			return
		}
	}
	res, err := eng.CheckStart(p.Folder, nil)
	if err != nil {
		writePlanError(w, err)
		return
	}
	advice := p.Advise(res)
	if p.Repo != "" && advice.Recommend == plans.AsFactory && errors.As(factory.PushUnknown(res), &ref) {
		advice = plans.Advice{Recommend: plans.AsAgent, Reason: ref.Why, Fix: ref.Fix}
	}
	advice.Reason = homeNote(p.Folder) + advice.Reason + note
	writeJSON(w, http.StatusOK, struct {
		plans.Advice
		Results []onboard.Check `json:"results"`
	}{advice, checksOf(res)})
}

// homeNote starts the card's reason for a plan in the home folder.
func homeNote(folder string) string {
	if !herdr.IsHome(folder) {
		return ""
	}
	return "This is your home folder, not a project. The agent gets a space of its own. "
}

// untilClosed ends when the daemon stops, not with the request: a phone that goes away stops no clone.
func (s *Server) untilClosed() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-s.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// runPlan is the only way from a plan to an agent, called by Store.Start.
func (s *Server) runPlan(p plans.Plan, c plans.Choice) (plans.Result, error) {
	if p.Repo != "" {
		ctx, cancel := s.untilClosed()
		defer cancel()
		if err := s.deps.Repos.Get(ctx, p); err != nil {
			return plans.Result{}, err
		}
	}
	if c.As == plans.AsFactory {
		eng, ok := s.deps.Factory.(planEngine)
		if !ok {
			return plans.Result{}, errors.New("factory is not available")
		}
		id, err := eng.StartPlan(p.ID, p.Folder, p.Goal(), p.Repo != "")
		return plans.Result{Project: id}, err
	}
	a, ok := s.deps.Supervisor.(AgentActions)
	if !ok {
		return plans.Result{}, errors.New("agent actions are not available here")
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	res, err := a.UserNewAgent(ctx, supervisor.NewAgentRequest{Kind: c.Kind, Dir: p.Folder, NewSpace: p.Repo != "" || herdr.IsHome(p.Folder), Text: p.Goal()})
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
