package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/app"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
	"github.com/kccarlos/herdr-sheepdog/internal/update"
)

// statusReport is `sheepdog status --json`.
type statusReport struct {
	Running bool `json:"running"`
	// PID is 0 when the daemon left no pid file here (startedElsewhere).
	PID       int        `json:"pid,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	// StartedBy is "login service", "background" (sheepdog start) or
	// "terminal" (sheepdog serve).
	StartedBy string `json:"started_by,omitempty"`
	Version   string `json:"version,omitempty"`
	// CLIVersion is this sheepdog binary's version.
	CLIVersion string `json:"cli_version"`
	Port       int    `json:"port"`
	URL        string `json:"url"`
	// Service is the login service: "not installed" or the manager's state.
	Service      string             `json:"service"`
	Voice        statusVoice        `json:"voice"`
	Orchestrator statusOrchestrator `json:"orchestrator"`
	Herdr        statusHerdr        `json:"herdr"`
	// Phones is known only while the daemon runs.
	Phones *statusPhones `json:"phones,omitempty"`
	// KeepAwake is set while the setting "Keep the computer awake while
	// agents work" is on.
	KeepAwake *statusKeepAwake `json:"keep_awake,omitempty"`
	LastError *statusLastError `json:"last_error,omitempty"`
	// Update is the update notice: from the running daemon, else from the
	// cache (omitted with update.check off).
	Update *update.Status `json:"update,omitempty"`
	// Panel is the herdr-app panel against this sheepdog's (omitted when
	// there is no panel installed).
	Panel *panelsync.State `json:"panel,omitempty"`
	// Keys says which env file the last daemon loaded its keys from
	// (omitted when none was recorded).
	Keys    *statusKeys `json:"keys,omitempty"`
	LogFile string      `json:"log_file"`
	DataDir string      `json:"data_dir"`
}

// statusKeys is the recorded env file (daemon.EnvRecord). Paths only.
type statusKeys struct {
	EnvFile string `json:"env_file"`
	// Problem is set when the daemon had keys from that file and it is
	// gone or unreadable.
	Problem string `json:"problem,omitempty"`
	// Advice is set when the file is not the default env file.
	Advice string `json:"advice,omitempty"`
}

// keysStatus reads the record; nil when there is none.
func keysStatus(dataDir string) *statusKeys {
	rec := daemon.ReadEnvRecord(dataDir)
	if rec.Path == "" {
		return nil
	}
	k := &statusKeys{EnvFile: rec.Path}
	f, err := os.Open(rec.Path)
	if err != nil {
		if rec.HadKeys {
			k.Problem = "keys came from " + rec.Path + " last time; that file is gone or unreadable"
		}
		return k
	}
	_ = f.Close()
	if rec.Path != configEnvPath() {
		k.Advice = envFileAdvice(rec.Path)
	}
	return k
}

// envFileAdvice is the warning for keys kept outside the default env file.
func envFileAdvice(path string) string {
	return "keys come from " + path + ", not the default env file: copy it to " + config.DefaultEnvPath() + " (chmod 600)"
}

type statusVoice struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	// Source is "daemon" (what the running daemon reports) or "config".
	Source string `json:"source"`
	// Problem says why the running daemon's voice is not connected
	// (setup mode, a failed connect being retried), or, from config, why
	// it would not connect.
	Problem string `json:"problem,omitempty"`
	fix     string // of a Problem from config
}

type statusOrchestrator struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Source   string `json:"source"`
	// Problem says why, from config, there would be no orchestrator.
	Problem string `json:"problem,omitempty"`
	fix     string
	command string
}

type statusHerdr struct {
	Reachable bool `json:"reachable"`
	// Program is the herdr the daemon uses: herdr-tui or herdr-core.
	Program string `json:"program"`
	Socket  string `json:"socket"`
	Detail  string `json:"detail,omitempty"`
	fix     string
	command string
}

type statusPhones struct {
	// PushDevices is how many phones are registered for notifications.
	PushDevices int `json:"push_devices"`
	// VoiceClientConnected is true while a phone or browser holds the
	// voice connection.
	VoiceClientConnected bool `json:"voice_client_connected"`
}

type statusKeepAwake struct {
	// Now: an agent works, and the computer does not fall asleep.
	Now bool `json:"now"`
	// Problem says why this computer cannot do it.
	Problem string `json:"problem,omitempty"`
}

type statusLastError struct {
	Time    time.Time `json:"time"`
	What    string    `json:"what"`
	Message string    `json:"message,omitempty"`
}

func printStatusUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog status [--json] [--config PATH]")
	fprintln(w, "")
	fprintln(w, "Says whether the daemon runs, and its pid, version, URL, voice and orchestrator")
	fprintln(w, "models, whether herdr answers, the phones it knows and its last error.")
	fprintln(w, "Exit status: 0 running, 3 not running, 1 error.")
}

// runStatus implements `sheepdog status`.
func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printStatusUsage(stderr) }
	configPath, envFile := lifecycleFlags(fs)
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	l, code, ok := loadLifecycle(ctx, "status", *configPath, *envFile, stdout, stderr)
	if !ok {
		return code
	}
	l.sayIgnored() // on stderr: --json stays clean
	r := l.status(ctx)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
	} else if o := style.For(stdout); o.Styled {
		showStatus(o, r, l.flags(), time.Now())
	} else {
		printStatus(stdout, r, time.Now())
	}
	if !r.Running {
		return 3
	}
	return 0
}

// status gathers the report: from the pid file and the running daemon's
// API when it runs, from config otherwise.
func (l *lifecycle) status(ctx context.Context) statusReport {
	cfg := l.cfg
	r := statusReport{
		CLIVersion: version, Port: cfg.Web.Port, URL: l.url(),
		LogFile: daemon.LogFile(cfg.DataDir), DataDir: cfg.DataDir, Service: "not installed",
		Voice:        statusVoice{Provider: cfg.Voice.Provider, Source: "config"},
		Orchestrator: statusOrchestrator{Enabled: cfg.Brain.Enabled, Provider: cfg.Brain.Provider, Model: cfg.Brain.Model, Source: "config"},
	}
	if !cfg.Voice.Enabled {
		r.Voice.Provider = app.VoiceOff
	}
	// What a daemon would do with this config and these keys, by doctor's
	// rules. A running one answers for itself below.
	if c := onboard.CheckVoice(cfg); c.Status == onboard.Fail {
		r.Voice.Problem, r.Voice.fix = c.Detail, c.Fix
	}
	if c := onboard.CheckOrchestrator(cfg); c.Status != onboard.OK {
		r.Orchestrator = statusOrchestrator{Source: "config", Problem: strings.TrimPrefix(c.Detail, "off: "), fix: c.Fix, command: c.Command}
	}
	if l.mgr.Run != nil {
		if st, err := l.mgr.Status(ctx); err == nil {
			r.Service = st
		}
	}
	r.Herdr = statusHerdrFor(cfg.Herdr)
	info, pidKnown, running := l.running(ctx)
	r.Running = running
	if running {
		r.URL, r.Version = info.URL, info.Version
		// `service install` refuses over a background daemon.
		if info.Background && strings.HasPrefix(r.Service, "not installed") && r.Service != service.NotAvailable {
			r.Service = "not installed (run: sheepdog stop" + l.flags() + " && sheepdog service install" + l.flags() + ")"
		}
		if pidKnown {
			r.PID = info.PID
			if !info.StartedAt.IsZero() {
				t := info.StartedAt
				r.StartedAt = &t
			}
			r.StartedBy = "terminal"
			if info.Background {
				r.StartedBy = "background"
				if strings.HasPrefix(r.Service, "installed") {
					r.StartedBy = "login service"
				}
			}
		}
		if hello, err := daemon.GetHello(ctx, r.URL); err == nil {
			r.Version = hello.Version
			r.Voice = statusVoice{Provider: hello.VoiceProvider, Model: hello.VoiceModel, Source: "daemon"}
		}
		var st struct {
			HerdrBackend string `json:"herdr_backend"`
			Brain        *struct {
				Provider string `json:"provider"`
				Model    string `json:"model"`
			} `json:"brain"`
			Voice struct {
				ClientConnected bool   `json:"client_connected"`
				Problem         string `json:"problem"`
			} `json:"voice"`
			Settings struct {
				On      bool   `json:"keep_awake"`
				Now     bool   `json:"keeping_awake"`
				Problem string `json:"keep_awake_problem"`
			} `json:"settings"`
			Update *update.Status `json:"update"`
		}
		if err := getJSON(ctx, r.URL, "/api/state", &st); err == nil {
			if st.HerdrBackend != "" {
				hc := cfg.Herdr
				hc.Backend = st.HerdrBackend
				r.Herdr = statusHerdrFor(hc)
			}
			r.Orchestrator = statusOrchestrator{Source: "daemon"}
			if st.Brain != nil {
				r.Orchestrator.Enabled, r.Orchestrator.Provider, r.Orchestrator.Model = true, st.Brain.Provider, st.Brain.Model
			}
			var push struct {
				Devices int `json:"devices"`
			}
			_ = getJSON(ctx, r.URL, "/api/push/status", &push)
			r.Phones = &statusPhones{PushDevices: push.Devices, VoiceClientConnected: st.Voice.ClientConnected}
			r.Voice.Problem = st.Voice.Problem
			if st.Settings.On {
				r.KeepAwake = &statusKeepAwake{Now: st.Settings.Now, Problem: st.Settings.Problem}
			}
			r.Update = st.Update
		}
	}
	if r.Update == nil && cfg.Update.Check {
		c, _ := update.ReadCache(cfg.DataDir)
		u := update.Compute(version, c, installHow())
		if r.Running && r.Version != "" {
			u.Current = r.Version
		}
		r.Update = &u
	}
	if !cfg.Update.Check && r.Update != nil && !r.Update.RestartPending {
		r.Update = nil
	}
	if ps := panelsync.Evaluate(panelHome(), panelSource()); ps.Installed {
		ps.AutoUpdate = cfg.Panel.AutoUpdate
		r.Panel = &ps
	}
	r.LastError = lastError(cfg.DataDir, redact.ForConfig(cfg))
	r.Keys = keysStatus(cfg.DataDir)
	return r
}

func statusHerdrFor(hc config.Herdr) statusHerdr {
	c := onboard.CheckHerdr(hc)
	program, socket := onboard.HerdrTarget(hc)
	if c.Status == onboard.OK {
		return statusHerdr{Reachable: true, Program: program, Socket: socket}
	}
	return statusHerdr{Program: program, Socket: socket, Detail: c.Detail, fix: c.Fix, command: c.Command}
}

func (h statusHerdr) line() string {
	if h.Reachable {
		return h.Program + " reachable (" + h.Socket + ")"
	}
	return h.Program + " NOT reachable: " + h.Detail
}

func ago(now, t time.Time) string {
	d := now.Sub(t).Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh%02dm ago", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

func printStatus(w io.Writer, r statusReport, now time.Time) {
	row := func(k, v string) { fprintf(w, "  %-13s %s\n", k, v) }
	if r.Running {
		fprintln(w, "sheepdog is running")
		switch {
		case r.PID == 0:
			row("pid", "unknown (no pid file here: "+startedElsewhere+")")
		case r.StartedAt != nil:
			row("pid", fmt.Sprintf("%d (started %s, %s)", r.PID, ago(now, *r.StartedAt), r.StartedBy))
		default:
			row("pid", fmt.Sprint(r.PID))
		}
		row("version", r.Version)
		if r.Version != "" && r.Version != r.CLIVersion {
			row("", fmt.Sprintf("this sheepdog is %s: run `sheepdog restart` to use it", r.CLIVersion))
		}
		row("url", r.URL+"/voice")
	} else {
		fprintln(w, "sheepdog is not running (start it with: sheepdog start)")
		row("url", r.URL+"/voice (when running)")
	}
	row("login service", r.Service)
	voice := r.Voice.Provider
	if r.Voice.Model != "" {
		voice += " (" + r.Voice.Model + ")"
	}
	if r.Voice.Source == "config" {
		voice += ", from config"
	}
	row("voice", voice)
	switch {
	case r.Voice.Problem == "":
	case r.Voice.Source == "config":
		row("", "will not connect: "+r.Voice.Problem)
	default:
		row("", "NOT connected: "+r.Voice.Problem)
	}
	orch := "off"
	if r.Orchestrator.Enabled {
		orch = r.Orchestrator.Provider + " / " + r.Orchestrator.Model
	}
	if r.Orchestrator.Source == "config" {
		orch += ", from config"
	}
	row("orchestrator", orch)
	if r.Orchestrator.Problem != "" {
		row("", r.Orchestrator.Problem)
	}
	row("herdr", r.Herdr.line())
	if r.Phones != nil {
		conn := "no voice client connected"
		if r.Phones.VoiceClientConnected {
			conn = "a voice client is connected"
		}
		row("phones", fmt.Sprintf("%d registered for push; %s", r.Phones.PushDevices, conn))
	}
	if k := r.KeepAwake; k != nil {
		switch {
		case k.Problem != "":
			row("keep awake", "NOT possible on this computer: "+k.Problem)
		case k.Now:
			row("keep awake", "on, and this computer stays awake now")
		default:
			row("keep awake", "on, no agent works now")
		}
	}
	if k := r.Keys; k != nil {
		switch {
		case k.Problem != "":
			row("keys", "NOT FOUND: "+k.Problem)
			row("", "restore the file, or copy your keys to "+config.DefaultEnvPath()+" (chmod 600), or run `sheepdog setup`")
		case k.Advice != "":
			row("keys", "from "+k.EnvFile)
			row("", "warning: "+k.Advice)
		default:
			row("keys", "from "+k.EnvFile)
		}
	}
	if r.LastError != nil {
		msg := r.LastError.What
		if r.LastError.Message != "" {
			msg += ": " + r.LastError.Message
		}
		row("last error", ago(now, r.LastError.Time)+": "+msg)
	} else {
		row("last error", "none recorded")
	}
	printUpdate(row, r)
	printPanel(row, r)
	row("log", r.LogFile)
	if !r.Running && fileSize(daemon.StdioFile(r.DataDir)) > 0 {
		row("crash output", daemon.StdioFile(r.DataDir))
	}
}

// showStatus is printStatus for a person at a terminal: the same facts, what
// is wrong first and each problem with its way out. flags are the --config
// and --env-file its commands need.
func showStatus(o style.Out, r statusReport, flags string, now time.Time) {
	var bad, warn, fine []style.Row
	var facts [][2]string
	fact := func(k, v string) { facts = append(facts, [2]string{k, v}) }
	title := "sheepdog is running"
	if !r.Running {
		title = "sheepdog is not running"
	}

	voice := r.Voice.Provider
	if r.Voice.Model != "" {
		voice += " (" + r.Voice.Model + ")"
	}
	switch {
	case r.Voice.Source == "config":
		voice += ", from config"
		if r.Voice.Problem != "" {
			bad = append(bad, style.Row{Sign: style.Bad, Name: "voice", Text: voice + ". Will not connect: " + r.Voice.Problem, Fix: r.Voice.fix})
		} else {
			fact("voice", voice)
		}
	case r.Voice.Problem != "":
		// The daemon's sentence holds the fix when it knows one; doctor checks
		// the key live and names the command.
		title += ", but the voice is not connected"
		bad = append(bad, style.Row{Sign: style.Bad, Name: "voice", Text: voice + ". NOT connected: " + r.Voice.Problem, Command: "sheepdog doctor" + flags})
	case r.Voice.Provider == app.VoiceOff:
		fine = append(fine, style.Row{Sign: style.Skip, Name: "voice", Text: voice})
	default:
		fine = append(fine, style.Row{Name: "voice", Text: voice})
	}

	orch := "off"
	if r.Orchestrator.Enabled {
		orch = r.Orchestrator.Provider + " / " + r.Orchestrator.Model
	}
	if r.Orchestrator.Source == "config" {
		orch += ", from config"
	}
	switch {
	case r.Orchestrator.Problem != "":
		warn = append(warn, style.Row{Sign: style.Warn, Name: "orchestrator", Text: orch + ": " + r.Orchestrator.Problem, Fix: r.Orchestrator.fix, Command: r.Orchestrator.command})
	case r.Orchestrator.Source == "config":
		fact("orchestrator", orch)
	case !r.Orchestrator.Enabled:
		fine = append(fine, style.Row{Sign: style.Skip, Name: "orchestrator", Text: orch})
	default:
		fine = append(fine, style.Row{Name: "orchestrator", Text: orch})
	}

	switch {
	case !r.Herdr.Reachable:
		if r.Running && len(bad) == 0 {
			title += ", but it does not reach your agents"
		}
		bad = append(bad, style.Row{Sign: style.Bad, Name: "herdr", Text: r.Herdr.line(), Fix: r.Herdr.fix, Command: r.Herdr.command})
	default:
		fine = append(fine, style.Row{Name: "herdr", Text: r.Herdr.line()})
	}

	if r.Running && r.Version != "" && r.Version != r.CLIVersion {
		warn = append(warn, style.Row{Sign: style.Warn, Name: "version", Text: r.Version + " is running, this sheepdog is " + r.CLIVersion, Command: "sheepdog restart" + flags})
	}
	if p := r.Phones; p != nil {
		conn := "no voice client connected"
		if p.VoiceClientConnected {
			conn = "a voice client is connected"
		}
		row := style.Row{Name: "phones", Text: fmt.Sprintf("%d registered for notifications; %s", p.PushDevices, conn)}
		if p.PushDevices == 0 {
			row.Sign = style.Skip
		}
		fine = append(fine, row)
	}
	if k := r.KeepAwake; k != nil {
		switch {
		case k.Problem != "":
			warn = append(warn, style.Row{Sign: style.Warn, Name: "keep awake", Text: "NOT possible on this computer: " + k.Problem, Fix: "if you do not need it, turn it off in Settings on the web page"})
		case k.Now:
			fine = append(fine, style.Row{Name: "keep awake", Text: "on, and this computer stays awake now"})
		default:
			fine = append(fine, style.Row{Name: "keep awake", Text: "on, no agent works now"})
		}
	}
	if k := r.Keys; k != nil {
		switch {
		case k.Problem != "":
			bad = append(bad, style.Row{Sign: style.Bad, Name: "keys", Text: "NOT FOUND: " + k.Problem,
				Fix: "restore the file, or copy your keys to " + config.DefaultEnvPath() + " (chmod 600), or set them again:", Command: "sheepdog setup"})
		case k.Advice != "":
			warn = append(warn, style.Row{Sign: style.Warn, Name: "keys", Text: "from " + k.EnvFile + ", not the default env file", Fix: "copy it to " + config.DefaultEnvPath() + " (chmod 600)"})
		}
	}
	if p := r.Panel; p != nil {
		v := cmp.Or(p.Version, "not installed by sheepdog setup")
		switch {
		case !p.UpdateAvailable:
			fine = append(fine, style.Row{Name: "panel", Text: "herdr-app panel is up to date (" + v + ")"})
		case p.Modified:
			warn = append(warn, style.Row{Sign: style.Warn, Name: "panel", Text: "herdr-app panel (" + v + ") is modified or not from sheepdog setup; a newer one is available", Command: "sheepdog setup"})
		case p.AutoUpdate:
			fine = append(fine, style.Row{Sign: style.Skip, Name: "panel", Text: "herdr-app panel (" + v + ") is older; it updates when the daemon (re)starts"})
		default:
			warn = append(warn, style.Row{Sign: style.Warn, Name: "panel", Text: "herdr-app panel (" + v + ") is older and panel.auto_update is off", Command: "sheepdog setup"})
		}
	}
	u := r.Update
	if u != nil && u.RestartPending {
		text, fix := "installed, but not running yet", ""
		if u.RestartTo != "" {
			text = u.RestartTo + " is " + text
		}
		if u.AutoRestart {
			fix = "it restarts itself when idle, or finish it now:"
		}
		warn = append(warn, style.Row{Sign: style.Warn, Name: "update", Text: text, Fix: fix, Command: "sheepdog update"})
	}

	// The facts under the signs, in the order people look for them.
	if r.Running {
		version := r.Version
		if u != nil && !u.RestartPending && !u.Available && u.Latest != "" && r.Version == r.CLIVersion {
			version += ", up to date"
		}
		pid := fmt.Sprint(r.PID)
		switch {
		case r.PID == 0:
			pid = "unknown (no pid file here: " + startedElsewhere + ")"
		case r.StartedAt != nil:
			pid = fmt.Sprintf("%d (started %s, %s)", r.PID, ago(now, *r.StartedAt), r.StartedBy)
		}
		head := [][2]string{{"page", r.URL + "/voice"}, {"version", version}, {"pid", pid}}
		if r.Version != "" && r.Version != r.CLIVersion { // a row above says it
			head = slices.Delete(head, 1, 2)
		}
		facts = append(head, facts...)
	} else {
		facts = append([][2]string{{"page", r.URL + "/voice (when running)"}}, facts...)
	}
	fact("login service", r.Service)
	if r.Keys != nil && r.Keys.Problem == "" && r.Keys.Advice == "" {
		fact("keys", "from "+r.Keys.EnvFile)
	}
	newer := u != nil && u.Available && !u.RestartPending
	if newer {
		fact("update", fmt.Sprintf("%s is available (you have %s)", u.Latest, u.Current))
		if last := r.Running && len(bad)+len(warn) == 0; !last { // else it is the closing line
			fact("to update", u.How)
		}
	}
	if e := r.LastError; e != nil {
		msg := e.What
		if e.Message != "" {
			msg += ": " + e.Message
		}
		fact("last error", ago(now, e.Time)+": "+msg)
	}
	fact("log", r.LogFile)
	if !r.Running && fileSize(daemon.StdioFile(r.DataDir)) > 0 {
		fact("crash output", daemon.StdioFile(r.DataDir))
	}

	o.Column = 19 // after "orchestrator"
	if !o.UTF8 {
		o.Column++ // its signs take two cells
	}
	o.Title(title)
	if !r.Running {
		o.Next("sheepdog start" + flags)
		o.Gap()
	}
	rows := append(bad, warn...)
	problems := len(rows) > 0
	o.Rows(append(rows, fine...))
	o.Gap()
	o.Pairs(facts)
	if newer && !problems && r.Running {
		o.Gap()
		o.Next(u.How)
	}
}

// maxErrorMsg bounds the last error's message.
const maxErrorMsg = 200

// lastError is the newest error event in the event log (the newest day
// file that has one), redacted.
func lastError(dataDir string, red *redact.Redactor) *statusLastError {
	files, err := eventlog.DayFiles(dataDir)
	if err != nil {
		return nil
	}
	for i := len(files) - 1; i >= 0 && i >= len(files)-3; i-- {
		if e := lastErrorIn(files[i], red); e != nil {
			return e
		}
	}
	return nil
}

func lastErrorIn(path string, red *redact.Redactor) *statusLastError {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var last *statusLastError
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, []byte("error")) && !bytes.Contains(line, []byte("failed")) {
			continue
		}
		var ev struct {
			TS      time.Time       `json:"ts"`
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(line, &ev) != nil || !logging.IsErrorEvent(ev.Type) {
			continue
		}
		e := &statusLastError{Time: ev.TS, What: ev.Type}
		var p map[string]any
		if json.Unmarshal(ev.Payload, &p) == nil {
			for _, k := range []string{"error", "err", "reason", "message"} {
				if s, ok := p[k].(string); ok && s != "" {
					e.Message = s
					break
				}
			}
		}
		e.Message = red.String(e.Message)
		if len(e.Message) > maxErrorMsg {
			e.Message = e.Message[:maxErrorMsg] + "…"
		}
		last = e
	}
	return last
}

// printPanel adds the herdr-app panel line: its version, and what to do when
// it is behind.
func printPanel(row func(k, v string), r statusReport) {
	p := r.Panel
	if p == nil {
		return
	}
	v := p.Version
	if v == "" {
		v = "not installed by sheepdog setup"
	}
	switch {
	case !p.UpdateAvailable:
		row("panel", "herdr-app panel is up to date ("+v+")")
	case p.Modified:
		row("panel", "herdr-app panel ("+v+") is modified or not from sheepdog setup; a newer one is available: run sheepdog setup")
	case p.AutoUpdate:
		row("panel", "herdr-app panel ("+v+") is older; it updates when the daemon (re)starts")
	default:
		row("panel", "herdr-app panel ("+v+") is older and panel.auto_update is off: run sheepdog setup")
	}
}

// printUpdate adds the update lines: a newer release, and an upgrade that
// is installed but not running yet.
func printUpdate(row func(k, v string), r statusReport) {
	u := r.Update
	if u == nil {
		return
	}
	if u.RestartPending {
		to := ""
		if u.RestartTo != "" {
			to = " (" + u.RestartTo + ")"
		}
		msg := "update installed" + to + ", to finish: sheepdog update"
		if u.AutoRestart {
			msg += " (or it restarts itself when idle)"
		}
		row("update", msg)
		return
	}
	if u.Available {
		row("update", fmt.Sprintf("%s is available (you have %s)", u.Latest, u.Current))
		row("", "to update: "+u.How)
	}
}
