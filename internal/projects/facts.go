package projects

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// outsideMost is how many files outside its own a thread's facts name.
const outsideMost = 20

// facts looks at what a thread says it made (design 6.4). What takes too long
// is left out.
func (e *Engine) facts(ctx context.Context, r Run, paths []string) Facts {
	ctx, cancel := context.WithTimeout(ctx, FactWait)
	defer cancel()
	found := make([]chan bool, len(paths))
	for i, path := range paths {
		found[i] = make(chan bool, 1)
		go func() { found[i] <- isThere(r.Cwd, path) }() // a folder on a network may hang
	}
	git := make(chan *GitFacts, 1)
	go func() { git <- gitFacts(ctx, r) }()

	out := Facts{Paths: []PathFact{}}
	for i, path := range paths {
		select {
		case ok := <-found[i]:
			out.Paths = append(out.Paths, PathFact{Path: path, Found: ok})
		case <-ctx.Done():
		}
	}
	select {
	case out.Git = <-git:
	case <-ctx.Done():
	}
	return out
}

// isThere looks only inside the folder: a link out of it does not count.
func isThere(folder, path string) bool {
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return false
		}
		path = rel
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	_, err = root.Stat(path)
	return err == nil
}

// git runs git without the programs that a repository's own settings could
// start: an agent in a sandbox may have written them. The hooks, fsmonitor and
// every filter are off; a file with a filter that was touched may so count as
// changed. The settings go by the environment, where a name may have any sign.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	off := []string{"core.fsmonitor", "false", "core.hooksPath", "/dev/null"}
	out, _ := runGit(ctx, dir, off, "config", "-z", "--name-only", "--get-regexp", `^filter\.`)
	for _, key := range strings.Split(out, "\x00") {
		switch {
		case strings.HasSuffix(key, ".clean"), strings.HasSuffix(key, ".smudge"), strings.HasSuffix(key, ".process"):
			off = append(off, key, "")
		case strings.HasSuffix(key, ".required"):
			off = append(off, key, "false")
		}
	}
	return runGit(ctx, dir, off, args...)
}

func runGit(ctx context.Context, dir string, settings []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GIT_CONFIG_COUNT=") || strings.HasPrefix(v, "GIT_CONFIG_KEY_") || strings.HasPrefix(v, "GIT_CONFIG_VALUE_")
	})
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(settings)/2))
	for i := 0; i < len(settings); i += 2 {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i/2, settings[i]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i/2, settings[i+1]))
	}
	cmd.WaitDelay = FactWait
	out, err := cmd.Output()
	return string(out), err
}

func gitFacts(ctx context.Context, r Run) *GitFacts {
	if r.Branch == "" || r.Base == "" {
		return nil
	}
	commits, err1 := git(ctx, r.Cwd, "rev-list", "--count", r.Base+"..HEAD")
	dirty, err2 := git(ctx, r.Cwd, "status", "--porcelain", "--ignore-submodules=all")
	changed, err3 := git(ctx, r.Cwd, "diff", "--no-ext-diff", "--ignore-submodules=all", "--no-textconv", "--name-only", "--no-renames", "-z", r.Base)
	fresh, err4 := git(ctx, r.Cwd, "ls-files", "--others", "--exclude-standard", "--full-name", "-z", ":/")
	prefix, err5 := git(ctx, r.Cwd, "rev-parse", "--show-prefix")
	n, err6 := strconv.Atoi(strings.TrimSpace(commits))
	for _, err := range []error{err1, err2, err3, err4, err5, err6} {
		if err != nil {
			return nil
		}
	}
	out := &GitFacts{Commits: n, Uncommitted: strings.TrimSpace(dirty) != "", Outside: []string{}}
	prefix = strings.TrimSuffix(prefix, "\n")
	for _, f := range strings.Split(changed+fresh, "\x00") {
		mine := f == "" || r.Brief != nil && slices.ContainsFunc(r.Brief.Files, func(own string) bool {
			own = filepath.Join(prefix, inFolder(r.Cwd, own))
			return own == "." || f == own || strings.HasPrefix(f, own+"/")
		})
		if !mine && len(out.Outside) < outsideMost {
			out.Outside = append(out.Outside, flow.CapRunes(flow.CleanText(f), MaxPart))
		}
	}
	return out
}

// inFolder is a file of a brief seen from the folder.
func inFolder(folder, file string) string {
	if filepath.IsAbs(file) {
		if rel, err := filepath.Rel(folder, file); err == nil {
			return rel
		}
	}
	return filepath.Clean(file)
}

// repository says whether folder is in a git repository, and with a first
// commit where a branch would begin.
func repository(ctx context.Context, folder string) (is bool, head string, dirty bool) {
	for d := folder; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			break
		}
		if d == filepath.Dir(d) {
			return false, "", false
		}
	}
	ctx, cancel := context.WithTimeout(ctx, FactWait)
	defer cancel()
	out, err := git(ctx, folder, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return true, "", false
	}
	changes, err := git(ctx, folder, "status", "--porcelain", "--ignore-submodules=all")
	return true, strings.TrimSpace(out), err != nil || strings.TrimSpace(changes) != ""
}
