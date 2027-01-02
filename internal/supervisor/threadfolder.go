package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

// The folder a thread that ended is opened in again. herdr chooses where a
// worktree goes, often outside the project folders, and once the thread is
// closed no terminal is open there. So one folder more than resolveSpawnDir
// allows may be opened: the thread's own worktree, while the thread's own
// branch is checked out in it. Nothing beside it, above it or below it.

var (
	// errBranchUnread: the files do not say which branch the copy is on.
	errBranchUnread = errors.New("the branch of its copy could not be read")
	// errFolderUnread: nobody can tell whether the folder is there.
	errFolderUnread = errors.New("its folder could not be read")
	// errNoWorktree: what is there is not the worktree that Git knows.
	errNoWorktree = errors.New("no worktree of its repository")
)

const (
	gitFileMost = 4 << 10 // of a .git file, a gitdir or a HEAD
	gitAskWait  = 5 * time.Second
)

// notThere: err proves that a file is missing or is something else. Any other
// error, such as too many open files or a network folder that is away, says
// nothing about it: an owner who reads "gone" may give up work that is there.
func notThere(err error) bool {
	for _, e := range []error{fs.ErrNotExist, syscall.ENOTDIR, syscall.EISDIR, errNoWorktree} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// folderNow is herdr.RealDir with the reason.
func folderNow(path string) (string, error) {
	if path == "" {
		return "", fs.ErrNotExist
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(dir)
	if err == nil && !st.IsDir() {
		err = syscall.ENOTDIR
	}
	return dir, err
}

// sameDir: a and b are one folder. Their text may differ: in links, and in case
// where the file system does not care.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	one, err := os.Stat(a)
	if err != nil || !one.IsDir() {
		return false
	}
	other, err := os.Stat(b)
	return err == nil && os.SameFile(one, other)
}

// readGitFile reads one of Git's small files. The agent can write it, and put a
// pipe or a device in its place: opening does not wait, and reading has an end.
func readGitFile(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	switch {
	case err != nil:
		return "", err
	case !st.Mode().IsRegular():
		return "", errNoWorktree
	}
	b, err := io.ReadAll(io.LimitReader(f, gitFileMost+1))
	if err == nil && len(b) > gitFileMost {
		err = errNoWorktree
	}
	return strings.TrimSpace(string(b)), err
}

// threadSpec is the start that opens the thread r again. Its Branch is that of
// the worktree it has; it asks for no new one.
func threadSpec(r projects.Run) projects.StartSpec {
	project, _, _ := strings.Cut(r.Key, ".")
	return projects.StartSpec{
		Project: project, Run: r.ID, Kind: r.Kind, Model: r.Model, Effort: r.Effort,
		Folder: r.Cwd, Name: projectName(r.Title), Branch: r.Branch, Args: r.Args, Beside: r.Beside,
	}
}

// Place implements projects.Host. errBranchUnread and errFolderUnread are no
// refusals: Reopen looks again.
func (h projectHost) Place(ctx context.Context, r projects.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := threadFolder(threadSpec(r))
	return err
}

// threadFolder is the folder of spec's thread, when it is still the one the
// thread began in. It only reads files. The error is one of Host.Place,
// errFolderUnread, or errBranchUnread together with the folder.
func threadFolder(spec projects.StartSpec) (string, error) {
	gone := projects.PlaceGone(projects.Run{Branch: spec.Branch})
	dir, err := folderNow(spec.Folder)
	if err != nil && !notThere(err) {
		return "", errFolderUnread
	} else if err != nil {
		return "", gone
	}
	if spec.Branch == "" {
		// The record has the folder with its links followed (startAgent), so a
		// link on the way was put there since, and leads somewhere else.
		if dir != filepath.Clean(spec.Folder) {
			return "", gone
		}
		return dir, nil
	}
	switch st, err := os.Lstat(filepath.Clean(spec.Folder)); {
	case err != nil && !notThere(err):
		return "", errFolderUnread
	case err != nil || !st.IsDir():
		return "", gone // also when a link is in its place
	}
	head, err := worktreeHead(dir)
	switch {
	case err != nil && !notThere(err):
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
	line, err := readGitFile(filepath.Join(dir, ".git")) // a main checkout has a folder there
	if err != nil {
		return "", err
	}
	gitDir, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok {
		return "", errNoWorktree
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	back, err := readGitFile(filepath.Join(gitDir, "gitdir"))
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(back) { // worktree.useRelativePaths
		its, err := folderNow(gitDir)
		if err != nil {
			return "", err
		}
		back = filepath.Join(its, back)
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
	if !os.SameFile(its, here) { // also a link in its place
		return "", errNoWorktree
	}
	if real, err := folderNow(back); err != nil {
		return "", err
	} else if real != back {
		return "", errNoWorktree
	}
	return readGitFile(filepath.Join(gitDir, "HEAD"))
}

// threadDir is threadFolder just before the agent starts there. What the files
// do not say, git is asked, and without an answer nothing starts.
func threadDir(ctx context.Context, spec projects.StartSpec) (string, error) {
	dir, err := threadFolder(spec)
	if errors.Is(err, errFolderUnread) {
		return "", &factory.Refusal{Code: projects.CodeFolder, Why: "Its folder could not be read."}
	}
	if !errors.Is(err, errBranchUnread) {
		return dir, err
	}
	// The agent can write the settings that git reads here: nothing of them is
	// run, and a pipe among them does not hold up the thread.
	ctx, cancel := context.WithTimeout(ctx, gitAskWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null",
		"--git-dir", filepath.Join(dir, ".git"), "symbolic-ref", "-q", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) { // 1: detached
		return "", &factory.Refusal{Code: projects.CodeFolder, Why: "The branch of its copy could not be read."}
	}
	return dir, onOwnBranch(spec, strings.TrimSpace(string(out)))
}

// openedIn looks, before the agent starts in pane, whether the terminal is where
// the thread is. herdr takes a path, so the folder could be exchanged between the
// last look and the opening; and herdr may open somewhere else when it is gone.
func openedIn(ctx context.Context, spec projects.StartSpec, pane herdr.PaneInfo, dir string) error {
	now, err := threadDir(ctx, spec)
	if err != nil {
		return err
	}
	if now != dir || pane.Cwd != "" && !sameDir(pane.Cwd, dir) {
		return fmt.Errorf("its terminal opened in another folder: %w", &factory.Refusal{Code: projects.CodeFolder, Why: "Its terminal opened in another folder."})
	}
	return nil
}

func projectName(name string) string {
	if r := []rune(name); len(r) > projects.MaxName {
		return string(r[:projects.MaxName])
	}
	return name
}
