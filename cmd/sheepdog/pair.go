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
	"github.com/kccarlos/herdr-sheepdog/internal/style"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

func printPairUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog pair [flags]")
	fprintln(w, "")
	fprintln(w, "Asks the running daemon for a new pairing code and prints it as a QR code. Scan it")
	fprintln(w, "in the Sheepdog app, or point any phone's camera at it to use sheepdog in the browser")
	fprintln(w, "or to get the app; the phone asks which. The code")
	fprintln(w, "works once and expires after 10 minutes; showing a new one (here or on the setup")
	fprintln(w, "page) replaces it. It holds the computer's addresses, its certificate's")
	fprintln(w, "fingerprint and the one-time code.")
	fprintln(w, "")
	fprintln(w, "While phone access is off, no phone can reach sheepdog: in a terminal, pair asks")
	fprintln(w, "whether to turn it on (Enter means no), restarts the daemon and shows the code.")
	fprintln(w, "")
	fprintln(w, "When a phone can come in by Wi-Fi and by Tailscale, it asks in a terminal which")
	fprintln(w, "address a browser opens (the app tries them all). The browser on this computer needs")
	fprintln(w, "no phone access: choose it, or use --browser here.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --browser WAY     the address a browser opens, without the question: lan (the same Wi-Fi)")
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
const phoneQuestion = "Let your phone (the iOS app, or the browser on Android and iPhone) reach sheepdog on your network (Wi-Fi, Tailscale), encrypted and for paired devices only?"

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
	// A script, a pipe or the plugin's small window (--compact) is not asked.
	person := len(p.Via) > 0 && p.Link != "" && *via == "" && !*compact && in.tty != nil && stdoutIsTerminal(stdout)
	if person && len(p.Via) > 1 {
		if *via, err = askAddress(in, p.Via[0]); err != nil {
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
	if o := style.For(stdout); o.Styled && !*plain && !*compact {
		waits := person && p.Expires != nil
		showPair(o, stdout, code, p, waits)
		if waits {
			awaitPhone(ctx, base, p.CodeID, *p.Expires, pairResult{
				paired: func(name string) { o.Gap(); o.Line(style.OK, name+" is connected.") },
				expired: func() {
					o.Gap()
					o.Line(style.Warn, "The code has expired.")
					o.Next("sheepdog pair" + pathFlags(*configPath, *envFile))
				},
			})
		}
		return 0
	}
	if stdoutIsTerminal(stdout) && !*compact { // never into a pipe or a log
		fprintf(stdout, "No camera? Paste this link in the browser to pair:\n%s\n\n", p.Link)
	}
	expires := ""
	if p.Expires != nil {
		expires = p.Expires.Local().Format("15:04")
	}
	if *compact {
		return printPairCompact(stdout, code, p, expires)
	}
	printPair(stdout, code, expires, p, tty)
	if person && p.Expires != nil {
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
		fprintf(stderr, "sheepdog pair: the sheepdog running at %s does not use the data folder %s, so a link would not work. It was %s. Run sheepdog pair as that user, with the same --config, and with SHEEPDOG_DATA_DIR set to its --data-dir if it has one.\n", base, dataDir, startedElsewhere)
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

// askAddress asks which address the code opens in a phone's browser, which stays
// there. The app gets every address, so it does not matter to the app.
// def is the one the daemon would use.
func askAddress(in *prompter, def string) (string, error) {
	return in.chooseDef("Where will the phone's browser use sheepdog (the app works with both)", []string{pair.KindLAN, pair.KindTailscale},
		[]string{"On this Wi-Fi", "Anywhere: the phone needs the Tailscale app, switched on"}, def)
}

var pairPoll = time.Second // how often waitForPhone looks

// waitForPhone says which device used the code, until the code expires or
// Ctrl+C.
func waitForPhone(ctx context.Context, base, code string, until time.Time, w io.Writer) {
	fprintln(w, "Waiting for the phone… (Ctrl+C to stop)")
	awaitPhone(ctx, base, code, until, pairResult{
		paired:  func(name string) { fprintf(w, "%s is connected.\n", printable(name)) },
		expired: func() { fprintln(w, "The code has expired. Run sheepdog pair for a new one.") },
	})
}

// pairResult says how the wait for a phone ended.
type pairResult struct {
	paired  func(name string)
	expired func()
}

// awaitPhone looks for the device that used the code (its code_id).
func awaitPhone(ctx context.Context, base, code string, until time.Time, say pairResult) {
	for ctx.Err() == nil {
		var r struct{ Paired web.PairedBy }
		_ = getJSON(ctx, base, "/api/devices", &r) // not answering: the next look may
		if r.Paired.Code == code {
			say.paired(r.Paired.Name)
			return
		}
		if time.Now().After(until) {
			say.expired()
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(pairPoll):
		}
	}
}

// printPair is the one code for the app's scanner and for any phone's camera,
// with the browser's certificate warning said before the phone shows it.
func printPair(w io.Writer, code, expires string, p pairResponse, tty bool) {
	fprintln(w, "Have the Sheepdog app? Scan the code there. If not, point the phone's camera at it:\nthe page it opens works in the browser, and on an iPhone or iPad also gets you the app.")
	if !p.Trusted {
		fprintln(w, "The browser (not the app) warns you first. That is expected: the certificate is sheepdog's own.\n  Safari: Show Details, then visit this website, then Visit Website.\n  Chrome: Advanced, then Proceed.\n  Firefox: Advanced, then Accept the Risk and Continue.")
	}
	fprintln(w, "")
	_, _ = io.WriteString(w, code)
	fprintln(w, "")
	if !tty {
		fprintln(w, "Does not scan? Try --invert (for a light background).")
		fprintln(w, "")
	}
	fprintf(w, "The browser opens %s%s.\n", p.Opens, pairWhere(p))
	fprintln(w, "The app keeps the first of these that answers:")
	for _, a := range p.Addresses {
		fprintf(w, "  %-10s %s\n", a.Kind, pair.HostPort(a.URL))
	}
	if pair.Front(p.Addresses, pair.KindTailscale) == "" {
		fprintln(w, "Away from home too? Put Tailscale on this computer and the phone, then pair again: https://tailscale.com/download")
	}
	fprintf(w, "The code works once, until %s. Every device already paired is told when a new one pairs.\n", expires)
}

// pairWhere says where the address the browser opens works, as the end of a
// sentence.
func pairWhere(p pairResponse) string {
	if p.Trusted || p.Opens == pair.Front(p.Addresses, pair.KindTailscale) {
		return ", at home and away: the phone needs the Tailscale app, switched on"
	} else if slices.ContainsFunc(p.Addresses, func(a pair.Address) bool { return a.Kind == pair.KindLAN && pair.HostPort(a.URL) == p.Opens }) {
		return ", only while the phone is on this Wi-Fi"
	}
	return "" // an address of web.advertise: only its owner knows
}

// showPair is printPair for a person at a terminal. What to read stands
// before the code, for the end of the output is what stays on the screen; at
// most two lines follow it. A window too narrow for the code gets the link
// alone: a code that wraps does not scan. NO_COLOR does not reach the code's
// own colours: without them it does not scan either.
func showPair(o style.Out, w io.Writer, code string, p pairResponse, waits bool) {
	cells := strings.Count(strings.SplitN(code, "\n", 2)[0], "▀")
	fits := o.Width >= cells
	if fits {
		o.Title("Scan this with your phone")
		o.Say("Have the Sheepdog app? Scan the code there. If not, point the phone's camera at it: the page it opens works in the browser, and on an iPhone or iPad also gets you the app.")
	} else {
		o.Title("Open this link on your phone")
	}
	if !p.Trusted {
		if fits {
			o.Gap()
		}
		o.Say("The browser (not the app) warns you first. That is expected: the certificate is sheepdog's own.")
		o.Gap()
		o.Pairs([][2]string{
			{"Safari", "Show Details, then visit this website, then Visit Website"},
			{"Chrome", "Advanced, then Proceed"},
			{"Firefox", "Advanced, then Accept the Risk and Continue"},
		})
	}
	o.Gap()
	o.Say("The browser opens " + p.Opens + pairWhere(p) + ".")
	if len(p.Addresses) != 1 || pair.HostPort(p.Addresses[0].URL) != p.Opens { // else the line above said it
		o.Say("The app keeps the first of these that answers:")
		var addrs [][2]string
		for _, a := range p.Addresses {
			addrs = append(addrs, [2]string{a.Kind, pair.HostPort(a.URL)})
		}
		o.Pairs(addrs)
	}
	o.Gap()
	if pair.Front(p.Addresses, pair.KindTailscale) == "" {
		o.Say("Away from home too? Put Tailscale on this computer and the phone, then pair again: https://tailscale.com/download")
	}
	o.Say("Every device already paired is told when a new one pairs.")
	o.Gap()
	if fits {
		o.Say("No camera? Paste this link in the browser to pair:")
	}
	o.Say(p.Link)
	o.Gap()
	once := "The code works once."
	if p.Expires != nil {
		once = "The code works once, until " + p.Expires.Local().Format("15:04") + "."
	}
	if !fits {
		o.Line(style.Warn, fmt.Sprintf("This window is too narrow for the QR code. Make it at least %d columns wide, then run sheepdog pair again.", cells))
		o.Say(once)
	} else {
		in := strings.Repeat(" ", min(2, o.Width-cells))
		for _, line := range strings.Split(strings.TrimSuffix(code, "\n"), "\n") {
			_, _ = io.WriteString(w, in+line+"\n")
		}
		o.Gap()
		o.Say(once)
	}
	if waits {
		o.Say("Waiting for the phone… Ctrl+C stops waiting.")
	}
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

// stdoutIsTerminal is replaced by tests.
var stdoutIsTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && style.IsTerminal(f)
}

// printPairCompact is the code with a one-line title and the addresses.
func printPairCompact(w io.Writer, code string, p pairResponse, expires string) int {
	fprintln(w, "Have the Sheepdog app? Scan it there. If not, use the phone's camera:")
	_, _ = io.WriteString(w, code)
	explain := pair.Explain(p.Addresses)
	if p.Opens == pair.Front(p.Addresses, pair.KindLAN) && pair.Front(p.Addresses, pair.KindTailscale) != "" {
		explain = "The browser uses this Wi-Fi. Away from home too: run sheepdog pair --browser tailscale; the phone needs the Tailscale app, switched on."
	}
	fprintln(w, wrapText(explain, 68))
	var hosts []string
	for _, a := range p.Addresses {
		hosts = append(hosts, pair.HostPort(a.URL))
	}
	fprintln(w, wrapText(strings.Join(hosts, " "), 68)) // a line each does not fit the plugin's popup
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
