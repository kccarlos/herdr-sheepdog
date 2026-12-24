package factory

import (
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
)

// A git that hung in one folder held idMu, so every other start waited for it.
func TestHungGitDelaysOnlyItsOwnStart(t *testing.T) {
	t.Parallel()
	slow, other := initGitRepo(t), initGitRepo(t)
	eng := newGitTestEngine(t, testPaths(t), nil)
	slowDir, err := filepath.EvalSymlinks(slow)
	if err != nil {
		t.Fatal(err)
	}
	var held atomic.Bool
	srv := hctest.New(t)
	srv.OnExec = func(p hc.ExecParams) (hc.ExecResult, error) {
		if dir, _ := filepath.EvalSymlinks(p.Cwd); dir == slowDir && held.CompareAndSwap(false, true) {
			// The first folder's git has not answered yet: another start runs to its end.
			if !eng.idMu.TryLock() {
				t.Error("idMu is held while git has not answered")
			} else {
				eng.idMu.Unlock()
				if err := eng.Start(other, "the other goal", 0); err != nil {
					t.Error(err)
				}
			}
		}
		return hctest.GitExec(p)
	}
	eng.git = world.NewGit(hc.NewClient(srv.Path), nil, nil)
	if err := eng.Start(slow, "the slow goal", 0); err != nil {
		t.Fatal(err)
	}
	if n := len(eng.projectDirs()); !held.Load() || n != 2 {
		t.Fatalf("held %v, %d projects", held.Load(), n)
	}
}
