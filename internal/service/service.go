// Package service installs `sheepdog serve` as a user service, so the
// daemon runs at login and restarts after a crash without a terminal or
// tmux: a launchd user agent on macOS, a systemd --user unit on Linux.
//
// The unit runs `sheepdog serve --env-file <config.DefaultEnvPath()>`
// (plus --config when one was given), with the PATH of the shell that
// installed it, so herdr and the agents' CLIs resolve as they do there.
// Everything that touches the system goes through Runner, and every path
// through Spec, so tests generate the files in a temp dir and never call
// launchctl or systemctl.
package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// Label is the launchd label and the plist's base name.
	Label = "io.github.kccarlos.sheepdog"
	// Unit is the systemd user unit's name.
	Unit = "sheepdog.service"
)

// ErrUnsupported is returned on a system with neither launchd nor
// systemd.
var ErrUnsupported = errors.New("service: only macOS (launchd) and Linux (systemd --user) are supported")

// Runner runs a system command (launchctl, systemctl, journalctl, tail)
// and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) (string, error)

// ExecRunner runs the command for real.
func ExecRunner(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// Spec is what the service runs and where its files go.
type Spec struct {
	// OS is "darwin" or "linux" (runtime.GOOS).
	OS string
	// Binary is the sheepdog executable to run (absolute).
	Binary string
	// EnvFile is passed as serve --env-file (config.DefaultEnvPath()).
	EnvFile string
	// ConfigPath, when set, is passed as serve --config.
	ConfigPath string
	// Home is the user's home directory; the unit file and the log go
	// under it.
	Home string
	// UID is the user's id, for launchctl's gui/<uid> domain.
	UID int
	// PATH is the PATH the daemon gets (the installing shell's).
	PATH string
	// StdioPath receives the daemon's stdout and stderr
	// (daemon.StdioFile: normally empty; a crash or an error printed
	// before the runtime log opened). The runtime log itself is the
	// daemon's own <data_dir>/logs/sheepdog.log.
	StdioPath string
}

// Args is the command line the service runs.
func (s Spec) Args() []string {
	args := []string{s.Binary, "serve", "--background", "--env-file", s.EnvFile}
	if s.ConfigPath != "" {
		args = append(args, "--config", s.ConfigPath)
	}
	return args
}

// UnitPath is the plist (macOS) or the unit file (Linux).
func (s Spec) UnitPath() string {
	if s.OS == "darwin" {
		return filepath.Join(s.Home, "Library", "LaunchAgents", Label+".plist")
	}
	return filepath.Join(s.Home, ".config", "systemd", "user", Unit)
}

func (s Spec) check() error {
	if s.OS != "darwin" && s.OS != "linux" {
		return ErrUnsupported
	}
	if !filepath.IsAbs(s.Binary) {
		return fmt.Errorf("service: binary %q is not an absolute path", s.Binary)
	}
	if s.Home == "" {
		return errors.New("service: no home directory")
	}
	return nil
}

// Render is the unit file's content.
func (s Spec) Render() ([]byte, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if s.OS == "darwin" {
		return s.plist(), nil
	}
	return s.systemdUnit(), nil
}

func xmlText(v string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(v))
	return b.String()
}

// plist is the launchd agent: started at login (RunAtLoad), restarted
// when it exits (KeepAlive) at most every 10 s, output to StdioPath.
func (s Spec) plist() []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + Label + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, a := range s.Args() {
		b.WriteString("\t\t<string>" + xmlText(a) + "</string>\n")
	}
	b.WriteString(`	</array>
	<key>WorkingDirectory</key>
	<string>` + xmlText(s.Home) + `</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>` + xmlText(s.PATH) + `</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>10</integer>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>StandardOutPath</key>
	<string>` + xmlText(s.StdioPath) + `</string>
	<key>StandardErrorPath</key>
	<string>` + xmlText(s.StdioPath) + `</string>
</dict>
</plist>
`)
	return []byte(b.String())
}

// systemdQuote quotes one ExecStart word when it needs it.
func systemdQuote(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\"'\\$%;") {
		return a
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `$$`, `%`, `%%`)
	return `"` + r.Replace(a) + `"`
}

// systemdUnit is the user unit: started with the user's session
// (default.target), restarted on failure after 5 s.
func (s Spec) systemdUnit() []byte {
	words := make([]string, 0, len(s.Args()))
	for _, a := range s.Args() {
		words = append(words, systemdQuote(a))
	}
	return []byte(`[Unit]
Description=sheepdog: manage your Herdr agent swarm by voice
After=network-online.target

[Service]
Type=simple
ExecStart=` + strings.Join(words, " ") + `
WorkingDirectory=` + systemdQuote(s.Home) + `
Environment=` + systemdQuote("PATH="+s.PATH) + `
` + s.systemdOutput() + `Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`)
}

// systemdOutput sends stdout and stderr to StdioPath when it is set
// (systemd 240+), otherwise they stay in the journal.
func (s Spec) systemdOutput() string {
	if s.StdioPath == "" {
		return ""
	}
	return "StandardOutput=append:" + s.StdioPath + "\nStandardError=append:" + s.StdioPath + "\n"
}

// Manager installs, removes and inspects the service.
type Manager struct {
	Spec Spec
	Run  Runner
	// Out receives what each step did.
	Out io.Writer
	// Sleep waits between launchctl retries; nil means time.Sleep.
	// Tests set it so they do not wait.
	Sleep func(time.Duration)
}

func (m Manager) sleep(d time.Duration) {
	if m.Sleep != nil {
		m.Sleep(d)
		return
	}
	time.Sleep(d)
}

// Timings of the launchd restart in Install.
const (
	bootoutWait   = 10 * time.Second // how long to wait for the old job to go
	bootoutPoll   = 250 * time.Millisecond
	bootstrapTry  = 5 // attempts when launchd answers "5: Input/output error"
	bootstrapBack = 500 * time.Millisecond
)

// launchdRetry reports whether a failed launchctl call is launchd's
// "Bootstrap failed: 5: Input/output error", which means the old job is
// still being torn down.
func launchdRetry(out string, err error) bool {
	return strings.Contains(out, "Input/output error") || strings.Contains(err.Error(), "exit status 5")
}

// restartDarwin replaces a loaded job: bootout, wait until launchd no
// longer knows it, then bootstrap, retrying with a growing pause on
// exit status 5 (bootstrap right after bootout races the teardown).
func (m Manager) restartDarwin(ctx context.Context, path string) error {
	job := m.domain() + "/" + Label
	// bootout fails when it is not loaded: that is the normal case.
	_, _ = m.Run(ctx, "launchctl", "bootout", job)
	for waited := time.Duration(0); waited < bootoutWait; waited += bootoutPoll {
		// print exits non-zero once the job is gone.
		if _, err := m.Run(ctx, "launchctl", "print", job); err != nil {
			break
		}
		m.sleep(bootoutPoll)
	}
	var out string
	var err error
	for try := 1; try <= bootstrapTry; try++ {
		if out, err = m.Run(ctx, "launchctl", "bootstrap", m.domain(), path); err == nil {
			return nil
		}
		if !launchdRetry(out, err) || try == bootstrapTry || ctx.Err() != nil {
			break
		}
		m.sleep(time.Duration(try) * bootstrapBack)
	}
	return fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(out))
}

func (m Manager) say(format string, a ...any) {
	if m.Out != nil {
		_, _ = fmt.Fprintf(m.Out, format+"\n", a...)
	}
}

func (m Manager) domain() string { return fmt.Sprintf("gui/%d", m.Spec.UID) }

// Install writes the unit file and starts the service (replacing a
// running one, so a reinstall picks up a new binary or flags).
func (m Manager) Install(ctx context.Context) error {
	data, err := m.Spec.Render()
	if err != nil {
		return err
	}
	path := m.Spec.UnitPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	prev, prevErr := os.ReadFile(path)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	m.say("wrote %s", path)
	// rollback puts the unit file back as it was when systemd never took
	// the new one: a unit file systemd does not know about would make
	// `sheepdog start` hand over to a service that cannot run.
	rollback := func(err error) error {
		if prevErr == nil {
			_ = os.WriteFile(path, prev, 0o644)
			return fmt.Errorf("%w; the previous unit file was put back", err)
		}
		_ = os.Remove(path)
		return fmt.Errorf("%w; the new unit file was removed", err)
	}
	if err := os.MkdirAll(filepath.Dir(m.Spec.StdioPath), 0o700); err != nil {
		return err
	}
	if m.Spec.OS == "darwin" {
		// Over SSH without a desktop login bootstrap fails: a plist left
		// behind would make start, restart and update fail from then on.
		if err := m.restartDarwin(ctx, path); err != nil {
			return rollback(err)
		}
		m.say("started %s (logs: sheepdog logs)", Label)
		return nil
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
		return rollback(systemdUserErr("daemon-reload", out, err))
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "enable", Unit); err != nil {
		return rollback(systemdUserErr("enable", out, err))
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "restart", Unit); err != nil {
		if prevErr != nil {
			_, _ = m.Run(ctx, "systemctl", "--user", "disable", "--now", Unit)
		}
		err = rollback(fmt.Errorf("systemctl restart: %v: %s", err, strings.TrimSpace(out)))
		_, _ = m.Run(ctx, "systemctl", "--user", "daemon-reload")
		return err
	}
	m.say("started %s (logs: sheepdog logs)", Unit)
	return nil
}

// ErrNoUserSession marks an install that failed because this login has no
// systemd user session (containers, su/sudo shells, no logind): start at
// login is not available here, and `sheepdog start` still works.
var ErrNoUserSession = errors.New("no systemd user session")

// systemdUserErr is a failed `systemctl --user` step; a missing user bus
// wraps ErrNoUserSession.
func systemdUserErr(step, out string, err error) error {
	msg := strings.TrimSpace(out)
	if errors.Is(err, exec.ErrNotFound) || strings.Contains(msg, "Failed to connect to bus") || strings.Contains(msg, "user scope bus") || strings.Contains(msg, "No medium found") || strings.Contains(msg, "XDG_RUNTIME_DIR") {
		return fmt.Errorf("systemctl %s: %w (%s)", step, ErrNoUserSession, msg)
	}
	return fmt.Errorf("systemctl %s: %v: %s", step, err, msg)
}

// Uninstall stops the service and removes the unit file. A service that
// is not installed is not an error.
func (m Manager) Uninstall(ctx context.Context) error {
	if err := m.Spec.check(); err != nil {
		return err
	}
	path := m.Spec.UnitPath()
	if m.Spec.OS == "darwin" {
		_, _ = m.Run(ctx, "launchctl", "bootout", m.domain()+"/"+Label)
	} else {
		_, _ = m.Run(ctx, "systemctl", "--user", "disable", "--now", Unit)
	}
	switch err := os.Remove(path); {
	case err == nil:
		m.say("stopped and removed %s", path)
	case errors.Is(err, os.ErrNotExist):
		m.say("not installed (no %s)", path)
		return nil
	default:
		return err
	}
	if m.Spec.OS == "linux" {
		_, _ = m.Run(ctx, "systemctl", "--user", "daemon-reload")
	}
	return nil
}

// NotAvailable is Status where no service is installed and none can be: this
// login has no systemd user session.
const NotAvailable = "not installed (start at login is not available in this login)"

// Available reports whether start at login can work from this login. It only
// reads: without a systemd user session even show-environment fails.
func (m Manager) Available(ctx context.Context) bool {
	if m.Spec.OS != "linux" || m.Run == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := m.Run(ctx, "systemctl", "--user", "show-environment")
	return err == nil || !errors.Is(systemdUserErr("show-environment", out, err), ErrNoUserSession)
}

// Status is the service's state in one line: not installed, or what
// launchd / systemd say about it.
func (m Manager) Status(ctx context.Context) (string, error) {
	if err := m.Spec.check(); err != nil {
		return "", err
	}
	path := m.Spec.UnitPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if !m.Available(ctx) {
			return NotAvailable, nil
		}
		return "not installed (run: sheepdog service install)", nil
	}
	if m.Spec.OS == "darwin" {
		out, err := m.Run(ctx, "launchctl", "print", m.domain()+"/"+Label)
		if err != nil {
			return fmt.Sprintf("installed (%s) but not loaded", path), nil
		}
		return "installed (" + path + "): " + launchdState(out), nil
	}
	out, _ := m.Run(ctx, "systemctl", "--user", "is-active", Unit)
	return fmt.Sprintf("installed (%s): %s", path, strings.TrimSpace(out)), nil
}

// Start starts an installed service that is not running and reports
// what it did. It never writes a unit file: a service that is not
// installed is left alone (installed false, no error), and one that
// already runs is not touched.
func (m Manager) Start(ctx context.Context) (installed, started bool, err error) {
	if err := m.Spec.check(); err != nil {
		return false, false, err
	}
	path := m.Spec.UnitPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	if m.Spec.OS == "darwin" {
		out, perr := m.Run(ctx, "launchctl", "print", m.domain()+"/"+Label)
		if perr != nil {
			// Not loaded (e.g. after a bootout): load it again.
			if out, err := m.Run(ctx, "launchctl", "bootstrap", m.domain(), path); err != nil {
				return true, false, fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(out))
			}
			return true, true, nil
		}
		if strings.Contains(out, "pid = ") {
			return true, false, nil
		}
		if out, err := m.Run(ctx, "launchctl", "kickstart", m.domain()+"/"+Label); err != nil {
			return true, false, fmt.Errorf("launchctl kickstart: %v: %s", err, strings.TrimSpace(out))
		}
		return true, true, nil
	}
	if out, _ := m.Run(ctx, "systemctl", "--user", "is-active", Unit); strings.TrimSpace(out) == "active" {
		return true, false, nil
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "start", Unit); err != nil {
		return true, false, systemdUserErr("start", out, err)
	}
	return true, true, nil
}

// Installed reports whether the unit file exists.
func (m Manager) Installed() bool {
	if m.Spec.check() != nil {
		return false
	}
	_, err := os.Stat(m.Spec.UnitPath())
	return err == nil
}

var (
	plistString = regexp.MustCompile(`<string>(.*?)</string>`)
	systemdWord = regexp.MustCompile(`^(?:"((?:[^"\\]|\\.)*)"|(\S+))`)
)

// InstalledFlag is the value the installed unit passes to serve for flag
// ("--config"), or "" when there is no unit or it does not name the flag.
func (m Manager) InstalledFlag(flag string) string {
	data, _ := os.ReadFile(m.Spec.UnitPath())
	if m.Spec.OS == "darwin" {
		_, rest, _ := strings.Cut(string(data), "<string>"+flag+"</string>")
		if v := plistString.FindStringSubmatch(rest); v != nil {
			return html.UnescapeString(v[1])
		}
		return ""
	}
	_, rest, _ := strings.Cut(string(data), " "+flag+" ")
	if v := systemdWord.FindStringSubmatch(rest); v != nil {
		return systemdUnquote.Replace(v[1]) + v[2]
	}
	return ""
}

// Stop stops an installed service so it stays stopped: launchd's
// KeepAlive and systemd's Restart would bring back a daemon that was
// only signalled, so the agent is booted out (it loads again at the next
// login or sheepdog start) and the unit stopped. installed is false (and
// nothing is done) when there is no unit file.
func (m Manager) Stop(ctx context.Context) (installed bool, err error) {
	if !m.Installed() {
		return false, nil
	}
	if m.Spec.OS == "darwin" {
		if _, perr := m.Run(ctx, "launchctl", "print", m.domain()+"/"+Label); perr != nil {
			return true, nil // not loaded: already stopped
		}
		if out, err := m.Run(ctx, "launchctl", "bootout", m.domain()+"/"+Label); err != nil {
			return true, fmt.Errorf("launchctl bootout: %v: %s", err, strings.TrimSpace(out))
		}
		return true, nil
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "stop", Unit); err != nil {
		return true, systemdUserErr("stop", out, err)
	}
	return true, nil
}

// Runs reports whether the service is running its daemon now.
func (m Manager) Runs(ctx context.Context) bool {
	if m.Spec.OS == "darwin" {
		out, err := m.Run(ctx, "launchctl", "print", m.domain()+"/"+Label)
		return err == nil && strings.Contains(out, "pid = ")
	}
	out, _ := m.Run(ctx, "systemctl", "--user", "is-active", Unit)
	return strings.TrimSpace(out) == "active"
}

// Restart restarts the service's running daemon in one step (launchctl
// kickstart -k, systemctl restart); both stop it with SIGTERM first.
func (m Manager) Restart(ctx context.Context) error {
	if m.Spec.OS == "darwin" {
		if out, err := m.Run(ctx, "launchctl", "kickstart", "-k", m.domain()+"/"+Label); err != nil {
			return fmt.Errorf("launchctl kickstart: %v: %s", err, strings.TrimSpace(out))
		}
		return nil
	}
	if out, err := m.Run(ctx, "systemctl", "--user", "restart", Unit); err != nil {
		return fmt.Errorf("systemctl restart: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}

// launchdState picks the state, pid and last exit code out of
// `launchctl print`, which repeats them for the job's parts further down.
func launchdState(out string) string {
	var parts []string
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		switch k {
		case "state", "pid", "last exit code":
			parts = append(parts, k+" "+v)
		}
	}
	if len(parts) == 0 {
		return "loaded"
	}
	return strings.Join(parts, ", ")
}

// InstalledPATH returns the PATH value recorded in the installed unit file, or
// ("", false) when the unit file does not exist or cannot be parsed.
func (m Manager) InstalledPATH() (string, bool) {
	if m.Spec.check() != nil {
		return "", false
	}
	data, err := os.ReadFile(m.Spec.UnitPath())
	if err != nil {
		return "", false
	}
	if m.Spec.OS == "darwin" {
		return plistEnvPATH(data)
	}
	return systemdEnvPATH(string(data))
}

func plistEnvPATH(data []byte) (string, bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tag string
	var text strings.Builder
	wantString := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			tag = t.Name.Local
			text.Reset()
		case xml.CharData:
			if tag == "key" || tag == "string" {
				text.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "key" {
				wantString = text.String() == "PATH"
			} else if t.Name.Local == "string" && wantString {
				return text.String(), true
			}
			tag = ""
		}
	}
}

// systemdUnquote undoes systemdQuote inside the quotes.
var systemdUnquote = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `$$`, `$`, `%%`, `%`)

func systemdEnvPATH(unit string) (string, bool) {
	for _, raw := range strings.Split(unit, "\n") {
		line := strings.TrimSpace(raw)
		val, ok := strings.CutPrefix(line, "Environment=")
		if !ok {
			continue
		}
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			val = systemdUnquote.Replace(val[1 : len(val)-1])
		}
		if p, ok := strings.CutPrefix(val, "PATH="); ok {
			return p, true
		}
	}
	return "", false
}

// PATHContains reports whether pathEnv includes dir as one of its entries.
func PATHContains(pathEnv, dir string) bool {
	if dir == "" {
		return false
	}
	want := filepath.Clean(dir)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry != "" && filepath.Clean(entry) == want {
			return true
		}
	}
	return false
}

// AugmentPATH returns current with resolved tool directories and standard user
// and package-manager bin directories appended when missing. Existing entries
// stay first in their original order so version-manager shims (mise, nvm, asdf)
// continue to win.
func AugmentPATH(current, home, goos string, binaries []string, lookPath func(string) (string, error)) string {
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if clean == "." || seen[clean] {
			return
		}
		seen[clean] = true
		out = append(out, dir)
	}
	for _, entry := range filepath.SplitList(current) {
		add(entry)
	}
	for _, bin := range binaries {
		if bin == "" {
			continue
		}
		if filepath.IsAbs(bin) {
			add(filepath.Dir(bin))
		} else if lookPath != nil {
			if p, err := lookPath(bin); err == nil && filepath.IsAbs(p) {
				add(filepath.Dir(p))
			}
		}
	}
	if lookPath != nil {
		for _, tool := range []string{"hc", "herdr", "herdr-app", "tailscale", "claude", "codex"} {
			if p, err := lookPath(tool); err == nil && filepath.IsAbs(p) {
				add(filepath.Dir(p))
			}
		}
	}
	for _, fb := range fallbackDirs(home, goos) {
		add(fb)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// MissingFallbackDirs returns standard user/package-manager bin directories
// absent from pathEnv on goos.
func MissingFallbackDirs(pathEnv, home, goos string) []string {
	var check []string
	if home != "" {
		check = append(check, filepath.Join(home, ".local", "bin"))
	}
	if goos == "darwin" {
		check = append(check, "/opt/homebrew/bin")
	}
	check = append(check, "/usr/local/bin")
	var missing []string
	for _, d := range check {
		if !PATHContains(pathEnv, d) {
			missing = append(missing, d)
		}
	}
	return missing
}

func fallbackDirs(home, goos string) []string {
	var dirs []string
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	}
	if goos == "darwin" {
		dirs = append(dirs, "/opt/homebrew/bin", "/opt/homebrew/sbin")
	}
	dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	return dirs
}
