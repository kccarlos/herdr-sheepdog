package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

// The files a person adds to a waiting plan (dev/reference/ws-contract.md "Plans").
// They are stored and named, never unpacked, shown or run, and no route reads them out.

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
		writeError(w, http.StatusForbidden, "files for plans are off on this computer, like the shell (the setup page switches it)")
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
		up, ok := readUpload(w, r, true)
		if !ok {
			return
		}
		fields["action"], fields["type"] = "file_added", up.typ
		status = http.StatusCreated
		p, err = s.deps.Plans.AddFile(id, plans.File{Name: cleanFileName(up.name, up.ext), Type: up.typ, By: plans.ByPerson, For: which}, up.body)
		if err == nil {
			fields["bytes"] = p.Added[len(p.Added)-1].Bytes
		}
	}
	var ref *factory.Refusal
	switch {
	case err == nil:
	case errors.As(err, &ref), errors.Is(err, plans.ErrNotSaved): // neither has a name or a path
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
	case errors.Is(err, plans.ErrNotSaved):
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		code := attachmentReadStatus(err)
		writeError(w, code, attachmentReadMessage(code))
	}
}

// planSweep is how often the files of plans that expired unseen are deleted.
const planSweep = time.Hour

func (s *Server) watchPlanFiles(ctx context.Context) {
	if s.deps.Plans == nil {
		return
	}
	t := time.NewTicker(planSweep)
	defer t.Stop()
	for {
		s.deps.Plans.Sweep()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
