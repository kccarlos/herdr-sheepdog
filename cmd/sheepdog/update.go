package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
	"github.com/kccarlos/herdr-sheepdog/internal/update"
)

// releaseRepo is the GitHub repository releases are published in.
const releaseRepo = update.Repo

const installScriptURL = "https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh"

// releaseAPI is the GitHub API root (tests point it at a stub).
var releaseAPI = "https://api.github.com"

// releaseClient fetches the release (tests replace it).
var releaseClient = &http.Client{Timeout: 10 * time.Second}

// installMethod is how this binary was installed.
type installMethod struct {
	// Kind is "herdr plugin", "homebrew", "source" or "binary".
	Kind string
	// Path is the executable (symlinks resolved).
	Path string
}

// programRoot is the directory the program at exe belongs to: the one above its
// bin/, or its own when that is a checkout (go build ./cmd/sheepdog there).
func programRoot(exe string) string {
	dir := filepath.Dir(exe)
	if fileExists(filepath.Join(dir, "herdr-plugin.toml")) && fileExists(filepath.Join(dir, "go.mod")) {
		return dir
	}
	return filepath.Dir(dir)
}

// detectInstall classifies exe: a herdr plugin's bin/sheepdog (the
// plugin directory has herdr-plugin.toml), a Homebrew Cellar binary, a
// build in a source checkout (programRoot), or a plain binary.
// herdr's plugin install directory is not verified yet: a checkout with
// both files outside a herdr/plugins path is reported as "source", whose
// upgrade steps cover both cases.
func detectInstall(exe string) installMethod {
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	root := programRoot(exe)
	switch {
	case fileExists(filepath.Join(root, "herdr-plugin.toml")) && fileExists(filepath.Join(root, "go.mod")) && !strings.Contains(root, "herdr"+string(filepath.Separator)+"plugins"):
		return installMethod{Kind: "source", Path: exe}
	case fileExists(filepath.Join(root, "herdr-plugin.toml")):
		return installMethod{Kind: "herdr plugin", Path: exe}
	case strings.Contains(exe, "/Cellar/"):
		return installMethod{Kind: "homebrew", Path: exe}
	}
	return installMethod{Kind: "binary", Path: exe}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// upgradeSteps says how to upgrade for an install method.
func upgradeSteps(m installMethod) []string {
	if m.Kind == "source" {
		// A checkout with herdr-plugin.toml may also be what herdr
		// installed or linked as the plugin: give both ways.
		root := programRoot(m.Path)
		return []string{"git -C " + root + " pull && make -C " + root + " build   (a checkout you cloned)", "herdr plugin update kccarlos.sheepdog   (if herdr installed it)"}
	}
	return []string{upgradeCommand(m)}
}

// updateDataDir is the data directory the update cache lives in ("" when
// the config does not load). Tests replace it.
var updateDataDir = func() string {
	if cfg, err := config.Load(""); err == nil {
		return cfg.DataDir
	}
	return ""
}

// release is a published release.
type release = update.Release

// errNoRelease: the repository is private or has no published release
// (GitHub answers 404 for both).
var errNoRelease = update.ErrNoRelease

// latestRelease is the newest v* release (ios-v* tags, drafts and
// prereleases are ignored).
// SHEEPDOG_RELEASE_API replaces the API root (a test release server).
func latestRelease(ctx context.Context) (release, error) {
	api := releaseAPI
	if v := os.Getenv("SHEEPDOG_RELEASE_API"); v != "" {
		api = v
	}
	return update.Latest(ctx, releaseClient, api)
}

// upgradeCommand is the one command that upgrades for m by hand.
func upgradeCommand(m installMethod) string {
	switch m.Kind {
	case "herdr plugin":
		return "herdr plugin update kccarlos.sheepdog"
	case "homebrew":
		return "brew upgrade kccarlos/tap/sheepdog" // Homebrew 6 refuses the short name of an untrusted tap
	case "source":
		root := programRoot(m.Path)
		return "git -C " + root + " pull && make -C " + root + " build"
	}
	command := "curl -fsSL " + installScriptURL + " | sh"
	home, err := os.UserHomeDir()
	if err != nil {
		return command
	}
	if filepath.Clean(filepath.Dir(m.Path)) != filepath.Clean(filepath.Join(home, ".local", "bin")) {
		command = "SHEEPDOG_INSTALL_DIR=" + filepath.Dir(m.Path) + " " + command
	}
	return command
}

// runUpdate implements `sheepdog update`: it checks the latest release,
// installs it without asking (a source checkout gets the steps instead)
// and restarts a running daemon that is not on the installed version.
func runUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fprintln(stderr, "usage: sheepdog update")
		fprintln(stderr, "")
		fprintln(stderr, "Checks the latest release on GitHub ("+releaseRepo+"), installs it the way this")
		fprintln(stderr, "sheepdog was installed (installer, Homebrew, herdr plugin; Sheepdog.app too when")
		fprintln(stderr, "Homebrew installed it) and restarts a running daemon. A source checkout gets the steps.")
	}
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	exe, _ := osExecutable()
	m := detectInstall(exe)
	if o := style.For(stdout); o.Styled {
		return showUpdate(ctx, o, m, stdout, stderr)
	}
	fprintf(stdout, "sheepdog %s, installed as a %s (%s)\n", version, m.Kind, m.Path)
	r, err := latestRelease(ctx)
	switch {
	case errors.Is(err, errNoRelease):
		fprintf(stdout, "No published release found for %s: the repository is private or has no release yet.\n", releaseRepo)
		fprintln(stdout, "Nothing to update to; check again later.")
		return 0
	case err != nil:
		fprintf(stderr, "Could not check for a new release: %v\n", err)
		fprintln(stderr, "Check your internet connection and try again.")
		return 1
	}
	rememberRelease(r)
	latest, okL := update.Semver(r.TagName)
	cur, okC := update.Base(version)
	switch {
	case !okC:
		fprintf(stdout, "The latest release is %s; this is a development build (%s), which cannot be compared.\n", r.TagName, version)
	case okL && !update.Newer(latest, cur):
		fprintf(stdout, "sheepdog %s is up to date (latest release %s).\n", version, r.TagName)
		if m.Kind == "source" {
			return 0
		}
		return finishUpdate(ctx, version, stdout, stderr)
	case m.Kind != "source":
		fprintf(stdout, "Installing sheepdog %s (you have %s)\n", r.TagName, version)
		if err := update.Install(ctx, m.Kind, m.Path, r.TagName, stdout); err != nil {
			fprintf(stderr, "Could not update: %v\n", err)
			return 1
		}
		return finishUpdate(ctx, r.TagName, stdout, stderr)
	default:
		fprintf(stdout, "sheepdog %s is available (you have %s): %s\n", r.TagName, version, r.HTMLURL)
	}
	fprintln(stdout, "To upgrade:")
	for _, s := range upgradeSteps(m) {
		fprintf(stdout, "  %s\n", s)
	}
	return 0
}

// rememberRelease keeps the answer for the notices (status, the pages).
func rememberRelease(r release) {
	if dir := updateDataDir(); dir != "" {
		_ = update.WriteCache(dir, update.Cache{CheckedAt: time.Now().UTC(), Tag: r.TagName, URL: r.HTMLURL})
	}
}

// showUpdate is the rest of runUpdate for a person at a terminal: the same
// steps and facts. Errors are plain and alone on stderr, as everywhere.
func showUpdate(ctx context.Context, o style.Out, m installMethod, stdout, stderr io.Writer) int {
	installed := func(more ...[2]string) {
		o.Pairs(append([][2]string{{"installed as", m.Kind + " (" + m.Path + ")"}}, more...))
	}
	r, err := latestRelease(ctx)
	switch {
	case errors.Is(err, errNoRelease):
		o.Title("Nothing to update to")
		o.Say("No published release found for " + releaseRepo + ": the repository is private or has no release yet. Check again later.")
		o.Gap()
		installed([2]string{"version", version})
		return 0
	case err != nil:
		fprintf(stderr, "Could not check for a new release: %v\n", err)
		fprintln(stderr, "Check your internet connection and try again.")
		return 1
	}
	rememberRelease(r)
	latest, okL := update.Semver(r.TagName)
	cur, okC := update.Base(version)
	switch {
	case !okC:
		o.Title("This is a development build")
		o.Say("It is " + version + ", which cannot be compared with the latest release, " + r.TagName + ".")
		o.Gap()
		installed()
	case okL && !update.Newer(latest, cur):
		o.Title("sheepdog " + version + " is up to date")
		installed([2]string{"latest release", r.TagName})
		if m.Kind == "source" {
			return 0
		}
		o.Gap()
		return finishUpdateWith(ctx, version, showUpdated(o), stderr)
	case m.Kind != "source":
		o.Title(o.To(version, r.TagName))
		installed([2]string{"what is new", r.HTMLURL})
		o.Gap()
		// The installer's own words: they say why it takes long, or fails.
		if err := update.Install(ctx, m.Kind, m.Path, r.TagName, stdout); err != nil {
			fprintf(stderr, "Could not update: %v\n", err)
			return 1
		}
		o.Gap()
		o.Line(style.OK, "Installed "+r.TagName)
		return finishUpdateWith(ctx, r.TagName, showUpdated(o), stderr)
	default:
		o.Title("sheepdog " + r.TagName + " is available")
		installed([2]string{"you have", version}, [2]string{"what is new", r.HTMLURL})
	}
	for _, s := range upgradeSteps(m) {
		command, when, _ := strings.Cut(s, "   (")
		o.Gap()
		if when = strings.TrimSuffix(when, ")"); when != "" {
			o.Say("To upgrade, " + when + ":")
		} else {
			o.Say("To upgrade:")
		}
		o.Next(command)
	}
	return 0
}

// showUpdated says the end of an update to a person.
func showUpdated(o style.Out) updateEnd {
	return updateEnd{
		restarting: o.Inset(),
		running:    func(v string) { o.Line(style.OK, "sheepdog "+v+" is running.") },
		notRunning: func(v string) {
			o.Line(style.Skip, "sheepdog "+v+" is installed; the daemon is not running.")
			o.Gap()
			o.Next("sheepdog start")
		},
	}
}

// updateEnd is how finishUpdate says what it did.
type updateEnd struct {
	restarting          io.Writer // what sheepdog restart prints
	running, notRunning func(version string)
}

func finishUpdate(ctx context.Context, want string, stdout, stderr io.Writer) int {
	return finishUpdateWith(ctx, want, updateEnd{
		restarting: stdout,
		running:    func(v string) { fprintf(stdout, "sheepdog %s is running.\n", v) },
		notRunning: func(v string) {
			fprintf(stdout, "sheepdog %s is installed; the daemon is not running (sheepdog start).\n", v)
		},
	}, stderr)
}

// finishUpdateWith restarts a running daemon that is not on version want
// right away, then says which version runs, as the daemon (or, when none
// runs, the installed program) reports it.
func finishUpdateWith(ctx context.Context, want string, say updateEnd, stderr io.Writer) int {
	l, code, ok := loadLifecycle(ctx, "restart", "", "", io.Discard, stderr)
	if !ok {
		return code
	}
	info, _, running := l.running(ctx)
	if !running {
		exe, _ := osExecutable()
		installed, _ := update.ProbeVersion(ctx, update.LaunchPath(os.Args[0], exe, exec.LookPath))
		say.notRunning(update.VersionOf(installed))
		return 0
	}
	if h, err := daemon.GetHello(ctx, info.URL); err != nil || h.Version != want {
		if code := runRestart(ctx, nil, say.restarting, stderr); code != 0 {
			return code
		}
		info, _, _ = l.running(ctx)
	}
	h, err := daemon.GetHello(ctx, info.URL)
	if err != nil {
		fprintf(stderr, "The daemon does not answer at %s: %v\n", info.URL, err)
		return 1
	}
	if h.Version != want {
		fprintf(stderr, "sheepdog %s is still running, not %s; see sheepdog doctor.\n", h.Version, want)
		return 1
	}
	say.running(h.Version)
	return 0
}
