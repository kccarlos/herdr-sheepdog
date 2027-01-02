package web

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

// Projects (dev/reference/ws-contract.md "Projects", feature projects): one
// conversation with a lead and its threads. The rules are the engine's; here
// are only the routes, and who may use them.

const projectsOff = "projects are not available"

// projectRead puts the check for the engine in front of a route that only reads.
func (s *Server) projectRead(h func(http.ResponseWriter, *http.Request, projects.API)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.deps.Projects == nil {
			writeError(w, http.StatusServiceUnavailable, projectsOff)
			return
		}
		h(w, r, s.deps.Projects)
	}
}

// projectOwner is projectRead for an act of the owner: only a paired device may
// do it. A program on this computer, an agent among them, may not, and no
// device may pass for the voice.
func (s *Server) projectOwner(h func(http.ResponseWriter, *http.Request, projects.API, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dev := deviceOf(r)
		if dev == "" || dev == localDevice || dev == projects.DevVoice {
			writeJSON(w, http.StatusForbidden, projects.Refused{Code: projects.CodeProofRequired, Error: projects.CodeProofRequired})
			return
		}
		s.projectRead(func(w http.ResponseWriter, r *http.Request, api projects.API) { h(w, r, api, dev) })(w, r)
	}
}

// writeProjectError is writeFactoryRefusal with the statuses of a project.
func writeProjectError(w http.ResponseWriter, err error) {
	var ref *factory.Refusal
	if !errors.As(err, &ref) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := projects.Refused{Code: ref.Code, Error: ref.Why, Fix: ref.Fix}
	var left *folderLeft
	if errors.As(err, &left) {
		out.Folder = left.path
	}
	writeJSON(w, cmp.Or(projects.Status[ref.Code], http.StatusBadRequest), out)
}

func badProjectInput(want string) error {
	return &factory.Refusal{Code: projects.CodeBadInput, Why: "The request could not be read: want " + want + "."}
}

// projectDone logs an act, without its words, and answers it.
func (s *Server) projectDone(w http.ResponseWriter, dev, id, action string, status int, v any, err error) {
	fields := map[string]any{"project": id, "action": action, "device_id": dev}
	if err != nil {
		fields["code"] = "error"
		var ref *factory.Refusal
		if errors.As(err, &ref) {
			fields["code"] = ref.Code
		}
	}
	s.log.Log(logSource, "web.project_action", "", fields)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, status, v)
}

func (s *Server) handleProjects(w http.ResponseWriter, _ *http.Request, api projects.API) {
	out := projects.List{Projects: []projects.Head{}, Archived: []projects.Head{}}
	for _, h := range api.Heads() {
		if h.Archived {
			out.Archived = append(out.Archived, h)
		} else {
			out.Projects = append(out.Projects, h)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProject(w http.ResponseWriter, r *http.Request, api projects.API) {
	v, err := api.View(r.PathValue("id"))
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleProjectChat(w http.ResponseWriter, r *http.Request, api projects.API) {
	q, ok := chatQuery(w, r)
	if !ok {
		return
	}
	page, err := api.Chat(r.Context(), r.PathValue("id"), q)
	if isRefusal(err) {
		writeProjectError(w, err)
		return
	}
	writeChat(w, page, err)
}

func (s *Server) handleProjectImage(w http.ResponseWriter, r *http.Request, api projects.API) {
	pic, err := api.Picture(r.Context(), r.PathValue("id"), r.URL.Query().Get("ref"))
	if isRefusal(err) {
		writeProjectError(w, err)
		return
	}
	s.writePicture(w, pic, err)
}

func isRefusal(err error) bool {
	var ref *factory.Refusal
	return errors.As(err, &ref)
}

func (s *Server) handleProjectCreate(w http.ResponseWriter, r *http.Request, api projects.API, dev string) {
	var in struct {
		projects.Create
		NewFolder *newFolder `json:"new_folder"` // instead of folder
	}
	if err := readJSON(r, &in); err != nil || in.NewFolder != nil && in.Folder != "" {
		writeProjectError(w, badProjectInput(`{"folder": "…"} or {"new_folder": {"parent": "…", "name": "…"}}`))
		return
	}
	// Not the request's context: a phone that goes away must not leave half a start.
	ctx, cancel := s.toolCtx()
	defer cancel()
	var made projectFolder
	if in.NewFolder != nil {
		var err error
		if made, err = s.makeProjectFolder(*in.NewFolder, in.Name); err != nil {
			s.projectDone(w, dev, "", "create", 0, nil, err)
			return
		}
		defer s.freeProjectFolder(made)
		in.Folder = made.path
	} else {
		path := filepath.Clean(expandHome(in.Folder)) // as text: the engine checks it before the disk is touched
		s.projectFolders.use(path)
		defer s.projectFolders.done(path)
	}
	head, err := api.Create(ctx, dev, in.Create)
	if err != nil && in.NewFolder != nil {
		err = s.dropProjectFolder(made, err)
	}
	s.projectDone(w, dev, head.ID, "create", http.StatusCreated, head, err)
}

func (s *Server) handleProjectSay(w http.ResponseWriter, r *http.Request, api projects.API, dev string) {
	// Only the text: what was heard is the voice's own to say (projects.Words).
	var in struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		writeProjectError(w, badProjectInput(`{"text": "…"}`))
		return
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	id := r.PathValue("id")
	said, err := api.Say(ctx, dev, id, projects.Words{Text: in.Text})
	s.projectDone(w, dev, id, "say", http.StatusOK, said, err)
}

// handleProjectAct serves every other act of the owner; verb is the route's.
func (s *Server) handleProjectAct(verb string) http.HandlerFunc {
	return s.projectOwner(func(w http.ResponseWriter, r *http.Request, api projects.API, dev string) {
		act, err := projectAct(verb, r)
		if err != nil {
			writeProjectError(w, err)
			return
		}
		ctx, cancel := s.toolCtx()
		defer cancel()
		id := r.PathValue("id")
		v, err := api.Act(ctx, dev, id, act)
		s.projectDone(w, dev, id, verb, http.StatusOK, v, err)
	})
}

// projectAct is the act of a route and its body. It refuses what an Act cannot
// say, such as a switch that is not there; limits are the engine's.
func projectAct(verb string, r *http.Request) (projects.Act, error) {
	act := projects.Act{Verb: verb, Target: r.PathValue("t")}
	if n := r.PathValue("n"); n != "" {
		var err error
		if act.N, err = strconv.ParseInt(n, 10, 64); err != nil || act.N < 1 {
			return act, &factory.Refusal{Code: projects.CodeUnknownItem, Why: "That is not here any more."}
		}
	}
	var in struct {
		How     string `json:"how"`
		Name    string `json:"name"`
		AtOnce  int64  `json:"at_once"`
		On      *bool  `json:"on"`
		Option  *int   `json:"option"`
		Text    string `json:"text"`
		Dismiss bool   `json:"dismiss"`
		Pinned  *bool  `json:"pinned"`

		ReadyAt time.Time `json:"ready_at"`
		Items   []string  `json:"items"`
	}
	switch verb {
	case projects.ActStop, projects.ActContinue, projects.ActThreadStop, projects.ActThreadClose, projects.ActNoteDelete:
		return act, nil // no body, or {}
	}
	bad := readJSON(r, &in) != nil
	want := ""
	switch verb {
	case projects.ActLead:
		want = `{"how": "reopen"} or {"how": "fresh"}`
		act.Target = in.How
		bad = bad || in.How != projects.HowReopen && in.How != projects.HowFresh
	case projects.ActSettings:
		want = `{"name": "…", "at_once": 3}`
		act.Text, act.N = in.Name, in.AtOnce
	case projects.ActArchive:
		want = `{"on": true} or {"on": false}`
		bad = bad || in.On == nil
		act.On = in.On != nil && *in.On
	case projects.ActDecide:
		want = `one of {"option": 0}, {"text": "…"} and {"dismiss": true}`
		given := 0
		for _, g := range []bool{in.Option != nil, in.Text != "", in.Dismiss} {
			if g {
				given++
			}
		}
		bad = bad || given != 1
		act.Option, act.Text, act.On = in.Option, in.Text, in.Dismiss
	case projects.ActOpened:
		want = `{"ready_at": "…"}`
		bad = bad || in.ReadyAt.IsZero()
		act.At = in.ReadyAt
	case projects.ActSuggestStart:
		want = `{"items": ["s4"]}`
		bad = bad || len(in.Items) == 0
		act.Items = in.Items
	case projects.ActNote:
		want = `{"text": "…"}`
		act.Text, act.On = in.Text, in.Pinned != nil && *in.Pinned
	case projects.ActNotePin:
		want = `{"pinned": true} or {"pinned": false}`
		bad = bad || in.Pinned == nil
		act.On = in.Pinned != nil && *in.Pinned
	}
	if bad {
		return act, badProjectInput(want)
	}
	return act, nil
}

// handleProjectReport is the agents' command, `sheepdog project`. A refusal is
// a Reply with 200 too, since the command's other way, a mailbox, has no status.
func (s *Server) handleProjectReport(w http.ResponseWriter, r *http.Request, api projects.API) {
	var c projects.Command
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, projects.MailMaxBytes)).Decode(&c); err != nil {
		writeJSON(w, http.StatusOK, projects.Reply{Code: projects.CodeBadInput, Why: "The command could not be read.", Fix: "Send less text."})
		return
	}
	// Not the request's context: a command that was cut off is done or not, never half.
	ctx, cancel := s.toolCtx()
	defer cancel()
	reply, err := api.Report(ctx, c)
	if err != nil {
		// The key goes into no log and no answer, whatever the error quotes.
		why := err.Error()
		if c.Key != "" {
			why = strings.ReplaceAll(why, c.Key, "[key]")
		}
		s.log.Log(logSource, "web.project_report_failed", "", map[string]any{"error": why})
		writeError(w, http.StatusInternalServerError, "the command failed in Sheepdog")
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

// projectHeads is "projects" of /api/state: nil, so left out, without the
// engine, and [] when there is none.
func (s *Server) projectHeads() []projects.Head {
	if s.deps.Projects == nil {
		return nil
	}
	heads := []projects.Head{}
	for _, h := range s.deps.Projects.Heads() {
		if !h.Archived {
			heads = append(heads, h)
		}
	}
	return heads
}

// projectTag is "project" of an agent in /api/state, nil when it is of none.
func (s *Server) projectTag(pane string) *projects.Tag {
	if s.deps.Projects == nil {
		return nil
	}
	if tag, ok := s.deps.Projects.RoleOf(pane); ok {
		return &tag
	}
	return nil
}
