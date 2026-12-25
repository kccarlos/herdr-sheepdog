package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

func printConnectUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog connect [ASSISTANT] [flags]      (such as: sheepdog connect claude)")
	fprintln(w, "       sheepdog connect --remove ASSISTANT")
	fprintln(w, "")
	fprintln(w, "Connects an AI personal assistant, such as Claude, to this computer. Without a name it")
	fprintln(w, "lists those you can connect and those that are connected. With one it shows a link, also")
	fprintln(w, "as a QR code, to open in the browser where you are signed in to that assistant, on any")
	fprintln(w, "computer or phone, and says when it is connected. The link works once, for 15 minutes.")
	fprintln(w, "")
	fprintln(w, "It is for a person at a terminal: whoever has the link can connect their own assistant,")
	fprintln(w, "so it never goes into a pipe, a file or a log.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --remove ASSISTANT  disconnect it, and decline its plans that still wait")
	fprintln(w, "  --config PATH       config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH     env file (default ./.env, else ~/.config/sheepdog/.env, as serve)")
}

const (
	signInFor      = 15 * time.Minute // how long the gateway keeps an opened sign-in
	assistantSteps = "https://sheepdog.top/docs/assistants/"
)

// connectFinish is how long an assistant may take to finish after Allow.
var connectFinish = time.Minute

// runConnect implements `sheepdog connect` over the routes the setup page uses.
func runConnect(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runConnectWith(ctx, args, newPrompter(stdin, stderr), stdout, stderr)
}

func runConnectWith(ctx context.Context, args []string, in *prompter, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printConnectUsage(stderr) }
	configPath := fs.String("config", "", "config file")
	envFile := fs.String("env-file", "", "env file")
	remove := fs.String("remove", "", "disconnect this assistant")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	assistant := ""
	if fs.NArg() > 0 { // flags may follow the name
		assistant = fs.Arg(0)
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return flagExit(err)
		}
	}
	if fs.NArg() > 0 || assistant != "" && *remove != "" {
		fprintln(stderr, "sheepdog connect: want one assistant, such as sheepdog connect claude")
		return 2
	}
	if in.tty == nil || !stdoutIsTerminal(stdout) { // before anything is opened
		fprintln(stderr, "sheepdog connect: only for a person at a terminal, since its link must not get into a pipe, a file or a log. Run it in your own terminal.")
		return 1
	}
	base, port, code := ownDaemon("connect", *configPath, *envFile, stderr)
	if code != 0 {
		return code
	}
	var s gateway.State
	if err := getJSON(ctx, base, "/api/assistants", &s); err != nil {
		return connectFailed(ctx, err, port, stderr)
	}
	if *remove != "" {
		return disconnectAssistant(ctx, base, strings.ToLower(*remove), s, port, stdout, stderr)
	}
	if assistant == "" {
		printAssistants(stdout, s)
		return 0
	}
	assistant = strings.ToLower(assistant)
	if !slices.Contains(s.Offers, assistant) {
		fprintf(stderr, "sheepdog connect: no assistant %q: want one of %s\n", assistant, printable(strings.Join(s.Offers, ", ")))
		return 2
	}
	return connectAssistant(ctx, base, assistant, s, port, stdout, stderr)
}

// connectAssistant opens a sign-in, shows its link and waits. The link goes to
// stdout, a terminal, and nowhere else: not into an error or a command's arguments.
func connectAssistant(ctx context.Context, base, assistant string, s gateway.State, port int, stdout, stderr io.Writer) int {
	name, computer := gateway.Name(assistant), printable(s.Computer)
	body, _ := json.Marshal(map[string]string{"assistant": assistant}) // a string always marshals
	var opened struct{ Link string }
	if err := postOnce(ctx, base, "/api/assistants/open", body, &opened, 25*time.Second); err != nil { // the daemon gives up after 20
		return connectFailed(ctx, err, port, stderr)
	}
	// The gateway wrote the link and is not trusted: no escape codes for the terminal.
	u, err := url.Parse(opened.Link)
	qr := ""
	if err == nil && u.Scheme == "https" && u.Host == s.Host && printable(opened.Link) == opened.Link {
		qr, err = pair.ANSI(opened.Link)
	}
	if err != nil || qr == "" {
		fprintln(stderr, "sheepdog connect: the gateway sent no usable link. Nothing was connected. Try again later; sheepdog doctor checks the gateway.")
		return 1
	}
	fprintf(stdout, "Connect %s to this computer, %s.\n", name, computer)
	fprintln(stdout, "It gets the names and states of your agents and folders, and can send you plans. It can never start, approve or answer anything.")
	if slices.ContainsFunc(s.Connections, func(c gateway.Connection) bool { return c.Assistant == assistant }) {
		fprintf(stdout, "%s is connected already. When you press Allow, the old connection ends.\n", name)
	}
	fprintf(stdout, "\n%s\n%s\n\n", qr, opened.Link)
	fprintf(stdout, "Open this link in the browser where you are signed in to %s, on any computer or phone.\n", name)
	fprintf(stdout, "It works once, for 15 minutes. Send it to nobody: whoever opens it can connect their own %s.\n", name)
	fprintf(stdout, "Add Sheepdog there, check that the page names %s, then press Allow. Each step: %s\n\n", computer, assistantSteps)
	if assistant == "claude" {
		fprintln(stdout, "No form opens? Claude Free allows one custom connector: in Claude, open Plugins and remove the old one.\nThen get a new link: press Ctrl+C and run sheepdog connect claude again.\n")
	}
	return waitForAssistant(ctx, base, assistant, s.Connections, stdout)
}

// waitForAssistant says how the sign-in just opened ends, by what the daemon knows.
func waitForAssistant(ctx context.Context, base, assistant string, before []gateway.Connection, w io.Writer) int {
	name, again := gateway.Name(assistant), "For a new link: sheepdog connect "+assistant
	var opened, allowed time.Time
	until := time.Now().Add(signInFor)
	fprintf(w, "Waiting for %s… (Ctrl+C to stop)\n", name)
	for {
		var s gateway.State
		if err := getJSON(ctx, base, "/api/assistants", &s); err == nil { // not answering: the next look may
			if slices.ContainsFunc(s.Connections, func(c gateway.Connection) bool {
				return c.Assistant == assistant && !slices.ContainsFunc(before, func(b gateway.Connection) bool { return b.ID == c.ID })
			}) {
				fprintf(w, "%s is connected. If its page still asks for something, finish it there.\n", name)
				fprintf(w, "Try saying in %s: Ask Sheepdog how my herdr agents are doing.\n", name)
				fprintf(w, "Not you? sheepdog connect --remove %s\n", assistant)
				return 0
			}
			r := cmp.Or(s.Request, &gateway.Request{})
			if opened.IsZero() && r.Assistant == assistant {
				opened = r.OpenedAt
				until = opened.Add(signInFor)
			}
			mine := !opened.IsZero() && r.OpenedAt.Equal(opened)
			switch {
			case !allowed.IsZero():
			case mine && r.Ended == "used":
				allowed = time.Now()
				fprintf(w, "Allowed. Waiting for %s to finish: leave its page open.\n", name)
			case mine && r.Ended == "declined":
				fprintf(w, "You pressed “Not this one”. Nothing was connected. %s\n", again)
				return 1
			case !mine || r.Ended != "":
				fprintf(w, "The sign-in ended, or another one was opened. %s\n", again)
				return 1
			}
		}
		if !allowed.IsZero() && time.Since(allowed) >= connectFinish {
			fprintf(w, "You pressed Allow, but %s did not finish. %s\n", name, again)
			return 1
		}
		if allowed.IsZero() && time.Now().After(until) {
			fprintf(w, "The link has expired. Nothing was connected. %s\n", again)
			return 1
		}
		select {
		case <-ctx.Done():
			fprintf(w, "\nStopped waiting. The link still works until %s; sheepdog connect shows whether %s is connected.\n", until.Local().Format("15:04"), name)
			return 1
		case <-time.After(pairPoll):
		}
	}
}

func disconnectAssistant(ctx context.Context, base, assistant string, s gateway.State, port int, stdout, stderr io.Writer) int {
	i := slices.IndexFunc(s.Connections, func(c gateway.Connection) bool { return c.Assistant == assistant })
	if i < 0 {
		fprintf(stderr, "sheepdog connect: %q is not connected. sheepdog connect lists those that are.\n", assistant)
		return 1
	}
	if err := sendOnce(ctx, http.MethodDelete, base, "/api/assistants/"+url.PathEscape(s.Connections[i].ID), nil, nil, 25*time.Second); err != nil {
		return connectFailed(ctx, err, port, stderr)
	}
	name := gateway.Name(assistant)
	fprintf(stdout, "%s is disconnected, and its plans that still waited are declined. Now remove Sheepdog in %s too.\n", name, name)
	return 0
}

func printAssistants(w io.Writer, s gateway.State) {
	fprintf(w, "AI personal assistants on this computer, %s:\n", printable(s.Computer))
	for _, id := range s.Offers {
		state := "not connected     sheepdog connect " + id
		for _, c := range s.Connections {
			if c.Assistant == id {
				state = fmt.Sprintf("connected since %s     to disconnect: sheepdog connect --remove %s", c.Since.Local().Format("2 Jan 15:04"), id)
			}
		}
		fprintf(w, "  %-10s %s\n", printable(gateway.Name(id)), printable(state))
	}
	if s.Problem != "" {
		fprintln(w, printable(s.Problem))
	}
}

// connectFailed says what to do about err, by the daemon's code for it.
func connectFailed(ctx context.Context, err error, port int, stderr io.Writer) int {
	msg := daemonFailure(ctx, err, port)
	var said *daemonError
	if ctx.Err() == nil && errors.As(err, &said) {
		switch said.code {
		case "off":
			msg = "AI personal assistants are off on this computer. To turn them on, take gateway_url = \"\" out of [assistants] in the config file, then run sheepdog restart."
		case "files_damaged":
			msg = "Sheepdog's list of assistants on this computer cannot be read or written. Run sheepdog doctor: it names the file."
		case "gateway_away":
			msg = "The gateway is not answering, so there is no link. Check this computer's internet connection and try again in a few minutes. Your agents, voice and phone work as before."
		case "gateway_refused":
			msg = "The gateway answers, but refused this. Run sheepdog update, then try again."
		case "key_refused":
			msg = "The gateway did not accept this computer's key. Try again; if it stays, run sheepdog doctor."
		case "too_many":
			msg = "10 sign-ins were opened in 15 minutes. Wait 15 minutes, then try again."
		}
	}
	fprintf(stderr, "sheepdog connect: %s\n", msg)
	return 1
}

// daemonFailure is err of a request to the daemon in words for a terminal.
func daemonFailure(ctx context.Context, err error, port int) string {
	var unreachable *url.Error
	switch {
	case ctx.Err() != nil:
		return "stopped before sheepdog answered."
	case errors.As(err, &unreachable) && unreachable.Timeout():
		return "sheepdog did not answer in time. Try again; sheepdog logs may say why."
	case errors.As(err, &unreachable):
		return fmt.Sprintf("the daemon is not answering on port %d: start it with sheepdog start, or look at sheepdog status.", port)
	case err.Error() == "unauthorized", err.Error() == "loopback_only":
		return "sheepdog answers only paired devices while Tailscale Funnel is on. Run tailscale funnel reset, then try again."
	}
	return printable(err.Error())
}

// ownDaemon is the address and port of the daemon that runs with this config's data
// folder; code is not 0 when there is none. Nothing is asked of any other daemon:
// a person must not see, or connect an assistant to, someone else's.
func ownDaemon(cmd, configPath, envFile string, stderr io.Writer) (base string, port, code int) {
	if code, ok := loadServeEnvFile(envFile, stderr); !ok {
		return "", 0, code
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fprintf(stderr, "sheepdog %s: %v\n", cmd, err)
		return "", 0, 1
	}
	base = daemon.LocalURL(cfg.Web.Bind, cfg.Web.Port)
	info, running := daemon.Running(cfg.DataDir)
	switch {
	case !running:
		fprintf(stderr, "sheepdog %s: no sheepdog runs with the data folder %s. Start it with sheepdog start. If one runs, it was %s: run this as that user, with the same --config, and with SHEEPDOG_DATA_DIR set to its --data-dir if it has one.\n", cmd, cfg.DataDir, startedElsewhere)
	case info.URL == "":
		fprintf(stderr, "sheepdog %s: sheepdog is still starting. Try again in a moment.\n", cmd)
	case info.URL != base:
		fprintf(stderr, "sheepdog %s: your sheepdog runs at %s, but the config says %s. Run sheepdog restart, then try again.\n", cmd, printable(info.URL), base)
	default:
		return base, cfg.Web.Port, 0
	}
	return "", 0, 1
}

// printable is s without what could move the cursor or hide text. All that a daemon
// says goes through it: a device, the gateway or an assistant may have chosen it.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
