package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
	"github.com/kccarlos/herdr-sheepdog/internal/app"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/modcopy"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

func printSetupUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog setup [--terminal] [--no-open] [--layout] [--config PATH] [--env-file PATH]")
	fprintln(w, "       sheepdog setup --non-interactive [--herdr auto|herdr|hc] [--phone-access on|off]")
	fprintln(w, "                      [--service on|off] [--start=false] [init's model flags: --card …]")
	fprintln(w, "")
	fprintln(w, "Sets sheepdog up in your browser: starts the daemon if it is not running (it")
	fprintln(w, "comes up without keys) and opens its setup page, http://127.0.0.1:<port>/setup:")
	fprintln(w, "a voice and its key (checked live) or no voice for now, the checks, start at")
	fprintln(w, "login, pairing your phone, and a button to open it. Run it again any time to add")
	fprintln(w, "a voice, change keys or re-pair.")
	fprintln(w, "")
	fprintln(w, "Without a display (over SSH) or with --terminal it asks the same questions in")
	fprintln(w, "the terminal instead (sheepdog init), then starts the daemon, or restarts a")
	fprintln(w, "running one, and says whether it comes back after the computer restarts.")
	fprintln(w, "")
	fprintln(w, "With herdr-app it installs the Sheepdog panel first; once the panel shows, setup")
	fprintln(w, "ends there and opens no browser: the rest is in the panel.")
	fprintln(w, "")
	fprintln(w, "With --non-interactive it asks nothing (for an agent: sheepdog agent-guide): the")
	fprintln(w, "models as sheepdog init --non-interactive writes them, keys only from the env, the")
	fprintln(w, "panel and the choices below, then it starts the daemon. A missing key stops it.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --terminal        ask in the terminal, no browser")
	fprintln(w, "  --no-open         print the page's URL without opening a browser")
	fprintln(w, "  --layout          only build the Sheepdog layout again from herdr-app's window;")
	fprintln(w, "                    a layout you changed is kept as layouts/sheepdog.json.old-<time>")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   secret file (default ~/.config/sheepdog/.env)")
	fprintln(w, "  --non-interactive ask nothing (see above); with it only:")
	fprintln(w, "  --herdr KIND      the herdr to watch: auto, herdr (herdr-tui) or hc (herdr-core)")
	fprintln(w, "  --phone-access on|off  let paired phones reach it over the network, or this machine only")
	fprintln(w, "  --service on|off  start sheepdog at login, or not")
	fprintln(w, "  --start=false     do not start the daemon (not with --service on, which starts it)")
}

// hasDisplay reports whether a browser can be opened here: not over
// SSH, and on Linux only with an X11 or Wayland display (tests replace
// it).
var hasDisplay = func() bool {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return false
	}
	if runtime.GOOS == "linux" {
		return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	}
	return true
}

// runSetup implements `sheepdog setup`.
func runSetup(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printSetupUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	terminal := fs.Bool("terminal", false, "terminal prompts")
	noOpen := fs.Bool("no-open", false, "do not open a browser")
	layoutOnly := fs.Bool("layout", false, "only build the Sheepdog layout again")
	var ni setupNonInteractiveOptions
	fs.BoolVar(&ni.on, "non-interactive", false, "ask nothing")
	fs.StringVar(&ni.herdr, "herdr", "", "auto | herdr | hc")
	fs.StringVar(&ni.phone, "phone-access", "", "on | off")
	fs.StringVar(&ni.service, "service", "", "on | off")
	fs.BoolVar(&ni.start, "start", true, "start the daemon")
	initFlagSet(&initOptions{}).VisitAll(func(f *flag.Flag) {
		if fs.Lookup(f.Name) == nil {
			fs.Var(f.Value, f.Name, f.Usage)
		}
	})
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	addUserBinToPath()
	var onlyNI []string // flags that go with --non-interactive only
	modelFlags := initModelFlags()
	fs.Visit(func(f *flag.Flag) {
		if slices.Contains(modelFlags, f.Name) {
			ni.initArgs = append(ni.initArgs, "--"+f.Name+"="+f.Value.String())
		}
		if slices.Contains(modelFlags, f.Name) || slices.Contains([]string{"herdr", "phone-access", "service", "start"}, f.Name) {
			onlyNI = append(onlyNI, "--"+f.Name)
		}
	})
	switch {
	case fs.NArg() > 0:
		fprintf(stderr, "sheepdog setup: unexpected %q\n", fs.Arg(0))
		return 2
	case ni.on:
		ni.configPath, ni.envFile = *configPath, *envFile
		return setupNonInteractive(ctx, ni, stdout, stderr)
	case len(onlyNI) > 0:
		fprintf(stderr, "sheepdog setup: %s: only with --non-interactive\n", strings.Join(onlyNI, ", "))
		return 2
	}
	if *layoutOnly {
		return setupLayoutAgain(panelHome(), stdout, stderr)
	}
	first := !setUp(*configPath, *envFile)
	if *terminal || !hasDisplay() {
		return setupTerminal(ctx, *configPath, *envFile, *terminal, first, stdin, stdout, stderr)
	}
	envPath := setupEnvPath(*configPath, *envFile)
	l, code, ok := loadLifecycle(ctx, "setup", *configPath, existingSetupEnvPath(envPath, *envFile), stdout, stderr)
	if !ok {
		return code
	}
	l.useEnvFile(envPath)
	l.fromSetup = true
	if l.portTaken(ctx) {
		return 1
	}
	if first {
		greet(stdout)
	}
	prompt := newPrompter(stdin, stdout)
	prompt.ctx = ctx
	var chosen, shown string
	wrote, err := setupEnvironment(ctx, l.cfg, envPath, setupEnvironmentOptions{
		Probe:         setupEnvironmentProbe(),
		Panel:         setupPanel,
		Layout:        herdrsheepdog.Layout,
		Prompt:        prompt,
		Interactive:   prompt.tty != nil,
		HerdrAppCheck: setupHerdrAppCheck,
		LayoutSwitch:  setupLayoutSwitch,
		LayoutClone:   setupLayoutClone,
		AppRunning:    setupHerdrAppRunning,
		Setenv:        os.Setenv,
		Out:           stdout,
		Chosen:        &chosen,
		Shown:         &shown,
	})
	if err != nil {
		fprintf(stderr, "sheepdog setup: %v\n", err)
		return 1
	} else if wrote {
		if _, pidKnown, running := l.running(ctx); running && (pidKnown || l.serviceInstalled()) {
			fprintln(stdout, "")
			fprintln(stdout, "Restarting the running daemon so it uses the new settings…")
			if code := l.restart(ctx); code != 0 {
				return code
			}
		}
	}
	info, _, running := l.running(ctx)
	if !running {
		fprintln(stdout, "Starting sheepdog…")
		if code := l.start(ctx); code != 0 {
			fprintln(stderr, "\nThe setup page needs the daemon. Fix the above, or set up in the terminal: sheepdog setup --terminal")
			return code
		}
		if info, _, running = l.running(ctx); !running {
			fprintln(stderr, "sheepdog started but does not answer; see sheepdog logs")
			return 1
		}
	}
	l.printRunningHerdr(ctx, info.URL, chosen, stdout)
	return finishSetup(shown, info.URL+"/setup", *noOpen, stdout, stderr)
}

// finishSetup ends a setup with a display: in the herdr-app panel when it is
// shown (no browser), else on the setup page.
func finishSetup(shown, url string, noOpen bool, stdout, stderr io.Writer) int {
	if o := style.For(stdout); o.Styled {
		return showSetupEnd(o, shown, url, noOpen, stderr)
	}
	if shown == "panel" {
		// Start at login is still only on the page.
		fprintln(stdout, "\nDone. The rest is in the panel.")
		fprintf(stdout, "Phone access and start at login are on the setup page: %s\n", url)
		return 0
	}
	fprintln(stdout, "")
	fprintln(stdout, "Set up sheepdog in your browser:")
	fprintln(stdout, "")
	fprintf(stdout, "    %s\n", url)
	fprintln(stdout, "")
	if noOpen {
		return 0
	}
	if err := openBrowser(url); err != nil {
		fprintf(stderr, "Could not open a browser (%v): open the URL above yourself, or run: sheepdog setup --terminal\n", err)
		return 1
	}
	fprintln(stdout, "Your browser should show the page now; if not, open the address above. You can close this terminal.")
	return 0
}

// showSetupEnd is finishSetup for a person at a terminal. It says "should":
// starting a browser does not tell whether a page came up.
func showSetupEnd(o style.Out, shown, url string, noOpen bool, stderr io.Writer) int {
	o.Gap()
	if shown == "panel" {
		o.Title("Done. The rest is in the panel.")
		o.Say("Phone access and start at login are on the setup page:")
		o.Say(url)
		return 0
	}
	o.Title("Set up sheepdog in your browser")
	var err error
	if !noOpen {
		err = openBrowser(url)
	}
	if noOpen || err != nil {
		o.Say("Open this page:")
		o.Say(url)
	} else {
		o.Say("Your browser should show this page now; if not, open it yourself:")
		o.Say(url)
		o.Gap()
		o.Say("You can close this terminal.")
	}
	if err != nil {
		fprintf(stderr, "\nCould not open a browser (%v): open the URL above yourself, or run: sheepdog setup --terminal\n", err)
		return 1
	}
	return 0
}

// setupTerminal is setup without a browser: `sheepdog init`'s questions,
// then the daemon is started, or restarted so it uses them.
func setupTerminal(ctx context.Context, configPath, envFile string, asked, first bool, stdin io.Reader, stdout, stderr io.Writer) int {
	if noTerminal(stdin, "setup", configPath, envFile, stderr) {
		return 1
	}
	// The env file can set the port and the data folder; the environment wins.
	saved, _ := onboard.ReadEnvFile(setupEnvPath(configPath, envFile))
	for _, k := range []string{webPortVar, dataDirVar} {
		if _, set := os.LookupEnv(k); !set && saved[k] != "" {
			_ = os.Setenv(k, saved[k])
		}
	}
	if !asked {
		port := 7777
		if cfg, err := config.Load(configPath); err == nil {
			port = cfg.Web.Port
		}
		fprintf(stdout, "No display here (SSH?): setting up in the terminal. The setup page is http://127.0.0.1:%d/setup on the computer itself.\n", port)
		fprintln(stdout, "")
	}
	if cfg, err := config.Load(configPath); err == nil {
		if l := (&lifecycle{cfg: cfg, configPath: configPath, envFile: envFile, errw: stderr}); !l.portOurs(ctx) {
			return 1
		}
	}
	if first {
		greet(stdout)
	}
	var initArgs []string
	if configPath != "" {
		initArgs = append(initArgs, "--config", configPath)
	}
	if envFile != "" {
		initArgs = append(initArgs, "--env-file", envFile)
	}
	shared := newPrompter(stdin, stdout)
	shared.ctx = ctx
	if code := runInitWith(ctx, initArgs, shared, stdout, stderr); code != 0 {
		return code
	}
	envPath := setupEnvPath(configPath, envFile)
	l, code, ok := loadLifecycle(ctx, "setup", configPath, existingSetupEnvPath(envPath, envFile), stdout, stderr)
	if !ok {
		return code
	}
	l.useEnvFile(envPath)
	var chosen string
	if _, err := setupEnvironment(ctx, l.cfg, envPath, setupEnvironmentOptions{
		Probe:         setupEnvironmentProbe(),
		Panel:         setupPanel,
		Layout:        herdrsheepdog.Layout,
		Prompt:        shared,
		Interactive:   shared.tty != nil,
		HerdrAppCheck: setupHerdrAppCheck,
		LayoutSwitch:  setupLayoutSwitch,
		LayoutClone:   setupLayoutClone,
		AppRunning:    setupHerdrAppRunning,
		Setenv:        os.Setenv,
		Out:           stdout,
		Chosen:        &chosen,
	}); err != nil {
		fprintf(stderr, "sheepdog setup: %v\n", err)
		return 1
	}
	if p := shared; p.tty != nil && l.cfg.Web.IsLoopback() {
		fprintln(stdout, "")
		yes, err := p.yesNo(phoneQuestion, false)
		if err == nil && yes {
			if err := onboard.SetPhoneAccess(envPath, true); err != nil {
				fprintf(stderr, "sheepdog setup: %v\n", err)
				return 1
			}
			fprintf(stdout, "Phone access: saved as on (SHEEPDOG_WEB_BIND=%s in %s). Scan the code from: sheepdog pair%s\n", onboard.PhoneBind, envPath, l.flags())
			if l, code, ok = loadLifecycle(ctx, "setup", configPath, envPath, io.Discard, stderr); !ok {
				return code
			}
			l.out = stdout
		}
	}
	installFailed := false
	if _, _, running := l.running(ctx); running {
		fprintln(stdout, "")
		fprintln(stdout, "Restarting the running daemon so it uses the new settings…")
		if code := l.restart(ctx); code != 0 {
			return code
		}
	} else {
		installFailed = offerService(ctx, initOptions{configPath: cmp.Or(configPath, config.DefaultPath()), envPath: envPath}, shared, stdout, stderr)
		fprintln(stdout, "")
		if _, _, running := l.running(ctx); !running {
			if code := l.start(ctx); code != 0 {
				return code
			}
		} else if _, err := l.waitUp(ctx, nil, 0); err != nil { // the service just started it
			fprintf(stderr, "sheepdog did not start: %v. Its log: sheepdog logs%s\n", err, l.flags())
			return 1
		}
	}
	if info, _, running := l.running(ctx); running {
		l.printRunningHerdr(ctx, info.URL, chosen, stdout)
	}
	fprintln(stdout, "")
	l.afterReboot(ctx, shared, installFailed)
	fprintln(stdout, "")
	fprintln(stdout, "Next:")
	if noHerdr(l.cfg) {
		fprintln(stdout, "  First "+onboard.HerdrInstall+" and start it. Sheepdog finds it by itself.")
	}
	fprintf(stdout, "  %-21s  pair a phone (QR code), or this computer's browser while phone access is off\n", "sheepdog pair"+l.flags())
	fprintf(stdout, "  %-21s  the Sheepdog page, on this computer\n", "sheepdog open"+l.flags())
	if l.cfg.Assistants.GatewayURL != "" {
		fprintf(stdout, "  %-21s  use it from Claude or another AI personal assistant\n", "sheepdog connect"+l.flags())
	}
	switch {
	case hasDisplay():
	case l.cfg.Voice.Enabled:
		fprintln(stdout, "")
		fprintf(stdout, "No browser here? From your own computer: ssh -N -L %[1]d:127.0.0.1:%[1]d <this host>, then open http://127.0.0.1:%[1]d/voice there.\n", l.cfg.Web.Port)
	case l.cfg.Assistants.GatewayURL != "":
		fprintln(stdout, "")
		fprintf(stdout, "No browser here? An AI assistant connects from this terminal: sheepdog connect claude%s\n", l.flags())
	}
	return 0
}

// portOurs reports whether the web port is free or this config's own daemon
// has it; if not, it says who does and which setting changes the port.
func (l *lifecycle) portOurs(ctx context.Context) bool {
	_, pidKnown, running := l.running(ctx)
	if pidKnown {
		return true
	}
	port := l.cfg.Web.Port
	if running {
		fprintf(l.errw, "Port %d belongs to another Sheepdog: another user's, or one with its own data folder. Nothing was installed or started. Give this one another port: %s\nThen run: sheepdog setup --terminal%s\n",
			port, otherPort(l.configPath, port), l.flags())
		return false
	}
	msg := portBusyMessage(ctx, l.cfg, l.configPath)
	if msg != "" {
		fprintln(l.errw, msg)
	}
	return msg == ""
}

// portTaken says so when another program holds the web port. Setup on the page
// and --non-interactive go on beside a Sheepdog that answers there.
func (l *lifecycle) portTaken(ctx context.Context) bool {
	if _, _, running := l.running(ctx); running {
		return false
	}
	msg := portBusyMessage(ctx, l.cfg, l.configPath)
	if msg != "" {
		fprintln(l.errw, msg)
	}
	return msg != ""
}

// readLinger reads whether systemd lingering is on (tests replace it).
var readLinger = onboard.SystemLinger

// afterReboot says whether the daemon comes back after the computer restarts,
// and which command changes that. On Linux a login service needs lingering to
// run with nobody logged in: it asks to turn that on, and Enter means yes only
// where there is no display (a server). It does not name an install that has
// just failed, or one that would replace another config's service.
func (l *lifecycle) afterReboot(ctx context.Context, in *prompter, installFailed bool) {
	if !l.serviceInstalled() {
		line := "Sheepdog does not start by itself after this computer restarts. Run then: sheepdog start" + l.flags()
		if l.otherService() {
			line = "The login service runs another config. This " + line
		} else if !installFailed && l.mgr.Available(ctx) {
			line += " (or set up start at login: sheepdog stop" + l.flags() + " && sheepdog service install" + l.flags() + ")"
		}
		fprintln(l.out, line)
		return
	}
	l.unusedFiles()
	const atLogin = "After this computer restarts, Sheepdog starts when you log in."
	if runtimeGOOS != "linux" {
		fprintln(l.out, atLogin)
		return
	}
	on, user, err := readLinger(ctx)
	if err != nil {
		fprintln(l.out, atLogin)
		return
	}
	if !on {
		fprintln(l.out, "Sheepdog now stops when you log out, and after a restart it waits until you log in.")
		fprintf(l.out, "To run without a login it needs: loginctl enable-linger %[1]s. That lets all your user services run while you are logged out. Undo: loginctl disable-linger %[1]s\n", user)
		yes, err := in.yesNo("Turn it on now?", !hasDisplay())
		if err != nil || !yes {
			fprintf(l.out, "Left off. %s To change that: loginctl enable-linger %s\n", atLogin, user)
			return
		}
		if out, err := serviceRunner(ctx, "loginctl", "--no-ask-password", "enable-linger", user); err != nil {
			fprintf(l.out, "Could not turn it on (%s). %s An administrator can change that: sudo loginctl enable-linger %s\n", cmp.Or(strings.TrimSpace(out), err.Error()), atLogin, user)
			return
		}
	}
	fprintln(l.out, "Sheepdog keeps running when you log out and starts by itself after this computer restarts.")
}

// unusedFiles says when the login service, which runs the Sheepdog of this data
// folder, reads another config or env file than the ones setup just saved.
func (l *lifecycle) unusedFiles() {
	runsEnv := l.mgr.InstalledFlag("--env-file")
	if runsEnv == "" { // a unit that does not tell
		return
	}
	unused := false
	for _, f := range [][3]string{{l.configPath, l.mgr.InstalledFlag("--config"), config.DefaultPath()}, {l.envFile, runsEnv, config.DefaultEnvPath()}} {
		mine, err := filepath.Abs(cmp.Or(f[0], f[2]))
		if runs := cmp.Or(f[1], f[2]); err == nil && !sameDir(mine, runs) {
			unused = true
			fprintf(l.out, "%s is NOT in use: the login service reads %s.\n", mine, runs)
		}
	}
	if unused {
		fprintf(l.out, "To use it, run: sheepdog service install%s\n", l.flags())
		fprintln(l.out, "For a second Sheepdog beside the first, give the config its own data_dir and web.port, then run setup again.")
	}
}

// setupEnvPath is the env file setup edits, matching init: an explicit
// --env-file, else .env beside the config file.
func setupEnvPath(configPath, envFile string) string {
	if envFile != "" {
		return envFile
	}
	return initEnvPath(configPath)
}

// existingSetupEnvPath is the setup env file loadLifecycle should read now:
// an explicit path, or the resolved one once init has created it.
func existingSetupEnvPath(envPath, requested string) string {
	if requested != "" {
		return requested
	}
	if _, err := os.Stat(envPath); err == nil {
		return envPath
	}
	return ""
}

type setupHerdrAppCheckFunc func(context.Context, string) (string, error)
type setupLayoutSwitchFunc func(context.Context) (string, error)

type setupEnvironmentOptions struct {
	Probe         onboard.Probe
	Panel         fs.FS
	Layout        []byte
	Prompt        *prompter
	Interactive   bool
	HerdrAppCheck setupHerdrAppCheckFunc
	LayoutSwitch  setupLayoutSwitchFunc
	LayoutClone   setupLayoutSwitchFunc
	Setenv        func(string, string) error
	Out           io.Writer
	Chosen        *string
	Shown         *string // set to "panel" when herdr-app runs and shows the panel
	AppRunning    func(context.Context) bool
	Backend       string // the herdr to pin without asking: setup --non-interactive --herdr
}

// These three seams are replaced in focused tests. They stay variables so
// runSetup can use the real machine, panel and command without a test ever
// needing to touch any of them.
var (
	setupEnvironmentProbe                        = onboard.SystemProbe
	setupPanel            fs.FS                  = herdrsheepdog.Panel
	setupHerdrAppCheck    setupHerdrAppCheckFunc = func(ctx context.Context, dir string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "herdr-app", "check", dir).CombinedOutput()
		return string(out), err
	}
	setupLayoutSwitch setupLayoutSwitchFunc = func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "herdr-app", "do", "layout.switch", `{"name":"sheepdog"}`).CombinedOutput()
		return string(out), err
	}
	// layout.clone keeps main's theme, sizes and options, and switches to the copy.
	setupLayoutClone setupLayoutSwitchFunc = func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "herdr-app", "do", "layout.clone", `{"name":"main","as":"sheepdog"}`).CombinedOutput()
		return string(out), err
	}
	setupHerdrAppRunning = func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, "herdr-app", "status").Run() == nil
	}
)

// setupEnvironment detects herdr-tui, herdr-core, herdr-app and Sheepdog.app,
// resolves an ambiguous backend, and offers or installs the panel. It returns
// whether it wrote the backend env setting.
func setupEnvironment(ctx context.Context, cfg config.Config, envPath string, o setupEnvironmentOptions) (bool, error) {
	if o.Out == nil {
		return false, fmt.Errorf("no output writer")
	}
	env := onboard.Detect(cfg, o.Probe, o.Panel)
	fprintln(o.Out, "Your setup:")
	fprintf(o.Out, "  %-23s %s\n", "herdr-tui", setupPresence(env.OldHerdr))
	fprintf(o.Out, "  %-23s %s\n", "herdr-core", setupPresence(env.HerdrCore))
	fprintf(o.Out, "  %-23s %s\n", "herdr-app", setupFound(env.HerdrApp))
	if env.OS == "darwin" {
		fprintf(o.Out, "  %-23s %s\n", "Sheepdog.app", setupFound(env.SheepdogApp))
	}

	advice := onboard.AdviseBackend(cfg, env)
	asking := o.Interactive && o.Prompt != nil && advice.Ask
	fprintln(o.Out, "")
	if advice.Why != "" {
		fprintln(o.Out, advice.Why)
	}
	curKind, _ := app.ResolveBackend(cfg.Herdr.Backend, env.OldHerdr.Answers, env.HerdrCore.Answers)
	pin := ""
	switch {
	case o.Backend != "":
		pin = o.Backend
	case asking:
		def := onboard.OrDefault(advice.Default, onboard.OrDefault(advice.Set, curKind))
		hcLabel := "herdr-core (hc)"
		if env.HerdrApp {
			hcLabel += " — herdr-app"
		}
		labels := []string{hcLabel, "herdr-tui"}
		labels[map[string]int{config.HerdrBackendHC: 0, config.HerdrBackendHerdr: 1}[curKind]] += " (current)"
		fprintln(o.Out, "Agents running in the other herdr will not appear in Sheepdog.")
		chosen, err := o.Prompt.chooseDef("Which herdr should Sheepdog use", []string{config.HerdrBackendHC, config.HerdrBackendHerdr}, labels, def)
		if err != nil {
			return false, err
		}
		pin = chosen
	case advice.Set != "":
		pin = advice.Set
	case advice.Ask:
		fprintf(o.Out, "Set it with this line in %s:\n  SHEEPDOG_HERDR_BACKEND=%s\n", envPath, advice.Default)
	}
	effective := cfg.Herdr.Backend
	if pin != "" {
		if err := onboard.EditEnvFile(envPath, map[string]string{"SHEEPDOG_HERDR_BACKEND": pin}, nil); err != nil {
			return false, err
		}
		if o.Setenv != nil {
			if err := o.Setenv("SHEEPDOG_HERDR_BACKEND", pin); err != nil {
				return false, fmt.Errorf("update SHEEPDOG_HERDR_BACKEND for the restart: %w", err)
			}
		}
		fprintf(o.Out, "Saved SHEEPDOG_HERDR_BACKEND=%s in %s.\n", pin, envPath)
		effective = pin
	}
	wroteBackend := pin != ""
	resolvedKind, backendLine := setupBackendLine(effective, env.OldHerdr.Answers, env.HerdrCore.Answers)
	fprintln(o.Out, backendLine)
	if o.Chosen != nil {
		*o.Chosen = resolvedKind
	}

	src := panelsync.Source{Panel: o.Panel, Layout: o.Layout, Version: version}
	if env.HerdrApp && env.Panel == onboard.PanelOutdated && cfg.Panel.AutoUpdate {
		// The daemon would replace it anyway (panel.auto_update), so only a
		// panel the user changed, or one without a marker, is asked about.
		if res, err := panelsync.Sync(env.HerdrAppHome, src); err == nil && res.State.Installed && !res.State.Modified {
			env.Panel = onboard.PanelCurrent
			if res.Updated {
				fprintln(o.Out, "Updated the Sheepdog panel for herdr-app (panel.auto_update).")
			}
		}
	}
	installedPanel := env.Panel == onboard.PanelCurrent
	if env.HerdrApp && (env.Panel == onboard.PanelMissing || env.Panel == onboard.PanelOutdated) {
		install := !o.Interactive
		if o.Interactive && o.Prompt != nil {
			var err error
			install, err = o.Prompt.yesNo("Install the Sheepdog panel for herdr-app?", true)
			if err != nil {
				return wroteBackend, err
			}
		}
		if install {
			if err := onboard.InstallPanel(env.HerdrAppHome, o.Panel); err != nil {
				return wroteBackend, fmt.Errorf("install the herdr-app panel: %w", err)
			}
			installedPanel = true
			fprintln(o.Out, "Installed the Sheepdog panel for herdr-app.")
			if o.HerdrAppCheck != nil && probeHasCommand(o.Probe, "herdr-app") {
				dir := filepath.Join(env.HerdrAppHome, "mods", "sheepdog")
				line, err := o.HerdrAppCheck(ctx, dir)
				hidden := 0
				if err == nil {
					// A passed check's engine WARN lines read like a failure (new-user
					// trials 1 and 2), so the screen gets only how many and where.
					for _, l := range strings.Split(line, "\n") {
						if f := strings.Fields(l); slices.Contains(f[:min(len(f), 2)], "WARN") {
							hidden++
						}
					}
				}
				if hidden > 0 {
					noun := "warnings"
					if hidden == 1 {
						noun = "warning"
					}
					fprintf(o.Out, "herdr-app check passed (%d %s hidden; herdr-app check %s shows them)\n", hidden, noun, dir)
				} else if text := setupLastLine(line); text != "" {
					fprintln(o.Out, "herdr-app check: "+text)
				}
				if err != nil {
					fprintf(o.Out, "Warning: herdr-app check failed: %v\n", err)
				}
			}
		}
	}
	if env.HerdrApp && installedPanel {
		prevShown := env.ShownLayout
		// Say what was installed, so the daemon can keep it current after an
		// upgrade (dev/reference/update.md); the layout step adds the layout to it.
		if err := panelsync.Record(env.HerdrAppHome, src); err != nil {
			fprintf(o.Out, "Warning: could not record the panel install: %v\n", err)
		}
		switched := setupSheepdogLayout(ctx, env, o)
		if _, err := panelsync.ReadMarker(filepath.Join(env.HerdrAppHome, "mods", "sheepdog")); err == nil {
			if switched && prevShown != "" && prevShown != "sheepdog" {
				if err := panelsync.RecordPreviousLayout(env.HerdrAppHome, prevShown); err != nil {
					fprintf(o.Out, "Warning: could not record the previous layout: %v\n", err)
				}
			}
			setupSheepdogShortcut(env, o)
		}
	}
	if env.HerdrApp {
		setupFactoryMod(env.HerdrAppHome, o)
	}
	if env.OS == "darwin" && env.HerdrApp && !env.SheepdogApp {
		fprintln(o.Out, "")
		fprintln(o.Out, "Install Sheepdog.app for voice on this Mac:")
		fprintln(o.Out, "  brew install --cask kccarlos/tap/sheepdog-app")
	}
	return wroteBackend, nil
}

// setupFactoryMod brings the software factory mod (gallery/factory), when its
// folder is there, to this version and records it, so the daemon keeps it
// current like the panel. Setup never adds it: that is the person's choice in
// the herdr.dev gallery.
func setupFactoryMod(home string, o setupEnvironmentOptions) {
	src := panelsync.Source{Panel: o.Panel, Version: version, Variant: modcopy.Factory}
	st := panelsync.Evaluate(home, src)
	if !st.Installed {
		return
	}
	// A copy setup recorded and the person then edited is theirs, as the daemon
	// treats it: only a person at the prompt may replace it.
	if st.Modified && st.Version != "" && !o.Interactive {
		fprintln(o.Out, "Kept your changed Software factory mod for herdr-app.")
		return
	}
	if st.UpdateAvailable {
		update := !o.Interactive
		if o.Interactive && o.Prompt != nil {
			update, _ = o.Prompt.yesNo("Replace the Software factory mod for herdr-app with this daemon's version?", true)
		}
		if !update {
			return
		}
		if err := panelsync.Install(home, src); err != nil {
			fprintf(o.Out, "Warning: could not update the Software factory mod: %v\n", err)
			return
		}
		fprintln(o.Out, "Updated the Software factory mod for herdr-app.")
	}
	if err := panelsync.Record(home, src); err != nil {
		fprintf(o.Out, "Warning: could not record the Software factory mod: %v\n", err)
	}
}

func setupBackendLine(want string, oldUp, coreUp bool) (kind, line string) {
	kind, why := app.ResolveBackend(want, oldUp, coreUp)
	if !oldUp && !coreUp && why != "pinned" {
		return kind, "herdr backend: neither is running; Sheepdog uses whichever starts first."
	}
	if (kind == config.HerdrBackendHC && !coreUp) || (kind != config.HerdrBackendHC && !oldUp) {
		why += "; not running"
	}
	name, _ := onboard.HerdrTarget(config.Herdr{Backend: kind})
	return kind, fmt.Sprintf("herdr backend: using %s (%s).", name, why)
}

func (l *lifecycle) printRunningHerdr(ctx context.Context, url, chosenKind string, w io.Writer) {
	var st struct {
		Herdr        string `json:"herdr"`
		HerdrBackend string `json:"herdr_backend"`
	}
	if getJSON(ctx, url, "/api/state", &st) != nil || st.Herdr == "mock" {
		return
	}
	hc := l.cfg.Herdr
	hc.Backend = st.HerdrBackend
	fprintln(w, formatDaemonHerdr(statusHerdrFor(hc), chosenKind))
}

func formatDaemonHerdr(h statusHerdr, chosenKind string) string {
	if want, _ := onboard.HerdrTarget(config.Herdr{Backend: chosenKind}); h.Program != want {
		return fmt.Sprintf("Daemon herdr: %s — differs from your choice (%s).\n  Fix: run `sheepdog restart` (or check SHEEPDOG_HERDR_BACKEND in your shell or login service).", h.line(), want)
	}
	return "Daemon herdr: " + h.line()
}

func setupSheepdogLayout(ctx context.Context, env onboard.Environment, o setupEnvironmentOptions) bool {
	if env.PanelDocked {
		fprintf(o.Out, "The Sheepdog panel is docked in herdr-app's %s layout.\n", env.ShownLayout)
		if o.AppRunning != nil && o.AppRunning(ctx) {
			setShown(o, "panel")
		} else {
			fprintln(o.Out, "herdr-app is not running: open it to see the panel.")
		}
		return false
	}

	switchNow := false
	declined := false
	if o.Interactive && o.Prompt != nil {
		yes, err := o.Prompt.yesNo("Switch herdr-app to the Sheepdog layout (herdr-app's window with the panel docked on the right)?", true)
		if err != nil {
			fprintf(o.Out, "Warning: could not ask about the Sheepdog layout: %v\n", err)
		} else {
			switchNow = yes
			declined = !yes
		}
	}
	if declined {
		fprintln(o.Out, "Skipped the Sheepdog layout. To dock the panel later, run sheepdog setup again, or open the panel and choose Copy my layout.")
		return false
	}
	if !switchNow {
		setupWriteLayout(ctx, env, o, false)
		if probeHasCommand(o.Probe, "herdr-app") {
			fprintln(o.Out, "To switch herdr-app to it, run:")
			fprintln(o.Out, `  herdr-app do layout.switch '{"name":"sheepdog"}'`)
		} else {
			fprintln(o.Out, "Open herdr-app's layout picker and choose Sheepdog, or press Ctrl+Shift+L to cycle to it.")
		}
		return false
	}

	if !setupWriteLayout(ctx, env, o, true) {
		return false
	}
	if !probeHasCommand(o.Probe, "herdr-app") {
		fprintln(o.Out, "Open herdr-app's layout picker and choose Sheepdog, or press Ctrl+Shift+L to cycle to it.")
		return false
	}
	if o.LayoutSwitch == nil {
		printLayoutSwitchManual(o.Out, nil)
		return false
	}
	out, err := o.LayoutSwitch(ctx)
	if err == nil {
		err = herdrAppAnswerError(out)
	}
	if err != nil {
		printLayoutSwitchManual(o.Out, err)
		return false
	}
	// herdr-app answers ok even for a layout it does not have, so the
	// switch counts only once its shared state says so.
	for i := 0; ; i++ {
		if onboard.ShownLayout(env.HerdrAppHome, o.Probe) == "sheepdog" {
			fprintln(o.Out, "Switched herdr-app to the Sheepdog layout.")
			setShown(o, "panel")
			return true
		}
		if i >= layoutConfirmTries {
			break
		}
		time.Sleep(layoutConfirmDelay)
	}
	printLayoutSwitchManual(o.Out, errors.New("herdr-app did not show it"))
	return false
}

func setShown(o setupEnvironmentOptions, s string) {
	if o.Shown != nil {
		*o.Shown = s
	}
}

func setupSheepdogShortcut(env onboard.Environment, o setupEnvironmentOptions) {
	if !o.Interactive || o.Prompt == nil || env.HerdrAppHome == "" {
		return
	}
	key := panelsync.DefaultFocusKey(env.OS)
	ks, err := panelsync.InspectKeybinding(env.HerdrAppHome, key)
	if err != nil {
		fprintf(o.Out, "Warning: could not inspect %s/keys.json: %v\n", env.HerdrAppHome, err)
		return
	}
	if mk, _ := panelsync.ReadMarker(filepath.Join(env.HerdrAppHome, "mods", "sheepdog")); ks.AlreadyOurs || mk.KeyDeclined {
		return
	}
	yes, err := o.Prompt.yesNo(fmt.Sprintf("Add a keyboard shortcut (%s) in herdr-app to focus the Sheepdog panel?", key), false)
	if err != nil {
		return
	} else if !yes {
		// Remembered in the panel marker, so later runs do not ask again.
		if err := panelsync.RecordKeyDeclined(env.HerdrAppHome); err != nil {
			fprintf(o.Out, "Warning: could not remember the answer: %v\n", err)
		}
		return
	}
	if ks.Bound {
		overwrite, err := o.Prompt.yesNo(fmt.Sprintf("%s is already bound to %q in keys.json. Replace it (sheepdog uninstall restores it)?", key, ks.Current), false)
		if err != nil || !overwrite {
			fprintf(o.Out, "Kept %s -> %s in keys.json.\n", key, ks.Current)
			return
		}
	}
	if err := panelsync.InstallKeybinding(env.HerdrAppHome, key); err != nil {
		fprintf(o.Out, "Warning: could not update keys.json: %v\n", err)
		return
	}
	fprintf(o.Out, "Added %s -> %s in %s/keys.json.\n", key, panelsync.FocusCommand, env.HerdrAppHome)
}

// How long setup waits for herdr-app to show the Sheepdog layout after
// the switch (tests set the delay to zero).
var (
	layoutConfirmTries = 10
	layoutConfirmDelay = 200 * time.Millisecond
)

// herdrAppAnswerError reads a `herdr-app do` answer: {"ok": true}, or
// {"error": "…"}. Anything else is not an error (an older herdr-app).
func herdrAppAnswerError(out string) error {
	var answer struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &answer) != nil {
		return nil
	}
	if answer.Error != "" {
		return errors.New(answer.Error)
	}
	return nil
}

// setupWriteLayout builds the Sheepdog layout from herdr-app's own window
// (dev/design/0018-herdr-app.md, section 2): herdr-app's copy of main when the
// person switches to it from main, else layouts/main.json. Our unedited layout
// is built again; an edited one is kept.
func setupWriteLayout(ctx context.Context, env onboard.Environment, o setupEnvironmentOptions, clone bool) bool {
	home := env.HerdrAppHome
	owner := panelsync.LayoutOwner(home, panelsync.Source{Layout: o.Layout})
	if owner == "edited" {
		backup, err := panelsync.RestoreBlock(home, time.Now())
		if err != nil {
			fprintf(o.Out, "Warning: could not put the panel back into your Sheepdog layout: %v\n", err)
			return false
		}
		if backup != "" {
			fprintf(o.Out, "Put the Sheepdog panel back into your Sheepdog layout (it was kept as %s).\n", backup)
			return true
		}
		if disk, _ := os.ReadFile(filepath.Join(home, "layouts", "sheepdog.json")); !panelsync.HasBlock(disk) {
			fprintln(o.Out, "Your Sheepdog layout (layouts/sheepdog.json) has no Sheepdog panel, and setup did not write it, so it kept it and did not switch to it. To get the panel, build the layout from herdr-app's window, keeping yours as a backup: sheepdog setup --layout")
			return false
		}
		fprintln(o.Out, "The Sheepdog layout was changed, so setup kept it. To build it again from herdr-app's window, keeping yours as a backup: sheepdog setup --layout")
		return true
	}
	var from []byte
	if owner == "" && clone && env.ShownLayout == "main" && o.LayoutClone != nil {
		from = setupCloneMain(ctx, home, o)
	}
	if err := panelsync.WriteLayout(home, from); err != nil {
		fprintf(o.Out, "Warning: could not build the Sheepdog layout: %v\n", err)
		return false
	}
	fprintln(o.Out, "Installed the Sheepdog layout for herdr-app.")
	return true
}

// setupCloneMain has herdr-app copy main as sheepdog and returns the copy, or
// nil when none appeared (the name was taken, or herdr-app is closed).
func setupCloneMain(ctx context.Context, home string, o setupEnvironmentOptions) []byte {
	if out, err := o.LayoutClone(ctx); err != nil || herdrAppAnswerError(out) != nil {
		return nil
	}
	for i := 0; ; i++ {
		if b, err := os.ReadFile(filepath.Join(home, "layouts", "sheepdog.json")); err == nil {
			if _, err := panelsync.AddBlock(b); err == nil {
				return b // whole: one written halfway waits for the next try, then main.json
			}
		}
		if i >= layoutConfirmTries {
			return nil
		}
		time.Sleep(layoutConfirmDelay)
	}
}

// setupLayoutAgain is `sheepdog setup --layout`, the panel's "Use it".
func setupLayoutAgain(home string, stdout, stderr io.Writer) int {
	backup, err := panelsync.RebuildLayout(home, panelSource(), time.Now())
	if backup != "" {
		fprintf(stdout, "Kept your layout as %s.\n", backup)
	}
	if err != nil {
		fprintf(stderr, "sheepdog setup: could not build the Sheepdog layout: %v\n", err)
		return 1
	}
	fprintln(stdout, "Built the Sheepdog layout again from herdr-app's window.")
	return 0
}

func printLayoutSwitchManual(w io.Writer, err error) {
	if err != nil {
		fprintf(w, "Warning: could not switch herdr-app to the Sheepdog layout: %v\n", err)
	}
	fprintln(w, "Switch it with:")
	fprintln(w, `  herdr-app do layout.switch '{"name":"sheepdog"}'`)
	fprintln(w, "or press Ctrl+Shift+L in herdr-app.")
}

func setupPresence(p onboard.Presence) string {
	switch {
	case p.Answers:
		return "installed, running"
	case p.Installed:
		return "installed, not running"
	default:
		return "not found"
	}
}

func setupFound(found bool) string {
	if found {
		return "installed"
	}
	return "not installed"
}

// addUserBinToPath lets setup see herdr-app and herdr-core in the terminal
// that just installed them: on Linux ~/.local/bin is often on PATH only from
// the next login.
func addUserBinToPath() {
	home, err := os.UserHomeDir()
	if err != nil || runtimeGOOS != "linux" {
		return
	}
	path, dir := os.Getenv("PATH"), filepath.Join(home, ".local", "bin")
	if !service.PATHContains(path, dir) {
		_ = os.Setenv("PATH", path+string(os.PathListSeparator)+dir)
	}
}

func probeHasCommand(p onboard.Probe, name string) bool {
	if p.LookPath == nil {
		return false
	}
	_, err := p.LookPath(name)
	return err == nil
}

func setupLastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// initEnvPath is the env file init writes for configPath: .env next to
// the config file.
func initEnvPath(configPath string) string {
	if configPath == "" {
		configPath = config.DefaultPath()
	}
	return filepath.Join(filepath.Dir(configPath), ".env")
}
