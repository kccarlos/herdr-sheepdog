package supervisor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

// The folder a thread that ended is opened in again. herdr chooses where a
// worktree goes, often outside the project folders, and once the thread is
// closed no terminal is open there. So one folder more than resolveSpawnDir
// allows may be opened: the thread's own worktree, while the thread's own
// branch is checked out in it. Nothing beside it, above it or below it.

// errBranchUnread: the files do not say which branch the copy is on.
var errBranchUnread = errors.New("the branch of its copy could not be read")

// threadSpec is the start that opens the thread r again. Its Branch is that of
// the worktree it has; it asks for no new one.
func threadSpec(r projects.Run) projects.StartSpec {
	project, _, _ := strings.Cut(r.Key, ".")
	return projects.StartSpec{
		Project: project, Run: r.ID, Kind: r.Kind, Model: r.Model, Effort: r.Effort,
		Folder: r.Cwd, Name: projectName(r.Title), Branch: r.Branch, Args: r.Args, Beside: r.Beside,
	}
}

// Place implements projects.Host. errBranchUnread is no refusal: Reopen looks
// again.
func (h projectHost) Place(ctx context.Context, r projects.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := threadFolder(threadSpec(r))
	return err
}

// threadFolder is the folder of spec's thread, when it is still the one the
// thread began in. It only reads files. The error is one of Host.Place, or
// errBranchUnread together with the folder.
func threadFolder(spec projects.StartSpec) (string, error) {
	gone := projects.PlaceGone(projects.Run{Branch: spec.Branch})
	dir := herdr.RealDir(spec.Folder)
	if spec.Branch == "" {
		// The record has the folder with its links followed (startAgent), so a
		// link on the way was put there since, and leads somewhere else.
		if dir == "" || dir != filepath.Clean(spec.Folder) {
			return "", gone
		}
		return dir, nil
	}
	if st, err := os.Lstat(filepath.Clean(spec.Folder)); dir == "" || err != nil || !st.IsDir() {
		return "", gone // also when a link is in its place
	}
	head, err := worktreeHead(dir)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return dir, errBranchUnread
	case err != nil:
		return "", gone
	case head == "ref: refs/heads/.invalid": // the reftable format keeps it elsewhere
		return dir, errBranchUnread
	}
	return dir, onOwnBranch(spec, strings.TrimPrefix(head, "ref: "))
}

// onOwnBranch: ref is spec's branch, and that is the one its thread was given.
// A detached HEAD is a commit and not a ref.
func onOwnBranch(spec projects.StartSpec, ref string) error {
	if spec.Project == "" || spec.Branch != "sheepdog/"+spec.Project+"/"+spec.Run || ref != "refs/heads/"+spec.Branch {
		return projects.PlaceOther()
	}
	return nil
}

// worktreeHead is the HEAD of the linked worktree whose top folder is dir, a
// path without links. Git keeps for each worktree where it is. That must be dir:
// else dir is a copy, or a link stands on the way to the real one.
func worktreeHead(dir string) (string, error) {
	line, err := os.ReadFile(filepath.Join(dir, ".git")) // a main checkout has a folder there
	if err != nil {
		return "", err
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(line)), "gitdir: ")
	if !ok {
		return "", errors.New("no worktree")
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	line, err = os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil {
		return "", err
	}
	back := strings.TrimSpace(string(line))
	if !filepath.IsAbs(back) { // worktree.useRelativePaths
		back = filepath.Join(herdr.RealDir(gitDir), back)
	}
	// Compared as files, for a file system may not care about case.
	back = filepath.Dir(filepath.Clean(back))
	its, err := os.Lstat(back)
	if err != nil {
		return "", err
	}
	here, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if herdr.RealDir(back) != back || !os.SameFile(its, here) {
		return "", errors.New("the worktree is somewhere else")
	}
	line, err = os.ReadFile(filepath.Join(gitDir, "HEAD"))
	return strings.TrimSpace(string(line)), err
}

// threadDir is threadFolder just before the agent starts there. What the files
// do not say, git is asked, and without an answer nothing starts.
func threadDir(ctx context.Context, spec projects.StartSpec) (string, error) {
	dir, err := threadFolder(spec)
	if !errors.Is(err, errBranchUnread) {
		return dir, err
	}
	out, err := exec.CommandContext(ctx, "git", "--git-dir", filepath.Join(dir, ".git"), "symbolic-ref", "-q", "HEAD").Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) { // 1: detached
		return "", &factory.Refusal{Code: projects.CodeFolder, Why: "The branch of its copy could not be read."}
	}
	return dir, onOwnBranch(spec, strings.TrimSpace(string(out)))
}

func projectName(name string) string {
	if r := []rune(name); len(r) > projects.MaxName {
		return string(r[:projects.MaxName])
	}
	return name
}
