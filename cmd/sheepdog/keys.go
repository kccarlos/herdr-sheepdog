package main

import (
	"bufio"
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
	fprintln(w, "An agent setting sheepdog up asks you to run this, so the key never passes")
	fprintln(w, "through the agent's chat.")
	fprintln(w, "")
	fprintln(w, "providers:")
	for _, p := range onboard.KeyProviders() {
		fprintf(w, "  %-11s %s, saved as %s; get one at %s\n", p.ID, p.Label, p.Env, p.Console)
	}
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   secret file (default .env beside the config file)")
	fprintln(w, "  --stdin           read the key from standard input (a script or a password")
	fprintln(w, "                    manager pipes it), not from a terminal")
	fprintln(w, "  --skip-validate   save it without checking it with the provider")
	fprintln(w, "  --no-restart      do not restart a running daemon")
}

// runKeys implements `sheepdog keys set <provider>`.
func runKeys(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printKeysUsage(stderr)
		if len(args) < 1 {
			return 2
		}
		return 0
	}
	if args[0] != "set" {
		fprintf(stderr, "sheepdog keys: unknown command %q\n\n", args[0])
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
		fprintf(stderr, "sheepdog keys set: name one provider: %s\n", onboard.KeyProviderIDs())
		return 2
	}
	p, ok := onboard.KeyProviderByID(names[0])
	if !ok {
		fprintf(stderr, "sheepdog keys set: unknown provider %q: use one of %s\n", names[0], onboard.KeyProviderIDs())
		return 2
	}
	key, err := readKey(p, stdin, stdout, *fromStdin)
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
			fprintf(stderr, "sheepdog keys set: %s — fix: %s. Nothing was saved.\n", c.Detail, c.Fix)
			return 1
		}
		fprintf(stdout, "  %s: %s\n", c.Status, c.Detail)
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

// readKey reads the key: hidden from a terminal, or the first line of
// stdin with --stdin. Without either it refuses: a key typed into a pipe
// an agent holds would land in the agent's transcript.
func readKey(p onboard.KeyProvider, stdin io.Reader, stdout io.Writer, fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if key := strings.TrimSpace(line); key != "" {
			return key, nil
		}
		return "", errors.New("no key on standard input")
	}
	in := newPrompter(stdin, stdout)
	if in.tty == nil {
		return "", errors.New("no terminal to type the key in. Run this in your own terminal, where the key is not shown (an agent setting sheepdog up asks you to)")
	}
	fprintf(stdout, "Get a key at %s\n", p.Console)
	key, err := in.secret(p.Label + " API key (not shown)")
	if key = strings.TrimSpace(key); err == nil && key == "" {
		err = errors.New("no key typed; nothing was saved")
	}
	return key, err
}
