package plans

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// A plan can name a GitHub repository that is not on this computer
// (dev/design/0019-connect-assistants.md, section 6). The assistant gives only owner/name;
// Sheepdog picks the folder, and nothing is looked up or fetched before Start.

const (
	cloneLimit  = 5 * time.Minute
	lookLimit   = 20 * time.Second // trying git and reading the origin of a folder that is there
	clonePrefix = ".sheepdog-clone-"
	diskFloor   = 5 << 30 // bytes a clone leaves free: the daemon and the agents need room to save
)

// The refusals of a repository. Their texts name it: they are for the card, not the log.
const (
	RefuseRepo      = factory.RefuseRepo
	RefuseRepoShown = "repo_not_shown"
)

// repoName is GitHub's owner/name and nothing else: no address, path, option or hidden folder.
var repoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}/[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

func checkRepo(repo string) error {
	if !repoName.MatchString(repo) || strings.HasSuffix(strings.ToLower(repo), ".git") {
		return refuse("bad_plan", "repo is the owner and the name of a GitHub repository, such as octocat/hello-world: no address, path or branch.")
	}
	return nil
}

// Repos puts the repository of a plan into the first of the project folders.
type Repos struct {
	root  string // "" when there is none
	from  string // where owner/name is found
	env   []string
	limit time.Duration
	look  time.Duration
	free  func(dir string) uint64
	one   sync.Mutex // held while a repository is looked at and cloned
}

// NewRepos takes supervisor.project_roots.
func NewRepos(roots []string) *Repos {
	r := &Repos{from: "https://github.com/", limit: cloneLimit, look: lookLimit, free: freeSpace}
	if len(roots) > 0 {
		r.root = roots[0]
	}
	return r
}

// Folder is where repo belongs. It looks at no disk: an assistant learns nothing from it.
func (r *Repos) Folder(repo string) (string, error) {
	if err := checkRepo(repo); err != nil {
		return "", err
	}
	if r.root == "" {
		return "", refuse("bad_plan", "This computer has no folder for new repositories. Use a place that status lists.")
	}
	return filepath.Join(r.root, path.Base(repo)), nil
}

// target is the folder of p's repository with the links above it resolved.
func (r *Repos) target(p Plan) (string, error) {
	folder, err := r.Folder(p.Repo)
	if err != nil {
		return "", err
	}
	if folder != p.Folder {
		return "", refuse(RefuseRepo, "The folder for new repositories on this computer changed since this plan came. Decline the plan and have it sent again.")
	}
	if b := fsaccess.Probe(r.root); b != nil {
		return "", refuse(RefuseRepo, "This computer has not let Sheepdog use %s yet. Allow it there, then press Start again.", b.Path)
	}
	root := herdr.RealDir(r.root)
	if root == "" {
		return "", refuse(RefuseRepo, "There is no folder %s on this computer. Make it, then press Start again.", r.root)
	}
	return filepath.Join(root, path.Base(p.Repo)), nil
}

func taken(p Plan) error {
	return refuse(RefuseRepo, "%s is there already and is not a clone of github.com/%s. Move or rename it, then press Start again.", p.Folder, p.Repo)
}

// freeSpace is what a person's program can still write to dir's disk; one that cannot be read has room.
func freeSpace(dir string) uint64 {
	var s syscall.Statfs_t
	if syscall.Statfs(dir, &s) != nil {
		return math.MaxUint64
	}
	return uint64(s.Bavail) * uint64(s.Bsize) //nolint:gosec,unconvert // their types differ between macOS and Linux
}

var errDisk = errors.New("the disk is almost full")

// watchDisk ends a clone through stop when too little space is left.
func (r *Repos) watchDisk(ctx context.Context, dir string, stop context.CancelCauseFunc) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if r.free(dir) < diskFloor {
				stop(errDisk)
			}
		}
	}
}

// reached says whether the site answers at all: only then can it be the repository's fault.
func (r *Repos) reached(ctx context.Context) bool {
	at, err := url.Parse(r.from)
	if err != nil || at.Host == "" {
		return true
	}
	port := at.Port()
	if port == "" {
		port = "443"
	}
	c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(at.Hostname(), port))
	if err != nil {
		return ctx.Err() != nil
	}
	_ = c.Close()
	return true
}

// There says whether p's repository is in its folder. Anything else in that place is an error.
func (r *Repos) There(ctx context.Context, p Plan) (bool, error) {
	target, err := r.target(p)
	if err != nil {
		return false, err
	}
	look, cancel := context.WithTimeout(ctx, r.look)
	defer cancel()
	// Run, not only looked for: macOS has a git that only says what to install.
	if exec.CommandContext(look, "git", "--version").Run() != nil && ctx.Err() == nil {
		return false, refuse(RefuseRepo, "git does not work on this computer. Install it (on a Mac: xcode-select --install), then press Start again.")
	}
	fi, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !fi.IsDir() { // a link too, wherever it leads
		return false, taken(p)
	}
	read := func(name string, args ...string) (string, error) {
		cmd := exec.CommandContext(look, name, args...)
		cmd.Dir, cmd.WaitDelay = target, time.Second
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	origin, err := world.GitHubOrigin(func(args ...string) (string, error) {
		// --git-dir: without it git would answer for a repository around this folder.
		return read("git", append([]string{"--git-dir=" + filepath.Join(target, ".git")}, args...)...)
	}, func(host string) (string, error) {
		out, err := read("ssh", "-G", "--", host)
		if err != nil {
			return "", err
		}
		return world.ParseSSHHostname(out)
	})
	if err != nil || !strings.EqualFold(origin, p.Repo) {
		return false, taken(p)
	}
	return true, nil
}

// Get makes sure that p's repository is in its folder: one that is there stays as it is, without
// a pull. Only a person's Start may call it.
func (r *Repos) Get(ctx context.Context, p Plan) error {
	if !r.one.TryLock() {
		return refuse(RefuseRepo, "Sheepdog is cloning the repository of another plan. Press Start again when that one has started.")
	}
	defer r.one.Unlock()
	if there, err := r.There(ctx, p); there || err != nil {
		return err
	}
	target, err := r.target(p)
	if err != nil {
		return err
	}
	full := refuse(RefuseRepo, "Less than %d GB is free on the disk of %s, so Sheepdog does not clone there. Free some space, then press Start again.", diskFloor>>30, r.root)
	if r.free(filepath.Dir(target)) < diskFloor {
		return full
	}
	// Beside the target, so on the same disk: the rename at the end is one step.
	tmp, err := os.MkdirTemp(filepath.Dir(target), clonePrefix+"*")
	if err != nil {
		return refuse(RefuseRepo, "Sheepdog cannot write to %s.", r.root)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	into := filepath.Join(tmp, "repository")
	switch err := r.clone(ctx, p.Repo, tmp, into); {
	case err == nil:
	case errors.Is(err, errDisk):
		return full
	case errors.Is(err, context.DeadlineExceeded):
		return refuse(RefuseRepo, "Cloning github.com/%s took longer than %d minutes and was stopped. Clone it yourself into %s, then press Start again.", p.Repo, int(r.limit.Minutes()), p.Folder)
	case !r.reached(ctx):
		return refuse(RefuseRepo, "This computer cannot reach github.com. Check its connection, then press Start again. Sheepdog clones without a proxy; if you need one, clone github.com/%s yourself into %s.", p.Repo, p.Folder)
	default:
		return refuse(RefuseRepo, "github.com/%s could not be read or saved. Sheepdog reads it without signing in, so a private repository does not work; it may also be renamed or gone. If you can reach it, clone it yourself into %s, then press Start again.", p.Repo, p.Folder)
	}
	// It does not follow a link and replaces no file and no folder with something in it.
	if err := os.Rename(into, target); err != nil {
		return taken(p)
	}
	return nil
}

// clone runs git with an environment of its own: no sign-in, no question, no settings or
// hooks, only HTTPS, and no way to another address.
func (r *Repos) clone(ctx context.Context, repo, tmp, into string) error {
	ctx, cancel := context.WithTimeout(ctx, r.limit)
	defer cancel()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go r.watchDisk(ctx, tmp, stop)
	cmd := exec.CommandContext(ctx, "git", "-c", "credential.helper=", "-c", "core.hooksPath=/dev/null",
		"-c", "http.followRedirects=false", "-c", "http.lowSpeedLimit=1000", "-c", "http.lowSpeedTime=60",
		"clone", "--quiet", "--no-recurse-submodules", "--", r.from+repo+".git", into)
	cmd.Dir, cmd.WaitDelay = tmp, time.Second
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=https"}, r.env...)
	// git's helpers do the download: the limit ends them too.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// Sweep deletes what a daemon that died left of a clone. One that still runs is younger.
func (r *Repos) Sweep() {
	root := herdr.RealDir(r.root)
	if root == "" {
		return
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), clonePrefix) {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 2*cloneLimit {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}
