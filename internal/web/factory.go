package web

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

// Factory is the factory engine's surface: read-only views, owner commands
// and the reports runs send with their token.
type Factory interface {
	Projects() []factory.ProjectView
	Graph(project string) (factory.GraphView, error)
	LogLines(project string, n int, task string, observations bool) ([]factory.LogEntry, error)
	Start(folder, goal string, maxRunning int) error
	Stop(project string) error
	Report(token, verb string, args json.RawMessage) error
}

// factoryAsker is the optional half of Factory backing open asks and owner answers.
type factoryAsker interface {
	Asks(open bool) []flow.Ask
	MintProof(askID, option, inputKind, deviceID string) (factory.AnswerProof, error)
	Answer(askID, option string, proof factory.AnswerProof) error
}

// factorySettings is the optional half of Factory backing settings views and proposals.
type factorySettings interface {
	SettingRows(project string) ([]flow.SettingRow, error)
	ProposeSetting(project, name, value, deviceID string) (flow.Ask, error)
	ProposeSettingFromTerminal(project string, args json.RawMessage) error
}

// factoryWarner is the optional half of Factory that hands back the start checks' warnings.
type factoryWarner interface {
	StartSetWarnings(folder, goal string, set map[string]string) ([]onboard.Result, error)
}

// factoryOwner is the optional half of Factory backing ticketed page check/start/stop routes.
type factoryOwner interface {
	CheckStart(folder string, set map[string]string) ([]onboard.Result, error)
	StartSet(folder, goal string, set map[string]string) error
}

// handleFactoryAgents is GET /api/factory/agents: the agent programs the
// factory can launch and found installed, for the panel's Set up with an agent.
func (s *Server) handleFactoryAgents(w http.ResponseWriter, r *http.Request) {
	fa, ok := s.deps.Factory.(interface {
		SetupAgents(context.Context) []factory.SetupAgent
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": append([]factory.SetupAgent{}, fa.SetupAgents(r.Context())...)})
}

func (s *Server) handleFactorySay(w http.ResponseWriter, r *http.Request) {
	if dev := deviceOf(r); dev == "" || dev == localDevice {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
		return
	}
	f, ok := s.deps.Factory.(interface {
		SayByID(context.Context, string, string, string) (factory.ProjectHead, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	var req struct{ Text string }
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, `want {"text": "…"}`)
		return
	}
	_, err := f.SayByID(r.Context(), r.PathValue("id"), req.Text, "")
	switch {
	case errors.Is(err, factory.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeFactoryRefusal(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// handleFactory serves POST /api/factory/{start,stop,setting,report}. Any of
// them carrying a run's token goes to the engine's acceptance step, which
// refuses a start or stop, and a setting from any run but the coordinator
// (design.md 7.2).
func (s *Server) handleFactory(cmd string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Folder, Goal, Project, Token, Verb string
			MaxRunning                         int `json:"max_running"`
			Args                               json.RawMessage
			Set                                map[string]string
		}
		if s.deps.Factory == nil {
			writeError(w, http.StatusServiceUnavailable, "factory is not available")
			return
		}
		err := readJSON(r, &req)
		status, ref := http.StatusBadRequest, (*factory.Refusal)(nil)
		var warnings []onboard.Result
		switch {
		case err != nil:
		case cmd == "report":
			if err = s.deps.Factory.Report(req.Token, req.Verb, req.Args); err != nil && !errors.As(err, &ref) {
				status = http.StatusInternalServerError // a daemon fault, not a refusal
			}
		case req.Token != "":
			err = s.deps.Factory.Report(req.Token, cmd, req.Args)
		case cmd == "setting":
			if f, ok := s.deps.Factory.(factorySettings); ok {
				err = f.ProposeSettingFromTerminal(req.Project, req.Args)
			} else {
				err = errors.New("factory is not available")
			}
		case cmd == "start":
			// The engine allows a chosen setting at a first start only (SE10).
			mr, had := req.Set["max_running"]
			if req.MaxRunning != 0 && had && strings.TrimSpace(mr) != strconv.Itoa(req.MaxRunning) {
				err = errors.New("max_running and set.max_running differ: send one")
				break
			}
			if req.MaxRunning != 0 {
				if req.Set == nil {
					req.Set = map[string]string{}
				}
				req.Set["max_running"] = strconv.Itoa(req.MaxRunning)
			}
			if fw, ok := s.deps.Factory.(factoryWarner); ok {
				warnings, err = fw.StartSetWarnings(req.Folder, req.Goal, req.Set)
			} else if len(req.Set) == 0 || req.MaxRunning != 0 && len(req.Set) == 1 {
				err = s.deps.Factory.Start(req.Folder, req.Goal, req.MaxRunning)
			} else if fo, ok := s.deps.Factory.(factoryOwner); ok {
				err = fo.StartSet(req.Folder, req.Goal, req.Set)
			} else {
				err = errors.New("factory is not available")
			}
		default:
			err = s.deps.Factory.Stop(req.Project)
		}
		if err != nil && cmd == "setting" && req.Token == "" && errors.As(err, &ref) {
			writeFactoryRefusal(w, err) // its code and fix words, as the other settings routes send them
			return
		}
		if err != nil {
			if cmd == "start" && req.Token == "" {
				// For the panel's setting-up card: why no project appeared (mods/sheepdog).
				s.log.Log(logSource, "web.factory.start_refused", "", map[string]string{"folder": strings.TrimSpace(req.Folder), "error": err.Error()})
			}
			writeError(w, status, err.Error())
			return
		}
		out := map[string]any{"ok": true}
		if len(warnings) > 0 {
			lines := make([]string, len(warnings))
			for i, r := range warnings {
				lines[i] = r.Line()
			}
			out["warnings"] = lines
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *Server) handleFactoryView(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.deps.Factory == nil {
			writeError(w, http.StatusServiceUnavailable, "factory is not available")
			return
		}
		id, v, err := r.PathValue("id"), any(nil), error(nil)
		switch kind {
		case "projects":
			v = map[string]any{"protocol": 1, "projects": append([]factory.ProjectView{}, s.deps.Factory.Projects()...)}
		case "graph":
			v, err = s.deps.Factory.Graph(id)
		case "status":
			e, ok := s.deps.Factory.(*factory.Engine)
			if q := r.URL.Query(); !ok || q.Get("data_dir") != "" && filepath.Clean(q.Get("data_dir")) != filepath.Clean(e.Paths.DataDir) {
				err = factory.ErrProjectNotFound
			} else if tasks, serr := e.ProjectStatusLexical(q.Get("folder")); serr != nil {
				err = serr
			} else {
				v = map[string]any{"tasks": append([]factory.TaskStatus{}, tasks...)}
			}
		default:
			q, n := r.URL.Query(), 0
			if raw := q.Get("n"); raw != "" {
				if n, err = strconv.Atoi(raw); err != nil || n < 0 {
					writeError(w, http.StatusBadRequest, "invalid n")
					return
				}
			}
			task, obs := q.Get("task"), q.Get("observations") == "1" || q.Get("observations") == "true"
			lines, lerr := s.deps.Factory.LogLines(id, n, task, obs)
			body := map[string]any{"protocol": 1, "project": id, "lines": append([]factory.LogEntry{}, lines...)}
			if lerr == nil && !obs && len(lines) == 0 {
				if all, aerr := s.deps.Factory.LogLines(id, 1, task, true); aerr == nil && len(all) > 0 {
					body["has_observations"] = true
				}
			}
			err, v = lerr, body
		}
		if errors.Is(err, factory.ErrProjectNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSON(w, http.StatusOK, v)
		}
	}
}

type factoryAskView struct {
	flow.Ask
	Command string `json:"command,omitempty"`
}

func (s *Server) handleFactoryAsks(w http.ResponseWriter, _ *http.Request) {
	asker, ok := s.deps.Factory.(factoryAsker)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	asks := []factoryAskView{}
	for _, a := range asker.Asks(true) {
		if a.Gated && a.Kind != flow.KindDecision {
			v := factoryAskView{Ask: a}
			if a.Kind == flow.KindOverride {
				v.Command = flow.FormatAskCommand(a)
			}
			asks = append(asks, v)
		}
	}
	v := s.voiceInfo(s.hub.state()) // voice: the page may offer a spoken answer
	writeJSON(w, http.StatusOK, map[string]any{"protocol": 1, "asks": asks, "voice": v.Mode != "off" && !v.SetupNeeded})
}

func (s *Server) handleFactoryAskAnswer(w http.ResponseWriter, r *http.Request) {
	dev := deviceOf(r)
	if dev == "" || dev == localDevice {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
		return
	}
	asker, ok := s.deps.Factory.(factoryAsker)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	var req struct{ Option string }
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Option) == "" {
		writeError(w, http.StatusBadRequest, `want {"option": "…"}`)
		return
	}
	askID := strings.TrimSpace(r.PathValue("id"))
	proof, err := asker.MintProof(askID, req.Option, factory.ProofInputTap, dev)
	if err == nil {
		err = asker.Answer(askID, req.Option, proof)
	}
	if err != nil {
		writeFactoryRefusal(w, err)
		return
	}
	s.log.Log(logSource, "web.factory.ask_answered", "", map[string]any{"ask_id": askID, "device_id": dev})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ask_id": askID, "device_id": dev})
}

func (s *Server) handleFactorySettings(w http.ResponseWriter, r *http.Request) {
	id, dev := strings.TrimSpace(r.PathValue("id")), deviceOf(r)
	if r.Method == http.MethodPost && (dev == "" || dev == localDevice) {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
		return
	}
	fs, ok := s.deps.Factory.(factorySettings)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "factory is not available")
		return
	}
	if r.Method == http.MethodPost {
		var req struct{ Name, Value string }
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, `want {"name": "…", "value": "…"}`)
			return
		}
		ask, err := fs.ProposeSetting(id, req.Name, req.Value, dev)
		if err != nil {
			writeFactoryRefusal(w, err)
			return
		}
		s.log.Log(logSource, "web.factory.setting_proposed", "", map[string]any{"project": id, "ask_id": ask.ID, "name": ask.Set.Name, "device_id": dev})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ask": ask})
		return
	}
	if r.PathValue("id") != "" && id == "" {
		writeError(w, http.StatusNotFound, factory.ErrProjectNotFound.Error())
	} else if rows, err := fs.SettingRows(id); errors.Is(err, factory.ErrProjectNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
	} else {
		writeJSON(w, http.StatusOK, map[string]any{"protocol": 1, "rows": append([]flow.SettingRow{}, rows...)})
	}
}

func (s *Server) handleFactoryOwner(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dev, reply := deviceOf(r), func(code int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(v)
		}
		if kind != "check" && (dev == "" || dev == localDevice) {
			reply(http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
			return
		}
		fo, ok := s.deps.Factory.(factoryOwner)
		if !ok || s.deps.Factory == nil {
			writeError(w, http.StatusServiceUnavailable, "factory is not available")
			return
		}
		var req struct {
			Folder, Goal, Project, Token string
			Set                          map[string]string
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		res, err, se, sce, sse, ref := []onboard.Result(nil), error(nil), (*factory.SettingError)(nil), (*factory.StartChecksError)(nil), (*factory.StoredSettingsError)(nil), (*factory.Refusal)(nil)
		switch {
		case req.Token != "":
			err = s.deps.Factory.Report(req.Token, kind, nil)
		case kind == "check":
			res, err = fo.CheckStart(req.Folder, req.Set)
		case kind == "start":
			err = fo.StartSet(req.Folder, req.Goal, req.Set)
		default:
			err = s.deps.Factory.Stop(req.Project)
		}
		switch {
		case err == nil && kind == "check":
			reply(http.StatusOK, map[string]any{"results": checksOf(res)})
		case err == nil:
			s.log.Log(logSource, "web.factory.project_"+kind, "", map[string]any{"folder": strings.TrimSpace(req.Folder), "project": strings.TrimSpace(req.Project), "device_id": dev})
			reply(http.StatusOK, map[string]any{"ok": true, "device_id": dev})
		case errors.As(err, &se):
			reply(http.StatusBadRequest, map[string]string{"name": se.Name, "message": se.Message, "error": se.Message})
		case errors.As(err, &sce):
			reply(http.StatusBadRequest, map[string]any{"error": sce.Error(), "results": checksOf(sce.Results)})
		case errors.As(err, &sse):
			reply(http.StatusBadRequest, map[string]string{"error": "Not started: a setting is not allowed. Change it in settings below."})
		case errors.As(err, &ref):
			reply(refusalStatus(ref.Code), map[string]string{"code": ref.Code, "error": ref.Why})
		default:
			reply(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
	}
}

func refusalStatus(code string) int {
	return cmp.Or(map[string]int{"not_found": http.StatusNotFound, flow.RefuseClosed: http.StatusConflict, "proof_required": http.StatusForbidden, "proof_rejected": http.StatusForbidden,
		"project_running": http.StatusConflict, "plan_changed": http.StatusConflict, "start_unclear": http.StatusConflict,
		"file_there": http.StatusConflict, "too_many_files": http.StatusConflict, plans.RefuseFileChanged: http.StatusConflict, plans.RefuseFilesShown: http.StatusConflict, plans.RefuseRepo: http.StatusConflict, plans.RefuseRepoShown: http.StatusConflict, "too_large": http.StatusRequestEntityTooLarge}[code], http.StatusBadRequest)
}

func writeFactoryRefusal(w http.ResponseWriter, err error) {
	var ref *factory.Refusal
	if !errors.As(err, &ref) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	body := map[string]string{"code": ref.Code, "error": ref.Why}
	if ref.Fix != "" {
		body["fix"] = ref.Fix
	}
	writeJSON(w, refusalStatus(ref.Code), body)
}

// checksOf is the page's form of the start checks (the setup wizard's Check).
func checksOf(rs []onboard.Result) []onboard.Check {
	out := make([]onboard.Check, 0, len(rs))
	for _, r := range rs {
		out = append(out, onboard.CheckOf(r))
	}
	return out
}
