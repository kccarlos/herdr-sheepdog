package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// fakeService points `sheepdog service` at a temp home and records the
// service-manager commands instead of running them.
func fakeService(t *testing.T) (home string, calls *[]string) {
	t.Helper()
	home = t.TempDir()
	var got []string
	oldRun, oldHome := serviceRunner, serviceHome
	serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
		got = append(got, name+" "+strings.Join(args, " "))
		return "", nil
	}
	serviceHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { serviceRunner, serviceHome = oldRun, oldHome })
	return home, &got
}

func TestServiceDryRun(t *testing.T) {
	home, calls := fakeService(t)
	cfg := filepath.Join(home, "config.toml")
	var out, errb strings.Builder
	code := run(context.Background(), []string{"service", "install", "--dry-run", "--binary", "/usr/local/bin/sheepdog", "--config", cfg, "--env-file", filepath.Join(home, "x.env")}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	s := service.Spec{OS: runtimeGOOS, Home: home}
	if !strings.Contains(out.String(), "would write "+s.UnitPath()) || !strings.Contains(out.String(), "/usr/local/bin/sheepdog") || !strings.Contains(out.String(), cfg) {
		t.Errorf("dry run output:\n%s", out.String())
	}
	if len(*calls) != 0 {
		t.Errorf("dry run ran %q", *calls)
	}
	if _, err := os.Stat(s.UnitPath()); !os.IsNotExist(err) {
		t.Errorf("dry run wrote the unit: %v", err)
	}
}

func TestServiceInstallStatusUninstall(t *testing.T) {
	home, calls := fakeService(t)
	cfg := filepath.Join(home, "config.toml")
	if err := os.WriteFile(cfg, []byte("[web]\nport = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	common := []string{"--binary", "/usr/local/bin/sheepdog", "--config", cfg}
	var out, errb strings.Builder
	if code := run(context.Background(), append([]string{"service", "install"}, common...), &out, &errb); code != 0 {
		t.Fatalf("install exit %d: %s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "does not exist yet (run sheepdog setup)") {
		t.Errorf("no warning about the missing env file: %q", errb.String())
	}
	if len(*calls) == 0 {
		t.Error("install ran no service-manager command")
	}
	out.Reset()
	if code := run(context.Background(), append([]string{"service", "status"}, common...), &out, &errb); code != 0 || !strings.HasPrefix(out.String(), "installed (") {
		t.Errorf("status exit %d: %q", code, out.String())
	}
	out.Reset()
	if code := run(context.Background(), append([]string{"service", "uninstall"}, common...), &out, &errb); code != 0 || !strings.Contains(out.String(), "stopped and removed") {
		t.Errorf("uninstall exit %d: %q", code, out.String())
	}
	if code := run(context.Background(), []string{"service", "bogus"}, &out, &errb); code != 2 {
		t.Errorf("unknown verb exit %d", code)
	}
}

func TestStableExecutableKeepsPlainPath(t *testing.T) {
	exe, err := stableExecutable()
	// The test binary is built by go test into a go-build temp dir.
	if err == nil && strings.Contains(exe, "go-build") {
		t.Errorf("a go-build path was accepted: %s", exe)
	}
}

func TestServiceStartNotInstalled(t *testing.T) {
	home, calls := fakeService(t)
	var out, errb strings.Builder
	code := run(context.Background(), []string{"service", "start", "--binary", "/usr/local/bin/sheepdog"}, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "not installed, nothing started") {
		t.Errorf("exit %d: %q %q", code, out.String(), errb.String())
	}
	if len(*calls) != 0 {
		t.Errorf("ran %q", *calls)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "systemd")); err == nil {
		t.Error("start created service files")
	}
}

func TestServiceStartInstalled(t *testing.T) {
	_, calls := fakeService(t)
	common := []string{"--binary", "/usr/local/bin/sheepdog"}
	var out, errb strings.Builder
	if code := run(context.Background(), append([]string{"service", "install"}, common...), &out, &errb); code != 0 {
		t.Fatalf("install exit %d: %s", code, errb.String())
	}
	*calls = nil
	out.Reset()
	if code := run(context.Background(), append([]string{"service", "start"}, common...), &out, &errb); code != 0 || out.String() == "" {
		t.Errorf("start exit %d: %q", code, out.String())
	}
	if len(*calls) == 0 {
		t.Error("start asked the service manager nothing")
	}
}

// init's last step offers the login service: yes installs it, no (or a
// service that is there already) does not.
func TestInitOffersService(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	_, calls := fakeService(t)
	oldExe := osExecutable
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	t.Cleanup(func() { osExecutable = oldExe })
	// A fresh config dir per run, one service home for all three.
	args := func() []string {
		return []string{"--config", filepath.Join(t.TempDir(), "config.toml"), "--orchestrator", "gemini", "--skip-validate"}
	}

	code, out := runInitTest(t, "\n"+initGeminiKey+"\n\n\n\nn\n", args()...)
	if code != 0 || !strings.Contains(out, "Start at login (optional)") || !strings.Contains(out, "skipped") {
		t.Fatalf("decline: code %d: %s", code, out)
	}
	if len(*calls) != 0 {
		t.Errorf("declined, but ran %q", *calls)
	}
	code, out = runInitTest(t, "\n"+initGeminiKey+"\n\n\n\ny\n", args()...)
	if code != 0 || len(*calls) == 0 || !strings.Contains(out, "wrote ") {
		t.Fatalf("accept: code %d calls %q: %s", code, *calls, out)
	}
	*calls = nil
	code, out = runInitTest(t, "\n"+initGeminiKey+"\n\n\n\n", args()...)
	if code != 0 || !strings.Contains(out, "already installed") || len(*calls) > 1 {
		t.Errorf("already installed: code %d calls %q: %s", code, *calls, out)
	}
}

// Non-interactive init asks nothing, the service included.
func TestInitNonInteractiveDoesNotOfferService(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	_, calls := fakeService(t)
	code, out := runInitTest(t, "", "--non-interactive", "--config", filepath.Join(t.TempDir(), "config.toml"))
	if code != 0 || strings.Contains(out, "login service") || len(*calls) != 0 {
		t.Errorf("code %d calls %q: %s", code, *calls, out)
	}
}

// A failed install with no systemd user session (a container, an su
// shell) says start at login is not available here and to run the daemon
// with sheepdog start, through service install and through init's offer,
// and nothing contradicts it; another failure gets no such hint.
func TestServiceInstallWithoutUserSession(t *testing.T) {
	origOS := runtimeGOOS
	origExe := osExecutable
	runtimeGOOS = "linux"
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	t.Cleanup(func() { runtimeGOOS, osExecutable = origOS, origExe })
	for _, tc := range []struct {
		name, reloadOut string
		hint            bool
	}{
		{"no user session", "Failed to connect to bus: No medium found", true},
		{"another failure", "Unit file is masked", false},
	} {
		for _, via := range []string{"service install", "init"} {
			home, _ := fakeService(t)
			serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
				if strings.Contains(strings.Join(args, " "), "daemon-reload") {
					return tc.reloadOut, errors.New("exit status 1")
				}
				return "", nil
			}
			cfg, env := filepath.Join(home, "config.toml"), filepath.Join(home, "x.env")
			if err := os.WriteFile(cfg, []byte("[web]\nport = 1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errb strings.Builder
			if via == "init" {
				offerService(context.Background(), initOptions{configPath: cfg, envPath: env}, newPrompter(strings.NewReader("y\n"), &out), &out, &errb)
			} else if code := run(context.Background(), []string{"service", "install", "--binary", "/usr/local/bin/sheepdog", "--config", cfg, "--env-file", env}, &out, &errb); code != 1 {
				t.Errorf("%s via %s: exit %d", tc.name, via, code)
			}
			s := errb.String()
			if strings.Contains(s, "Run the daemon with: sheepdog start") != tc.hint || strings.Contains(s, "after fixing the above") {
				t.Errorf("%s via %s:\n%s", tc.name, via, s)
			}
		}
	}
}

// backgroundDaemon holds dataDir's lock for a child of this test, the way a
// `sheepdog start` daemon does, and lets go when the child exits.
// With successor, another daemon takes the lock as soon as the child is gone,
// as the service's does.
func backgroundDaemon(t *testing.T, dataDir string, successor bool) (pid int, gone <-chan struct{}) {
	t.Helper()
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	lock, err := daemon.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Write(daemon.Info{PID: child.Process.Pid, Background: true}); err != nil {
		t.Fatal(err)
	}
	done, end := make(chan struct{}), make(chan struct{})
	go func() {
		_ = child.Wait()
		lock.Release()
		var next *daemon.Lock
		if successor {
			if next, err = daemon.Acquire(dataDir); err == nil {
				err = next.Write(daemon.Info{PID: os.Getpid()})
			}
			if err != nil {
				t.Error(err)
			}
		}
		close(done)
		<-end
		if next != nil {
			next.Release()
		}
	}()
	t.Cleanup(func() { _ = child.Process.Kill(); <-done; close(end) })
	return child.Process.Pid, done
}

// TestServiceWithABackgroundDaemon: `service install` over a daemon started by
// `sheepdog start` used to leave a service that could not take the port, and
// stop, restart and update failing with "still running".
func TestServiceWithABackgroundDaemon(t *testing.T) {
	for _, tc := range []struct {
		name               string
		runs, installFails bool
		wantCode           int
		wantStopped        bool
	}{
		{name: "install takes over", wantStopped: true},
		{name: "failed install leaves it", installFails: true, wantCode: 1},
		{name: "the service's own daemon", runs: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeService(t)
			cfg, dataDir, _ := lifeSetup(t, "")
			pid, gone := backgroundDaemon(t, dataDir, true)
			serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
				switch cmd := name + " " + strings.Join(args, " "); {
				case tc.installFails && (strings.Contains(cmd, "daemon-reload") || strings.Contains(cmd, "bootstrap")):
					return "Failed to connect to bus", errors.New("exit status 1")
				case strings.Contains(cmd, "is-active") && tc.runs:
					return "active\n", nil
				case strings.Contains(cmd, "bootout"):
					tc.runs = false // else Install waits for the old job to go
				case strings.Contains(cmd, "launchctl print") && tc.runs:
					return fmt.Sprintf("pid = %d\n", pid), nil
				case strings.Contains(cmd, "launchctl print"):
					return "", errors.New("exit status 113")
				}
				return "", nil
			}
			code, out, errs := runCLI("service", "install", "--binary", "/usr/local/bin/sheepdog", "--config", cfg)
			stopped := false
			select {
			case <-gone:
				stopped = true
			default:
			}
			if code != tc.wantCode || stopped != tc.wantStopped || strings.Contains(out, "ran in the background") != tc.wantStopped || strings.Contains(errs, "killing it") {
				t.Errorf("exit %d, daemon stopped %v\nstdout: %s\nstderr: %s", code, stopped, out, errs)
			}
		})
	}
}

// An install made by an older version is already in that state: stop gets out.
func TestStopWithAUnitOverABackgroundDaemon(t *testing.T) {
	home, _ := fakeService(t)
	cfg, dataDir, _ := lifeSetup(t, "")
	unit := service.Spec{OS: runtimeGOOS, Home: home}.UnitPath()
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("unit"), 0o644); err != nil {
		t.Fatal(err)
	}
	pid, gone := backgroundDaemon(t, dataDir, false)
	origExe := osExecutable // the test binary's own path is refused
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	defer func() { osExecutable = origExe }()
	serviceRunner = func(_ context.Context, _ string, args ...string) (string, error) {
		if args[0] == "print" {
			return "", errors.New("exit status 113")
		}
		return "", nil // is-active: not active; stop and bootout succeed
	}
	code, out, errs := runCLI("stop", "--config", cfg)
	if code != 0 || !strings.Contains(out, fmt.Sprintf("sheepdog stopped (pid %d)", pid)) {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errs)
	}
	<-gone
}
