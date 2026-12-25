package herdr

import (
	"os"
	"path/filepath"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// RealDir is path made absolute with every symlink resolved, or "" when it
// is not an existing directory.
func RealDir(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return ""
	}
	return real
}

// HomeName is what the home folder is called where a space takes its folder's
// name: the folder's own name is the account's, and it reaches agents' names and
// the titles of phone notifications.
const HomeName = "home folder"

// IsHome reports whether path is the home folder, through links on either side.
func IsHome(path string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	a, errA := os.Stat(path)
	b, errB := os.Stat(home)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// PaneDir is the first pane in one existing folder.
type PaneDir struct {
	Path string
	Pane PaneInfo
}

// PaneDirs returns the first pane in each existing folder, in snapshot
// order. allow, when not nil, is checked first and skips a pane the caller
// cannot access.
func PaneDirs(snap Snapshot, allow func(string) bool) []PaneDir {
	var dirs []PaneDir
	seen := map[string]bool{}
	for _, p := range snap.Panes {
		cwd := hc.LocalCwd(p.PaneID, p.Cwd)
		if cwd == "" || (allow != nil && !allow(cwd)) {
			continue
		}
		path := RealDir(cwd)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		dirs = append(dirs, PaneDir{Path: path, Pane: p})
	}
	return dirs
}

// PaneInDir is the first pane whose folder resolves to dir. Agent spawning
// and phone shells use PaneDirs to find a folder's existing space.
func PaneInDir(snap Snapshot, dir string) (PaneInfo, bool) {
	path := RealDir(dir)
	if path == "" {
		return PaneInfo{}, false
	}
	for _, d := range PaneDirs(snap, nil) {
		if d.Path == path {
			return d.Pane, true
		}
	}
	return PaneInfo{}, false
}
