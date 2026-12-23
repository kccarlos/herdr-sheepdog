package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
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
	fprintln(w, "In a terminal it asks whether the phone uses the app or its browser. The browser on")
	fprintln(w, "this computer needs no phone access: choose it, or use --browser here.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --browser WAY     for a phone's browser, without the question: lan (the same Wi-Fi)")
	fprintln(w, "                    or tailscale (at home and away); here is this computer's browser")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   env file (default ./.env, else ~/.config/sheepdog/.env, as serve)")
	fprintln(w, "  --plain           no colour codes (the default when stdout is not a terminal)")
	fprintln(w, "  --compact         fewer lines around the code, to fit a small window or popup")
	fprintln(w, "  --invert          with --plain (or piped): for a light terminal background")
}

// pairResponse is the daemon's GET /api/pair.
type pairResponse struct {
	Link      string         `json:"link"`
	CodeID    string         `json:"code_id"`
	Expires   *time.Time     `json:"expires"`
	Addresses []pair.Address `json:"addresses"`
	Opens     string         `json:"opens"`
	Trusted   bool           `json:"trusted"`
	Via       []string       `json:"via"`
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
	via := fs.String("browser", "", "lan, tailscale or here")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *via != "" && *via != pair.KindLAN && *via != pair.KindTailscale && *via != browserHere {
		fprintf(stderr, "sheepdog pair: --browser %q: want lan, tailscale or here\n", *via)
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
	if p.PhoneAccessOff && *via == "" && !*compact && in.tty != nil && stdoutIsTerminal(stdout) {
		if *via, err = in.chooseDef("What do you want to pair", []string{browserHere, "phone"}, []string{"The browser on this computer, or one forwarded over SSH", "A phone or another computer (turns phone access on)"}, browserHere); err != nil {
			fprintf(stderr, "sheepdog pair: %v\n", err)
			return 1
		}
		if *via == "phone" {
			*via = ""
		}
	}
	if *via == browserHere {
		return pairThisComputer(ctx, base, cfg.DataDir, stdout, stderr)
	}
	if p.PhoneAccessOff && in.tty != nil {
		var ok bool
		if p, ok = offerPhoneAccess(ctx, base, phoneOffCommand(*configPath, *envFile), in, stderr); !ok {
			return 1
		}
	}
	if p.Link != "" && len(p.Via) == 0 && *via != "" { // a daemon from before ?via=
		fprintln(stderr, "The running sheepdog is older and cannot choose the address: run sheepdog restart, then try again.")
		*via = ""
	}
	// A script, a pipe or the plugin's small window (--compact) is not asked.
	asked := len(p.Via) > 0 && p.Link != "" && *via == "" && !*compact && in.tty != nil && stdoutIsTerminal(stdout)
	if asked {
		if *via, err = askPhoneUse(in, p.Via); err != nil {
			fprintf(stderr, "sheepdog pair: %v\n", err)
			return 1
		}
	}
	if p.Link != "" && *via != "" { // the same code, opening the address picked
		p = pairResponse{}
		if err := getJSON(ctx, base, "/api/pair?via="+*via, &p); err != nil {
			fprintf(stderr, "sheepdog pair: %v\n", err)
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
	if stdoutIsTerminal(stdout) && !*compact { // never into a pipe or a log
		fprintf(stdout, "No camera? Paste this link in the browser to pair:\n%s\n\n", p.Link)
	}
	expires := ""
	if p.Expires != nil {
		expires = p.Expires.Local().Format("15:04")
	}
	if *via != "" {
		printPairBrowser(stdout, code, *via, expires, p)
	} else if *compact {
		return printPairCompact(stdout, code, p.Addresses, expires)
	} else {
		printPairApp(stdout, code, expires, p.Addresses, tty)
	}
	if asked && p.Expires != nil {
		waitForPhone(ctx, base, p.CodeID, *p.Expires, stdout)
	}
	return 0
}

// browserHere is --browser for the browser on this computer.
const browserHere = "here"

// pairThisComputer prints a link that pairs a browser on this computer. It
// opens nothing: other users of the computer can read a command's arguments.
func pairThisComputer(ctx context.Context, base, dataDir string, stdout, stderr io.Writer) int {
	if !stdoutIsTerminal(stdout) { // never into a pipe or a log
		fprintln(stderr, "sheepdog pair: the link is shown only in a terminal: run sheepdog pair --browser here in your own.")
		return 1
	}
	// The code goes through the data folder: another one's daemon never sees it.
	if info, ok := daemon.Running(dataDir); !ok || info.URL != "" && info.URL != base {
		fprintf(stderr, "sheepdog pair: the sheepdog running at %s does not use the data folder %s, so a link would not work. It was started with another --data-dir or --config, or by another user. Run sheepdog pair as that user, with the same --config, and with SHEEPDOG_DATA_DIR set to its --data-dir if it has one.\n", base, dataDir)
		return 1
	}
	var hello struct {
		Computer struct{ ID, Name string }
	}
	err := getJSON(ctx, base, "/api/hello", &hello)
	code := ""
	if err == nil {
		code, err = web.NewLocalBrowserCode(dataDir, time.Now())
	}
	if err != nil {
		fprintf(stderr, "sheepdog pair: no code: %v\n", err)
		return 1
	}
	q := url.Values{"d": {hello.Computer.ID}, "n": {hello.Computer.Name}, "e": {code}}
	fprintf(stdout, "Open this link in the browser on this computer, or paste it where the page asks for a code:\n\n%s/voice#pair=1&%s\n\nIt works once, for %d minutes, and only on this computer or through ssh -L to it. Phone access stays as it is.\n", base, q.Encode(), int(web.BrowserCodeLifetime/time.Minute))
	return 0
}

// askPhoneUse asks what the code is for: "" is the Sheepdog app, else the way
// (--browser) the phone's browser comes in, of those this computer has.
func askPhoneUse(in *prompter, ways []string) (string, error) {
	where := map[string]string{pair.KindLAN: "on the same Wi-Fi", pair.KindTailscale: "anywhere, with Tailscale"}
	ids, labels := []string{"app"}, []string{"Sheepdog app      iPhone and iPad"}
	for _, w := range ways {
		ids, labels = append(ids, w), append(labels, "Phone's browser   "+where[w])
	}
	if !slices.Contains(ways, pair.KindTailscale) {
		fprintln(in.out, "Away from home too? Put Tailscale on this computer and the phone first: https://tailscale.com/download")
	}
	use, err := in.chooseDef("What will you use on the phone", ids, labels, "app")
	if use == "app" {
		use = ""
	}
	return use, err
}

// printPairBrowser is the code for a phone's browser, with the certificate
// warning said before the phone shows it.
func printPairBrowser(w io.Writer, code, via, expires string, p pairResponse) {
	fprintln(w, "Point the phone's camera at this code.")
	if !p.Trusted {
		fprintln(w, "The browser warns you. That is expected.\n  Chrome: Advanced, then Proceed.\n  Safari: Show Details, then visit this website, then Visit Website.\n  Firefox: Advanced, then Accept the Risk and Continue.")
	}
	fprintln(w, "On an iPhone or iPad, then tap Use in this browser.")
	_, _ = io.WriteString(w, code)
	where := map[string]string{pair.KindLAN: "only while the phone is on this Wi-Fi", pair.KindTailscale: "at home and away, with Tailscale on the phone too"}
	fprintf(w, "Opens %s, %s.\nWorks once, until %s.\n", p.Opens, where[via], expires)
}

var pairPoll = time.Second // how often waitForPhone looks

// waitForPhone says which device used the code (its code_id), until the code
// expires or Ctrl+C.
func waitForPhone(ctx context.Context, base, code string, until time.Time, w io.Writer) {
	fprintln(w, "Waiting for the phone… (Ctrl+C to stop)")
	for ctx.Err() == nil {
		var r struct{ Paired web.PairedBy }
		_ = getJSON(ctx, base, "/api/devices", &r) // not answering: the next look may
		if r.Paired.Code == code {
			fprintf(w, "%s is connected.\n", r.Paired.Name)
			return
		}
		if time.Now().After(until) {
			fprintln(w, "The code has expired. Run sheepdog pair for a new one.")
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(pairPoll):
		}
	}
}

// printPairApp is the code for the app, which any phone's camera opens too.
func printPairApp(stdout io.Writer, code, expires string, addrs []pair.Address, tty bool) {
	fprintln(stdout, "Scan this in the Sheepdog app, or with your phone's camera:")
	fprintln(stdout, "")
	_, _ = io.WriteString(stdout, code)
	fprintln(stdout, "")
	if !tty {
		fprintln(stdout, "Does not scan? Try --invert (for a light background).")
		fprintln(stdout, "")
	}
	fprintln(stdout, pair.Explain(addrs))
	fprintln(stdout, "The code holds these addresses (the app keeps the first that answers):")
	for _, a := range addrs {
		fprintf(stdout, "  %-10s %s\n", a.Kind, pair.HostPort(a.URL))
	}
	fprintf(stdout, "It works once and expires at %s. Every device already paired is told when a new one pairs.\n", expires)
}

// phoneOffCommand turns phone access off again, for the files pair was given.
func phoneOffCommand(configPath, envFile string) string {
	c := "sheepdog setup --non-interactive --phone-access off"
	if configPath != "" {
		c += " --config " + shellWord(configPath)
	}
	if envFile != "" {
		c += " --env-file " + shellWord(envFile)
	}
	return c
}

// shellWord is s as one word of a command to paste: quoted when it holds
// anything but the plain characters of a path.
func shellWord(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool {
		return r < utf8.RuneSelf && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("/._-+,:@%", r)
	}) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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
	if err := setPhoneAccess(ctx, base, true, stderr); err != nil {
		fprintf(stderr, "sheepdog pair: %v\n", err)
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

// phoneState is what GET /api/setup/state says of phone access.
type phoneState struct {
	Boot  string `json:"boot"`
	Phone struct {
		Enabled bool `json:"enabled"` // it listens beyond this computer
	} `json:"phone"`
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// phoneBindSetError: the choice (on or off) is saved, but the daemon's
// environment wins.
type phoneBindSetError bool

func (on phoneBindSetError) Error() string {
	return fmt.Sprintf("phone access is still %s: the choice was saved, but a %s set where sheepdog is started wins over it. Remove it there (your shell or a service file), then run sheepdog restart and try again", onOff(!bool(on)), webBindVar)
}

// setPhoneAccess has the running daemon save phone access in the env file it
// uses and restart, and returns nil only once the daemon is back and says it
// is so. It looks first: access found on needs no restart, which would wipe a
// pairing code just shown; off is always saved, since the file may still say
// on. A restart in progress is waited out, never repeated.
func setPhoneAccess(ctx context.Context, base string, on bool, progress io.Writer) error {
	asked, old := false, "" // the daemon was asked to restart; its boot
	until := time.Now().Add(daemonRestartWait)
	for {
		var st phoneState
		err := getJSON(ctx, base, "/api/setup/state", &st)
		var unreachable *url.Error
		switch {
		case err != nil:
			if !asked && !errors.As(err, &unreachable) {
				return fmt.Errorf("could not turn phone access %s: %w", onOff(on), err)
			}
		case !asked && on && st.Phone.Enabled:
			return nil
		case !asked:
			fprintf(progress, "Turning phone access %s and restarting sheepdog…\n", onOff(on))
			// Not postJSON: its retry would restart the daemon that comes up next.
			err := postOnce(ctx, base, "/api/setup/phone", fmt.Appendf(nil, `{"enable":%t}`, on), nil, 15*time.Second)
			if err != nil && !errors.Is(err, syscall.ECONNREFUSED) {
				return fmt.Errorf("could not turn phone access %s: %w", onOff(on), err)
			}
			if err == nil {
				asked, old = true, st.Boot
			}
		case st.Boot == old: // not restarted yet
		case st.Phone.Enabled == on:
			return nil
		default:
			return phoneBindSetError(on)
		}
		if ctx.Err() != nil || time.Now().After(until) {
			if !asked {
				return errors.New("sheepdog does not answer, so nothing was saved and phone access is as it was. Check sheepdog status and sheepdog logs, then try again")
			}
			return fmt.Errorf("sheepdog has not come back with phone access %s. Check sheepdog status and sheepdog logs, then try again", onOff(on))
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

// stdoutIsTerminal is replaced by tests.
var stdoutIsTerminal = func(w io.Writer) bool {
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
