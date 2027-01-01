package files

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Find answers whether asked, a path as an agent writes one (relative to the
// folder, absolute, or "~/…"), is a regular file that a read would open, and
// its path from the folder. It applies the rails of a read: a sensitive name
// or a link that leaves the folder is not found.
func (r *Root) Find(asked string) (string, bool) {
	rel, ok := r.relative(asked)
	if !ok {
		return "", false
	}
	p, err := r.resolve(rel)
	if err != nil {
		return "", false
	}
	// resolve left no link in p.
	info, err := r.root.Lstat(p)
	if err != nil || info.Mode()&fs.ModeType != 0 {
		return "", false
	}
	return rel, true
}

// relative is asked as a clean slash path below the folder.
func (r *Root) relative(asked string) (string, bool) {
	if rest, ok := strings.CutPrefix(asked, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		asked = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(asked) {
		return below(path.Clean(asked))
	}
	// The agent may name the folder as it was started in, or as it resolves.
	dir := r.root.Name()
	for _, d := range []string{dir, resolvePath(dir)} {
		if rel, err := filepath.Rel(d, asked); err == nil {
			if p, ok := below(filepath.ToSlash(rel)); ok {
				return p, true
			}
		}
	}
	return "", false
}

// below reports whether a clean path names something under the folder.
func below(p string) (string, bool) {
	return p, p != "." && p != ".." && !strings.HasPrefix(p, "../")
}
