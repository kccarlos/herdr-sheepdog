package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// makingProjects lets a test look at the disk while the project is made.
type makingProjects struct {
	*fakeProjects
	create func(projects.Create) (projects.Head, error)
}

func (m *makingProjects) Create(_ context.Context, _ string, in projects.Create) (projects.Head, error) {
	return m.create(in)
}

type spacesSupervisor struct {
	*supervisor.Supervisor
	spaces []supervisor.Space
}

func (s spacesSupervisor) Spaces(context.Context) (supervisor.SpacesView, error) {
	return supervisor.SpacesView{Spaces: s.spaces}, nil
}

// newFolderFixture is a paired device and one project root. Projects are made
// in a list, as the engine does, and refused when theirs is taken.
func newFolderFixture(t *testing.T) (*projectFixture, *makingProjects, string) {
	t.Helper()
	f := newProjectFixture(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.srv.deps.ProjectRoots = []string{root}
	m := &makingProjects{fakeProjects: f.api}
	m.create = func(in projects.Create) (projects.Head, error) {
		for _, h := range f.api.heads {
			if h.Folder == in.Folder && !h.Archived {
				return projects.Head{}, &factory.Refusal{Code: projects.CodeFolderTaken, Why: h.Name + " already works in this folder."}
			}
		}
		h := projects.Head{ID: "pnew", Name: in.Name, Folder: in.Folder}
		f.api.heads = append(f.api.heads, h)
		return h, nil
	}
	f.srv.deps.Projects = m
	return f, m, root
}

type newFolderAnswer struct {
	Parent, Name, Path, Display, Reason, Why string
	Exists                                   bool
	Parents                                  []struct{ Path, Display string }
}

func (f *projectFixture) newFolder(query ...string) (int, newFolderAnswer) {
	f.t.Helper()
	q := url.Values{}
	for i := 0; i < len(query); i += 2 {
		q.Set(query[i], query[i+1])
	}
	code, body := f.call("GET", "/api/folders/new?"+q.Encode(), "")
	b, _ := json.Marshal(body)
	var a newFolderAnswer
	if err := json.Unmarshal(b, &a); err != nil {
		f.t.Fatal(err)
	}
	return code, a
}

func (f *projectFixture) makeIn(parent, name, more string) (int, map[string]any) {
	f.t.Helper()
	b, _ := json.Marshal(map[string]string{"parent": parent, "name": name})
	code, body := f.call("POST", "/api/projects", `{"new_folder":`+string(b)+more+`}`)
	out, _ := body.(map[string]any)
	return code, out
}

// Guards against a name that leaves its place, hides the folder, reads as an
// option of a command, or is lost only because it is not Latin.
func TestCleanFolderName(t *testing.T) {
	for in, want := range map[string]string{
		"Garden site": "Garden site", "花园网站": "花园网站", "  Shop \n 2 ": "Shop 2", "web/api": "web-api", `a\b:c`: "a-b-c",
		"../../etc": "etc", ".env": "env", "-rf": "rf", "~": "", "..": "", "/": "", "  ": "", "?!": "", "v1.2.": "v1.2", "C++": "C++", "🚀": "🚀", "～": "～",
		"a\u202eb": "a b", "می\u200cروم": "می\u200cروم", "👩\u200d💻": "👩\u200d💻", "❤\ufe0f\u200d🔥 x": "❤\ufe0f\u200d🔥 x", "gar\u200dden": "gar den", "👩\u200d": "👩", "Inc.": "Inc",
	} {
		got := cleanFolderName(in)
		if got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
		if got != "" && (!validFolderName(got) || cleanFolderName(got) != got) {
			t.Errorf("%q gives %q, which would be refused", in, got)
		}
	}
}

// Guards against a folder proposed where the owner keeps none, outside the
// project folders, or in a repository, whose copies for threads would not have
// it. Nothing is made by asking.
func TestNewFolderPlaces(t *testing.T) {
	f, _, root := newFolderFixture(t)
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkdirs(t, root, "code/a", "code/b", "code/c", "sites/x", "mono/.git", "mono/p", "mono/q", "mono/r", "mono/s", "trees/t1", "trees/t2", "trees/t3", "trees/t4", "closed/y", "closed/z", "closed/w", "closed/v")
	for _, n := range []string{"t1", "t2", "t3", "t4"} {
		writeT(t, filepath.Join(root, "trees", n, ".git"), "gitdir: elsewhere")
	}
	paths := func(a newFolderAnswer) (out []string) {
		for _, p := range a.Parents {
			out = append(out, strings.TrimPrefix(p.Path, root))
		}
		return out
	}
	if _, a := f.newFolder(); !slices.Equal(paths(a), []string{""}) || a.Parent != root || a.Name != "" || a.Path != "" {
		t.Errorf("nothing is known = %+v, want the project root", a)
	}
	for _, p := range []string{"sites/x", "mono/p", "mono/q", "mono/r", "mono/s", "trees/t1", "trees/t2", "trees/t3", "trees/t4", "code/a"} {
		f.api.heads = append(f.api.heads, projects.Head{Folder: filepath.Join(root, p), Archived: true})
	}
	for _, p := range []string{"1", "2", "3", "4", "5"} {
		f.api.heads = append(f.api.heads, projects.Head{Folder: filepath.Join(other, p)})
	}
	f.srv.deps.Supervisor = spacesSupervisor{f.srv.deps.Supervisor.(*supervisor.Supervisor), []supervisor.Space{{Path: filepath.Join(root, "code/b")}, {Path: filepath.Join(root, "code/a")}, {Path: ""}, {Path: root}}}
	code, a := f.newFolder("name", "Garden")
	if code != http.StatusOK || !slices.Equal(paths(a), []string{"/code", "/sites", ""}) || a.Path != filepath.Join(root, "code/Garden") {
		t.Errorf("places = %d %v, folder %s", code, paths(a), a.Path)
	}
	if exists(a.Path) {
		t.Error("asking made the folder")
	}

	// Where the daemon may not write, nothing can be made.
	if os.Getuid() != 0 {
		closed := filepath.Join(root, "closed")
		for _, n := range []string{"y", "z", "w", "v"} {
			f.api.heads = append(f.api.heads, projects.Head{Folder: filepath.Join(closed, n)})
		}
		if err := os.Chmod(closed, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
		if _, a := f.newFolder(); slices.Contains(paths(a), "/closed") {
			t.Errorf("places = %v, one of them is read-only", paths(a))
		}
	}

	f.srv.deps.ProjectRoots = []string{filepath.Join(root, "gone")}
	if code, a := f.newFolder("name", "Garden"); code != http.StatusOK || a.Parents == nil || len(a.Parents) != 0 || a.Path != "" || a.Why != "No project folder is set" {
		t.Errorf("without a project folder = %d %+v, want no place", code, a)
	}
}

// A place the system keeps from the daemon is not proposed, and one that the
// person chose says so.
func TestNewFolderWithoutAccess(t *testing.T) {
	f, _, root := newFolderFixture(t)
	old := folderProbe
	t.Cleanup(func() { folderProbe = old })
	folderProbe = func(p string) *fsaccess.Blocked { return &fsaccess.Blocked{Path: p, Reason: fsaccess.Denied} }
	if code, a := f.newFolder("name", "x"); code != http.StatusOK || len(a.Parents) != 0 {
		t.Errorf("= %d %+v", code, a)
	}
	if code, a := f.newFolder("name", "x", "parent", root); code != http.StatusForbidden || a.Reason != "needs_access" {
		t.Errorf("chosen = %d %+v", code, a)
	}
	if code, body := f.makeIn(root, "x", ""); code != http.StatusConflict || body["code"] != projects.CodeFolder || !strings.HasPrefix(body["error"].(string), "This computer has not let") {
		t.Errorf("made = %d %v", code, body)
	}
}

// Guards against a proposal that is taken already: by files, by a file, by a
// link, by a project, or, on a Mac, by the same name in other letters.
func TestNewFolderNames(t *testing.T) {
	f, _, root := newFolderFixture(t)
	mkdirs(t, root, "garden/old", "garden 2", "empty", "busy", "Shop")
	writeT(t, filepath.Join(root, "notes"), "x")
	symlinkT(t, filepath.Join(root, "nowhere"), filepath.Join(root, "link"))
	f.api.heads = []projects.Head{{Folder: filepath.Join(root, "garden 2")}, {Folder: filepath.Join(root, "busy")}}
	want := map[string]string{"garden": "garden 3", "empty": "empty", "busy": "busy 2", "notes": "notes 2", "link": "link 2", "a/b": "a-b", "花园": "花园", strings.Repeat("长", 60): strings.Repeat("长", projects.MaxName)}
	if _, err := os.Stat(filepath.Join(root, "shop")); err == nil { // this disk takes them for one
		want["shop"] = "shop 2"
	}
	for name, to := range want {
		if code, a := f.newFolder("name", name, "parent", root); code != http.StatusOK || a.Name != to || a.Path != filepath.Join(root, to) || a.Parents != nil {
			t.Errorf("%s = %d %+v, want %s", name, code, a, to)
		}
	}
	if code, a := f.newFolder("name", "..", "parent", root); code != http.StatusBadRequest || a.Reason != "bad_name" {
		t.Errorf(".. = %d %+v", code, a)
	}
	if code, a := f.newFolder("name", "x", "parent", filepath.Dir(root)); code != http.StatusForbidden || a.Reason != "outside_projects" {
		t.Errorf("outside = %d %+v", code, a)
	}
}

// Guards against a project that gets another folder than the one shown, and
// against a way around the rails of the folder picker.
func TestProjectInANewFolder(t *testing.T) {
	f, m, root := newFolderFixture(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	symlinkT(t, outside, filepath.Join(root, "out"))
	mkdirs(t, root, "full/x", "left")
	var got projects.Create
	create := m.create
	m.create = func(in projects.Create) (projects.Head, error) {
		got = in
		if fi, err := os.Stat(in.Folder); err != nil || !fi.IsDir() {
			t.Errorf("the engine was asked before the folder was there: %v", err)
		}
		return create(in)
	}
	path := filepath.Join(root, "Garden site")
	code, body := f.makeIn(root, "Garden site", `,"name":"Garden site","goal":"Move it","kind":"codex"`)
	if code != http.StatusCreated || body["folder"] != path || !reflect.DeepEqual(got, projects.Create{Folder: path, Name: "Garden site", Goal: "Move it", Kind: "codex"}) {
		t.Errorf("made = %d %v, the engine got %+v", code, body, got)
	}
	// The daemon started anew meanwhile and knows no key: the project is found, and there is no second folder.
	if code, body = f.makeIn(root, "Garden site", ""); code != http.StatusConflict || body["code"] != projects.CodeFolderTaken || body["folder"] != path {
		t.Errorf("again = %d %v", code, body)
	}
	writeT(t, filepath.Join(path, "index.html"), "x")
	if code, body = f.makeIn(root, "Garden site", ""); code != http.StatusConflict || body["code"] != projects.CodeFolderTaken {
		t.Errorf("again, with files = %d %v", code, body)
	}
	// Left empty by a start that was cut off.
	if code, body = f.makeIn(root, "left", ""); code != http.StatusCreated || body["folder"] != filepath.Join(root, "left") {
		t.Errorf("an empty folder = %d %v", code, body)
	}
	got = projects.Create{}
	for _, c := range []struct{ parent, name, code string }{
		{root, "full", projects.CodeFolderExists}, {root, "out", projects.CodeFolderExists},
		{root, "", projects.CodeFolder}, {root, "..", projects.CodeFolder}, {root, "a/b", projects.CodeFolder}, {root, ".env", projects.CodeFolder}, {root, "-rf", projects.CodeFolder},
		{outside, "x", projects.CodeFolder}, {filepath.Join(root, "out"), "x", projects.CodeFolder}, {filepath.Dir(root), "x", projects.CodeFolder}, {filepath.Join(root, "gone"), "x", projects.CodeFolder}, {"", "x", projects.CodeFolder},
	} {
		if code, body := f.makeIn(c.parent, c.name, ""); code != http.StatusConflict || body["code"] != c.code || got.Folder != "" {
			t.Errorf("%s in %s = %d %v, the engine got %+v", c.name, c.parent, code, body, got)
		}
	}
	if code, body := f.call("POST", "/api/projects", `{"folder":"`+root+`","new_folder":{"parent":"`+root+`","name":"two"}}`); code != http.StatusBadRequest || exists(filepath.Join(root, "two")) {
		t.Errorf("both folders = %d %v", code, body)
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Errorf("made outside the project folders: %v", ents)
	}
	if !slices.Contains(f.srv.features(), wsproto.FeatureProjectNewFolder) {
		t.Error("no client is told of it")
	}
}

// Only a paired device makes a folder this way: an agent on this computer may not.
func TestNewFolderNeedsADevice(t *testing.T) {
	f, _, root := newFolderFixture(t)
	var out map[string]any
	code, raw := f.postJSON("/api/projects", map[string]any{"new_folder": map[string]string{"parent": root, "name": "x"}}, &out)
	if code != http.StatusForbidden || out["code"] != projects.CodeProofRequired || exists(filepath.Join(root, "x")) {
		t.Errorf("without a device = %d %s", code, raw)
	}
}

// Guards the one place that removes a folder: only one that this request made,
// that is empty and where nothing was started.
func TestNewFolderAfterARefusal(t *testing.T) {
	f, m, root := newFolderFixture(t)
	mkdirs(t, root, "mine")
	path := ""
	for _, c := range []struct {
		name, folder, code string
		then               func()
		stays              bool
	}{
		{"nothing was started", "a", projects.CodeTooManyProjects, nil, false},
		{"something is in it", "b", projects.CodeUnreachable, func() { writeT(t, filepath.Join(path, "note"), "x") }, true},
		{"its terminal may be there", "c", projects.CodeStartFailed, nil, true},
		{"it was there before", "mine", projects.CodeTooManyProjects, nil, true},
		{"a project has it now", "d", projects.CodeTooManyProjects, func() { f.api.heads = append(f.api.heads, projects.Head{Folder: path}) }, true},
		{"it is a file now", "e", projects.CodeTooManyProjects, func() {
			if err := os.Remove(path); err != nil {
				t.Error(err)
			}
			writeT(t, path, "x")
		}, true},
	} {
		path = filepath.Join(root, c.folder)
		m.create = func(projects.Create) (projects.Head, error) {
			if c.then != nil {
				c.then()
			}
			return projects.Head{}, &factory.Refusal{Code: c.code, Why: "No."}
		}
		code, body := f.makeIn(root, c.folder, "")
		named := body["folder"] == path
		if code != projects.Status[c.code] || body["code"] != c.code || exists(path) != c.stays || named != c.stays {
			t.Errorf("%s: %d %v, on disk %v, want %v", c.name, code, body, exists(path), c.stays)
		}
	}
}

// The parent becomes a link out of the project folders after the project was
// refused: what is removed is not what is there now.
func TestNewFolderRemovalStaysInRoot(t *testing.T) {
	f, m, root := newFolderFixture(t)
	outside := t.TempDir()
	mkdirs(t, outside, "x")
	mkdirs(t, root, "in")
	m.create = func(projects.Create) (projects.Head, error) {
		if err := os.Rename(filepath.Join(root, "in"), filepath.Join(root, "moved")); err != nil {
			t.Error(err)
		}
		symlinkT(t, outside, filepath.Join(root, "in"))
		return projects.Head{}, &factory.Refusal{Code: projects.CodeTooManyProjects, Why: "No."}
	}
	if code, body := f.makeIn(filepath.Join(root, "in"), "x", ""); code != http.StatusConflict || !exists(filepath.Join(outside, "x")) {
		t.Errorf("= %d %v, and a folder outside was removed", code, body)
	}
}

// Guards against removing a folder that only has the name of the one this
// request made: the person's own, put there while the project was refused.
func TestNewFolderRemovalOnlyOfItsOwn(t *testing.T) {
	for name, swap := range map[string]func(t *testing.T, root, path string){
		"the folder was replaced": func(t *testing.T, root, path string) {
			if err := os.Remove(path); err != nil {
				t.Error(err)
			}
			mkdirs(t, root, "in/x")
		},
		"the place leads to another one": func(t *testing.T, root, _ string) {
			mkdirs(t, root, "theirs/x")
			if err := os.Rename(filepath.Join(root, "in"), filepath.Join(root, "moved")); err != nil {
				t.Error(err)
			}
			symlinkT(t, "theirs", filepath.Join(root, "in"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, m, root := newFolderFixture(t)
			mkdirs(t, root, "in")
			path := filepath.Join(root, "in", "x")
			m.create = func(projects.Create) (projects.Head, error) {
				swap(t, root, path)
				return projects.Head{}, &factory.Refusal{Code: projects.CodeTooManyProjects, Why: "No."}
			}
			if code, body := f.makeIn(filepath.Join(root, "in"), "x", ""); code != http.StatusConflict || !exists(path) {
				t.Errorf("= %d %v, and a folder that this request did not make was removed", code, body)
			}
		})
	}
}

// Guards against a refused request that takes the folder from under another one
// that is making its project there at that moment.
func TestNewFolderOfTwoRequests(t *testing.T) {
	for name, second := range map[string]string{
		"both ask for a new one": `{"new_folder":{"parent":"ROOT","name":"x"}}`,
		"one names the folder":   `{"folder":"ROOT/x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f, m, root := newFolderFixture(t)
			path := filepath.Join(root, "x")
			inFirst, inSecond, firstDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			m.create = func(in projects.Create) (projects.Head, error) {
				if calls.Add(1) == 1 {
					close(inFirst)
					<-inSecond
					return projects.Head{}, &factory.Refusal{Code: projects.CodeNotKind, Why: "No."}
				}
				close(inSecond)
				<-firstDone
				return projects.Head{ID: "p2", Folder: in.Folder}, nil
			}
			go func() {
				defer close(firstDone)
				if code, body := f.makeIn(root, "x", ""); code != projects.Status[projects.CodeNotKind] {
					t.Errorf("first = %d %v", code, body)
				}
			}()
			<-inFirst
			if code, body := f.call("POST", "/api/projects", strings.ReplaceAll(second, "ROOT", root)); code != http.StatusCreated || !exists(path) {
				t.Errorf("second = %d %v, its folder is there: %v", code, body, exists(path))
			}
		})
	}
}

// Guards against a folder in a repository when a client names the place itself:
// only the proposals kept to it.
func TestNewFolderNotInARepository(t *testing.T) {
	f, _, root := newFolderFixture(t)
	mkdirs(t, root, "mono/.git", "mono/apps", "tree/sub")
	writeT(t, filepath.Join(root, "tree", ".git"), "gitdir: elsewhere")
	for _, in := range []string{"mono", "mono/apps", "mono/.git", "tree/sub"} {
		parent := filepath.Join(root, in)
		if code, a := f.newFolder("name", "x", "parent", parent); code != http.StatusConflict || a.Reason != "in_repository" {
			t.Errorf("asked for %s = %d %+v", in, code, a)
		}
		if code, body := f.makeIn(parent, "x", ""); code != http.StatusConflict || body["code"] != projects.CodeFolder || exists(filepath.Join(parent, "x")) {
			t.Errorf("made in %s = %d %v", in, code, body)
		}
	}
}

// Guards against New folder that is missing without a word.
func TestNewFolderSaysWhyThereIsNoPlace(t *testing.T) {
	f, _, root := newFolderFixture(t)
	for _, c := range []struct {
		name  string
		roots []string
		why   string
	}{
		{"none is set", nil, "No project folder is set"},
		{"it is gone", []string{filepath.Join(root, "gone")}, "No project folder is set"},
		{"in a repository", []string{filepath.Join(root, "mono", "apps")}, "Your project folders are in a Git repository"},
		{"closed", []string{filepath.Join(root, "closed")}, "Sheepdog cannot write in your project folders"},
		{"one is free", []string{filepath.Join(root, "mono", "apps"), filepath.Join(root, "free")}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			mkdirs(t, root, "mono/.git", "mono/apps", "closed", "free")
			closed := filepath.Join(root, "closed")
			if err := os.Chmod(closed, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
			if c.name == "closed" && os.Getuid() == 0 {
				t.Skip("root may write everywhere")
			}
			f.srv.deps.ProjectRoots = c.roots
			if code, a := f.newFolder(); code != http.StatusOK || a.Why != c.why || (len(a.Parents) == 0) != (c.why != "") {
				t.Errorf("= %d %+v, want %q", code, a, c.why)
			}
		})
	}
}

// Guards against "makes" for a folder that is there, and against a refusal that
// sends the person to a folder that is not theirs to use.
func TestNewFolderThatIsThere(t *testing.T) {
	f, _, root := newFolderFixture(t)
	mkdirs(t, root, "left", "full/x")
	for name, want := range map[string]bool{"left": true, "full": false, "new": false} {
		if code, a := f.newFolder("name", name, "parent", root); code != http.StatusOK || a.Exists != want {
			t.Errorf("%s = %d %+v, want exists %v", name, code, a, want)
		}
	}
	for _, c := range []struct{ name, project, fix string }{
		{"full", "", "Sheepdog proposes full 2 instead."},
		{"full", "left", "Sheepdog proposes left instead."},
	} {
		code, body := f.makeIn(root, c.name, `,"name":"`+c.project+`"`)
		if code != http.StatusConflict || body["code"] != projects.CodeFolderExists || body["fix"] != c.fix || !strings.HasPrefix(body["error"].(string), "The name full is taken now in ") {
			t.Errorf("= %d %v, want %q", code, body, c.fix)
		}
	}
}
