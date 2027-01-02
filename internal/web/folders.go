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
	"syscall"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
)

// The folder picker (dev/reference/ws-contract.md "Folders", features folders
// and folders.create): browse the project roots one level at a time, check
// a pasted path, and make a new folder inside a root. The rail is in code:
// a path must sit under a root as text before the disk is touched (no
// existence oracle, no macOS prompt for a path outside), then it is opened
// relative to that real root through os.Root, which refuses any link or
// .. that leaves it without following it. Agent folders never widen it.
// Refusals are logged as web.folders_refused with the reason only.

// Caps on one listing (vars so tests can lower them).
var (
	folderListCap = 500
	folderScanCap = 5000
)

// folderProbe is the macOS access probe (a var so tests can stand in for
// a prompt that never answers).
var folderProbe = fsaccess.Probe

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
	errBadPath   = &folderError{http.StatusBadRequest, "bad_path", "paste a full path starting with / or ~/"}
	errBadBody   = &folderError{http.StatusBadRequest, "bad_body", "the request is not the expected JSON"}
	errBadName   = &folderError{http.StatusBadRequest, "bad_name", "a folder name has no / or \\, no control characters, does not start with a dot and is at most 255 bytes"}
	errOutside   = &folderError{http.StatusForbidden, "outside_projects", "that folder is outside the project folders"}
	errNoFolder  = &folderError{http.StatusNotFound, "not_a_folder", "no folder at that path"}
	errExists    = &folderError{http.StatusConflict, "exists", "a folder or file with that name is already there"}
	errAccess    = &folderError{http.StatusForbidden, "needs_access", "this computer has not let sheepdog use that folder yet"}
	errNotFolder = errors.New("not a folder")
)

func (e *folderError) Error() string { return e.text }

type folderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Link bool   `json:"link,omitempty"`
	Git  string `json:"git,omitempty"`
}

// openedFolder is a folder that passed the rail.
type openedFolder struct {
	f          *os.File // opened through os.Root; nil when blocked
	real, root string   // real path; the outermost real root holding it
	blocked    *fsaccess.Blocked
}

// displayPath writes home (as set, or resolved) as ~.
func displayPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	for _, h := range []string{home, realDir(home)} {
		if h != "" && h != "/" && inside(p, h) {
			return "~" + strings.TrimPrefix(p, h)
		}
	}
	return p
}

// openFolder runs the rail on a path from the phone. Order matters: the
// text gate, then the access probe of the matched root (or the protected
// folder the path is in, never the path itself), then the open relative to
// the real root, and only then symlinks resolved for the answer.
func (s *Server) openFolder(want string, roots []string) (*openedFolder, error) {
	want = strings.TrimSpace(want)
	if want == "" || len(want) > folderPathMax || strings.ContainsRune(want, 0) {
		return nil, errBadPath
	}
	if want == "~" || strings.HasPrefix(want, "~/") {
		want = expandHome(want)
	}
	if !filepath.IsAbs(want) {
		return nil, errBadPath
	}
	want = filepath.Clean(want)
	matched, base, rel := false, "", ""
	for i, r := range s.deps.ProjectRoots {
		for _, spelled := range []string{filepath.Clean(expandHome(r)), roots[i]} {
			if spelled != "" && spelled != "." && inside(want, spelled) && base == "" {
				matched, base, rel = true, roots[i], strings.TrimPrefix(strings.TrimPrefix(want, spelled), string(filepath.Separator))
			}
		}
	}
	switch {
	case !matched:
		return nil, errOutside
	case base == "": // only a root that does not resolve
		return nil, errNoFolder
	}
	probe := base
	if home, _ := os.UserHomeDir(); fsaccess.Protected(home, want) != "" {
		probe = want // Probe reads only the protected folder itself
	}
	if b := folderProbe(probe); b != nil {
		return &openedFolder{blocked: b}, nil
	}
	f, err := openInRoot(base, rel)
	if err != nil {
		return nil, openError(err)
	}
	real := realDir(want)
	root := inRoots(real, roots)
	if root == "" {
		_ = f.Close()
		return nil, errOutside
	}
	return &openedFolder{f: f, real: real, root: root}, nil
}

// openInRoot opens rel under root as a folder, through os.Root.
func openInRoot(root, rel string) (*os.File, error) {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rt.Close() }()
	if rel == "" {
		rel = "."
	}
	// O_DIRECTORY: a FIFO or file fails at once instead of blocking.
	f, err := rt.OpenFile(rel, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.IsDir() {
		_ = f.Close()
		return nil, errNotFolder
	}
	return f, nil
}

// openError maps an open or mkdir error under a root to its refusal.
func openError(err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return errExists
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR), errors.Is(err, errNotFolder):
		return errNoFolder
	case errors.Is(err, fs.ErrPermission):
		return errAccess
	}
	if errors.As(err, new(syscall.Errno)) {
		return err // a system error (EMFILE, EIO, ELOOP…): 500 failed
	}
	return errOutside // os.Root refused a link or .. that leaves the root
}

// refuseFolder answers a refusal and logs its reason.
func (s *Server) refuseFolder(w http.ResponseWriter, err error) {
	var fe *folderError
	if !errors.As(err, &fe) {
		fe = &folderError{http.StatusInternalServerError, "failed", "could not use that folder"}
	}
	s.log.Log(logSource, "web.folders_refused", "", map[string]any{"reason": fe.reason})
	writeJSON(w, fe.status, map[string]string{"error": fe.text, "reason": fe.reason})
}

// handleFolders is GET /api/folders (the roots) and GET /api/folders?path=
// (one folder and its child folders).
func (s *Server) handleFolders(w http.ResponseWriter, r *http.Request) {
	roots := realRoots(s.deps.ProjectRoots)
	if !r.URL.Query().Has("path") {
		list, blocked := []map[string]any{}, []fsaccess.Blocked{}
		for i, root := range s.deps.ProjectRoots {
			real := roots[i]
			row := map[string]any{"name": filepath.Base(real), "path": real, "display": displayPath(real)}
			if real == "" {
				row = map[string]any{"name": filepath.Base(root), "path": "", "display": displayPath(expandHome(root)), "missing": true}
			} else if b := folderProbe(real); b != nil {
				blocked = append(blocked, *b)
			}
			list = append(list, row)
		}
		writeJSON(w, http.StatusOK, map[string]any{"roots": list, "shell": s.term.shellAllowed(), "needs_access": blocked})
		return
	}
	of, err := s.openFolder(r.URL.Query().Get("path"), roots)
	if err == nil && of.blocked != nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []folderEntry{}, "truncated": false, "needs_access": []fsaccess.Blocked{*of.blocked}})
		return
	}
	if errors.Is(err, errAccess) {
		want := filepath.Clean(expandHome(strings.TrimSpace(r.URL.Query().Get("path"))))
		writeJSON(w, http.StatusOK, map[string]any{"entries": []folderEntry{}, "truncated": false, "needs_access": []fsaccess.Blocked{{Path: want, Reason: fsaccess.Denied}}})
		return
	}
	if err != nil {
		s.refuseFolder(w, err)
		return
	}
	defer func() { _ = of.f.Close() }()
	var parent *string
	if of.real != of.root {
		p := filepath.Dir(of.real)
		parent = &p
	}
	_, agents := s.deps.Supervisor.(AgentActions)
	answer := map[string]any{
		"path": of.real, "display": displayPath(of.real), "name": filepath.Base(of.real), "root": of.root, "parent": parent,
		"git": gitMark(of.real), "can_start": of.real != of.root && agents, "can_shell": s.term.shellAllowed(),
		"entries": []folderEntry{}, "truncated": false, "needs_access": []fsaccess.Blocked{},
	}
	entries, truncated, err := listFolders(of.f, of.real, roots)
	switch {
	case errors.Is(err, fs.ErrPermission):
		answer["needs_access"] = []fsaccess.Blocked{{Path: of.real, Reason: fsaccess.Denied}}
	case err != nil:
		s.refuseFolder(w, err)
		return
	default:
		answer["entries"], answer["truncated"] = entries, truncated
	}
	writeJSON(w, http.StatusOK, answer)
}

// expandHome turns a leading ~ into the home folder ("" without one).
func expandHome(p string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~"))
}

// listFolders reads the opened folder's child folders: no hidden names, a
// link only when it resolves inside a root (as its real path), sorted
// ignoring case, at most folderListCap kept of folderScanCap read.
func listFolders(f *os.File, real string, roots []string) ([]folderEntry, bool, error) {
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
				// Check the target as text first, so a link out is never
				// followed (no macOS prompt for a folder outside).
				target, err := os.Readlink(e.Path)
				if err != nil {
					continue
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(real, target)
				}
				if !slices.ContainsFunc(roots, func(r string) bool { return r != "" && inside(filepath.Clean(target), r) }) {
					continue
				}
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
// (JSON decoding already turns invalid UTF-8 into U+FFFD.)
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
		s.refuseFolder(w, errBadBody)
		return
	}
	of, err := s.makeFolder(req.Parent, req.Name, false)
	if err != nil {
		s.refuseFolder(w, err)
		return
	}
	path := filepath.Join(of.real, req.Name)
	writeJSON(w, http.StatusCreated, map[string]string{"path": path, "display": displayPath(path)})
}

// makeFolder makes the folder name in parent, which it returns (closed) once it
// passed the rail, also with the error of the making. noRepo refuses a parent in a
// git repository.
func (s *Server) makeFolder(parent, name string, noRepo bool) (*openedFolder, error) {
	if !validFolderName(name) {
		return nil, errBadName
	}
	roots := realRoots(s.deps.ProjectRoots)
	of, err := s.openFolder(parent, roots)
	if err == nil && of.blocked != nil {
		err = errAccess
	}
	if err != nil {
		return nil, err
	}
	_ = of.f.Close()
	if noRepo && inRepository(of.real) {
		return nil, errInRepo
	}
	rel, err := filepath.Rel(of.root, filepath.Join(of.real, name))
	if err != nil {
		return nil, errOutside
	}
	folderCreateGap()
	if err := mkdirInRoot(of.root, rel); err != nil {
		err = openError(err)
		if errors.Is(err, errOutside) {
			// Refused by os.Root: outside only if the parent no longer
			// passes the rail.
			if again, aerr := s.openFolder(parent, roots); aerr == nil {
				if again.f != nil {
					_ = again.f.Close()
				}
				err = errors.New("mkdir failed")
			}
		}
		return of, err
	}
	s.log.Log(logSource, "web.folder_created", "", nil)
	return of, nil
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
