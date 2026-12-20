// Package testguard keeps a package's tests off the real GitHub CLI, the
// machine's GitHub sign-in and the user's git configuration. A test that
// reaches the real gh would call GitHub over the network and wait on it, so
// TestMain installs the guard and fails the run when any test got past it.
package testguard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// guardExit is the exit status of the guard's gh, so a caller that reports
// the status shows where the call came from.
const guardExit = 97

// Guard is the environment Install set up.
type Guard struct {
	dir, log string
	// RealGH is the gh that was on PATH before the guard, for a test that runs
	// gh offline on purpose; "" when gh is not installed.
	RealGH string
}

// Install puts a gh that records its call and fails first on PATH, removes
// GitHub tokens, points gh at an empty config and git at an empty global
// config. On macOS it also calls Xcode's git directly instead of through the
// /usr/bin/git shim, which runs xcrun on every one of the many git calls the
// tests make (same binary, about a third less time per call).
func Install() (*Guard, error) {
	dir, err := os.MkdirTemp("", "sheepdog-test-guard-")
	if err != nil {
		return nil, err
	}
	g := &Guard{dir: dir, log: filepath.Join(dir, "gh-calls")}
	if p, err := exec.LookPath("gh"); err == nil {
		g.RealGH = p
	}
	script := "#!/bin/sh\nprintf 'cwd=%s argv=%s\\n' \"$PWD\" \"$*\" >> '" + g.log + "'\n" +
		"echo 'test guard: a test ran the real gh (see the gh-calls report after the run)' >&2\nexit " + fmt.Sprint(guardExit) + "\n"
	empty := filepath.Join(dir, "gitconfig")
	steps := []func() error{
		func() error { return os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700) },
		func() error { return os.WriteFile(empty, nil, 0o600) },
		func() error { return os.Mkdir(filepath.Join(dir, "gh-config"), 0o700) },
		func() error { return directGit(dir) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
		_ = os.Unsetenv(k)
	}
	env := map[string]string{
		"GH_CONFIG_DIR":       filepath.Join(dir, "gh-config"),
		"GIT_CONFIG_GLOBAL":   empty,
		"GIT_CONFIG_NOSYSTEM": "1",
		"PATH":                dir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	for k, v := range env {
		if err := os.Setenv(k, v); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	return g, nil
}

// directGit links dir/git to the git that macOS's /usr/bin/git shim would run.
func directGit(dir string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	if p, err := exec.LookPath("git"); err != nil || p != "/usr/bin/git" {
		return nil
	}
	out, err := exec.Command("xcrun", "--find", "git").Output()
	target := strings.TrimSpace(string(out))
	if err != nil || !filepath.IsAbs(target) {
		return nil // no developer tools: keep the shim
	}
	return os.Symlink(target, filepath.Join(dir, "git"))
}

// Calls returns one line per real gh call the guard caught, with the working
// directory (a test's temporary directory names the test) and the arguments.
func (g *Guard) Calls() []string {
	raw, _ := os.ReadFile(g.log)
	if s := strings.TrimSpace(string(raw)); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

// Close removes the guard's directory.
func (g *Guard) Close() { _ = os.RemoveAll(g.dir) }

// Main runs m inside the guard and fails the run when a test reached the real gh.
func Main(m *testing.M) int {
	g, err := Install()
	if err != nil {
		fmt.Fprintf(os.Stderr, "test guard: %v\n", err)
		return 2
	}
	defer g.Close()
	return g.Check(m.Run())
}

// Check turns code into a failure when the guard caught a real gh call, and
// prints each call.
func (g *Guard) Check(code int) int {
	calls := g.Calls()
	if len(calls) == 0 {
		return code
	}
	fmt.Fprintf(os.Stderr, "FAIL: test guard: %d call(s) to the real gh; tests must use a fake gh:\n", len(calls))
	for _, c := range calls {
		fmt.Fprintf(os.Stderr, "  %s\n", c)
	}
	return 1
}
