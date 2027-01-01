package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Regression: the change an agent asks for is drawn with lines of a file outside
// its folder, or a secret file reached by a link passes as an ordinary one.
func TestForEdit(t *testing.T) {
	top := t.TempDir()
	dir, private := filepath.Join(top, "shop"), filepath.Join(top, "data")
	for name, text := range map[string]string{"shop/src/a.ts": "a\n", "shop/.env": "K=1\n", "out.txt": "x\n", "data/log": "x\n", "shop/bin": "a\x00b",
		"shop/.claude/worktrees/one/src/a.ts": "w\n", "shop/.claude/worktrees/one/.env": "K=2\n", "shop/.claude/settings.json": "{}\n"} {
		p := filepath.Join(top, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"shop/notes": ".env", "shop/away": "../out.txt", "shop/dangling": "none.txt", "linked": "shop"} {
		if err := os.Symlink(to, filepath.Join(top, link)); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		dir, path string
		want      EditTarget
		err       error
	}{
		"a file":                       {dir, "shop/src/a.ts", EditTarget{Rel: "src/a.ts", Exists: true, Text: "a\n"}, nil},
		"in a folder behind a link":    {filepath.Join(top, "linked"), "shop/src/a.ts", EditTarget{Rel: "src/a.ts", Exists: true, Text: "a\n"}, nil},
		"a new one":                    {dir, "shop/src/deep/b.ts", EditTarget{Rel: "src/deep/b.ts"}, nil},
		"a secret one":                 {dir, "shop/.env", EditTarget{Rel: ".env", Sensitive: true, Exists: true, Text: "K=1\n"}, nil},
		"a link to a secret one":       {dir, "shop/notes", EditTarget{Rel: "notes", Sensitive: true, Exists: true, Text: "K=1\n"}, nil},
		"in a worktree of Claude Code": {filepath.Join(dir, ".claude", "worktrees", "one"), "shop/.claude/worktrees/one/src/a.ts", EditTarget{Rel: "src/a.ts", Exists: true, Text: "w\n"}, nil},
		"a secret one in a worktree":   {filepath.Join(dir, ".claude", "worktrees", "one"), "shop/.claude/worktrees/one/.env", EditTarget{Rel: ".env", Sensitive: true, Exists: true, Text: "K=2\n"}, nil},
		"a worktree, from the project": {dir, "shop/.claude/worktrees/one/src/a.ts", EditTarget{Rel: ".claude/worktrees/one/src/a.ts", Sensitive: true, Exists: true, Text: "w\n"}, nil},
		"Claude Code's own folder":     {filepath.Join(dir, ".claude"), "shop/.claude/settings.json", EditTarget{}, ErrSensitive},
		"all the worktrees":            {filepath.Join(dir, ".claude", "worktrees"), "shop/.claude/worktrees/one/src/a.ts", EditTarget{}, ErrSensitive},
		"no text":                      {dir, "shop/bin", EditTarget{Rel: "bin", Exists: true, Binary: true}, nil},
		"outside":                      {dir, "out.txt", EditTarget{}, ErrOutside},
		"a link that leaves":           {dir, "shop/away", EditTarget{}, ErrOutside},
		"a link to nowhere":            {dir, "shop/dangling", EditTarget{}, ErrOutside},
		"a folder":                     {dir, "shop/src", EditTarget{}, ErrNotFile},
		"no folder known":              {"", "shop/src/a.ts", EditTarget{}, ErrBadPath},
		"Sheepdog's own data":          {top, "data/log", EditTarget{}, ErrPrivateRoot},
	} {
		got, err := ForEdit(tc.dir, filepath.Join(top, tc.path), private)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: %+v, %v, want %+v, %v", name, got, err, tc.want, tc.err)
		}
	}
}
