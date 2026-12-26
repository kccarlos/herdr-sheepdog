package web

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

// The files a person adds to a waiting plan (dev/reference/ws-contract.md "Plans").
// They are stored and named, never unpacked, shown or run, and no route reads them out.

// planUploadTime is enough for 20 MB at 200 kbit/s. After it a lost phone holds nothing open.
const planUploadTime = 15 * time.Minute

var errPlanFilesOff = errors.New("files for plans are off on this computer, like the shell (the setup page switches it)")

// signedOut is a device that was removed, or whose sign-in ended, while its file arrived.
type signedOut struct{ reason string }

func (signedOut) Error() string { return "unauthorized" }

// mayStillAdd is asked when the whole file is here: the route's own checks were made before it.
func (s *Server) mayStillAdd(r *http.Request) error {
	if dev, reason := s.authenticate(r); dev == "" || dev != deviceOf(r) {
		return signedOut{reason}
	}
	if !s.shellOn.Load() {
		return errPlanFilesOff
	}
	return nil
}

// pairedDevice lets only a paired device go on: not this computer, where agents run.
func pairedDevice(w http.ResponseWriter, dev string) bool {
	if dev == "" || dev == localDevice {
		writeJSON(w, http.StatusForbidden, map[string]string{"code": "proof_required", "error": "proof_required"})
		return false
	}
	return true
}

// handlePlanFile adds one file (multipart field "file"; ?for=N says that it is entry N of
// the plan's list) or removes one. The log gets its size and type, never its name.
func (s *Server) handlePlanFile(w http.ResponseWriter, r *http.Request) {
	id, dev := r.PathValue("id"), deviceOf(r)
	switch {
	case !pairedDevice(w, dev):
		return
	case s.deps.Plans == nil:
		writeError(w, http.StatusServiceUnavailable, "plans are not available")
		return
	case !s.shellOn.Load(): // like attachments: it writes files on the computer
		writeError(w, http.StatusForbidden, errPlanFilesOff.Error())
		return
	}
	fields := map[string]any{"action": "file_removed", "plan": id, "device_id": dev}
	status := http.StatusOK
	var p plans.Plan
	var err error
	if r.Method == http.MethodDelete {
		n, _ := strconv.Atoi(r.PathValue("n")) // no file has the number 0
		p, err = s.deps.Plans.RemoveFile(id, n)
	} else {
		which := 0
		if q := r.URL.Query().Get("for"); q != "" {
			if which, err = strconv.Atoi(q); err != nil || which < 1 {
				writeError(w, http.StatusBadRequest, "for is the number of an entry in files, from 1")
				return
			}
		}
		// The server clears it before the connection's next request. A test's recorder has none.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(s.planUpload))
		up, ok := readUpload(w, r, true)
		if !ok {
			return
		}
		fields["action"], fields["type"] = "file_added", up.typ
		status = http.StatusCreated
		p, err = s.deps.Plans.AddFile(id, plans.File{Name: cleanFileName(up.name, up.ext), Type: up.typ, By: plans.ByPerson, For: which}, up.body,
			func() error { return s.mayStillAdd(r) })
		if err == nil {
			fields["bytes"] = p.Added[len(p.Added)-1].Bytes
		}
	}
	var ref *factory.Refusal
	var out signedOut
	switch {
	case err == nil:
	case errors.As(err, &ref), errors.As(err, &out), errors.Is(err, errPlanFilesOff), errors.Is(err, plans.ErrNotSaved): // none has a name or a path
		fields["error"] = err.Error()
	default:
		fields["error"] = "upload failed"
	}
	s.log.Log(logSource, "web.plan", "", fields)
	switch {
	case err == nil:
		writeJSON(w, status, viewOf(p))
	case ref != nil:
		writeFactoryRefusal(w, err)
	case errors.As(err, &out):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "reason": out.reason})
	case errors.Is(err, errPlanFilesOff):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, plans.ErrNotSaved):
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		code := attachmentReadStatus(err)
		writeError(w, code, attachmentReadMessage(code))
	}
}

// The Server is where the files go that an assistant sends for its own plan.
var _ gateway.Files = (*Server)(nil)

// WantedFiles are the files of a plan that its assistant may send now.
func (s *Server) WantedFiles(connection, id string) (out []gateway.Wanted) {
	if s.deps.Plans == nil || !s.shellOn.Load() {
		return nil
	}
	p, err := s.deps.Plans.Read(connection, id)
	if err != nil {
		return nil
	}
	for _, n := range p.Wanted() {
		out = append(out, gateway.Wanted{Entry: n, Name: p.Files[n-1].Name, Bytes: p.Files[n-1].Bytes})
	}
	return out
}

// AddPlanFile puts entry n of a plan's list in, as sent by the plan's own assistant, with the checks of a
// person's file. The log gets neither its name nor its link.
func (s *Server) AddPlanFile(connection, id string, n int, open func(int64) (io.ReadCloser, error), allowed func() error) error {
	may := func() error {
		if s.deps.Plans == nil || !s.shellOn.Load() {
			return &factory.Refusal{Code: "off", Why: errPlanFilesOff.Error()}
		}
		return nil
	}
	f := plans.File{By: plans.ByAssistant, Connection: connection, For: n}
	err := func() error {
		if err := may(); err != nil {
			return err
		}
		p, err := s.deps.Plans.MayAdd(id, f)
		if err != nil {
			return err
		}
		l := p.Files[n-1]
		body, err := open(l.Bytes)
		if err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
		up, err := sniff(l.Name, body, true)
		if err != nil {
			return err
		}
		f.Name, f.Type = cleanFileName(up.name, up.ext), up.typ
		_, err = s.deps.Plans.AddFile(id, f, up.body, func() error { return cmp.Or(may(), allowed()) })
		return err
	}()
	fields := map[string]any{"action": "file_added", "plan": id, "by": plans.ByAssistant, "type": f.Type}
	var ref *factory.Refusal
	switch {
	case errors.As(err, &ref), errors.Is(err, plans.ErrNotSaved): // neither has a name or a path
		fields["error"] = err.Error()
	case err != nil: // it can hold the gateway's address
		fields["error"] = "upload failed"
	}
	s.log.Log(logSource, "web.plan", "", fields)
	return err
}

// planSweep is how often the files of plans that expired unseen are deleted, and what a crash left of a clone.
const planSweep = time.Hour

func (s *Server) watchPlanFiles(ctx context.Context) {
	if s.deps.Plans == nil {
		return
	}
	t := time.NewTicker(planSweep)
	defer t.Stop()
	for {
		s.deps.Plans.Sweep()
		// Only where a clone can have been: macOS may ask before the folder is read.
		if slices.ContainsFunc(s.deps.Plans.List(), func(p plans.Plan) bool { return p.Repo != "" && !p.ChangedAt.Equal(p.CreatedAt) }) {
			s.deps.Repos.Sweep()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
