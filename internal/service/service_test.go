package service

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRunner records the commands instead of running them: no test
// touches launchctl or systemctl.
type fakeRunner struct {
	calls []string
	out   map[string]string
	fail  map[string]bool
}

func (f *fakeRunner) run(_ context.Context, name string, args ...string) (string, error) {
	cmd := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, cmd)
	if f.fail[cmd] {
		if o, ok := f.out[cmd]; ok {
			return o, errors.New("exit status 1")
		}
		return "boom", errors.New("exit status 1")
	}
	return f.out[cmd], nil
}

func spec(t *testing.T, goos string) Spec {
	home := t.TempDir()
	return Spec{OS: goos, Binary: "/opt/homebrew/bin/sheepdog", EnvFile: filepath.Join(home, ".config", "sheepdog", ".env"), Home: home, UID: 501, PATH: "/opt/homebrew/bin:/usr/bin:/bin"}
}

func TestPlist(t *testing.T) {
	s := spec(t, "darwin")
	s.ConfigPath = "/Users/a b/cfg & co.toml"
	data, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	// Well-formed XML whatever the paths hold.
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	dec.Strict = true
	for {
		if _, err := dec.Token(); err != nil {
			if err.Error() == "EOF" {
				break
			}
			t.Fatalf("plist is not XML: %v\n%s", err, data)
		}
	}
	text := string(data)
	for _, want := range []string{
		"<string>" + Label + "</string>",
		"<string>/opt/homebrew/bin/sheepdog</string>\n\t\t<string>serve</string>\n\t\t<string>--background</string>\n\t\t<string>--env-file</string>\n\t\t<string>" + s.EnvFile + "</string>\n\t\t<string>--config</string>\n\t\t<string>/Users/a b/cfg &amp; co.toml</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
		"<key>KeepAlive</key>\n\t<true/>",
		"<string>/opt/homebrew/bin:/usr/bin:/bin</string>",
		"<string>" + filepath.Join(s.Home, "Library", "Logs", "sheepdog", "serve.log") + "</string>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("plist lacks %q:\n%s", want, text)
		}
	}
	if s.UnitPath() != filepath.Join(s.Home, "Library", "LaunchAgents", Label+".plist") {
		t.Errorf("unit path = %s", s.UnitPath())
	}
}

func TestSystemdUnit(t *testing.T) {
	s := spec(t, "linux")
	s.Binary = "/home/u/my bin/sheepdog"
	data, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		`ExecStart="/home/u/my bin/sheepdog" serve --background --env-file ` + s.EnvFile,
		"Environment=PATH=/opt/homebrew/bin:/usr/bin:/bin",
		"Restart=on-failure",
		"WantedBy=default.target",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("unit lacks %q:\n%s", want, text)
		}
	}
	if s.UnitPath() != filepath.Join(s.Home, ".config", "systemd", "user", Unit) {
		t.Errorf("unit path = %s", s.UnitPath())
	}
	if got := systemdQuote("50%$x"); got != `"50%%$$x"` {
		t.Errorf("quote = %s", got)
	}
}

func TestRenderRefuses(t *testing.T) {
	s := spec(t, "windows")
	if _, err := s.Render(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("windows: %v", err)
	}
	s = spec(t, "darwin")
	s.Binary = "sheepdog"
	if _, err := s.Render(); err == nil {
		t.Error("a relative binary was accepted")
	}
}

func TestInstallDarwin(t *testing.T) {
	s := spec(t, "darwin")
	f := &fakeRunner{fail: map[string]bool{"launchctl print gui/501/" + Label: true}}
	var out strings.Builder
	m := Manager{Spec: s, Run: f.run, Out: &out, Sleep: func(time.Duration) {}}
	if st, _ := m.Status(context.Background()); !strings.HasPrefix(st, "not installed") {
		t.Errorf("status before = %q", st)
	}
	if err := m.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.UnitPath()); err != nil {
		t.Fatalf("plist not written: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(s.LogPath())); err != nil {
		t.Errorf("log dir not made: %v", err)
	}
	want := []string{"launchctl bootout gui/501/" + Label, "launchctl print gui/501/" + Label, "launchctl bootstrap gui/501 " + s.UnitPath()}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q", f.calls)
	}
	delete(f.fail, "launchctl print gui/501/"+Label)
	f.out = map[string]string{"launchctl print gui/501/" + Label: "gui/501/io.github.kccarlos.sheepdog = {\n\tstate = running\n\tpid = 4242\n\tlast exit code = 0\n}"}
	st, err := m.Status(context.Background())
	if err != nil || !strings.HasSuffix(st, "state running, pid 4242, last exit code 0") {
		t.Errorf("status = %q, %v", st, err)
	}
	f.calls = nil
	if err := m.Uninstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.UnitPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("plist still there: %v", err)
	}
	if len(f.calls) != 1 || f.calls[0] != "launchctl bootout gui/501/"+Label {
		t.Errorf("uninstall calls = %q", f.calls)
	}
	if err := m.Uninstall(context.Background()); err != nil {
		t.Errorf("uninstall when not installed: %v", err)
	}
}

func TestInstallDarwinBootstrapFails(t *testing.T) {
	s := spec(t, "darwin")
	f := &fakeRunner{fail: map[string]bool{"launchctl bootstrap gui/501 " + s.UnitPath(): true}}
	if err := (Manager{Spec: s, Run: f.run, Sleep: func(time.Duration) {}}).Install(context.Background()); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
	// A failure that is not status 5 is not retried.
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, "launchctl bootstrap") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("bootstrap tried %d times", n)
	}
}

// An install whose service does not come up leaves no new unit file, so
// `sheepdog start` runs the daemon itself; an earlier one is put back.
func TestInstallThatCannotStartRollsBack(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		for _, hadUnit := range []bool{false, true} {
			s := spec(t, goos)
			if hadUnit {
				if err := errors.Join(os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755), os.WriteFile(s.UnitPath(), []byte("old unit"), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			f := &fakeRunner{fail: map[string]bool{"launchctl bootstrap gui/501 " + s.UnitPath(): true, "systemctl --user restart " + Unit: true}}
			m := Manager{Spec: s, Run: f.run, Sleep: func(time.Duration) {}}
			if err := m.Install(context.Background()); err == nil {
				t.Fatalf("%s: no error", goos)
			}
			data, err := os.ReadFile(s.UnitPath())
			if hadUnit {
				if string(data) != "old unit" {
					t.Errorf("%s: previous unit not put back: %q, %v", goos, data, err)
				}
				continue
			}
			if installed, _, err := m.Start(context.Background()); installed || err != nil {
				t.Errorf("%s: start after a failed install: installed %v, %v", goos, installed, err)
			}
		}
	}
}

// scriptRunner answers launchctl from a script: print says the job is
// loaded for the first loaded calls, bootstrap fails with status 5 for
// the first busy calls.
type scriptRunner struct {
	calls  []string
	loaded int
	busy   int
}

func (r *scriptRunner) run(_ context.Context, name string, args ...string) (string, error) {
	r.calls = append(r.calls, strings.Join(append([]string{name}, args...), " "))
	switch args[0] {
	case "print":
		if r.loaded > 0 {
			r.loaded--
			return "state = running", nil
		}
		return "Could not find service", errors.New("exit status 113")
	case "bootstrap":
		if r.busy > 0 {
			r.busy--
			return "Bootstrap failed: 5: Input/output error", errors.New("exit status 5")
		}
	}
	return "", nil
}

func TestInstallDarwinWaitsAndRetries(t *testing.T) {
	s := spec(t, "darwin")
	r := &scriptRunner{loaded: 3, busy: 2}
	var slept time.Duration
	m := Manager{Spec: s, Run: r.run, Sleep: func(d time.Duration) { slept += d }}
	if err := m.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	count := func(prefix string) (n int) {
		for _, c := range r.calls {
			if strings.HasPrefix(c, prefix) {
				n++
			}
		}
		return
	}
	if count("launchctl print") != 4 || count("launchctl bootstrap") != 3 {
		t.Errorf("calls = %q", r.calls)
	}
	// bootstrap never ran before the job was gone.
	lastPrint, firstBoot := -1, -1
	for i, c := range r.calls {
		if strings.HasPrefix(c, "launchctl print") {
			lastPrint = i
		}
		if strings.HasPrefix(c, "launchctl bootstrap") && firstBoot < 0 {
			firstBoot = i
		}
	}
	if firstBoot < lastPrint {
		t.Errorf("bootstrap before the job was gone: %q", r.calls)
	}
	if slept <= 0 {
		t.Error("no waiting")
	}
}

func TestInstallDarwinGivesUp(t *testing.T) {
	s := spec(t, "darwin")
	r := &scriptRunner{loaded: 1 << 20, busy: 1 << 20}
	var slept time.Duration
	m := Manager{Spec: s, Run: r.run, Sleep: func(d time.Duration) { slept += d }}
	err := m.Install(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Input/output error") {
		t.Fatalf("err = %v", err)
	}
	if slept < 10*time.Second || slept > 30*time.Second {
		t.Errorf("slept %v", slept)
	}
}

func TestInstallLinux(t *testing.T) {
	s := spec(t, "linux")
	f := &fakeRunner{out: map[string]string{"systemctl --user is-active " + Unit: "active\n"}}
	m := Manager{Spec: s, Run: f.run}
	if err := m.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"systemctl --user daemon-reload", "systemctl --user enable " + Unit, "systemctl --user restart " + Unit}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q", f.calls)
	}
	if st, _ := m.Status(context.Background()); !strings.HasSuffix(st, ": active") {
		t.Errorf("status = %q", st)
	}
	f.calls = nil
	if err := m.Uninstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	want = []string{"systemctl --user disable --now " + Unit, "systemctl --user daemon-reload"}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Errorf("uninstall calls = %q", f.calls)
	}
}

func TestStart(t *testing.T) {
	t.Run("not installed leaves everything alone", func(t *testing.T) {
		f := &fakeRunner{}
		m := Manager{Spec: spec(t, "linux"), Run: f.run}
		installed, started, err := m.Start(context.Background())
		if installed || started || err != nil || len(f.calls) != 0 {
			t.Errorf("installed=%v started=%v err=%v calls=%q", installed, started, err, f.calls)
		}
		if _, err := os.Stat(m.Spec.UnitPath()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Start wrote a unit: %v", err)
		}
	})
	t.Run("linux active is not touched", func(t *testing.T) {
		s := spec(t, "linux")
		writeUnit(t, s)
		f := &fakeRunner{out: map[string]string{"systemctl --user is-active " + Unit: "active\n"}}
		installed, started, err := Manager{Spec: s, Run: f.run}.Start(context.Background())
		if !installed || started || err != nil || len(f.calls) != 1 {
			t.Errorf("installed=%v started=%v err=%v calls=%q", installed, started, err, f.calls)
		}
	})
	t.Run("linux inactive is started", func(t *testing.T) {
		s := spec(t, "linux")
		writeUnit(t, s)
		f := &fakeRunner{out: map[string]string{"systemctl --user is-active " + Unit: "inactive\n"}}
		installed, started, err := Manager{Spec: s, Run: f.run}.Start(context.Background())
		want := "systemctl --user is-active " + Unit + "|systemctl --user start " + Unit
		if !installed || !started || err != nil || strings.Join(f.calls, "|") != want {
			t.Errorf("installed=%v started=%v err=%v calls=%q", installed, started, err, f.calls)
		}
	})
	t.Run("linux start fails", func(t *testing.T) {
		s := spec(t, "linux")
		writeUnit(t, s)
		f := &fakeRunner{fail: map[string]bool{"systemctl --user start " + Unit: true}}
		if _, _, err := (Manager{Spec: s, Run: f.run}).Start(context.Background()); err == nil {
			t.Error("a failed start was not reported")
		}
	})
	t.Run("darwin running is not touched", func(t *testing.T) {
		s := spec(t, "darwin")
		writeUnit(t, s)
		f := &fakeRunner{out: map[string]string{"launchctl print gui/501/" + Label: "state = running\n\tpid = 7\n"}}
		_, started, err := Manager{Spec: s, Run: f.run}.Start(context.Background())
		if started || err != nil || len(f.calls) != 1 {
			t.Errorf("started=%v err=%v calls=%q", started, err, f.calls)
		}
	})
	t.Run("darwin loaded but idle is kickstarted", func(t *testing.T) {
		s := spec(t, "darwin")
		writeUnit(t, s)
		f := &fakeRunner{out: map[string]string{"launchctl print gui/501/" + Label: "state = waiting\n"}}
		_, started, err := Manager{Spec: s, Run: f.run}.Start(context.Background())
		if !started || err != nil || f.calls[len(f.calls)-1] != "launchctl kickstart gui/501/"+Label {
			t.Errorf("started=%v err=%v calls=%q", started, err, f.calls)
		}
	})
	t.Run("darwin not loaded is bootstrapped", func(t *testing.T) {
		s := spec(t, "darwin")
		writeUnit(t, s)
		f := &fakeRunner{fail: map[string]bool{"launchctl print gui/501/" + Label: true}}
		_, started, err := Manager{Spec: s, Run: f.run}.Start(context.Background())
		if !started || err != nil || f.calls[len(f.calls)-1] != "launchctl bootstrap gui/501 "+s.UnitPath() {
			t.Errorf("started=%v err=%v calls=%q", started, err, f.calls)
		}
	})
}

// writeUnit makes the service look installed.
func writeUnit(t *testing.T, s Spec) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.UnitPath(), []byte("unit"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestStopUnloadsInsteadOfSignalling: launchd's KeepAlive and systemd's
// Restart bring back a daemon that only got a signal, so Stop boots the
// agent out / stops the unit, and does nothing without a unit file.
func TestStopUnloadsInsteadOfSignalling(t *testing.T) {
	t.Run("not installed", func(t *testing.T) {
		f := &fakeRunner{}
		installed, err := Manager{Spec: spec(t, "darwin"), Run: f.run}.Stop(context.Background())
		if installed || err != nil || len(f.calls) != 0 {
			t.Errorf("installed=%v err=%v calls=%q", installed, err, f.calls)
		}
	})
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			s := spec(t, goos)
			if err := os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.UnitPath(), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			f := &fakeRunner{}
			installed, err := Manager{Spec: s, Run: f.run}.Stop(context.Background())
			if !installed || err != nil {
				t.Fatalf("installed=%v err=%v", installed, err)
			}
			want := "systemctl --user stop " + Unit
			if goos == "darwin" {
				want = "launchctl print gui/501/" + Label + "|launchctl bootout gui/501/" + Label
			}
			if strings.Join(f.calls, "|") != want {
				t.Errorf("calls = %q, want %q", f.calls, want)
			}
		})
	}
}

// TestRestartInOneStep: the service's daemon restarts with kickstart -k /
// systemctl restart, never bootout + bootstrap; Runs says whether the
// service runs it (a pid in launchctl print, systemd active).
func TestRestartInOneStep(t *testing.T) {
	for goos, want := range map[string]string{
		"linux":  "systemctl --user restart " + Unit,
		"darwin": "launchctl kickstart -k gui/501/" + Label,
	} {
		f := &fakeRunner{}
		if err := (Manager{Spec: spec(t, goos), Run: f.run}).Restart(context.Background()); err != nil || strings.Join(f.calls, "|") != want {
			t.Errorf("%s: err=%v calls=%q, want %q", goos, err, f.calls, want)
		}
	}
	print := "launchctl print gui/501/" + Label
	active := "systemctl --user is-active " + Unit
	for _, tc := range []struct {
		name, goos string
		f          *fakeRunner
		want       bool
	}{
		{"darwin running", "darwin", &fakeRunner{out: map[string]string{print: "state = running\n\tpid = 7\n"}}, true},
		{"darwin loaded, no pid", "darwin", &fakeRunner{out: map[string]string{print: "state = waiting\n"}}, false},
		{"darwin not loaded", "darwin", &fakeRunner{fail: map[string]bool{print: true}}, false},
		{"linux active", "linux", &fakeRunner{out: map[string]string{active: "active\n"}}, true},
		{"linux inactive", "linux", &fakeRunner{out: map[string]string{active: "inactive\n"}}, false},
	} {
		if got := (Manager{Spec: spec(t, tc.goos), Run: tc.f.run}).Runs(context.Background()); got != tc.want {
			t.Errorf("%s: Runs = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestUnitsRestartOnCrashAndUseStdioPath: the launchd agent keeps the
// daemon alive and the systemd unit restarts it on failure; both send
// stdout/stderr to StdioPath and run serve --background.
func TestUnitsRestartOnCrashAndUseStdioPath(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		s := spec(t, goos)
		s.StdioPath = filepath.Join(s.Home, ".local", "share", "sheepdog", "logs", "stdio.log")
		data, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		wants := []string{"<key>KeepAlive</key>\n\t<true/>", "<string>" + s.StdioPath + "</string>", "<string>--background</string>"}
		if goos == "linux" {
			wants = []string{"Restart=on-failure", "StandardOutput=append:" + s.StdioPath, "StandardError=append:" + s.StdioPath, "serve --background"}
		}
		for _, w := range wants {
			if !strings.Contains(text, w) {
				t.Errorf("%s unit lacks %q:\n%s", goos, w, text)
			}
		}
	}
}

func TestAugmentPATHPreservesShimsAndAppendsFallbacks(t *testing.T) {
	home := "/Users/dev"
	shim := "/Users/dev/.local/share/mise/shims"
	nvm := "/Users/dev/.nvm/versions/node/v22/bin"
	cur := shim + ":" + nvm + ":/usr/bin:/bin"
	look := func(name string) (string, error) {
		switch name {
		case "hc":
			return "/Users/dev/custom-hc/bin/hc", nil
		case "tailscale":
			return "/Applications/Tailscale.app/Contents/MacOS/Tailscale", nil
		default:
			return "", os.ErrNotExist
		}
	}
	got := AugmentPATH(cur, home, "darwin", []string{"/opt/sheepdog/bin/sheepdog"}, look)
	parts := strings.Split(got, ":")
	if len(parts) < 6 || parts[0] != shim || parts[1] != nvm {
		t.Fatalf("version-manager shims did not stay first: %v", parts)
	}
	for _, want := range []string{
		"/opt/sheepdog/bin",
		"/Users/dev/custom-hc/bin",
		"/Applications/Tailscale.app/Contents/MacOS",
		"/Users/dev/.local/bin",
		"/opt/homebrew/bin",
		"/usr/local/bin",
	} {
		if !PATHContains(got, want) {
			t.Errorf("augmented PATH %q missing %q", got, want)
		}
	}
}

func TestInstalledPATHReadsDarwinAndLinuxUnits(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		s := spec(t, goos)
		s.PATH = "/Users/dev/my shims:/usr/local/bin:/usr/bin:/bin"
		data, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.UnitPath(), data, 0o644); err != nil {
			t.Fatal(err)
		}
		got, ok := (Manager{Spec: s}).InstalledPATH()
		if !ok || got != s.PATH {
			t.Errorf("%s InstalledPATH() = %q, %v; want %q", goos, got, ok, s.PATH)
		}
	}
}

// A login without a systemd user session (a container, an su shell) must
// not keep the new unit file: `sheepdog start` would then hand over to a
// service systemd cannot run. An earlier unit file is put back as it was.
func TestInstallLinuxNoUserSessionRollsBack(t *testing.T) {
	const noBus = "Failed to connect to bus: No medium found"
	for _, hadUnit := range []bool{false, true} {
		s := spec(t, "linux")
		if hadUnit {
			if err := os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.UnitPath(), []byte("old unit"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := "systemctl --user daemon-reload"
		f := &fakeRunner{fail: map[string]bool{cmd: true}, out: map[string]string{cmd: noBus}}
		err := (Manager{Spec: s, Run: f.run}).Install(context.Background())
		if !errors.Is(err, ErrNoUserSession) {
			t.Fatalf("hadUnit=%v: err = %v, want ErrNoUserSession", hadUnit, err)
		}
		// The error says what happened to the unit file, nothing more.
		say := map[bool]string{false: "the new unit file was removed", true: "the previous unit file was put back"}[hadUnit]
		if !strings.Contains(err.Error(), say) {
			t.Errorf("hadUnit=%v: err %q does not say %q", hadUnit, err, say)
		}
		data, rerr := os.ReadFile(s.UnitPath())
		switch {
		case hadUnit && string(data) != "old unit":
			t.Errorf("previous unit not restored: %q, %v", data, rerr)
		case !hadUnit && !errors.Is(rerr, os.ErrNotExist):
			t.Errorf("new unit file left behind: %v", rerr)
		}
	}
}

// A container with no systemctl at all is the same case: no user session
// to install into, said the same way.
func TestInstallLinuxWithoutSystemctl(t *testing.T) {
	run := func(_ context.Context, name string, _ ...string) (string, error) {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound} // what os/exec returns
	}
	if err := (Manager{Spec: spec(t, "linux"), Run: run}).Install(context.Background()); !errors.Is(err, ErrNoUserSession) {
		t.Errorf("err = %v, want ErrNoUserSession", err)
	}
}

// A unit of another config is another Sheepdog's: starting it for this config
// waits for a daemon that never comes.
func TestForConfig(t *testing.T) {
	const def = "/home/dev/.config/sheepdog/config.toml"
	for _, goos := range []string{"linux", "darwin"} {
		for _, tc := range []struct {
			unit, ask string
			want      bool
		}{
			{"", "", true}, {"", def, true}, {def, "", true}, {"/my dir/a.toml", "/my dir/a.toml", true},
			{"", "/a.toml", false}, {"/a.toml", "", false}, {"/a.toml", "/b.toml", false}, {"/a.toml.old", "/a.toml", false},
		} {
			s := Spec{OS: goos, Home: t.TempDir(), Binary: "/bin/sheepdog", EnvFile: "/x.env", ConfigPath: tc.unit}
			unit, err := s.Render()
			if err := errors.Join(err, os.MkdirAll(filepath.Dir(s.UnitPath()), 0o755), os.WriteFile(s.UnitPath(), unit, 0o644)); err != nil {
				t.Fatal(err)
			}
			s.ConfigPath = tc.ask
			if got := (Manager{Spec: s}).ForConfig(def); got != tc.want {
				t.Errorf("%s: unit of %q asked for %q: %v", goos, tc.unit, tc.ask, got)
			}
		}
	}
}
