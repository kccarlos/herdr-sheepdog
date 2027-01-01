package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "This branch" has what was committed since the base as well as what was not,
// keeps the Files rule for both, takes the nearer of origin's and the local
// base, runs no filter program, and reads a file name as a name.
func TestChangesBranch(t *testing.T) {
	dir := codeRepo(t)
	// This computer's main is ahead of origin's: the branch left this one.
	gitT(t, dir, "switch", "-q", "main")
	commitT(t, dir, "mine.txt", "on main\n")
	gitT(t, dir, "switch", "-qC", "work")
	commitT(t, dir, ".env", "KEY=committed\n")
	commitT(t, dir, "*", "star\n")
	commitT(t, dir, "done.txt", "done\n")
	writeT(t, filepath.Join(dir, ".env"), "KEY=private\n")
	writeT(t, filepath.Join(dir, "*"), "star\nmore\n")
	writeT(t, filepath.Join(dir, "new.txt"), "new\n")
	marker := filepath.Join(t.TempDir(), "ran")
	writeT(t, filepath.Join(dir, ".git", "info", "attributes"), "*.txt filter=x\n")
	gitT(t, dir, "config", "filter.x.clean", "touch "+marker+"; cat")
	writeT(t, filepath.Join(dir, "done.txt"), "done\n") // touched: git reads it again

	h := newHarness(t, harnessOpts{})
	trackIn(t, h, "w1:p1", dir)
	var got ChangesResponse
	if code := h.getJSON(windowPath("w1:p1", "changes")+"?view=branch", &got); code != http.StatusOK {
		t.Fatalf("branch = %d", code)
	}
	var paths []string
	for _, f := range got.Files {
		paths = append(paths, f.Path+" "+f.Status)
	}
	if want := "* added,done.txt added,new.txt untracked"; strings.Join(paths, ",") != want || got.Hidden != 1 || got.Base != "main" || got.View != "branch" || got.Added != 4 {
		t.Fatalf("got %q, want %q: %+v", strings.Join(paths, ","), want, got)
	}
	var d DiffResponse
	if code := h.getJSON(windowPath("w1:p1", "changes/*")+"?view=branch", &d); code != http.StatusOK || !strings.Contains(d.Diff, "+more") || strings.Contains(d.Diff, "KEY=") {
		t.Fatalf("star = %d %q", code, d.Diff)
	}
	if code := h.getJSON(windowPath("w1:p1", "changes/.env")+"?view=branch", nil); code != http.StatusForbidden {
		t.Errorf(".env = %d", code)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("a filter ran: %v", err)
	}
	// The same name in today's view is a name too.
	gitT(t, dir, "config", "--unset", "filter.x.clean")
	d = DiffResponse{}
	if code := h.getJSON(windowPath("w1:p1", "changes/*"), &d); code != http.StatusOK || strings.Contains(d.Diff, "KEY=") {
		t.Errorf("star, not committed = %d %q", code, d.Diff)
	}
}

// The base is offered only where there is one and the agent is not on it.
func TestChangesBase(t *testing.T) {
	dir := codeRepo(t)
	h := newHarness(t, harnessOpts{})
	trackIn(t, h, "w1:p1", dir)
	look := func(want string, code int) {
		t.Helper()
		var got ChangesResponse
		h.getJSON(windowPath("w1:p1", "changes"), &got)
		if got.Base != want {
			t.Errorf("base = %q, want %q", got.Base, want)
		}
		if c := h.getJSON(windowPath("w1:p1", "changes")+"?view=branch", nil); c != code {
			t.Errorf("branch view = %d, want %d", c, code)
		}
	}
	look("main", http.StatusOK)
	gitT(t, dir, "switch", "-q", "main")
	look("", http.StatusNotFound)
	gitT(t, dir, "switch", "-q", "--orphan", "alone")
	commitT(t, dir, "z", "z\n")
	look("", http.StatusNotFound)
}

// A file's hash stays while its diff does, and changes with it: a "Viewed"
// mark hangs on it.
func TestChangesHash(t *testing.T) {
	dir := codeRepo(t)
	h := newHarness(t, harnessOpts{})
	trackIn(t, h, "w1:p1", dir)
	hash := func() string {
		t.Helper()
		var got ChangesResponse
		h.getJSON(windowPath("w1:p1", "changes"), &got)
		if len(got.Files) != 1 || got.Files[0].Hash == "" {
			t.Fatalf("files = %+v", got.Files)
		}
		return got.Files[0].Hash
	}
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	first := hash()
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	if hash() != first {
		t.Error("writing the same again changed it")
	}
	writeT(t, filepath.Join(dir, "a.txt"), "six\n") // the same counts
	if hash() == first {
		t.Error("another line kept it")
	}
	// The same file now, against another commit.
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	commitT(t, dir, "a.txt", "mid\n")
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	if hash() == first {
		t.Error("another old side kept it")
	}
}
