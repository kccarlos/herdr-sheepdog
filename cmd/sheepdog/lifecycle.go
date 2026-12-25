package main

// The daemon's user-facing lifecycle: sheepdog start, stop, restart,
// status, logs and open. Each works whether or not the login service is
// installed: with it, start and stop go through launchd / systemd (whose
// KeepAlive / Restart would bring back a daemon that was only signalled);
// without it, start runs `serve --background` as a detached process and
// stop signals the pid in <data_dir>/sheepdog.pid.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/app"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// lifecycle is the loaded setup a lifecycle command works on.
type lifecycle struct {
	cfg        config.Config
	configPath string // as given ("" = default), passed on to serve
	envFile    string // as given ("" = default), passed on to serve
	mgr        service.Manager
	out, errw  io.Writer
	// fromSetup: started by sheepdog setup, which opens the page itself.
	fromSetup bool
}

// lifecycleFlags adds --config and --env-file to fs.
func lifecycleFlags(fs *flag.FlagSet) (configPath, envFile *string) {
	return fs.String("config", "", "config file"), fs.String("env-file", "", "secret file")
}

// loadLifecycle loads the env file and config the daemon would use.
func loadLifecycle(ctx context.Context, name, configPath, envFile string, stdout, stderr io.Writer) (*lifecycle, int, bool) {
	// start, restart and redact-logs read the env file the last daemon loaded
	// (an explicit --env-file wins), not whatever ./.env this working
	// directory offers.
	if envFile == "" && (name == "start" || name == "restart" || name == "redact-logs") {
		if p := startEnvFile(configPath, ""); p != config.DefaultEnvPath() {
			envFile = p
			fprintf(stdout, "using the env file the last run loaded: %s\n", p)
		}
	}
	if code, ok := loadServeEnvFile(envFile, stderr); !ok {
		return nil, code, false
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fprintf(stderr, "sheepdog %s: %v\n", name, err)
		return nil, 1, false
	}
	l := &lifecycle{cfg: cfg, configPath: configPath, envFile: envFile, out: stdout, errw: stderr}
	if spec, err := serviceSpecFor(cfg, configPath, envFile, ""); err == nil {
		l.mgr = service.Manager{Spec: spec, Run: serviceRunner}
	}
	_ = ctx
	return l, 0, true
}

// startEnvFile is the env file the daemon reads on the next sheepdog start or
// restart with these flags: the one given, else the last daemon's, else the
// default one.
func startEnvFile(configPath, envFile string) string {
	return cmp.Or(envFile, recordedEnvFile(configPath), config.DefaultEnvPath())
}

// recordedEnvFile is the env file the last daemon recorded
// (daemon.EnvRecord) when it still exists and differs from the default
// ("" otherwise: the usual lookup applies).
func recordedEnvFile(configPath string) string {
	cfg, err := config.Load(configPath)
	if err != nil {
		return ""
	}
	p := daemon.ReadEnvRecord(cfg.DataDir).Path
	if p == "" || p == configEnvPath() {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// serviceInstalled reports whether the login service is there and runs this
// Sheepdog. Another one's service is left alone.
func (l *lifecycle) serviceInstalled() bool {
	return l.mgr.Run != nil && l.mgr.Installed() && serviceOurs(l.mgr, l.cfg.DataDir)
}

// serviceOurs reports whether the installed service runs the Sheepdog of
// dataDir: a Sheepdog is its data folder and the lock in it, whatever path its
// config has. When the unit or its config does not tell, it is ours.
func serviceOurs(m service.Manager, dataDir string) bool {
	path, envFile := m.InstalledFlag("--config"), m.InstalledFlag("--env-file")
	if _, err := os.Stat(path); envFile == "" || path != "" && err != nil {
		return true
	}
	cfg, err := config.Load(path)
	env, _ := onboard.ReadEnvFile(envFile) // it can set the data folder too
	return err != nil || sameDir(cfg.DataDir, dataDir) || sameDir(env[dataDirVar], dataDir)
}

func sameDir(a, b string) bool {
	if r, err := filepath.EvalSymlinks(a); err == nil {
		a = r
	}
	if r, err := filepath.EvalSymlinks(b); err == nil {
		b = r
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// otherService reports whether the login service runs another config.
func (l *lifecycle) otherService() bool {
	return l.mgr.Run != nil && l.mgr.Installed() && !l.serviceInstalled()
}

// sayIgnored says when --config names another file than the one the login
// service of this data folder runs: the service starts with its own.
func (l *lifecycle) sayIgnored() {
	if l.configPath == "" || !l.serviceInstalled() {
		return
	}
	runs := cmp.Or(l.mgr.InstalledFlag("--config"), config.DefaultPath())
	if mine, err := filepath.Abs(l.configPath); err == nil && !sameDir(mine, runs) {
		fprintf(l.errw, "The login service for this data folder runs %s, not %s. To change that: sheepdog service install%s\n", runs, mine, l.flags())
	}
}

// flags are the --config and --env-file a printed command needs, absolute: it
// may be run from another folder.
func (l *lifecycle) flags() string { return pathFlags(l.configPath, l.envFile) }

func pathFlags(configPath, envFile string) (s string) {
	add := func(flag, path, def string) {
		if abs, err := filepath.Abs(path); path != "" && err == nil && abs != def {
			s += flag + shellWord(abs)
		}
	}
	add(" --config ", configPath, config.DefaultPath())
	add(" --env-file ", envFile, config.DefaultEnvPath())
	return s
}

// serviceFailed says that the login service did not do what (start, stop …),
// and what helps when this shell cannot reach it.
func (l *lifecycle) serviceFailed(what string, err error) int {
	fprintf(l.errw, "sheepdog %s: the login service did not %s: %v\n", what, what, err)
	if errors.Is(err, service.ErrNoUserSession) {
		fprintln(l.errw, "A shell from su or sudo cannot reach the login service. Log in as this user directly (ssh, or the login screen) and run the same command there.")
	}
	return 1
}

// useEnvFile makes later start and stop calls use envFile, even when setup has
// just created it beside a custom config.
func (l *lifecycle) useEnvFile(envFile string) {
	l.envFile = envFile
	if spec, err := serviceSpecFor(l.cfg, l.configPath, envFile, ""); err == nil {
		l.mgr = service.Manager{Spec: spec, Run: serviceRunner}
	}
}

// url is the daemon's local base URL from config.
func (l *lifecycle) url() string { return daemon.LocalURL(l.cfg.Web.Bind, l.cfg.Web.Port) }

// running is the running daemon: from the pid file, or (startedElsewhere)
// whatever sheepdog answers on the configured port. pidKnown is false then.
func (l *lifecycle) running(ctx context.Context) (info daemon.Info, pidKnown, ok bool) {
	if info, ok := daemon.Running(l.cfg.DataDir); ok {
		if info.URL == "" {
			info.URL = l.url()
		}
		return info, true, true
	}
	if st, h := daemon.ProbePort(ctx, l.cfg.Web.Bind, l.cfg.Web.Port); st == daemon.PortSheepdog {
		return daemon.Info{URL: l.url(), Version: h.Version}, false, true
	}
	return daemon.Info{}, false, false
}

// startedElsewhere is why a running sheepdog has no pid file in this data
// folder.
const startedElsewhere = "started with another --data-dir or --config, or by another user"

func alreadyRunning(info daemon.Info, pidKnown bool) string {
	if pidKnown {
		return (&daemon.ErrRunning{Info: info}).Error()
	}
	return fmt.Sprintf("sheepdog is already running (%s; no pid file here: %s)", info.URL, startedElsewhere)
}

func printStartUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog start [--config PATH] [--env-file PATH]")
	fprintln(w, "")
	fprintln(w, "Starts the daemon in the background: through the login service when it is")
	fprintln(w, "installed (sheepdog service install), otherwise as a detached process that")
	fprintln(w, "writes its pid to <data_dir>/sheepdog.pid. Waits until it answers, then prints")
	fprintln(w, "the voice page's URL. Does nothing when it is already running.")
}

// startTimeout bounds the wait for a started daemon to answer.
var startTimeout = 20 * time.Second

// runStart implements `sheepdog start`.
func runStart(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printStartUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	l, code, ok := loadLifecycle(ctx, "start", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	l.sayIgnored()
	return l.start(ctx)
}

func (l *lifecycle) start(ctx context.Context) int { return l.launch(ctx, 0) }

// restart restarts the daemon: in one step through the login service when
// it runs under it (nothing is unloaded), otherwise stop and start.
func (l *lifecycle) restart(ctx context.Context) int {
	info, pidKnown, running := l.running(ctx)
	if running && pidKnown && info.PID == 0 {
		// It holds the lock but has not written its pid: setup's service
		// install started it a moment ago.
		if up, err := l.waitUp(ctx, nil, 0); err == nil {
			info = up
		}
	}
	if running && pidKnown && l.serviceInstalled() && l.mgr.Runs(ctx) {
		return l.launch(ctx, info.PID)
	}
	if code := l.stop(ctx); code != 0 {
		return code
	}
	return l.start(ctx)
}

// launch starts the daemon, or with oldPID restarts the login service's
// daemon of that pid, and waits for it to answer.
func (l *lifecycle) launch(ctx context.Context, oldPID int) int {
	if info, pidKnown, ok := l.running(ctx); ok && oldPID == 0 {
		fprintln(l.out, alreadyRunning(info, pidKnown))
		return 0
	}
	if msg := portBusyMessage(ctx, l.cfg, l.configPath); msg != "" && oldPID == 0 {
		fprintln(l.errw, msg)
		return 1
	}
	if err := app.Check(l.cfg, app.Options{}); err != nil {
		fprintf(l.errw, "sheepdog cannot start: %s\n", strings.TrimSuffix(strings.TrimPrefix(err.Error(), "app: "), "; use --voice=off to run without it"))
		fprintln(l.errw, "Run `sheepdog setup` to set it up, or `sheepdog doctor` to see what is missing.")
		return 1
	}
	if k := keysStatus(l.cfg.DataDir); k != nil && k.Problem != "" {
		fprintf(l.errw, "sheepdog start: warning: %s; the daemon will come up in setup mode (copy your keys to %s, chmod 600, or pass --env-file)\n", k.Problem, config.DefaultEnvPath())
	}
	stdio, logFile := daemon.StdioFile(l.cfg.DataDir), daemon.LogFile(l.cfg.DataDir)
	from, logFrom := fileSize(stdio), fileSize(logFile)
	var exited <-chan error
	how := "in the background"
	if l.otherService() {
		how += ", because the login service runs another config"
	}
	if oldPID != 0 {
		if err := l.mgr.Restart(ctx); err != nil {
			fprintf(l.errw, "sheepdog restart: the login service did not restart: %v\n", err)
			return 1
		}
		how = "again by the login service"
	} else if l.serviceInstalled() {
		if _, _, err := l.mgr.Start(ctx); err != nil {
			return l.serviceFailed("start", err)
		}
		how = "by the login service"
	} else {
		ch, err := spawnDetached(l.mgr.Spec.Args(), l.daemonEnv(), stdio, l.mgr.Spec.Home)
		if err != nil {
			fprintf(l.errw, "sheepdog start: %v\n", err)
			return 1
		}
		exited = ch
	}
	info, err := l.waitUp(ctx, exited, oldPID)
	if err != nil {
		fprintf(l.errw, "sheepdog did not start: %v\n", err)
		tail := newOutput(stdio, from)
		if t := newOutput(logFile, logFrom); t != "" {
			tail = strings.TrimSpace(tail + "\n" + tailOf(t, 15))
		}
		if tail != "" {
			fprintf(l.errw, "\nIt printed:\n%s\n", tail)
		}
		fprintf(l.errw, "\nThe log: %s (sheepdog logs)\n", logFile)
		return 1
	}
	fprintf(l.out, "sheepdog started %s (pid %d)\n", how, info.PID)
	fprintf(l.out, "  voice page  %s/voice\n", info.URL)
	fprintln(l.out, "  logs        sheepdog logs -f"+l.flags())
	if onboard.CheckVoice(l.cfg).Status == onboard.Fail && !l.fromSetup {
		fprintf(l.out, "  setup       no voice key yet, so the voice is off: run `sheepdog setup` (%s/setup)\n", info.URL)
	}
	return 0
}

// waitUp waits until the daemon holds its lock, has written its URL and
// answers /api/hello (a pid other than oldPID), or exited reports that the
// detached process died.
func (l *lifecycle) waitUp(ctx context.Context, exited <-chan error, oldPID int) (daemon.Info, error) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		if info, ok := daemon.Running(l.cfg.DataDir); ok && info.URL != "" && info.PID != oldPID {
			if _, err := daemon.GetHello(ctx, info.URL); err == nil {
				return info, nil
			}
		}
		select {
		case err := <-exited:
			if err == nil {
				err = errors.New("it exited")
			}
			return daemon.Info{}, fmt.Errorf("it exited (%v)", err)
		case <-ctx.Done():
			return daemon.Info{}, fmt.Errorf("it did not answer within %s", startTimeout)
		case <-time.After(150 * time.Millisecond):
		}
	}
}

const (
	webBindVar = "SHEEPDOG_WEB_BIND"
	webPortVar = "SHEEPDOG_WEB_PORT"
	dataDirVar = "SHEEPDOG_DATA_DIR"
)

// bindFromEnvFile: this process has webBindVar from an env file, not from
// the shell that started it.
var bindFromEnvFile bool

// daemonEnv is the detached daemon's environment: this process's, less a bind
// that came from the env file when the daemon reads one from its own. The
// environment wins over the file, so a bind passed on would keep phone access
// as it was, whatever the file says after setup, pair or the panel changed it.
func (l *lifecycle) daemonEnv() []string {
	env := os.Environ()
	saved, err := onboard.ReadEnvFile(l.mgr.Spec.EnvFile)
	if !bindFromEnvFile || err != nil || saved[webBindVar] == "" {
		return env
	}
	return slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, webBindVar+"=") })
}

// spawnDetached starts argv in a new session with stdin from /dev/null
// and stdout/stderr appended to stdio, and reports its exit on the
// channel. Tests replace it.
var spawnDetached = func(argv, env []string, stdio, dir string) (<-chan error, error) {
	if err := os.MkdirAll(filepath.Dir(stdio), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(stdio, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = nil
	cmd.Stdout, cmd.Stderr = f, f
	cmd.Dir = dir
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ch := make(chan error, 1)
	go func() { ch <- cmd.Wait() }()
	return ch, nil
}

// tailOf is the last n lines of s.
func tailOf(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i, l := range lines {
		if len(l) > 300 {
			lines[i] = l[:300] + "…"
		}
	}
	return strings.Join(lines, "\n")
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// newOutput is what path gained after offset from (at most 4 KB, the end).
func newOutput(path string, from int64) string {
	b, err := os.ReadFile(path)
	if err != nil || int64(len(b)) <= from {
		return ""
	}
	b = b[from:]
	if len(b) > 4096 {
		b = b[len(b)-4096:]
	}
	return strings.TrimSpace(string(b))
}

func printStopUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog stop [--config PATH] [--env-file PATH]")
	fprintln(w, "")
	fprintln(w, "Stops the daemon: unloads the login service when it is installed (it starts")
	fprintln(w, "again at the next login or with sheepdog start), otherwise sends SIGTERM to the")
	fprintln(w, "pid in <data_dir>/sheepdog.pid and waits for a clean shutdown.")
}

// stopTimeout bounds the wait for a clean shutdown before SIGKILL.
var stopTimeout = 10 * time.Second

// runStop implements `sheepdog stop`.
func runStop(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printStopUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	l, code, ok := loadLifecycle(ctx, "stop", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	l.sayIgnored()
	return l.stop(ctx)
}

// stop stops the daemon and returns the exit code.
func (l *lifecycle) stop(ctx context.Context) int {
	info, pidKnown, running := l.running(ctx)
	if l.serviceInstalled() {
		ran := l.mgr.Runs(ctx) // asked before the unload
		if _, err := l.mgr.Stop(ctx); err != nil {
			return l.serviceFailed("stop", err)
		}
		// A daemon the service does not run (started before the unit was
		// written, or in a terminal) is signalled below like any other.
		if running && (!pidKnown || ran && waitGone(ctx, l.cfg.DataDir, info.PID, stopTimeout)) {
			fprintln(l.out, "sheepdog stopped (login service unloaded; it starts again at login or with sheepdog start)")
			return 0
		}
	}
	switch {
	case !running:
		fprintln(l.out, "sheepdog is not running")
		return 0
	case !pidKnown:
		fprintf(l.errw, "a sheepdog is running at %s but left no pid file here (%s).\n", info.URL, startedElsewhere)
		fprintln(l.errw, "Stop it where it was started (Ctrl-C in its terminal), or find its pid with:")
		fprintf(l.errw, "  lsof -nP -iTCP:%d -sTCP:LISTEN\n", l.cfg.Web.Port)
		return 1
	}
	// Read again just before the signal: only the holder of this data dir's
	// lock is signalled, and never pid 0, which is this process's group.
	info, held := daemon.Running(l.cfg.DataDir)
	if !held {
		fprintln(l.out, "sheepdog stopped")
		return 0
	}
	if info.PID <= 0 {
		fprintf(l.errw, "sheepdog stop: %s names no process; nothing was signalled\n", daemon.PidFile(l.cfg.DataDir))
		return 1
	}
	if err := syscall.Kill(info.PID, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		fprintf(l.errw, "sheepdog stop: signal pid %d: %v\n", info.PID, err)
		return 1
	}
	if !waitGone(ctx, l.cfg.DataDir, info.PID, stopTimeout) {
		fprintf(l.errw, "sheepdog stop: pid %d did not exit within %s; killing it\n", info.PID, stopTimeout)
		_ = syscall.Kill(info.PID, syscall.SIGKILL)
		waitGone(ctx, l.cfg.DataDir, info.PID, 2*time.Second)
	}
	fprintf(l.out, "sheepdog stopped (pid %d)\n", info.PID)
	return 0
}

// waitGone waits until pid has released dataDir's lock and exited.
func waitGone(ctx context.Context, dataDir string, pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, held := daemon.Running(dataDir); !held && !daemon.Alive(pid) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return false
}

// runRestart implements `sheepdog restart`.
func runRestart(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("restart", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fprintln(stderr, "usage: sheepdog restart [--config PATH] [--env-file PATH]")
		fprintln(stderr, "")
		fprintln(stderr, "Restarts the daemon: through the login service in one step when it runs")
		fprintln(stderr, "under it, otherwise stops it when it runs and starts it (sheepdog stop, start).")
	}
	configPath, envFile := lifecycleFlags(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	l, code, ok := loadLifecycle(ctx, "restart", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	l.sayIgnored()
	return l.restart(ctx)
}

// flagExit maps a flag parse error to an exit code (help: 0).
func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// openBrowser opens url in the user's browser (tests replace it).
var openBrowser = func(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, url).Start()
}

// pages are what `sheepdog open` opens.
var pages = map[string]string{"voice": "/voice", "setup": "/setup", "factory": "/factory", "debug": "/debug"}

// runOpen implements `sheepdog open [voice|setup|factory|debug]`.
func runOpen(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fprintln(stderr, "usage: sheepdog open [voice|setup|factory|debug] [--config PATH]")
		fprintln(stderr, "")
		fprintln(stderr, "Opens a page of the running daemon in your browser (default: voice).")
	}
	configPath, envFile := lifecycleFlags(fs)
	page := "voice"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		page, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	path, known := pages[page]
	if !known {
		fprintf(stderr, "sheepdog open: unknown page %q (want voice, setup, factory or debug)\n", page)
		return 2
	}
	l, code, ok := loadLifecycle(ctx, "open", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	info, _, running := l.running(ctx)
	if !running {
		fprintln(stderr, "sheepdog is not running. Start it with: sheepdog start")
		return 1
	}
	url := info.URL + path
	if !hasDisplay() {
		fprintf(stdout, "No browser here (SSH?): %s is on this computer. From your own computer: ssh -N -L %[2]d:127.0.0.1:%[2]d <this host>, then open http://127.0.0.1:%[2]d%[3]s there.\n", url, l.cfg.Web.Port, path)
		return 0
	}
	fprintf(stdout, "opening %s\n", url)
	if err := openBrowser(url); err != nil {
		fprintf(stderr, "sheepdog open: could not start a browser (%v); open the URL above yourself\n", err)
		return 1
	}
	return 0
}

// getJSON fetches base+path into v (the daemon on loopback needs no
// credentials).
func getJSON(ctx context.Context, base, path string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return apiError(path, resp)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// daemonError is the daemon's own sentence, with its code if it gave one.
type daemonError struct{ code, text string }

func (e *daemonError) Error() string { return e.text }

// apiError is the daemon's own sentence, else the path and status.
func apiError(path string, resp *http.Response) error {
	var said struct{ Code, Error string }
	if json.NewDecoder(resp.Body).Decode(&said) == nil && said.Error != "" {
		return &daemonError{said.Code, said.Error}
	}
	return fmt.Errorf("%s: %s", path, resp.Status)
}

// postJSON posts in as JSON to base+path on loopback.
func postJSON(ctx context.Context, base, path string, in any) error {
	return postJSONTimeout(ctx, base, path, in, 15*time.Second)
}

// daemonRestartWait is how long a POST waits for a daemon that refuses
// connections: the old daemon stops listening, then waits up to 5 s for
// HTTP to drain and up to 5 s more for its loops (app.Options.Drain, twice),
// then the new one starts and retries its listen for up to 2 s
// (listenRetry). 20 s is startTimeout, the bound sheepdog restart already
// gives a start; the VM test of 2026-12-11 measured gaps of 0.2 to 0.4 s.
// The cost: a call to a daemon that is stopped for good fails after 20 s
// instead of at once.
var daemonRestartWait = 20 * time.Second

// netDial is the daemon client's dialer (tests count its refusals).
var netDial = (&net.Dialer{}).DialContext

var daemonClient = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
	return netDial(ctx, network, addr)
}}}

// postJSONTimeout posts in as JSON. A refused connection means the daemon
// is not listening (it is restarting), so the request never reached it: it
// is sent again until daemonRestartWait has passed. Any other error, a
// reset or a timeout included, may come after the daemon read the request,
// so it is returned as it is.
func postJSONTimeout(ctx context.Context, base, path string, in any, timeout time.Duration) error {
	return postJSONInto(ctx, base, path, in, nil, timeout)
}

// postJSONInto is postJSONTimeout that also reads the reply into out, when set.
func postJSONInto(ctx context.Context, base, path string, in, out any, timeout time.Duration) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	until := time.Now().Add(daemonRestartWait)
	for {
		err := postOnce(ctx, base, path, body, out, timeout)
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return err
		}
		if time.Now().After(until) {
			return fmt.Errorf("sheepdog is not running at %s (waited %s); start it with: sheepdog start", base, daemonRestartWait)
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func postOnce(ctx context.Context, base, path string, body []byte, out any, timeout time.Duration) error {
	return sendOnce(ctx, http.MethodPost, base, path, body, out, timeout)
}

func sendOnce(ctx context.Context, method, base, path string, body []byte, out any, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json") // the setup API refuses a change without it
	resp, err := daemonClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return apiError(path, resp)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
