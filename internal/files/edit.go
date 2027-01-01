package files

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// EditTarget is the file that an agent asks to change, as it is now.
type EditTarget struct {
	// Rel is its path from the agent's folder, with "/".
	Rel string
	// Sensitive: a name on the path, or on that of the file a link leads to, is
	// hidden for safety. Text is then for counting lines, and for nothing else:
	// no screen, log or message may have it.
	Sensitive bool
	Exists    bool
	Binary    bool
	Text      string
}

// worktree is the folder of an agent that Claude Code gave a copy of the project of
// its own: a working folder like any other, though it lies in Claude Code's.
var worktree = regexp.MustCompile(`/\.claude/worktrees/([^/]+(/|$))`)

func sensitiveFolder(p string) bool { return SensitivePath(worktree.ReplaceAllString(p, "/$1")) }

// ForEdit reads the file at path, as an agent names it, for the change the agent
// asks to make (internal/edit). It has to lie in dir, the agent's folder, also
// after its links; private folders, a file that is no regular one and one over
// TextMax are refused. A file that is not there yet is no error.
func ForEdit(dir, path string, private ...string) (EditTarget, error) {
	if dir == "" || !filepath.IsAbs(path) {
		return EditTarget{}, ErrBadPath
	}
	if err := checkRoot(dir, sensitiveFolder, private); err != nil {
		return EditTarget{}, err
	}
	root, real := resolvePath(dir), resolvePath(path)
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == "." || !pathContains(root, real) {
		return EditTarget{}, ErrOutside
	}
	t := EditTarget{Rel: filepath.ToSlash(rel), Sensitive: SensitivePath(filepath.ToSlash(rel))}
	if spelled, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path)); err == nil && spelled != ".." && !strings.HasPrefix(spelled, ".."+string(filepath.Separator)) {
		t.Rel = filepath.ToSlash(spelled)
		t.Sensitive = t.Sensitive || SensitivePath(t.Rel)
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return EditTarget{}, osErr(err)
	}
	defer func() { _ = r.Close() }()
	f, info, err := (&Root{root: r}).openAt(rel)
	if errors.Is(err, ErrNotFound) {
		if _, err := os.Lstat(path); err == nil {
			return EditTarget{}, ErrOutside // a link to nowhere: who writes it writes there
		}
		return t, nil
	}
	if err != nil {
		return EditTarget{}, err
	}
	defer func() { _ = f.Close() }()
	if !info.Mode().IsRegular() {
		return EditTarget{}, ErrNotFile
	}
	b, err := readUpTo(f, TextMax+1)
	if err != nil {
		return EditTarget{}, err
	}
	if len(b) > TextMax {
		return EditTarget{}, ErrTooLarge
	}
	t.Exists = true
	if t.Binary = bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b); !t.Binary {
		t.Text = string(b)
	}
	return t, nil
}
