package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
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
	// On Linux the offer first only asks whether there is a user session.
	if slices.ContainsFunc(*calls, func(c string) bool { return c != "systemctl --user show-environment" }) {
		t.Errorf("declined, but ran %q", *calls)
	}
	*calls = nil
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

// lockMu orders a test's own use of a lock with its release: children exit on
// signals, which order nothing for the race detector.
var lockMu sync.Mutex

func releaseShared(lock *daemon.Lock) {
	lockMu.Lock()
	defer lockMu.Unlock()
	lock.Release()
}

// heldBy holds dataDir's lock for a daemon of info, running as a child of
// this test; the lock is let go when the child exits.
func heldBy(t *testing.T, dataDir string, info daemon.Info) (lock *daemon.Lock, pid int, gone <-chan struct{}) {
	t.Helper()
	child := exec.Command("/bin/sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	lock, err := daemon.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	info.PID = child.Process.Pid
	if err := lock.Write(info); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = child.Wait()
		releaseShared(lock)
		close(done)
	}()
	t.Cleanup(func() { _ = child.Process.Kill(); <-done })
	return lock, info.PID, done
}

func exited(t *testing.T, gone <-chan struct{}) {
	t.Helper()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the daemon did not exit")
	}
}

// unitOverADaemon is fakeService and lifeSetup with a service manager that has
// the job loaded without a daemon (runs: with one), and writes the unit file
// when installed is true.
func unitOverADaemon(t *testing.T, installed, runs bool) (cfg, dataDir, unit string, calls *[]string) {
	t.Helper()
	home, calls := fakeService(t)
	cfg, dataDir, _ = lifeSetup(t, "")
	unit = service.Spec{OS: runtimeGOOS, Home: home}.UnitPath()
	if installed {
		if err := errors.Join(os.MkdirAll(filepath.Dir(unit), 0o755), os.WriteFile(unit, []byte("unit"), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	orig := osExecutable // the test binary's own path is refused
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	t.Cleanup(func() { osExecutable = orig })
	booted := false
	serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
		*calls = append(*calls, name+" "+strings.Join(args, " "))
		switch {
		case slices.Contains(args, "bootout"):
			booted = true
		case slices.Contains(args, "print") && booted:
			return "", errors.New("exit status 113")
		case slices.Contains(args, "print") && runs:
			return "pid = 1\n", nil
		case slices.Contains(args, "is-active") && runs:
			return "active\n", nil
		}
		return "", nil
	}
	return cfg, dataDir, unit, calls
}

const runFirst = "Sheepdog is already running in the background. Run: sheepdog stop --config %[1]s && sheepdog service install --config %[1]s\n"

// `service install` over a daemon the service does not run used to leave a
// service that could not take the port, and stop, restart and update failing.
func TestServiceInstallOverABackgroundDaemon(t *testing.T) {
	for _, tc := range []struct {
		name             string
		background, runs bool
		refused          bool
	}{
		{name: "from sheepdog start", background: true, refused: true},
		{name: "the service's own", background: true, runs: true},
		{name: "in a terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, dataDir, unit, calls := unitOverADaemon(t, false, tc.runs)
			_, _, gone := heldBy(t, dataDir, daemon.Info{Background: tc.background})
			code, out, errs := runCLI("service", "install", "--config", cfg)
			_, statErr := os.Stat(unit)
			if refused := code == 1 && errs == fmt.Sprintf(runFirst, cfg); refused != tc.refused || (code == 0) == tc.refused || (statErr != nil) != tc.refused {
				t.Errorf("exit %d, unit %v\nstdout: %s\nstderr: %s", code, statErr, out, errs)
			}
			if tc.refused && slices.ContainsFunc(*calls, func(c string) bool {
				return !strings.Contains(c, "print") && !strings.Contains(c, "is-active")
			}) {
				t.Errorf("a refused install changed the service: %q", *calls)
			}
			select {
			case <-gone:
				t.Error("install stopped the daemon")
			default:
			}
		})
	}
}

// The command install names works, without a unit and over one that an older
// version left beside a background daemon.
func TestStopThenServiceInstall(t *testing.T) {
	for name, installed := range map[string]bool{"no unit": false, "broken by an older version": true} {
		t.Run(name, func(t *testing.T) {
			cfg, dataDir, unit, _ := unitOverADaemon(t, installed, false)
			_, pid, gone := heldBy(t, dataDir, daemon.Info{Background: true})
			code, out, errs := runCLI("stop", "--config", cfg)
			if code != 0 || !strings.Contains(out, fmt.Sprintf("sheepdog stopped (pid %d)", pid)) {
				t.Fatalf("stop: exit %d\nstdout: %s\nstderr: %s", code, out, errs)
			}
			exited(t, gone)
			code, out, errs = runCLI("service", "install", "--config", cfg)
			if _, err := os.Stat(unit); code != 0 || err != nil {
				t.Fatalf("install: exit %d, %v\nstdout: %s\nstderr: %s", code, err, out, errs)
			}
		})
	}
}

// stop signals what holds the lock when it signals, and never pid 0, which
// would be its own process group.
func TestStopReadsThePidAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		zero bool
	}{{name: "another pid"}, {name: "no pid", zero: true}} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, dataDir, _, _ := unitOverADaemon(t, true, false)
			lock, _, gone := heldBy(t, dataDir, daemon.Info{Background: true})
			next := exec.Command("sleep", "30")
			if err := next.Start(); err != nil {
				t.Fatal(err)
			}
			nextGone := make(chan struct{})
			// Its exit frees the lock, or stop would wait out its kill.
			go func() {
				_ = next.Wait()
				releaseShared(lock)
				close(nextGone)
			}()
			t.Cleanup(func() { _ = next.Process.Kill(); <-nextGone })
			inner := serviceRunner
			serviceRunner = func(ctx context.Context, name string, args ...string) (string, error) {
				if slices.Contains(args, "bootout") || slices.Contains(args, "stop") {
					info := daemon.Info{PID: next.Process.Pid}
					if tc.zero {
						info.PID = 0
					}
					lockMu.Lock()
					err := lock.Write(info)
					lockMu.Unlock()
					if err != nil {
						t.Error(err)
					}
				}
				return inner(ctx, name, args...)
			}
			code, out, errs := runCLI("stop", "--config", cfg)
			if tc.zero {
				if code != 1 || !strings.Contains(errs, "names no process") {
					t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errs)
				}
			} else {
				exited(t, nextGone)
			}
			select {
			case <-gone:
				t.Error("signalled the pid read before the unload")
			default:
			}
		})
	}
}

// Over a background daemon on a computer without a systemd user session,
// status does not advise an install that would fail.
func TestStatusWithoutUserSession(t *testing.T) {
	origOS := runtimeGOOS
	runtimeGOOS = "linux"
	t.Cleanup(func() { runtimeGOOS = origOS })
	cfg, dataDir, _, _ := unitOverADaemon(t, false, false)
	heldBy(t, dataDir, daemon.Info{Background: true, URL: "http://127.0.0.1:1"})
	serviceRunner = func(_ context.Context, name string, _ ...string) (string, error) {
		return "Failed to connect to bus: No medium found", errors.New("exit status 1")
	}
	_, out, _ := runCLI("status", "--config", cfg)
	if !strings.Contains(out, "not installed (start at login is not available in this login)") || strings.Contains(out, "service install") {
		t.Errorf("status:\n%s", out)
	}
}

// status and init name the command that works over a background daemon.
func TestAdviceOverABackgroundDaemon(t *testing.T) {
	cfg, dataDir, unit, _ := unitOverADaemon(t, false, false)
	heldBy(t, dataDir, daemon.Info{Background: true, URL: "http://127.0.0.1:1"})
	want := "sheepdog stop --config " + cfg + " && sheepdog service install --config " + cfg
	if _, out, _ := runCLI("status", "--config", cfg); !strings.Contains(out, "not installed (run: "+want+")") {
		t.Errorf("status:\n%s", out)
	}
	want = "sheepdog stop --config " + cfg + " --env-file " + cfg + ".env && sheepdog service install"
	var out, errb strings.Builder
	offerService(context.Background(), initOptions{configPath: cfg, envPath: cfg + ".env"}, newPrompter(strings.NewReader("y\n"), &out), &out, &errb)
	if _, err := os.Stat(unit); !strings.Contains(out.String(), want) || !os.IsNotExist(err) || errb.Len() != 0 {
		t.Errorf("init: unit %v\n%s%s", err, out.String(), errb.String())
	}
}

// A restart just after `service install` met a daemon that held its lock but
// had not written its pid: it said "already running" and restarted nothing.
func TestRestartWaitsForThePid(t *testing.T) {
	cfg, dataDir, _, _ := unitOverADaemon(t, true, true)
	lock, err := daemon.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { releaseShared(lock) })
	url := helloServer(t)
	up := func(pid int) {
		lockMu.Lock()
		defer lockMu.Unlock()
		if err := lock.Write(daemon.Info{PID: pid, URL: url, Background: true}); err != nil {
			t.Error(err)
		}
	}
	inner := serviceRunner
	serviceRunner = func(ctx context.Context, name string, args ...string) (string, error) {
		if slices.Contains(args, "kickstart") || slices.Contains(args, "restart") {
			up(1002)
		}
		return inner(ctx, name, args...)
	}
	booted := time.AfterFunc(50*time.Millisecond, func() { up(1001) })
	defer booted.Stop()
	code, out, errs := runCLI("restart", "--config", cfg)
	if code != 0 || !strings.Contains(out, "started again by the login service (pid 1002)") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errs)
	}
}

// A Sheepdog is its data folder: the login service is this one's also when the
// command names its config by another path, or names another config with the
// same data folder (sheepdog update names none). Signalling its daemon would
// leave two, or none.
func TestServiceOfTheSameDataFolder(t *testing.T) {
	for _, verb := range []string{"restart", "stop"} {
		for _, other := range []string{"a config with the same data folder", "a symlink"} {
			t.Run(verb+" with "+other, func(t *testing.T) {
				cfg, dataDir, unit, _ := unitOverADaemon(t, false, true)
				installed := filepath.Join(t.TempDir(), "work.toml")
				link := os.Symlink(cfg, installed)
				if other != "a symlink" {
					link = errors.Join(link, os.Remove(installed), os.WriteFile(installed, fmt.Appendf(nil, "data_dir = %q\n", dataDir), 0o600))
				}
				home, _ := serviceHome()
				body, err := service.Spec{OS: runtimeGOOS, Home: home, Binary: "/usr/local/bin/sheepdog", EnvFile: "/x.env", ConfigPath: installed}.Render()
				if err := errors.Join(link, err, os.MkdirAll(filepath.Dir(unit), 0o755), os.WriteFile(unit, body, 0o644)); err != nil {
					t.Fatal(err)
				}
				url := helloServer(t)
				lock, pid, _ := heldBy(t, dataDir, daemon.Info{Background: true, URL: url})
				byService := false
				inner := serviceRunner
				serviceRunner = func(ctx context.Context, name string, args ...string) (string, error) {
					switch {
					case slices.Contains(args, "kickstart"), slices.Contains(args, "restart"):
						byService = true
						lockMu.Lock()
						defer lockMu.Unlock()
						return "", lock.Write(daemon.Info{PID: pid + 1, URL: url, Background: true})
					case slices.Contains(args, "bootout"), slices.Contains(args, "stop"):
						byService = true
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
					return inner(ctx, name, args...)
				}
				code, out, errs := runCLI(verb, "--config", cfg)
				if want := map[string]string{"restart": "started again by the login service", "stop": "login service unloaded"}[verb]; code != 0 || !byService || !strings.Contains(out, want) {
					t.Errorf("exit %d, by the service: %v\nstdout: %s\nstderr: %s", code, byService, out, errs)
				}
			})
		}
	}
}

// Setup's port check goes by the env file too: it can move the port or the data
// folder, and such a setup was refused.
func TestSetupPortCheckReadsTheEnvFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		env     string // what .env sets
		refused bool
	}{
		{"a free port", webPortVar, false},
		{"a taken port", webPortVar, true},
		{"its data folder, and its daemon runs", dataDirVar, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			unsetEnv(t, webPortVar, dataDirVar)
			hello := helloServer(t)
			taken, free := hello[strings.LastIndex(hello, ":")+1:], fmt.Sprint(freePort(t))
			port, value := taken, free
			if tc.refused {
				port, value = free, taken
			}
			if tc.env == dataDirVar {
				value = filepath.Join(dir, "moved")
				heldBy(t, value, daemon.Info{Background: true, URL: hello})
			}
			cfg := filepath.Join(dir, "config.toml")
			if err := errors.Join(os.WriteFile(cfg, fmt.Appendf(nil, "data_dir = %q\n[web]\nport = %s\n", filepath.Join(dir, "data"), port), 0o600),
				os.WriteFile(filepath.Join(dir, ".env"), []byte(tc.env+"="+value+"\n"), 0o600)); err != nil {
				t.Fatal(err)
			}
			var out, errb strings.Builder
			runSetup(context.Background(), []string{"--terminal", "--config", cfg}, strings.NewReader(""), &out, &errb) // no answers: it ends at the first question
			if refused := strings.Contains(errb.String(), "belongs to another Sheepdog"); refused != tc.refused || strings.Contains(out.String(), "Starting point") == tc.refused {
				t.Errorf("refused %v\nstdout: %s\nstderr: %s", refused, out.String(), errb.String())
			}
		})
	}
}

// The port text told a first-time user to edit a file that was not there. The
// command it prints makes one that sheepdog reads.
func TestOtherPortMakesTheConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my files", "config.toml")
	how := otherPort(path, 7777)
	if out, err := exec.Command("/bin/sh", "-c", how).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", how, err, out)
	}
	unsetEnv(t, webPortVar)
	if cfg, err := config.Load(path); err != nil || cfg.Web.Port != 7778 {
		t.Errorf("%s: port %d, %v", how, cfg.Web.Port, err)
	}
	if got, want := otherPort(path, 7777), "set port, for example 7778, under [web] in "+path; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPathFlagsAreAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pathFlags("b/config.toml", "b/.env"), " --config "+wd+"/b/config.toml --env-file "+wd+"/b/.env"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// helloServer answers as a started daemon does.
func helloServer(t *testing.T) (url string) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name":"sheepdog"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Setup in a terminal with Enter at every question used to end with nothing
// running and nothing coming back after a restart, and to say neither.
func TestSetupTerminalEnterRunsSheepdog(t *testing.T) {
	const back = "starts by itself after this computer restarts"
	const enable = "loginctl --no-ask-password enable-linger dev"
	const install = "&& sheepdog service install"
	for _, tc := range []struct {
		name              string
		mac               bool
		unit              string // the unit already there, and stopped: ours (or a link to our config), one with another config for our data folder, or another Sheepdog's
		display, lingers  bool
		noBus, denied     bool // systemctl --user has no session; loginctl refuses
		taken             bool // another Sheepdog has the port
		noVoice           bool // Enter keeps no voice
		code              int
		enables, detached bool
		want, forbid      string
	}{
		{name: "a server", enables: true, want: back},
		{name: "a server that lingers", lingers: true, want: back},
		{name: "a stopped service", lingers: true, unit: "ours", want: back},
		{name: "a service by a link to our config", lingers: true, unit: "link", want: back},
		{name: "a service with another config file", lingers: true, unit: "other file", want: "To use it, run: sheepdog service install --config "},
		{name: "a server that refuses", denied: true, enables: true, want: "sudo loginctl enable-linger dev"},
		{name: "a desktop", display: true, want: "starts when you log in. To change that: loginctl enable-linger dev"},
		{name: "a Mac", mac: true, display: true, unit: "ours", want: "After this computer restarts, Sheepdog starts when you log in.\n", forbid: "loginctl"},
		{name: "no user session", noBus: true, detached: true, want: "does not start by itself after this computer restarts. Run then: sheepdog start --config ", forbid: install},
		{name: "no user session, no voice", noBus: true, noVoice: true, detached: true, want: "No browser here? An AI assistant connects from this terminal: sheepdog connect claude --config ", forbid: install},
		{name: "another config's service", unit: "another", detached: true, want: "The login service runs another config. This Sheepdog does not start by itself", forbid: install},
		{name: "another Sheepdog on the port", taken: true, code: 1, want: "belongs to another Sheepdog", forbid: "Starting point"},
		{name: "our service from an su shell", unit: "ours", noBus: true, code: 1, want: "Log in as this user directly", forbid: "restarts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t) // puts runtimeGOOS and serviceRunner back
			if tc.mac {
				runtimeGOOS = "darwin"
			}
			hello := helloServer(t)
			if tc.taken {
				t.Setenv("SHEEPDOG_WEB_PORT", hello[strings.LastIndex(hello, ":")+1:])
			}
			origDisplay, origLinger, origSpawn := hasDisplay, readLinger, spawnDetached
			t.Cleanup(func() { hasDisplay, readLinger, spawnDetached = origDisplay, origLinger, origSpawn })
			hasDisplay = func() bool { return tc.display }
			readLinger = func(context.Context) (bool, string, error) { return tc.lingers, "dev", nil }

			cfg, dataDir := filepath.Join(dir, "config.toml"), filepath.Join(dir, "data")
			if err := os.WriteFile(cfg, fmt.Appendf(nil, "data_dir = %q\n", dataDir), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.unit != "" {
				home, _ := serviceHome()
				spec := service.Spec{OS: runtimeGOOS, Home: home, Binary: "/usr/local/bin/sheepdog", EnvFile: filepath.Join(dir, ".env"), ConfigPath: cfg}
				var made error
				switch tc.unit {
				case "another":
					spec.ConfigPath, _, _ = lifeSetup(t, "")
				case "link":
					spec.ConfigPath = filepath.Join(dir, "link.toml")
					made = os.Symlink(cfg, spec.ConfigPath)
				case "other file":
					spec.ConfigPath = filepath.Join(dir, "other.toml")
					made = os.WriteFile(spec.ConfigPath, fmt.Appendf(nil, "data_dir = %q\n", dataDir), 0o600)
				}
				unit, err := spec.Render()
				if err := errors.Join(made, err, os.MkdirAll(filepath.Dir(spec.UnitPath()), 0o755), os.WriteFile(spec.UnitPath(), unit, 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			up := func() { heldBy(t, dataDir, daemon.Info{Background: true, URL: hello}) }
			detached := false
			spawnDetached = func(_, _ []string, _, _ string) (<-chan error, error) {
				detached = true
				up()
				return nil, nil
			}
			var calls []string
			serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
				calls = append(calls, name+" "+strings.Join(args, " "))
				switch {
				case tc.noBus && name == "systemctl":
					return "Failed to connect to user scope bus via local transport: No medium found", errors.New("exit status 1")
				case tc.denied && name == "loginctl":
					return "Access denied", errors.New("exit status 1")
				case slices.Contains(args, "print"): // launchd: not loaded
					return "", errors.New("exit status 113")
				case slices.Contains(args, "start"), slices.Contains(args, "bootstrap"): // the unit's daemon is slow: up only once setup waits for it
					up()
				}
				return "", nil
			}
			var out, errb strings.Builder
			answers := "2\n" + initGeminiKey + strings.Repeat("\n", 12)
			if tc.noVoice {
				answers = strings.Repeat("\n", 12)
			}
			in := strings.NewReader(answers)
			code := runSetup(context.Background(), []string{"--terminal", "--config", cfg}, in, &out, &errb)
			_, running := daemon.Running(dataDir)
			all := out.String() + errb.String()
			if code != tc.code || running != (tc.code == 0) || detached != tc.detached || slices.Contains(calls, enable) != tc.enables ||
				!strings.Contains(all, tc.want) || tc.forbid != "" && strings.Contains(all, tc.forbid) || strings.Contains(all, "then sheepdog start") {
				t.Errorf("exit %d, running %v, detached %v, calls %q\n%s", code, running, detached, calls, all)
			}
			if said := strings.Contains(all, cfg+" is NOT in use: the login service reads "); said != (tc.unit == "other file") {
				t.Errorf("said that our config is not in use: %v\n%s", said, all)
			}
			// Only the voice page needs the port forwarded.
			if said := strings.Contains(all, "/voice there."); said != (code == 0 && !tc.display && !tc.noVoice) {
				t.Errorf("sent to the voice page: %v\n%s", said, all)
			}
			if said := strings.Contains(all, "sheepdog connect claude"); said != (code == 0 && tc.noVoice) {
				t.Errorf("named sheepdog connect claude: %v\n%s", said, all)
			}
			// Where an install cannot work it is not offered.
			if tc.noBus && tc.detached && (strings.Contains(all, "Install it now?") || !strings.Contains(all, "start at login is not available in this login")) {
				t.Errorf("offered start at login without a user session:\n%s", all)
			}
			if first := strings.Contains(all, "Next:\n  First install herdr-app ("); first != (code == 0) {
				t.Errorf("no herdr here, and the next step is to install it: %v\n%s", first, all)
			}
			if said := strings.Contains(all, "  sheepdog connect"); said != (code == 0) {
				t.Errorf("the last lines name sheepdog connect: %v\n%s", said, all)
			}
		})
	}
}
