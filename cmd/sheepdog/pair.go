package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

func printPairUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog pair [flags]")
	fprintln(w, "")
	fprintln(w, "Asks the running daemon for a new pairing code and prints it as a QR code. Scan it")
	fprintln(w, "in the iOS app, or with any phone's camera to use sheepdog in the browser. The code")
	fprintln(w, "works once and expires after 10 minutes; showing a new one (here or on the setup")
	fprintln(w, "page) replaces it. It holds the computer's addresses, its certificate's")
	fprintln(w, "fingerprint and the one-time code.")
	fprintln(w, "")
	fprintln(w, "While phone access is off, no phone can reach sheepdog: in a terminal, pair asks")
	fprintln(w, "whether to turn it on (Enter means no), restarts the daemon and shows the code.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   env file (default ./.env, else ~/.config/sheepdog/.env, as serve)")
	fprintln(w, "  --plain           no colour codes (the default when stdout is not a terminal)")
	fprintln(w, "  --compact         fewer lines around the code, to fit a small window or popup")
	fprintln(w, "  --invert          with --plain (or piped): for a light terminal background")
}

// pairResponse is the daemon's GET /api/pair.
type pairResponse struct {
	Link      string         `json:"link"`
	Expires   *time.Time     `json:"expires"`
	Addresses []pair.Address `json:"addresses"`
	Error     string         `json:"error"`
	// PhoneAccessOff: the daemon listens on this computer only.
	PhoneAccessOff bool `json:"phone_access_off"`
}

// phoneQuestion is asked by pair and by setup in the terminal.
const phoneQuestion = "Let the iOS app reach sheepdog on your network (Wi-Fi, Tailscale), encrypted and for paired devices only?"

// runPair implements `sheepdog pair`: the daemon mints the one-time code
// (only it can check it later), so this asks the running daemon on
// loopback for a new one.
func runPair(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// The question goes to stderr: stdout is the code, and may be a file.
	in := newPrompter(stdin, stderr)
	in.ctx = ctx
	return runPairWith(ctx, args, in, stdout, stderr)
}

func runPairWith(ctx context.Context, args []string, in *prompter, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printPairUsage(stderr) }
	configPath := fs.String("config", "", "config file")
	envFile := fs.String("env-file", "", "env file")
	invert := fs.Bool("invert", false, "for a light terminal")
	plain := fs.Bool("plain", false, "no colours")
	compact := fs.Bool("compact", false, "fewer lines around the code")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if code, ok := loadServeEnvFile(*envFile, stderr); !ok {
		return code
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fprintf(stderr, "sheepdog pair: %v\n", err)
		return 1
	}
	base := daemon.LocalURL(cfg.Web.Bind, cfg.Web.Port)
	var p pairResponse
	if err := getJSON(ctx, base, "/api/pair?new=1", &p); err != nil {
		fprintf(stderr, "sheepdog pair: the daemon is not answering on port %d (%v): start it with sheepdog start\n", cfg.Web.Port, err)
		return 1
	}
	if p.PhoneAccessOff && in.tty != nil {
		var ok bool
		if p, ok = offerPhoneAccess(ctx, base, phoneOffCommand(*configPath, *envFile), in, stderr); !ok {
			return 1
		}
	}
	if p.Link == "" {
		fprintf(stderr, "sheepdog pair: %s\n", p.Error)
		if p.PhoneAccessOff {
			fprintln(stderr, "Or run sheepdog pair in your own terminal: it asks whether to turn phone access on.")
		}
		return 1
	}
	tty := stdoutIsTerminal(stdout) && !*plain
	var code string
	if tty {
		code, err = pair.ANSI(p.Link)
	} else {
		code, err = pair.Terminal(p.Link, *invert)
	}
	if err != nil {
		fprintf(stderr, "sheepdog pair: %v\n", err)
		return 1
	}
	expires := ""
	if p.Expires != nil {
		expires = p.Expires.Local().Format("15:04")
	}
	if *compact {
		return printPairCompact(stdout, code, p.Addresses, expires)
	}
	fprintln(stdout, "Scan this in the Sheepdog app, or with your phone's camera:")
	fprintln(stdout, "")
	_, _ = io.WriteString(stdout, code)
	fprintln(stdout, "")
	if !tty {
		fprintln(stdout, "Does not scan? Try --invert (for a light background).")
		fprintln(stdout, "")
	}
	fprintln(stdout, pair.Explain(p.Addresses))
	fprintln(stdout, "The code holds these addresses (the app keeps the first that answers):")
	for _, a := range p.Addresses {
		fprintf(stdout, "  %-10s %s\n", a.Kind, pair.HostPort(a.URL))
	}
	fprintf(stdout, "It works once and expires at %s. Every device already paired is told when a new one pairs.\n", expires)
	return 0
}

// phoneOffCommand turns phone access off again, for the files pair was given.
func phoneOffCommand(configPath, envFile string) string {
	c := "sheepdog setup --non-interactive --phone-access off"
	if configPath != "" {
		c += " --config " + configPath
	}
	if envFile != "" {
		c += " --env-file " + envFile
	}
	return c
}

// offerPhoneAccess asks the person whether to open sheepdog to their
// network, by setup's rules: only at a terminal, and anything but a yes
// changes nothing. On a yes the daemon saves it and restarts, as from the
// setup page, and the new pairing code is returned once it is back.
func offerPhoneAccess(ctx context.Context, base, offCommand string, in *prompter, stderr io.Writer) (pairResponse, bool) {
	fprintln(stderr, "Phone access is off, so no phone can reach sheepdog. Turning it on restarts sheepdog, which ends a voice conversation in progress.")
	if yes, err := in.yesNo(phoneQuestion, false); err != nil || !yes {
		fprintln(stderr, "Phone access stays off, so there is no code to show. Nothing was changed.")
		return pairResponse{}, false
	}
	if !turnOnPhoneAccess(ctx, base, stderr) {
		return pairResponse{}, false
	}
	fprintf(stderr, "Phone access is on. To turn it off again: %s\n", offCommand)
	var p pairResponse
	if err := getJSON(ctx, base, "/api/pair?new=1", &p); err != nil {
		fprintf(stderr, "sheepdog pair: no code (%v): run sheepdog pair again\n", err)
		return pairResponse{}, false
	}
	return p, true
}

// turnOnPhoneAccess has the daemon save phone access and restart, and waits
// until it is back with it on. The question may have waited for long, so it
// looks first: access turned on meanwhile needs no restart, which would wipe
// a code just shown. A restart in progress is waited out, never repeated.
func turnOnPhoneAccess(ctx context.Context, base string, stderr io.Writer) bool {
	asked := "" // the boot of the daemon that was asked to restart
	until := time.Now().Add(daemonRestartWait)
	for {
		var st struct {
			Boot  string `json:"boot"`
			Phone struct {
				Enabled bool `json:"enabled"`
			} `json:"phone"`
		}
		err := getJSON(ctx, base, "/api/setup/state", &st)
		var unreachable *url.Error
		switch {
		case err != nil:
			if asked == "" && !errors.As(err, &unreachable) {
				fprintf(stderr, "sheepdog pair: could not turn on phone access: %v\n", err)
				return false
			}
		case st.Phone.Enabled && st.Boot != asked:
			return true
		case asked == "":
			fprintln(stderr, "Turning on phone access and restarting sheepdog…")
			// Not postJSON: its retry would restart the daemon that comes up next.
			err := postOnce(ctx, base, "/api/setup/phone", []byte(`{"enable":true}`), 15*time.Second)
			if err != nil && !errors.Is(err, syscall.ECONNREFUSED) {
				fprintf(stderr, "sheepdog pair: could not turn on phone access: %v\n", err)
				return false
			}
			if err == nil {
				asked = st.Boot
			}
		case st.Boot != asked:
			fprintln(stderr, "sheepdog pair: phone access was saved, but sheepdog came back with it off: a SHEEPDOG_WEB_BIND set where sheepdog is started wins over the saved one. Remove it there (your shell or a service file), then run sheepdog restart and sheepdog pair.")
			return false
		}
		if ctx.Err() != nil || time.Now().After(until) {
			fprintln(stderr, "sheepdog pair: sheepdog has not come back with phone access on. Check sheepdog status and sheepdog logs, then run sheepdog pair again.")
			return false
		}
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// isTerminal reports whether f is a terminal. /dev/null is a character
// device too, and a run with no input must not count as one that can answer.
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(st, null)
}

func stdoutIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && isTerminal(f)
}

// printPairCompact is the code with a one-line title and
// the addresses, one per line.
func printPairCompact(w io.Writer, code string, addrs []pair.Address, expires string) int {
	fprintln(w, "Scan in the Sheepdog app or with your phone's camera:")
	_, _ = io.WriteString(w, code)
	fprintln(w, wrapText(pair.Explain(addrs), 68))
	for _, a := range addrs {
		fprintln(w, pair.HostPort(a.URL))
	}
	fprintf(w, "Works once, until %s.\n", expires)
	return 0
}

// wrapText breaks s at spaces into lines of at most width runes.
func wrapText(s string, width int) string {
	var out, line strings.Builder
	for _, w := range strings.Fields(s) {
		if line.Len() > 0 && line.Len()+1+len(w) > width {
			out.WriteString(line.String() + "\n")
			line.Reset()
		}
		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(w)
	}
	return out.String() + line.String()
}
