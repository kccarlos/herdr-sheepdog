package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/files"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// The file browser (dev/reference/ws-contract.md "Files", feature files): a
// read-only look at an agent's or a space's folder. internal/files keeps
// the rails (os.Root, the sensitive names, regular files only); this layer
// finds the folder the daemon knows, maps each error to a status and a
// reason, and logs every read as files.read with metadata, never contents.
// A list logs nothing.

var (
	errNoAgent  = errors.New("not a tracked agent")
	errNoCwd    = errors.New("no folder yet")
	errNoSpaces = errors.New("spaces are not available here")
)

// filesRoot opens the folder a files route serves: the agent's (pane_id)
// or the space's (id), which name it in the audit.
func (s *Server) filesRoot(r *http.Request) (root *files.Root, pane, space string, err error) {
	var dir string
	if pane = r.PathValue("pane_id"); pane != "" {
		row, ok := s.agentRow(r.Context(), pane)
		if !ok {
			return nil, "", "", errNoAgent
		}
		if c := hc.Computer(pane); c != "" {
			return nil, "", "", fmt.Errorf("%w on this computer: the agent and its files are on %s", errNoCwd, c)
		}
		dir = row.Cwd
	} else {
		a, ok := s.deps.Supervisor.(AgentActions)
		if !ok || s.deps.Supervisor == nil {
			return nil, "", "", errNoSpaces
		}
		space = r.PathValue("id")
		if dir, err = a.SpaceFolder(r.Context(), space); err != nil {
			return nil, "", "", err
		}
	}
	if dir == "" {
		return nil, "", "", errNoCwd
	}
	if err = files.CheckRoot(dir, s.deps.DataDir); err != nil {
		return nil, pane, space, err
	}
	root, err = files.Open(dir)
	return root, pane, space, err
}

// filesStatus is an error's status, reason and message. The message is
// fixed words, never the error's own text, which can carry a path on the
// computer or a system error; an error not listed here is 500 "failed".
func filesStatus(err error) (status int, reason, message string) {
	switch {
	case errors.Is(err, errNoAgent):
		return http.StatusNotFound, "no_agent", "not a tracked agent"
	case errors.Is(err, supervisor.ErrNoSuchSpace):
		return http.StatusNotFound, "no_space", "no such space"
	case errors.Is(err, errNoCwd):
		return http.StatusNotFound, "no_cwd", err.Error() // our own words, above
	case errors.Is(err, files.ErrNotFound):
		return http.StatusNotFound, "not_found", "not found"
	case errors.Is(err, files.ErrOutside):
		return http.StatusForbidden, "outside", "that leaves the folder"
	case errors.Is(err, files.ErrHomeRoot):
		return http.StatusForbidden, "home_root", "home folder cannot be browsed"
	case errors.Is(err, files.ErrPrivateRoot):
		return http.StatusForbidden, "private_root", "sheepdog data folder cannot be browsed"
	case errors.Is(err, files.ErrSensitive):
		return http.StatusForbidden, "sensitive", "hidden for safety"
	case errors.Is(err, files.ErrNotFile):
		return http.StatusForbidden, "not_file", "not a regular file"
	case errors.Is(err, files.ErrDenied):
		return http.StatusForbidden, "denied", "the system refused"
	case errors.Is(err, files.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "too_large", "too large to show"
	case errors.Is(err, files.ErrNotImage):
		return http.StatusUnsupportedMediaType, "not_image", "not an image"
	case errors.Is(err, files.ErrBadPath):
		return http.StatusBadRequest, "bad_path", "not a clean relative path"
	case errors.Is(err, errNoSpaces):
		return http.StatusServiceUnavailable, "", "spaces are not available here"
	}
	return http.StatusInternalServerError, "failed", "could not be read"
}

// filesError answers {"error", "reason"}.
func filesError(w http.ResponseWriter, err error) {
	status, reason, message := filesStatus(err)
	body := map[string]string{"error": message}
	if reason != "" {
		body["reason"] = reason
	}
	writeJSON(w, status, body)
}

// filesListTimeout bounds one list or search, as changesTimeout bounds git.
const filesListTimeout = changesTimeout

// filesCheckMax bounds the paths one check looks at.
const filesCheckMax = 50

// checkFiles answers which of the asked paths are files a read would open,
// each with its path from the folder: what a client may show as a link.
func checkFiles(root *files.Root, asked []string) map[string]string {
	found := map[string]string{}
	for _, p := range asked[:min(len(asked), filesCheckMax)] {
		if rel, ok := root.Find(p); ok {
			found[p] = rel
		}
	}
	return found
}

// handleFilesList is GET …/files?path=&q=: a folder's list, or with q a
// search of the names under it, or with check= which of those paths are
// files.
func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	if !s.deps.Files {
		writeJSON(w, http.StatusForbidden, map[string]string{"reason": "files_off", "error": "file browsing is disabled on this computer"})
		return
	}
	root, _, _, err := s.filesRoot(r)
	if err != nil {
		filesError(w, err)
		return
	}
	defer func() { _ = root.Close() }()
	if asked := r.URL.Query()["check"]; len(asked) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"found": checkFiles(root, asked)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), filesListTimeout)
	defer cancel()
	rel := r.URL.Query().Get("path")
	var list files.Listing
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		list, err = root.Search(ctx, rel, q)
	} else {
		list, err = root.List(ctx, rel)
	}
	if err != nil {
		filesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleFileRead is GET …/files/{path}: one file as JSON, or with ?raw=1
// an image's bytes under its own content type.
func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request) {
	if !s.deps.Files {
		writeJSON(w, http.StatusForbidden, map[string]string{"reason": "files_off", "error": "file browsing is disabled on this computer"})
		return
	}
	root, pane, space, err := s.filesRoot(r)
	if err != nil {
		filesError(w, err)
		return
	}
	defer func() { _ = root.Close() }()
	rel := r.PathValue("path")
	raw := r.URL.Query().Get("raw") == "1"
	audit := map[string]any{"path": rel, "raw": raw}
	if space != "" {
		audit["space"] = space
	}
	if !raw {
		f, err := root.Read(rel)
		s.logRead(pane, audit, f.Size, err)
		if err != nil {
			filesError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, f)
		return
	}
	f, ctype, body, err := root.Image(rel)
	s.logRead(pane, audit, f.Size, err)
	if err != nil {
		filesError(w, err)
		return
	}
	defer func() { _ = body.Close() }()
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.CopyN(w, body, f.Size)
}

// logRead logs files.read: the path and the size, or why it was refused.
func (s *Server) logRead(pane string, fields map[string]any, size int64, err error) {
	if err != nil {
		_, fields["reason"], _ = filesStatus(err)
	} else {
		fields["size"] = size
	}
	s.log.Log(logSource, "files.read", pane, fields)
}
