package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// The folder picker's routes (dev/reference/ws-contract.md "Folders"): a test
// per rail, each named after the regression it catches.

// folderAnswer is the wire shape, with its own tags so a renamed JSON key
// fails here instead of being decoded by the same struct that wrote it.
type folderAnswer struct {
	Roots []struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Display string `json:"display"`
		Missing bool   `json:"missing"`
	} `json:"roots"`
	Shell     bool    `json:"shell"`
	Path      string  `json:"path"`
	Display   string  `json:"display"`
	Name      string  `json:"name"`
	Root      string  `json:"root"`
	Parent    *string `json:"parent"`
	Git       string  `json:"git"`
	CanStart  bool    `json:"can_start"`
	CanShell  bool    `json:"can_shell"`
	Truncated bool    `json:"truncated"`
	Entries   []struct {
		Name string `json:"name"`
		Path string `json:"path"`
		Link bool   `json:"link"`
		Git  string `json:"git"`
	} `json:"entries"`
	NeedsAccess []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"needs_access"`
	Error  string `json:"error"`
	Reason string `json:"reason"`
}

func (a folderAnswer) names() []string {
	var out []string
	for _, e := range a.Entries {
		out = append(out, e.Name)
	}
	return out
}

// getFolder asks GET /api/folders with a raw query ("" lists the roots).
func getFolder(t *testing.T, h *harness, rawQuery string) (int, folderAnswer, string) {
	t.Helper()
	u := h.http.URL + "/api/folders"
	if rawQuery != "" {
		u += "?" + rawQuery
	}
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var a folderAnswer
	_ = json.Unmarshal(raw, &a)
	return resp.StatusCode, a, string(raw)
}

func pathQuery(p string) string { return "path=" + url.QueryEscape(p) }

func mkdirs(t *testing.T, base string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(base, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func symlinkT(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// One level of child folders: files, hidden folders and .git are out, the
// git mark is this folder's own .git (never a parent's), names sort
// ignoring case, and the flags say what the phone may offer. Catches: files
// or hidden folders listed; a git mark that walks up; New space offered at
// a root; Up leaving the root; browsing wrongly gated on the shell switch.
func TestFoldersListAndFlags(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	mkdirs(t, root, "app/.git", "app/src", "Zed", "beta", ".hidden", ".git", "wt")
	writeT(t, filepath.Join(root, "README.md"), "x")
	writeT(t, filepath.Join(root, "wt/.git"), "gitdir: elsewhere")

	code, a, raw := getFolder(t, h, pathQuery(root))
	if code != http.StatusOK {
		t.Fatalf("root = %d %s", code, raw)
	}
	if got, want := a.names(), []string{"app", "beta", "lib", "wt", "Zed"}; !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
	git := map[string]string{}
	for _, e := range a.Entries {
		git[e.Name] = e.Git
	}
	if git["app"] != "repo" || git["wt"] != "worktree" || git["lib"] != "" {
		t.Errorf("git marks = %v", git)
	}
	if a.Path != root || a.Root != root || a.Parent != nil || a.CanStart || !a.CanShell {
		t.Errorf("at the root = %s", raw)
	}
	// app/src is inside a repo, but is not one: no walking up.
	if _, a, _ = getFolder(t, h, pathQuery(filepath.Join(root, "app/src"))); a.Git != "" {
		t.Errorf("app/src git = %q, want none (no walking up)", a.Git)
	}
	for _, shellOn := range []bool{true, false} {
		h.srv.shellOn.Store(shellOn)
		code, a, raw = getFolder(t, h, pathQuery(filepath.Join(root, "app")))
		if code != http.StatusOK || a.Parent == nil || *a.Parent != root || !a.CanStart || a.CanShell != shellOn || a.Git != "repo" || a.Name != "app" {
			t.Errorf("shell %v: app = %d %s", shellOn, code, raw)
		}
	}
}

// The rail for browsing and pasting. Every refusal is decided on the text
// before the disk, then on the real path; agent folders never widen it.
// Catches: a symlink escape followed; checking the text path instead of
// the real path; a prefix check before Clean or without the separator;
// "not a folder" vs "outside" revealing what exists; reusing shellDir's
// agent-folder loop; a relative path resolved against the daemon's folder.
func TestFoldersRail(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkdirs(t, outside, "secret-proj/sub")
	mkdirs(t, root+"-secret") // a sibling sharing the root's prefix
	symlinkT(t, filepath.Join(outside, "secret-proj"), filepath.Join(root, "out"))
	mkdirs(t, outside, "locked")
	if err := os.Chmod(filepath.Join(outside, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(outside, "locked"), 0o700) })
	symlinkT(t, filepath.Join(outside, "locked"), filepath.Join(root, "locked-out"))
	symlinkT(t, "lib", filepath.Join(root, "alias"))                         // relative, inside
	symlinkT(t, filepath.Join(root, "lib"), filepath.Join(root, "absalias")) // absolute, inside
	// Agents working outside the roots, local and remote.
	trackIn(t, h, "w1:p1", filepath.Join(outside, "secret-proj"))
	trackIn(t, h, "box~t4", filepath.Join(outside, "secret-proj"))

	outsideBody := ""
	for _, tc := range []struct {
		name, query string
		code        int
		reason      string
	}{
		{"symlink out", pathQuery(filepath.Join(root, "out")), 403, "outside_projects"},
		{"symlink out to a locked folder", pathQuery(filepath.Join(root, "locked-out")), 403, "outside_projects"},
		{"dot dot", pathQuery(root + "/app/../.."), 403, "outside_projects"},
		{"absolute link inside, pasted (os.Root opens no absolute link)", pathQuery(filepath.Join(root, "absalias")), 403, "outside_projects"},
		{"sibling prefix", pathQuery(root + "-secret"), 403, "outside_projects"},
		{"agent folder outside, existing", pathQuery(filepath.Join(outside, "secret-proj")), 403, "outside_projects"},
		{"empty", "path=", 400, "bad_path"},
		{"outside, missing", pathQuery(filepath.Join(outside, "nope")), 403, "outside_projects"},
		{"relative", pathQuery("app"), 400, "bad_path"},
		{"NUL", pathQuery(root + "/a\x00b"), 400, "bad_path"},
		{"too long", pathQuery("/" + strings.Repeat("a", 5000)), 400, "bad_path"},
		{"missing inside", pathQuery(filepath.Join(root, "nope")), 404, "not_a_folder"},
		{"a file inside", pathQuery(filepath.Join(root, "f.txt")), 404, "not_a_folder"},
	} {
		if tc.name == "a file inside" {
			writeT(t, filepath.Join(root, "f.txt"), "x")
		}
		code, a, raw := getFolder(t, h, tc.query)
		if code != tc.code || a.Reason != tc.reason {
			t.Errorf("%s: %d %s, want %d %s", tc.name, code, raw, tc.code, tc.reason)
		}
		if strings.Contains(raw, "secret-proj") || strings.Contains(raw, outside) {
			t.Errorf("%s: leaked the outside folder: %s", tc.name, raw)
		}
		if tc.reason == "outside_projects" {
			if outsideBody == "" {
				outsideBody = raw
			} else if raw != outsideBody {
				t.Errorf("%s: refusal %s differs from %s (an existence oracle)", tc.name, raw, outsideBody)
			}
		}
	}

	// The listing leaves the escaping link out without naming its target
	// and keeps the inside one, resolved.
	_, a, raw := getFolder(t, h, pathQuery(root))
	if slices.Contains(a.names(), "out") || strings.Contains(raw, outside) {
		t.Errorf("escaping link listed: %s", raw)
	}
	for _, name := range []string{"alias", "absalias"} {
		i := slices.Index(a.names(), name)
		if i < 0 || !a.Entries[i].Link || a.Entries[i].Path != filepath.Join(root, "lib") {
			t.Errorf("inside link %s = %s", name, raw)
		}
	}

	// Never wider than the shell: whatever the browser shows, shellDir
	// opens at the same real path.
	for _, p := range []string{root, filepath.Join(root, "app"), filepath.Join(root, "alias")} {
		_, a, _ := getFolder(t, h, pathQuery(p))
		got, err := h.srv.term.shellDir(p)
		if err != nil || got != a.Path {
			t.Errorf("%s: browser %q, shellDir %q %v", p, a.Path, got, err)
		}
	}
}

// A root configured through a symlink (macOS /var is /private/var) is
// browsable under both spellings, ~ is shown for a home reached through a
// link, and the roots list says which roots are missing. Catches: a text
// gate that only knows one spelling; a full path where ~ belongs; a
// missing root dropped or shown with a path.
func TestFoldersRoots(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	home := filepath.Dir(root)
	homeLink := filepath.Join(t.TempDir(), "home")
	symlinkT(t, home, homeLink)
	t.Setenv("HOME", homeLink)
	link := filepath.Join(home, "linked-root")
	symlinkT(t, root, link)
	h.srv.deps.ProjectRoots = []string{"~/linked-root", filepath.Join(home, "gone")}

	code, a, raw := getFolder(t, h, "")
	if code != http.StatusOK || len(a.Roots) != 2 || !a.Shell {
		t.Fatalf("roots = %d %s", code, raw)
	}
	r0, r1 := a.Roots[0], a.Roots[1]
	if r0.Path != root || r0.Display != "~/"+filepath.Base(root) || r0.Missing || r0.Name != filepath.Base(root) {
		t.Errorf("root 0 = %+v", r0)
	}
	if !r1.Missing || r1.Path != "" || r1.Display != "~/gone" {
		t.Errorf("missing root = %+v", r1)
	}
	for _, p := range []string{filepath.Join(homeLink, "linked-root", "app"), filepath.Join(root, "app"), "~/linked-root/app"} {
		if code, a, raw := getFolder(t, h, pathQuery(p)); code != http.StatusOK || a.Path != filepath.Join(root, "app") || a.Root != root {
			t.Errorf("%s = %d %s", p, code, raw)
		}
	}

	// Nested roots answer the same in any order (the outermost root
	// counts, as for a new agent), and a link into a second root is kept.
	second, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	symlinkT(t, second, filepath.Join(root, "two"))
	for _, roots := range [][]string{{filepath.Join(root, "app"), root, second}, {second, root, filepath.Join(root, "app")}} {
		h.srv.deps.ProjectRoots = roots
		code, a, raw := getFolder(t, h, pathQuery(filepath.Join(root, "app")))
		if code != http.StatusOK || !a.CanStart || a.Root != root || a.Parent == nil {
			t.Errorf("nested %v: %d %s", roots, code, raw)
		}
		_, a, raw = getFolder(t, h, pathQuery(root))
		if i := slices.Index(a.names(), "two"); i < 0 || a.Entries[i].Path != second {
			t.Errorf("link into a second root: %s", raw)
		}
	}
}

// Big folders are cut, not read to the end. Catches: unbounded answers or
// reads.
func TestFoldersTruncates(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	oldList, oldScan := folderListCap, folderScanCap
	t.Cleanup(func() { folderListCap, folderScanCap = oldList, oldScan })

	big := filepath.Join(root, "big")
	mkdirs(t, big, "a", "b", "c", "d")
	folderListCap = 3
	if _, a, raw := getFolder(t, h, pathQuery(big)); len(a.Entries) != 3 || !a.Truncated {
		t.Errorf("list cap: %s", raw)
	}
	folderListCap, folderScanCap = 100, 2
	if _, a, raw := getFolder(t, h, pathQuery(big)); len(a.Entries) > 2 || !a.Truncated {
		t.Errorf("scan cap: %s", raw)
	}
}

// A folder the system will not let the daemon read answers 200 with
// needs_access, so the phone shows its fix. Catches: a 500 or a hang on
// the macOS permission check (no probe before the read).
func TestFoldersNeedsAccess(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	h, _, root := newShellHarness(t, true)
	locked := filepath.Join(root, "locked")
	mkdirs(t, locked, "inner")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	code, a, raw := getFolder(t, h, pathQuery(locked))
	if code != http.StatusOK || len(a.Entries) != 0 || len(a.NeedsAccess) != 1 || a.NeedsAccess[0].Reason != "denied" {
		t.Errorf("locked = %d %s", code, raw)
	}
	code, raw = h.postJSON("/api/folders", map[string]string{"parent": locked, "name": "new"}, &a)
	if code != http.StatusForbidden || a.Reason != "needs_access" {
		t.Errorf("create in locked = %d %s", code, raw)
	}

	// A FIFO is not a folder: refused at once, never waited on.
	if err := syscall.Mkfifo(filepath.Join(root, "stuck"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, raw := getFolder(t, h, pathQuery(filepath.Join(root, "stuck"))); code != http.StatusNotFound {
		t.Errorf("fifo = %d %s", code, raw)
	}

	// The probe stands in for a macOS prompt that is waiting: the answer
	// says so, and only the root (or a protected folder) is probed, never a
	// path through a link that leaves the root.
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	symlinkT(t, outside, filepath.Join(root, "out"))
	old := folderProbe
	t.Cleanup(func() { folderProbe = old })
	var mu sync.Mutex
	var probed []string
	folderProbe = func(p string) *fsaccess.Blocked {
		mu.Lock()
		defer mu.Unlock()
		probed = append(probed, p)
		return &fsaccess.Blocked{Path: p, Reason: fsaccess.Slow}
	}
	code, a, raw = getFolder(t, h, pathQuery(filepath.Join(root, "app")))
	if code != http.StatusOK || len(a.NeedsAccess) != 1 || a.NeedsAccess[0].Reason != "slow" || len(a.Entries) != 0 {
		t.Errorf("slow = %d %s", code, raw)
	}
	getFolder(t, h, pathQuery(filepath.Join(root, "out", "x")))
	mu.Lock()
	defer mu.Unlock()
	if want := []string{root, root}; !slices.Equal(probed, want) {
		t.Errorf("probed %v, want only the root %v", probed, want)
	}
}

// New folder here: only a plain name, only at or below a root, never over
// something that exists. Catches each rail: a name with a separator, a
// hidden or dot name, an over-long or control-character name; a parent
// outside, through a link out, beside or above a root; overwriting a
// folder or a (dangling) symlink.
func TestFolderCreate(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	symlinkT(t, outside, filepath.Join(root, "out"))
	symlinkT(t, filepath.Join(outside, "dangling"), filepath.Join(root, "dangle"))

	for _, tc := range []struct {
		name, parent, folder string
		code                 int
		reason               string
	}{
		{"at a root", root, "new-app", 201, ""},
		{"inside a project", filepath.Join(root, "app"), "notes", 201, ""},
		{"255 bytes", root, strings.Repeat("a", 255), 201, ""},
		{"exists", root, "lib", 409, "exists"},
		{"dangling symlink name", root, "dangle", 409, "exists"},
		{"empty", root, "", 400, "bad_name"},
		{"dot", root, ".", 400, "bad_name"},
		{"dot dot", root, "..", 400, "bad_name"},
		{"hidden", root, ".cache", 400, "bad_name"},
		{"slash", root, "a/b", 400, "bad_name"},
		{"backslash", root, "a\\b", 400, "bad_name"},
		{"control", root, "a\nb", 400, "bad_name"},
		{"256 bytes", root, strings.Repeat("a", 256), 400, "bad_name"},
		{"parent outside", outside, "x", 403, "outside_projects"},
		{"parent links out", filepath.Join(root, "out"), "x", 403, "outside_projects"},
		{"parent above a root", filepath.Dir(root), "x", 403, "outside_projects"},
		{"parent gone", filepath.Join(root, "gone"), "x", 404, "not_a_folder"},
		{"parent relative", "app", "x", 400, "bad_path"},
	} {
		var a folderAnswer
		code, raw := h.postJSON("/api/folders", map[string]string{"parent": tc.parent, "name": tc.folder}, &a)
		if code != tc.code || a.Reason != tc.reason {
			t.Errorf("%s: %d %s, want %d %s", tc.name, code, raw, tc.code, tc.reason)
			continue
		}
		if code == 201 {
			want := filepath.Join(tc.parent, tc.folder)
			if fi, err := os.Stat(want); err != nil || !fi.IsDir() || a.Path != want {
				t.Errorf("%s: answered %s, on disk %v", tc.name, raw, err)
			}
		}
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Errorf("created outside the roots: %v", ents)
	}
	if _, err := os.Lstat(filepath.Join(outside, "dangling")); err == nil {
		t.Error("created through a dangling symlink")
	}
	var a folderAnswer
	if code, raw := h.rawPost("/api/folders", "{", &a); code != http.StatusBadRequest || a.Reason != "bad_body" {
		t.Errorf("bad body = %d %s", code, raw)
	}
}

// The parent is swapped for a link out of the root after the check and
// before the folder is made: the create still stays inside the root.
// Catches: making the folder by its text path (os.Mkdir) instead of
// relative to the opened root.
func TestFolderCreateRaceStaysInRoot(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "swap")
	mkdirs(t, root, "swap")
	old := folderCreateGap
	t.Cleanup(func() { folderCreateGap = old })
	folderCreateGap = func() {
		if err := os.Remove(parent); err != nil {
			t.Error(err)
		}
		symlinkT(t, outside, parent)
	}

	var a folderAnswer
	code, raw := h.postJSON("/api/folders", map[string]string{"parent": parent, "name": "new"}, &a)
	if code != http.StatusForbidden || a.Reason != "outside_projects" {
		t.Errorf("swapped parent = %d %s, want 403 outside_projects", code, raw)
	}
	if _, err := os.Lstat(filepath.Join(outside, "new")); err == nil {
		t.Error("the folder was made outside the root")
	}

	// A parent replaced by a file is gone, not outside.
	mkdirs(t, root, "swap2")
	parent = filepath.Join(root, "swap2")
	folderCreateGap = func() {
		if err := os.Remove(parent); err != nil {
			t.Error(err)
		}
		writeT(t, parent, "x")
	}
	code, raw = h.postJSON("/api/folders", map[string]string{"parent": parent, "name": "new"}, &a)
	if code != http.StatusNotFound || a.Reason != "not_a_folder" {
		t.Errorf("parent turned file = %d %s, want 404 not_a_folder", code, raw)
	}
}

// The handshake names both features, and the picker works without a live
// terminal (a mock herdr, as the app's fixture daemons run): the shell is
// simply not offered. Catches: a feature left out (the app would keep the
// typed path); the picker tied to the terminal or the shell switch.
func TestFoldersFeatures(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkdirs(t, root, "app")
	h.srv.deps.ProjectRoots = []string{root}
	f := h.srv.features()
	if !slices.Contains(f, wsproto.FeatureFolders) || !slices.Contains(f, wsproto.FeatureFoldersCreate) {
		t.Errorf("features %v lack folders", f)
	}
	code, a, raw := getFolder(t, h, pathQuery(filepath.Join(root, "app")))
	if code != http.StatusOK || !a.CanStart || a.CanShell {
		t.Errorf("no terminal: %d %s", code, raw)
	}
	h.srv.deps.ProjectRoots = nil
	if code, a, raw := getFolder(t, h, ""); code != http.StatusOK || a.Roots == nil || len(a.Roots) != 0 {
		t.Errorf("no roots: %d %s", code, raw)
	}
}
