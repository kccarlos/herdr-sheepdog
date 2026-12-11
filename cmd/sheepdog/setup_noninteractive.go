package main

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// initStringFlags and initBoolFlags are init's model flags, which
// `sheepdog setup --non-interactive` passes through to init.
var (
	initStringFlags = []string{"card", "voice", "voice-model", "voice-name", "orchestrator", "model",
		"vertex-project", "vertex-location", "compat-name", "compat-base-url", "compat-model", "compat-key-env"}
	initBoolFlags = []string{"reuse-openai-key", "test-tools", "skip-validate"}
)

// setupNonInteractiveOptions are the flags of setup --non-interactive.
type setupNonInteractiveOptions struct {
	on                  bool
	herdr               string // "", auto, herdr, hc
	phone               string // "", on, off
	service             string // "", on, off
	start               bool
	configPath, envFile string
	initArgs            []string // init's model flags, as given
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

	// 1. The models: init --non-interactive when there is no config yet or
	// model flags were given; otherwise the config is kept.
	if _, err := os.Stat(cfgPath); err != nil || len(o.initArgs) > 0 {
		args := append(append([]string{"--non-interactive"}, pathArgs...), o.initArgs...)
		if code := runInitWith(ctx, args, newPrompter(strings.NewReader(""), stdout), stdout, stderr); code != 0 {
			return code
		}
	} else {
		fprintf(stdout, "Models: keeping %s (pass --card, --voice or --orchestrator to change them).\n", cfgPath)
	}

	// 2. herdr, the herdr-app panel and its layout.
	envPath := setupEnvPath(o.configPath, o.envFile)
	l, code, ok := loadLifecycle(ctx, "setup", o.configPath, existingSetupEnvPath(envPath, o.envFile), stdout, stderr)
	if !ok {
		return code
	}
	l.useEnvFile(envPath)
	fprintln(stdout, "")
	var chosen string
	if _, err := setupEnvironment(ctx, l.cfg, envPath, setupEnvironmentOptions{
		Probe:         setupEnvironmentProbe(),
		Panel:         setupPanel,
		Layout:        herdrsheepdog.Layout,
		HerdrAppCheck: setupHerdrAppCheck,
		LayoutSwitch:  setupLayoutSwitch,
		Setenv:        os.Setenv,
		Out:           stdout,
		Chosen:        &chosen,
		Backend:       o.herdr,
	}); err != nil {
		fprintf(stderr, "sheepdog setup: %v\n", err)
		return 1
	}

	// 3. Phone access.
	if o.phone != "" {
		on := o.phone == "on"
		if err := onboard.SetPhoneAccess(envPath, on); err != nil {
			fprintf(stderr, "sheepdog setup: %v\n", err)
			return 1
		}
		if on {
			fprintf(stdout, "Phone access on: SHEEPDOG_WEB_BIND=%s in %s (encrypted, paired devices only).\n", onboard.PhoneBind, envPath)
		} else {
			fprintf(stdout, "Phone access off: this machine only (%s).\n", envPath)
		}
		if l, code, ok = loadLifecycle(ctx, "setup", o.configPath, envPath, io.Discard, stderr); !ok {
			return code
		}
		l.out = stdout
	}

	// 4. Start at login. A failure is reported and the rest still runs:
	// the daemon can run without the login service.
	failed := false
	serviceStarted := false
	if o.service != "" {
		svcArgs := append([]string{"uninstall"}, pathArgs...)
		if o.service == "on" {
			svcArgs = append([]string{"install", "--env-file", envPath}, configArgs(o.configPath)...)
			// The service starts its own daemon: one started from a
			// terminal would hold the port.
			if _, pidKnown, running := l.running(ctx); running && pidKnown && !l.serviceInstalled() {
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
	if o.start && !serviceStarted {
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
	if info, _, running := l.running(ctx); running {
		l.printRunningHerdr(ctx, info.URL, chosen, stdout)
	}

	fprintln(stdout, "")
	next := []string{"Next:", "  sheepdog doctor --json   check everything; each failure names its fix"}
	if o.phone == "on" || (o.phone == "" && !l.cfg.Web.IsLoopback()) {
		next = append(next, "  sheepdog pair            the QR code for the iOS app (the person scans it)")
	}
	next = append(next, "  sheepdog open            the voice page, on this computer")
	fprintln(stdout, strings.Join(next, "\n"))
	if failed {
		fprintln(stderr, "sheepdog setup: start at login was not changed (see above); everything else is set")
		return 1
	}
	return 0
}

// configArgs is --config PATH when a config path was given.
func configArgs(configPath string) []string {
	if configPath == "" {
		return nil
	}
	return []string{"--config", configPath}
}
