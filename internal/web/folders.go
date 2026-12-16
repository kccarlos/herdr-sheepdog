package web

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
)

// The folder picker (docs/dev/ws-contract.md "Folders", features folders
// and folders.create): browse the project roots one level at a time, check
// a pasted path, and make a new folder inside a root. The rail is in code:
// a path must sit under a root as text before the disk is touched (no
// existence oracle, no macOS prompt for a path outside), then its real path
// must stay inside a real root (inRoots, as for the shell). Agent folders
// never widen it. Refusals are logged as web.folders_refused with the
// reason only, never a path.

// Caps on one listing (vars so tests can lower them).
var (
	folderListCap = 500
	folderScanCap = 5000
)

// folderCreateGap runs between the check and the mkdir; tests swap the
// parent there to prove the mkdir itself cannot leave the root.
var folderCreateGap = func() {}

const folderPathMax = 4096

// folderError is a refusal: its status, reason and fixed words.
type folderError struct {
	status       int
	reason, text string
}

var (
	errBadPath  = &folderError{http.StatusBadRequest, "bad_path", "paste a full path starting with / or ~/"}
	errBadName  = &folderError{http.StatusBadRequest, "bad_name", "a folder name has no / or \\, no control characters, does not start with a dot and is at most 255 bytes"}
	errOutside  = &folderError{http.StatusForbidden, "outside_projects", "that folder is outside the project folders"}
	errNoFolder = &folderError{http.StatusNotFound, "not_a_folder", "no folder at that path"}
	errExists   = &folderError{http.StatusConflict, "exists", "a folder or file with that name is already there"}
	errAccess   = &folderError{http.StatusForbidden, "needs_access", "this computer has not let sheepdog read that folder yet"}
)

func (e *folderError) Error() string { return e.text }

type folderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Link bool   `json:"link,omitempty"`
	Git  string `json:"git,omitempty"`
}

// inRoots returns the real root that real (already a real path) lies in,
// the root itself included, or "".
func inRoots(real string, roots []string) string {
	for _, r := range roots {
		if rr := realDir(r); rr != "" && inside(real, rr) {
			return rr
		}
	}
	return ""
}

// displayPath writes home (as set, or resolved) as ~.
func displayPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	for _, h := range []string{home, realDir(home)} {
		if h != "" && inside(p, h) {
			return "~" + strings.TrimPrefix(p, h)
		}
	}
	return p
}

// resolveFolder runs the rail on a path from the phone: its real path and
// real root, needs_access when the system will not let it be read, or the
// refusal.
func (s *Server) resolveFolder(want string) (real, root string, blocked *fsaccess.Blocked, err error) {
	want = strings.TrimSpace(want)
	if want == "" || len(want) > folderPathMax || strings.ContainsRune(want, 0) {
		return "", "", nil, errBadPath
	}
	if want == "~" || strings.HasPrefix(want, "~/") {
		want = expandHome(want)
	}
	if !filepath.IsAbs(want) {
		return "", "", nil, errBadPath
	}
	want = filepath.Clean(want)
	// The text gate: no disk access outside the roots.
	if !slices.ContainsFunc(s.deps.ProjectRoots, func(r string) bool {
		rr := realDir(r)
		return inside(want, filepath.Clean(expandHome(r))) || (rr != "" && inside(want, rr))
	}) {
		return "", "", nil, errOutside
	}
	if b := fsaccess.Probe(want); b != nil {
		return "", "", b, nil
	}
	if real = realDir(want); real == "" {
		return "", "", nil, errNoFolder
	}
	if root = inRoots(real, s.deps.ProjectRoots); root == "" {
		return "", "", nil, errOutside
	}
	return real, root, nil, nil
}

// refuseFolder answers a refusal and logs its reason.
func (s *Server) refuseFolder(w http.ResponseWriter, err error) {
	var fe *folderError
	if !errors.As(err, &fe) {
		fe = &folderError{http.StatusInternalServerError, "failed", "could not read that folder"}
	}
	s.log.Log(logSource, "web.folders_refused", "", map[string]any{"reason": fe.reason})
	writeJSON(w, fe.status, map[string]string{"error": fe.text, "reason": fe.reason})
}

// handleFolders is GET /api/folders (the roots) and GET /api/folders?path=
// (one folder and its child folders).
func (s *Server) handleFolders(w http.ResponseWriter, r *http.Request) {
	if !r.URL.Query().Has("path") {
		roots, blocked := []map[string]any{}, []fsaccess.Blocked{}
		for _, root := range s.deps.ProjectRoots {
			real := realDir(root)
			row := map[string]any{"name": filepath.Base(real), "path": real, "display": displayPath(real)}
			if real == "" {
				row = map[string]any{"name": filepath.Base(root), "path": "", "display": displayPath(expandHome(root)), "missing": true}
			} else if b := fsaccess.Probe(real); b != nil {
				blocked = append(blocked, *b)
			}
			roots = append(roots, row)
		}
		writeJSON(w, http.StatusOK, map[string]any{"roots": roots, "shell": s.term.shellAllowed(), "needs_access": blocked})
		return
	}
	real, root, blocked, err := s.resolveFolder(r.URL.Query().Get("path"))
	if err != nil {
		s.refuseFolder(w, err)
		return
	}
	if blocked != nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []folderEntry{}, "needs_access": []fsaccess.Blocked{*blocked}})
		return
	}
	entries, truncated, err := listFolders(real, s.deps.ProjectRoots)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			writeJSON(w, http.StatusOK, map[string]any{"entries": []folderEntry{}, "needs_access": []fsaccess.Blocked{{Path: real, Reason: fsaccess.Denied}}})
			return
		}
		s.refuseFolder(w, errNoFolder)
		return
	}
	var parent *string
	if real != root {
		p := filepath.Dir(real)
		parent = &p
	}
	_, agents := s.deps.Supervisor.(AgentActions)
	writeJSON(w, http.StatusOK, map[string]any{
		"path": real, "display": displayPath(real), "name": filepath.Base(real), "root": root, "parent": parent,
		"git": gitMark(real), "can_start": real != root && agents, "can_shell": s.term.shellAllowed(),
		"entries": entries, "truncated": truncated, "needs_access": nil,
	})
}

// expandHome turns a leading ~ into the home folder.
func expandHome(p string) string {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// listFolders reads real's child folders: no hidden names, a link only
// when it resolves inside a root (as its real path), sorted ignoring case,
// at most folderListCap kept of folderScanCap read.
func listFolders(real string, roots []string) ([]folderEntry, bool, error) {
	f, err := os.Open(real)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	out, scanned, truncated := []folderEntry{}, 0, false
	for !truncated {
		batch, err := f.ReadDir(256)
		for _, d := range batch {
			if scanned++; scanned > folderScanCap || len(out) >= folderListCap {
				truncated = true
				break
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			e := folderEntry{Name: name, Path: filepath.Join(real, name)}
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				if e.Path = realDir(e.Path); e.Path == "" || inRoots(e.Path, roots) == "" {
					continue
				}
				e.Link = true
			case !d.IsDir():
				continue
			}
			e.Git = gitMark(e.Path)
			out = append(out, e)
		}
		if err == io.EOF || (err == nil && len(batch) == 0) {
			break
		}
		if err != nil {
			return nil, false, err
		}
	}
	slices.SortFunc(out, func(a, b folderEntry) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, truncated, nil
}

// gitMark is "repo" when dir has a .git folder, "worktree" when .git is a
// file; it never looks at a parent.
func gitMark(dir string) string {
	fi, err := os.Lstat(filepath.Join(dir, ".git"))
	switch {
	case err != nil:
		return ""
	case fi.IsDir():
		return "repo"
	case fi.Mode().IsRegular():
		return "worktree"
	}
	return ""
}

// validFolderName is the one rule the phone also checks: one component,
// no / or \, no control characters, no leading dot, at most 255 bytes.
func validFolderName(name string) bool {
	if name == "" || len(name) > 255 || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}

// handleFolderCreate is POST /api/folders {"parent", "name"}: a new empty
// folder at a root or inside one, made relative to the opened real root so
// a parent swapped for a link mid-request cannot take it outside.
func (s *Server) handleFolderCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	if !validFolderName(req.Name) {
		s.refuseFolder(w, errBadName)
		return
	}
	parent, root, blocked, err := s.resolveFolder(req.Parent)
	if err == nil && blocked != nil {
		err = errAccess
	}
	if err != nil {
		s.refuseFolder(w, err)
		return
	}
	rel, err := filepath.Rel(root, filepath.Join(parent, req.Name))
	if err != nil {
		s.refuseFolder(w, errOutside)
		return
	}
	folderCreateGap()
	if err := mkdirInRoot(root, rel); err != nil {
		switch {
		case errors.Is(err, fs.ErrExist):
			err = errExists
		case errors.Is(err, fs.ErrNotExist):
			err = errNoFolder
		case errors.Is(err, fs.ErrPermission):
			err = errAccess
		default:
			err = errOutside
		}
		s.refuseFolder(w, err)
		return
	}
	path := filepath.Join(parent, req.Name)
	s.log.Log(logSource, "web.folder_created", "", nil)
	writeJSON(w, http.StatusCreated, map[string]string{"path": path, "display": displayPath(path)})
}

// mkdirInRoot makes rel under root through os.Root, which refuses any
// step (a link, ..) that would leave root.
func mkdirInRoot(root, rel string) error {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = rt.Close() }()
	return rt.Mkdir(rel, 0o755)
}
