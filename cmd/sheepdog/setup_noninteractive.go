package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// setupNonInteractiveOptions are the flags of setup --non-interactive.
type setupNonInteractiveOptions struct {
	on                  bool
	herdr               string // "", auto, herdr, hc
	phone               string // "", on, off
	service             string // "", on, off
	start               bool
	configPath, envFile string
	initArgs            []string // init's model flags, as given (initModelFlags)
}

// setupNonInteractive is setup with no questions, for an agent or a
// script. It never asks for a key: a missing one stops it with the
// command the person runs to type it (sheepdog keys set).
func setupNonInteractive(ctx context.Context, o setupNonInteractiveOptions, stdout, stderr io.Writer) int {
	if o.herdr != "" && !slices.Contains(config.HerdrBackends, o.herdr) {
		fprintf(stderr, "sheepdog setup: --herdr %q: use auto, herdr or hc\n", o.herdr)
		return 2
	}
	for name, v := range map[string]string{"--phone-access": o.phone, "--service": o.service} {
		if v != "" && v != "on" && v != "off" {
			fprintf(stderr, "sheepdog setup: %s %q: use on or off\n", name, v)
			return 2
		}
	}
	if o.service == "on" && !o.start {
		fprintln(stderr, "sheepdog setup: --start=false does not hold with --service on: the login service starts the daemon. Leave out one of them.")
		return 2
	}
	cfgPath := o.configPath
	if cfgPath == "" {
		cfgPath = config.DefaultPath()
	}
	var pathArgs []string
	if o.configPath != "" {
		pathArgs = append(pathArgs, "--config", o.configPath)
	}
	if o.envFile != "" {
		pathArgs = append(pathArgs, "--env-file", o.envFile)
	}

	// A taken port stops it here, before anything is written. A request that
	// only turns something off goes on, and starts no daemon.
	offOnly := (o.service == "off" || o.phone == "off") && o.service != "on" && o.phone != "on" && o.herdr == "" && len(o.initArgs) == 0
	saved, _ := onboard.ReadEnvFile(setupEnvPath(o.configPath, o.envFile))
	for _, k := range []string{webPortVar, dataDirVar} {
		if _, set := os.LookupEnv(k); !set && saved[k] != "" {
			_ = os.Setenv(k, saved[k])
		}
	}
	if cfg, err := config.Load(o.configPath); err == nil && o.start {
		if (&lifecycle{cfg: cfg, configPath: o.configPath, envFile: o.envFile, errw: stderr}).portTaken(ctx) {
			if !offOnly {
				return 1
			}
			o.start = false
			fprintln(stdout, "Not starting sheepdog: another program has its port.")
		}
	}

	// 1. The models: init --non-interactive when nothing is saved yet or a
	// flag chooses them; otherwise the saved choice is kept (its keys are
	// checked below). The setup page saves most choices to the env file only.
	choose := slices.ContainsFunc(o.initArgs, func(a string) bool {
		return !strings.HasPrefix(a, "--skip-validate=") && !strings.HasPrefix(a, "--test-tools=")
	})
	kept := cfgPath
	if _, err := os.Stat(cfgPath); err != nil {
		envPath := setupEnvPath(o.configPath, o.envFile)
		saved, err := onboard.ReadEnvFile(envPath)
		if err != nil {
			fprintf(stderr, "sheepdog setup: read %s: %v\n", envPath, err)
			return 1
		}
		kept = ""
		if saved["SHEEPDOG_BRAIN_PROVIDER"] != "" || saved["SHEEPDOG_VOICE_PROVIDER"] != "" || saved["SHEEPDOG_VOICE_ENABLED"] != "" {
			kept = envPath
		}
	}
	// A file that chooses nothing, on a computer without a key, is no choice to keep.
	if cfg, err := config.LoadSaved(o.configPath, saved); err == nil && kept != "" && newInstall(ctx, cfg, saved, cfgPath) {
		kept = ""
	}
	// Phone access alone leaves the models alone: turning it off must work
	// with nothing saved yet and with a key missing.
	phoneOnly := o.phone != "" && o.herdr == "" && o.service == "" && len(o.initArgs) == 0
	keep := phoneOnly || kept != "" && !choose
	if keep && slices.Contains(o.initArgs, "--test-tools=true") {
		fprintln(stderr, "sheepdog setup: --test-tools tests the models it writes: add --card, --voice or --orchestrator")
		return 2
	}
	if !keep {
		args := append(append([]string{"--non-interactive"}, pathArgs...), o.initArgs...)
		if code := runInitWith(ctx, args, newPrompter(strings.NewReader(""), stdout), stdout, stderr); code != 0 {
			return code
		}
	} else if kept != "" {
		fprintf(stdout, "Models: keeping %s (pass --card, --voice or --orchestrator to change them).\n", kept)
	}

	// 2. herdr, the herdr-app panel and its layout.
	envPath := setupEnvPath(o.configPath, o.envFile)
	nextEnvPath := startEnvFile(o.configPath, o.envFile)
	if phoneOnly {
		envPath = nextEnvPath
	}
	l, code, ok := loadLifecycle(ctx, "setup", o.configPath, existingSetupEnvPath(envPath, o.envFile), stdout, stderr)
	if !ok {
		return code
	}
	l.useEnvFile(envPath)
	if keep && !phoneOnly { // a kept setup still needs its keys
		if rs := onboard.KeyFailures(l.cfg); len(rs) > 0 {
			fprintf(stderr, "sheepdog setup: %s\n", rs[0].Line())
			return 1
		}
	}
	fprintln(stdout, "")
	var chosen string
	if _, err := setupEnvironment(ctx, l.cfg, envPath, setupEnvironmentOptions{
		Probe:         setupEnvironmentProbe(),
		Panel:         setupPanel,
		Layout:        herdrsheepdog.Layout,
		HerdrAppCheck: setupHerdrAppCheck,
		LayoutSwitch:  setupLayoutSwitch,
		LayoutClone:   setupLayoutClone,
		AppRunning:    setupHerdrAppRunning,
		Setenv:        os.Setenv,
		Out:           stdout,
		Chosen:        &chosen,
		Backend:       o.herdr,
	}); err != nil {
		fprintf(stderr, "sheepdog setup: %v\n", err)
		return 1
	}

	// 3. Phone access: a running daemon saves it itself, in the env file it
	// uses, which may be another one. What came of it is said at the end.
	phoneOn, phoneAsked := o.phone == "on", false
	var phoneErr error
	if o.phone != "" && o.start {
		var info daemon.Info
		if info, _, phoneAsked = l.running(ctx); phoneAsked {
			phoneErr = setPhoneAccess(ctx, info.URL, phoneOn, stdout)
		}
	}
	phoneDone := phoneAsked && phoneOnly // the daemon has restarted: no other step is left
	if o.phone != "" && !phoneDone {
		files := []string{envPath}
		if !o.start && nextEnvPath != envPath {
			files = append(files, nextEnvPath)
		}
		for _, f := range files {
			if err := onboard.SetPhoneAccess(f, phoneOn); err != nil {
				fprintf(stderr, "sheepdog setup: %v\n", err)
				return 1
			}
		}
		if l, code, ok = loadLifecycle(ctx, "setup", o.configPath, envPath, io.Discard, stderr); !ok {
			return code
		}
		l.out = stdout
	}

	var bindSet phoneBindSetError
	if phoneDone && errors.As(phoneErr, &bindSet) {
		// The bind may be only in the running daemon's own environment, which
		// its restart in place keeps: restart it fully (step 5), then look again.
		phoneDone = false
		l.useEnvFile(startEnvFile(o.configPath, ""))
	}

	// 4. Start at login. A failure is reported and the rest still runs:
	// the daemon can run without the login service.
	failed := false
	serviceStarted := false
	if o.service != "" {
		svcArgs := append([]string{"uninstall"}, pathArgs...)
		if o.service == "on" {
			svcArgs = append(append([]string{"install"}, pathArgs...), "--env-file", envPath)
			// The service starts its own daemon: one started from a
			// terminal would hold the port.
			if _, pidKnown, running := l.running(ctx); running && pidKnown && (!l.serviceInstalled() || !l.mgr.Runs(ctx)) {
				fprintln(stdout, "Stopping the daemon started from a terminal, so the login service can start its own…")
				if code := l.stop(ctx); code != 0 {
					return code
				}
			}
		}
		if code := runService(ctx, svcArgs, stdout, stderr); code != 0 {
			failed = true
		} else if o.service == "on" {
			serviceStarted = true
			fprintln(stdout, "Start at login: on.")
		} else {
			fprintln(stdout, "Start at login: off.")
		}
	}

	// 5. The daemon, with the new settings.
	if o.start && !serviceStarted && !phoneDone {
		if _, pidKnown, running := l.running(ctx); running {
			if pidKnown || l.serviceInstalled() {
				fprintln(stdout, "Restarting the running daemon so it uses the new settings…")
				if code := l.restart(ctx); code != 0 {
					return code
				}
			} else {
				fprintln(stdout, "A sheepdog not started by this one answers on the port: restart it yourself so it uses the new settings.")
			}
		} else {
			fprintln(stdout, "Starting sheepdog…")
			if code := l.start(ctx); code != 0 {
				return code
			}
		}
	}
	if o.phone != "" {
		if !phoneDone {
			phoneErr = l.checkPhoneAccess(ctx, phoneOn, o.start, serviceStarted, nextEnvPath)
		} else if phoneErr == nil {
			fprintf(stdout, "Phone access: %s.\n", o.phone)
		}
	}
	if info, _, running := l.running(ctx); running {
		l.printRunningHerdr(ctx, info.URL, chosen, stdout)
	}

	fprintln(stdout, "")
	fprintln(stdout, "Next: sheepdog doctor --json (each failure names its fix), sheepdog open (the voice page)")
	if o.phone == "on" || (o.phone == "" && !l.cfg.Web.IsLoopback()) {
		fprintln(stdout, "The person pairs their phone (iPhone or Android) with: sheepdog pair")
	}
	if failed {
		fprintln(stderr, "sheepdog setup: start at login was not changed (see above)")
	}
	if phoneErr != nil {
		fprintf(stderr, "sheepdog setup: %v\n", phoneErr)
	}
	if failed || phoneErr != nil {
		fprintln(stderr, "sheepdog setup: everything else is set")
		return 1
	}
	return 0
}

// checkPhoneAccess says phone access is on or off only as the running daemon
// reports it. With no daemon running it says what was saved, no more.
func (l *lifecycle) checkPhoneAccess(ctx context.Context, on, restarted, serviceStarted bool, envPath string) error {
	_, _, running := l.running(ctx)
	if !running && !serviceStarted {
		fprintf(l.out, "Phone access: saved as %s in %s for the next start; sheepdog is not running.\n", onOff(on), envPath)
		return nil
	}
	var st phoneState
	err := getJSON(ctx, l.url(), "/api/setup/state", &st)
	// The login service's daemon may still be coming up.
	for until := time.Now().Add(daemonRestartWait); err != nil && ctx.Err() == nil && time.Now().Before(until); {
		time.Sleep(200 * time.Millisecond)
		err = getJSON(ctx, l.url(), "/api/setup/state", &st)
	}
	switch {
	case err != nil:
		return fmt.Errorf("phone access was saved as %s, but sheepdog does not say whether it is (%w). Check sheepdog status and sheepdog logs", onOff(on), err)
	case st.Phone.Enabled == on:
		fprintf(l.out, "Phone access: %s.\n", onOff(on))
		return nil
	case !restarted:
		return fmt.Errorf("phone access is still %s: the running sheepdog was not restarted. Run the same command without --start=false", onOff(!on))
	}
	return phoneBindSetError(on)
}
