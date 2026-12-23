package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

func printKeysUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog keys set <provider> [--config PATH] [--env-file PATH] [--stdin]")
	fprintln(w, "                         [--skip-validate] [--no-restart]")
	fprintln(w, "")
	fprintln(w, "Saves one API key: you type it in this terminal (it is not shown), sheepdog")
	fprintln(w, "checks it with the provider, writes it to the env file (mode 0600) and")
	fprintln(w, "restarts a running daemon so it uses the key. The key is never printed.")
	fprintln(w, "An agent setting sheepdog up hands this prompt to you: you type the key in")
	fprintln(w, "your own terminal, where it is not shown, rather than in the agent's chat.")
	fprintln(w, "")
	fprintln(w, "providers:")
	for _, p := range onboard.KeyProviders() {
		fprintf(w, "  %-11s %s, saved as %s; get one at %s\n", p.ID, p.Label, p.Env, p.Console)
	}
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   secret file (default .env beside the config file)")
	fprintln(w, "  --stdin           read the key from a pipe (a script or a password manager);")
	fprintln(w, "                    at a terminal the key is still hidden")
	fprintln(w, "  --skip-validate   save it without checking it with the provider")
	fprintln(w, "  --no-restart      do not restart a running daemon")
}

// runKeys implements `sheepdog keys set <provider>`.
func runKeys(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" {
		printKeysUsage(stderr)
		if len(args) < 1 {
			return 2
		}
		return 0
	}
	if args[0] != "set" {
		fprintln(stderr, "sheepdog keys: unknown command (sheepdog keys --help lists them)") // not repeated: it may be a key
		printKeysUsage(stderr)
		return 2
	}
	fs := flag.NewFlagSet("keys set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printKeysUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	fromStdin := fs.Bool("stdin", false, "read the key from stdin")
	skip := fs.Bool("skip-validate", false, "do not check the key")
	noRestart := fs.Bool("no-restart", false, "do not restart the daemon")
	// The provider may come before or after the flags.
	rest, names := args[1:], []string(nil)
	for {
		if err := fs.Parse(rest); err != nil {
			return flagExit(err)
		}
		if fs.NArg() == 0 {
			break
		}
		names, rest = append(names, fs.Arg(0)), fs.Args()[1:]
	}
	if len(names) != 1 {
		fprintln(stderr, "sheepdog keys set: name one provider (sheepdog keys --help lists them)")
		return 2
	}
	p, ok := onboard.KeyProviderByID(names[0])
	if !ok {
		// Not repeated: what was typed may be a key pasted in the wrong place.
		fprintln(stderr, "sheepdog keys set: unknown provider (sheepdog keys --help lists them)")
		return 2
	}
	key, err := readKey(ctx, p, newPrompter(stdin, stdout), *fromStdin)
	if err != nil {
		fprintf(stderr, "sheepdog keys set: %v\n", err)
		return 1
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fprintf(stderr, "sheepdog keys set: %v\n", err)
		return 1
	}
	if *skip {
		fprintf(stdout, "Not checked (--skip-validate): run sheepdog doctor to check %s.\n", p.Env)
	} else {
		fprintf(stdout, "Checking the key with %s…\n", p.Label)
		c := onboard.ValidateKey(ctx, onboardEndpoints(), cfg, initPresets(), onboard.ValidateRequest{Kind: p.Kind, Key: key, Preset: p.Preset})
		if c.Status == "fail" {
			hint := ""
			if strings.Contains(c.Detail, "unreachable") {
				hint = " If the key is right, --skip-validate saves it unchecked."
			}
			fprintf(stderr, "sheepdog keys set: %s — fix: %s. Nothing was saved.%s\n", c.Detail, c.Fix, hint)
			return 1
		}
		fprintf(stdout, "  %s: %s\n", c.Status, c.Detail)
		if c.Status == "warn" && c.Fix != "" {
			fprintf(stdout, "  fix: %s\n", c.Fix)
		}
	}
	envPath := setupEnvPath(*configPath, *envFile)
	if err := onboard.EditEnvFile(envPath, map[string]string{p.Env: key}, nil); err != nil {
		fprintf(stderr, "sheepdog keys set: %v\n", err)
		return 1
	}
	fprintf(stdout, "Saved %s in %s (0600).\n", p.Env, envPath)
	return restartForKey(ctx, *configPath, envPath, *noRestart, stdout, stderr)
}

// restartForKey restarts a daemon this sheepdog runs, so it uses the new
// key, or says what to do.
func restartForKey(ctx context.Context, configPath, envPath string, noRestart bool, stdout, stderr io.Writer) int {
	l, code, ok := loadLifecycle(ctx, "keys", configPath, envPath, io.Discard, stderr)
	if !ok {
		return code
	}
	l.out = stdout
	if !l.cfg.Voice.Enabled {
		line, _ := orchestratorNow(l.cfg)
		fprintln(stdout, "You chose no voice for now, so the voice stays off. To add one, run sheepdog setup. "+line)
	}
	_, pidKnown, running := l.running(ctx)
	switch {
	case !running:
		fprintln(stdout, "The daemon is not running: it uses the key when it starts (sheepdog start).")
	case !pidKnown && !l.serviceInstalled():
		fprintln(stdout, "A sheepdog not started by this one answers on the port: restart it yourself so it uses the key.")
	case noRestart:
		fprintln(stdout, "The running daemon uses the key after a restart: sheepdog restart")
	default:
		fprintln(stdout, "Restarting the running daemon so it uses the key…")
		return l.restart(ctx)
	}
	return 0
}

// readKey reads the key, hidden at a terminal (with --stdin too), or the
// first line of a pipe with --stdin. A pipe without --stdin is refused: a
// key typed into a pipe an agent holds would land in its transcript.
// Ctrl+C (ctx) ends the prompt.
func readKey(ctx context.Context, p onboard.KeyProvider, in *prompter, fromStdin bool) (string, error) {
	in.ctx = ctx
	if fromStdin && in.tty == nil {
		line, err := in.r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if key := strings.TrimSpace(line); key != "" {
			return key, nil
		}
		return "", errors.New("no key on standard input")
	}
	if in.tty == nil {
		return "", errors.New("no terminal to type the key in. Run this in your own terminal, where the key is not shown (an agent setting sheepdog up asks you to)")
	}
	fprintf(in.out, "Get a key at %s\n", p.Console)
	key, err := in.secret(p.Label + " API key (not shown)")
	if key = strings.TrimSpace(key); err == nil && key == "" {
		err = errors.New("no key typed; nothing was saved")
	}
	return key, err
}
