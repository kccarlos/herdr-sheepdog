package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

// A new folder for a new project (dev/reference/ws-contract.md "Folders", feature
// project-new-folder). GET /api/folders/new says where it would be and what it
// would be called, POST /api/projects with "new_folder" makes exactly that. The
// rail is the picker's: openFolder and mkdirInRoot. Nothing here deletes a
// folder that holds anything.

const (
	newFolderParents = 6  // places offered
	newFolderNumbers = 99 // "garden 2" to "garden 99"
)

var (
	errNoName = &folderError{http.StatusBadRequest, "bad_name", "a folder cannot be called that: the name needs a letter or a digit"}
	errInRepo = &folderError{http.StatusConflict, "in_repository", "that place is inside a git repository"}
)

// joins: a joiner beside r shapes the word or the sign, as in Persian or in an
// emoji of two people. Beside other letters nobody would see it.
func joins(r rune) bool {
	return r > unicode.MaxASCII && (unicode.IsSymbol(r) || unicode.IsMark(r) || unicode.IsLetter(r) && !unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic))
}

// folderText is flow.CleanText, but keeps the joiners that a name needs.
func folderText(raw string) string {
	in := []rune(raw)
	out := slices.Clone(in)
	for i, r := range in {
		if (r == '\u200c' || r == '\u200d') && i > 0 && i+1 < len(in) && joins(in[i-1]) && joins(in[i+1]) {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			out[i] = ' '
		}
	}
	return strings.Join(strings.Fields(string(out)), " ")
}

// fitFolderName is the name that a folder gets for a project called name.
func fitFolderName(name string) string {
	return cleanFolderName(flow.CapRunes(folderText(name), projects.MaxName))
}

// cleanFolderName makes a project's name one that a folder can have, in any
// script: one component, and no first character that hides it or that a command
// takes for an option or for home. "" when nothing is left.
func cleanFolderName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:`, r) { // Finder shows a : as /
			return '-'
		}
		return r
	}, folderText(name))
	name = strings.TrimRight(strings.TrimLeft(name, ".-~ "), ".- ")
	if !strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSymbol(r) }) {
		return ""
	}
	return name
}

// openProjectFolders are the folders that open projects work in.
func (s *Server) openProjectFolders() map[string]bool {
	out := map[string]bool{}
	for _, h := range s.projectHeads() {
		out[h.Folder] = true
	}
	return out
}

// unusedFolder: path is an empty folder that is called exactly so and has no
// open project. Such a one is as good as new: a start that was cut off left it.
// Exactly: on a Mac "garden" also finds "Garden", and two spellings of one
// folder would be two projects in it.
func unusedFolder(path string, taken map[string]bool) bool {
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() || taken[path] {
		return false
	}
	inside, err := os.ReadDir(path)
	if err != nil || len(inside) != 0 {
		return false
	}
	beside, err := os.ReadDir(filepath.Dir(path))
	return err == nil && slices.ContainsFunc(beside, func(d fs.DirEntry) bool { return d.Name() == filepath.Base(path) })
}

// freeFolderName is name, or name with the first number that is free in parent.
func freeFolderName(parent, name string, taken map[string]bool) string {
	for n := 1; n <= newFolderNumbers; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s %d", name, n)
		}
		path := filepath.Join(parent, try)
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) || unusedFolder(path, taken) {
			return try
		}
	}
	return ""
}

// inRepository: git would take dir for a part of a repository. A thread there
// works in a copy of the repository, which does not have the new folder.
func inRepository(dir string) bool {
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

type folderPlace struct {
	Path    string `json:"path"`
	Display string `json:"display"`
}

// folderPlaces are where a new folder can go, the best first: where most folders
// of projects and spaces are, then the project roots. Only inside the roots, and
// only where the daemon may write.
func (s *Server) folderPlaces(ctx context.Context, roots []string) []folderPlace {
	used, order, seen := map[string]int{}, []string{}, map[string]bool{}
	add := func(folder string) {
		if folder == "" || seen[folder] || inRoots(folder, roots) == "" || gitMark(folder) == "worktree" {
			return
		}
		seen[folder] = true
		parent := filepath.Dir(folder)
		if used[parent]++; used[parent] == 1 {
			order = append(order, parent)
		}
	}
	if s.deps.Projects != nil {
		for _, h := range s.deps.Projects.Heads() { // the archived ones too, the newest first
			add(h.Folder)
		}
	}
	if a, ok := s.deps.Supervisor.(AgentActions); ok {
		if v, err := a.Spaces(ctx); err == nil {
			for _, sp := range v.Spaces {
				add(sp.Path)
			}
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return used[b] - used[a] })
	out := []folderPlace{}
	for _, p := range append(order, roots...) {
		if p == "" || len(out) == newFolderParents || slices.ContainsFunc(out, func(o folderPlace) bool { return o.Path == p }) {
			continue
		}
		of, err := s.openFolder(p, roots)
		if err != nil || of.blocked != nil {
			continue
		}
		_ = of.f.Close()
		if of.real == p && !inRepository(p) && unix.Access(p, unix.W_OK) == nil {
			out = append(out, folderPlace{Path: p, Display: displayPath(p)})
		}
	}
	return out
}

// whyNoPlace says in a few words why folderPlaces has none.
func (s *Server) whyNoPlace(roots []string) string {
	there := slices.DeleteFunc(slices.Clone(roots), func(r string) bool { return r == "" || !isDir(r) })
	switch {
	case len(there) == 0:
		return "No project folder is set"
	case !slices.ContainsFunc(there, func(r string) bool { return !inRepository(r) }):
		return "Your project folders are in a Git repository"
	}
	return "Sheepdog cannot write in your project folders"
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// handleFolderNew is GET /api/folders/new?name=&parent=: what a new folder for a
// project of that name would be. It makes nothing.
func (s *Server) handleFolderNew(w http.ResponseWriter, r *http.Request) {
	roots, q := realRoots(s.deps.ProjectRoots), r.URL.Query()
	answer, parent := map[string]any{}, q.Get("parent")
	if parent == "" {
		places := s.folderPlaces(r.Context(), roots)
		answer["parents"] = places
		if len(places) == 0 {
			answer["why"] = s.whyNoPlace(roots)
			writeJSON(w, http.StatusOK, answer)
			return
		}
		parent = places[0].Path
	}
	of, err := s.openFolder(parent, roots)
	if err == nil && of.blocked != nil {
		err = errAccess
	}
	if err != nil {
		s.refuseFolder(w, err)
		return
	}
	_ = of.f.Close()
	if inRepository(of.real) {
		s.refuseFolder(w, errInRepo)
		return
	}
	answer["parent"], answer["parent_display"] = of.real, displayPath(of.real)
	if name := q.Get("name"); folderText(name) != "" {
		if name = fitFolderName(name); name == "" {
			s.refuseFolder(w, errNoName)
			return
		}
		if name = freeFolderName(of.real, name, s.openProjectFolders()); name == "" {
			s.refuseFolder(w, errExists)
			return
		}
		path := filepath.Join(of.real, name)
		answer["name"], answer["path"], answer["display"] = name, path, displayPath(path)
		if _, err := os.Lstat(path); err == nil {
			answer["exists"] = true // empty, and without a project: it is used
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// newFolder is "new_folder" of POST /api/projects: parent and name as
// GET /api/folders/new gave them.
type newFolder struct {
	Parent string `json:"parent"`
	Name   string `json:"name"`
}

// projectFolder is the folder of a project that asked for a new one.
type projectFolder struct {
	path, root string
	made       *os.File // the folder that this request made; nil: it was there, unused
}

// foldersInUse counts the requests that make a project in a folder now, by its
// path. mu also covers the making and the removing of a new folder, so that none
// goes from under a request that has just found it.
type foldersInUse struct {
	mu sync.Mutex
	n  map[string]int
}

func (u *foldersInUse) addLocked(path string) {
	if u.n == nil {
		u.n = map[string]int{}
	}
	u.n[path]++
}

// use counts path until done.
func (u *foldersInUse) use(path string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.addLocked(path)
}

func (u *foldersInUse) done(path string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.n[path]--; u.n[path] <= 0 {
		delete(u.n, path)
	}
}

// makeProjectFolder makes the folder that the person was shown, or refuses. It
// never takes another name by itself: when the name is taken by now, the refusal
// names the one that is proposed next for a project called project. Without an error the folder counts as in
// use, and freeProjectFolder ends that.
func (s *Server) makeProjectFolder(in newFolder, project string) (projectFolder, error) {
	if in.Name == "" || cleanFolderName(in.Name) != in.Name {
		return projectFolder{}, folderRefusal(errBadName)
	}
	s.projectFolders.mu.Lock()
	defer s.projectFolders.mu.Unlock()
	of, err := s.makeFolder(in.Parent, in.Name, true)
	if of == nil {
		return projectFolder{}, folderRefusal(err)
	}
	out := projectFolder{path: filepath.Join(of.real, in.Name), root: of.root}
	// It is there: left by a start that was cut off, or the project is there
	// already and this is a second try. The engine says so then.
	if errors.Is(err, errExists) {
		taken := s.openProjectFolders()
		if taken[out.path] || unusedFolder(out.path, taken) {
			s.projectFolders.addLocked(out.path)
			return out, nil
		}
		return projectFolder{}, &folderLeft{out.path, nameTaken(of.real, in.Name, freeFolderName(of.real, cmp.Or(fitFolderName(project), in.Name), taken))}
	}
	if err != nil {
		return projectFolder{}, folderRefusal(err)
	}
	// Held open, so that its number on the disk is given to no other folder.
	// Without it the folder is never removed.
	if rel, err := filepath.Rel(of.root, out.path); err == nil {
		out.made, _ = openInRoot(of.root, rel)
	}
	s.projectFolders.addLocked(out.path)
	return out, nil
}

func (s *Server) freeProjectFolder(f projectFolder) {
	if f.made != nil {
		_ = f.made.Close()
	}
	s.projectFolders.done(f.path)
}

// nameTaken: something got the name after the person was shown it. next: the
// name that is free now.
func nameTaken(parent, name, next string) error {
	out := &factory.Refusal{Code: projects.CodeFolderExists, Why: fmt.Sprintf("The name %s is taken now in %s.", name, displayPath(parent)), Fix: "Give the project another name."}
	if next != "" {
		out.Fix = fmt.Sprintf("Sheepdog proposes %s instead.", next)
	}
	return out
}

// folderRefusal is a refusal of the picker as one of a project.
func folderRefusal(err error) error {
	why := "the folder could not be made"
	var fe *folderError
	if errors.As(err, &fe) {
		why = fe.text
	}
	first, n := utf8.DecodeRuneInString(why)
	return &factory.Refusal{Code: projects.CodeFolder, Why: string(unicode.ToUpper(first)) + why[n:] + ".", Fix: "Choose another place or name."}
}

// folderLeft is a refusal with the folder that is there all the same.
type folderLeft struct {
	path string
	err  error
}

func (e *folderLeft) Error() string { return e.err.Error() }
func (e *folderLeft) Unwrap() error { return e.err }

// dropProjectFolder takes the folder away again when this request made it, it is
// still empty, nothing was started in it and no other request uses it. Otherwise it stays, and the refusal
// names it, so that the next try can use it.
func (s *Server) dropProjectFolder(f projectFolder, err error) error {
	var ref *factory.Refusal
	s.projectFolders.mu.Lock()
	defer s.projectFolders.mu.Unlock()
	// After a failed start its terminal may still be closing there.
	if f.made != nil && errors.As(err, &ref) && ref.Code != projects.CodeStartFailed && s.projectFolders.n[f.path] == 1 &&
		!s.openProjectFolders()[f.path] && removeEmptyFolder(f.root, f.path, f.made) == nil {
		s.log.Log(logSource, "web.folder_removed", "", nil)
		return err
	}
	return &folderLeft{f.path, err}
}

// removeEmptyFolder removes path below root when it is still the folder made, not
// another one that took its name. The system refuses it for a folder that holds
// anything and for a file, also when that came just now.
func removeEmptyFolder(root, path string, made *os.File) error {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	parent, err := openInRoot(root, filepath.Dir(rel))
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	var was, is unix.Stat_t
	if err := unix.Fstat(int(made.Fd()), &was); err != nil {
		return err
	}
	if err := unix.Fstatat(int(parent.Fd()), filepath.Base(rel), &is, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if was.Dev != is.Dev || was.Ino != is.Ino {
		return errors.New("another folder has its name now")
	}
	return unix.Unlinkat(int(parent.Fd()), filepath.Base(rel), unix.AT_REMOVEDIR)
}
