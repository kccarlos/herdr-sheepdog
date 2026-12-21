package onboard

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

type fakeFSInfo struct {
	name string
	dir  bool
}

func (f fakeFSInfo) Name() string { return f.name }
func (f fakeFSInfo) Size() int64  { return 0 }
func (f fakeFSInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir | 0o755
	}
	return 0o644
}
func (f fakeFSInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFSInfo) IsDir() bool        { return f.dir }
func (f fakeFSInfo) Sys() any           { return nil }

type fakeProbe struct {
	goos    string
	home    string
	env     map[string]string
	paths   map[string]bool
	dirs    map[string]bool
	files   map[string]string
	sockets map[string]bool
}

func (f *fakeProbe) probe() Probe {
	return Probe{
		GOOS: f.goos,
		Home: f.home,
		Getenv: func(k string) string {
			return f.env[k]
		},
		LookPath: func(name string) (string, error) {
			if f.paths[name] {
				return "/fake/bin/" + name, nil
			}
			return "", fs.ErrNotExist
		},
		Stat: func(name string) (fs.FileInfo, error) {
			if f.dirs[name] {
				return fakeFSInfo{name: filepath.Base(name), dir: true}, nil
			}
			if _, ok := f.files[name]; ok {
				return fakeFSInfo{name: filepath.Base(name)}, nil
			}
			return nil, fs.ErrNotExist
		},
		ReadFile: func(name string) ([]byte, error) {
			body, ok := f.files[name]
			if !ok {
				return nil, fs.ErrNotExist
			}
			return []byte(body), nil
		},
		SocketAnswers: func(name string) bool {
			return f.sockets[name]
		},
	}
}

func testPanel(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, body := range files {
		out[name] = &fstest.MapFile{Data: []byte(body), Mode: 0o644}
	}
	return out
}

func testHerdr() config.Herdr {
	return config.Herdr{
		Backend:  config.HerdrBackendAuto,
		Socket:   "/fake/old.sock",
		HCSocket: "/fake/hc.sock",
	}
}

func TestDetect(t *testing.T) {
	panel := testPanel(map[string]string{
		"mods/sheepdog/main.js":       "main",
		"mods/sheepdog/model/view.js": "view",
	})
	for _, tc := range []struct {
		name  string
		probe *fakeProbe
		want  Environment
	}{
		{
			name: "herdr-tui only on linux",
			probe: &fakeProbe{
				goos: "linux", home: "/fake/home",
				paths:   map[string]bool{"herdr": true},
				sockets: map[string]bool{"/fake/old.sock": true},
			},
			want: Environment{
				OS: "linux", OldHerdr: Presence{Installed: true, Answers: true},
				HerdrAppHome: "/fake/home/.config/herdr-app", ShownLayout: "main", Panel: PanelNotApplicable,
			},
		},
		{
			name: "herdr-core only with a custom app home",
			probe: &fakeProbe{
				goos: "linux", home: "/fake/home",
				env:     map[string]string{"HERDR_APP_HOME": "/custom/herdr-app"},
				paths:   map[string]bool{"hc": true, "herdr-app": true},
				dirs:    map[string]bool{"/custom/herdr-app/mods/sheepdog": true},
				sockets: map[string]bool{"/fake/hc.sock": true},
			},
			want: Environment{
				OS: "linux", HerdrCore: Presence{Installed: true, Answers: true},
				HerdrApp: true, HerdrAppHome: "/custom/herdr-app", ShownLayout: "main", Panel: PanelOutdated,
			},
		},
		{
			name: "herdr-app without a panel",
			probe: &fakeProbe{
				goos: "linux", home: "/fake/home",
				paths: map[string]bool{"herdr-app": true},
			},
			want: Environment{
				OS: "linux", HerdrApp: true, HerdrAppHome: "/fake/home/.config/herdr-app", ShownLayout: "main", Panel: PanelMissing,
			},
		},
		{
			name: "both on darwin, apps and current panel",
			probe: &fakeProbe{
				goos: "darwin", home: "/fake/home",
				env:   map[string]string{"HERDR_APP_HOME": "/fake/app-home"},
				paths: map[string]bool{"herdr": true, "herdr-core": true},
				dirs: map[string]bool{
					"/Applications/Herdr.app": true, "/Applications/Sheepdog.app": true,
					"/fake/app-home/mods/sheepdog": true,
				},
				files: map[string]string{
					"/fake/app-home/mods/sheepdog/main.js":       "main",
					"/fake/app-home/mods/sheepdog/model/view.js": "view",
					"/fake/app-home/mods/sheepdog/extra.txt":     "kept",
				},
				sockets: map[string]bool{"/fake/old.sock": true, "/fake/hc.sock": true},
			},
			want: Environment{
				OS:       "darwin",
				OldHerdr: Presence{Installed: true, Answers: true}, HerdrCore: Presence{Installed: true, Answers: true},
				HerdrApp: true, HerdrAppHome: "/fake/app-home", ShownLayout: "main", Panel: PanelCurrent, SheepdogApp: true,
			},
		},
		{
			name: "outdated panel is not fooled by extras",
			probe: &fakeProbe{
				goos: "darwin", home: "/fake/home",
				paths: map[string]bool{"herdr-app": true},
				dirs:  map[string]bool{"/fake/home/.config/herdr-app/mods/sheepdog": true},
				files: map[string]string{
					"/fake/home/.config/herdr-app/mods/sheepdog/main.js":       "main",
					"/fake/home/.config/herdr-app/mods/sheepdog/model/view.js": "old",
					"/fake/home/.config/herdr-app/mods/sheepdog/gpui-kit.d.ts": "extra",
				},
			},
			want: Environment{
				OS: "darwin", HerdrApp: true, HerdrAppHome: "/fake/home/.config/herdr-app", ShownLayout: "main", Panel: PanelOutdated,
			},
		},
		{
			name: "linux ignores app bundles",
			probe: &fakeProbe{
				goos: "linux", home: "/fake/home",
				dirs: map[string]bool{
					"/Applications/Herdr.app": true, "/Applications/Sheepdog.app": true,
				},
			},
			want: Environment{
				OS: "linux", HerdrAppHome: "/fake/home/.config/herdr-app", ShownLayout: "main", Panel: PanelNotApplicable,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Detect(config.Config{Herdr: testHerdr()}, tc.probe.probe(), panel)
			if got != tc.want {
				t.Errorf("Detect() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDetectHerdrAppLayout(t *testing.T) {
	const home = "/fake/app-home"
	docked := `{"id":"root","type":"row","children":[{"id":"panel","type":"block","content":{"mod":"sheepdog"}}]}`
	notDocked := `{"id":"root","type":"row","children":[{"id":"main","type":"block","content":{"mod":"tabs"}}]}`
	wantLayout := []byte(docked)
	for _, tc := range []struct {
		name   string
		files  map[string]string
		shown  string
		docked bool
	}{
		{name: "shared absent", shown: "main"},
		{name: "shared present", files: map[string]string{
			home + "/shared.json": `{"layout":"work"}`,
		}, shown: "work"},
		{name: "shown layout without the panel", files: map[string]string{
			home + "/shared.json":       `{"layout":"work"}`,
			home + "/layouts/work.json": notDocked,
		}, shown: "work"},
		{name: "shown layout docks the panel", files: map[string]string{
			home + "/shared.json":         `{"layout":"custom"}`,
			home + "/layouts/custom.json": docked,
		}, shown: "custom", docked: true},
		{name: "sheepdog layout missing", files: map[string]string{
			home + "/shared.json":       `{"layout":"work"}`,
			home + "/layouts/work.json": notDocked,
		}, shown: "work"},
		{name: "sheepdog layout current", files: map[string]string{
			home + "/shared.json":           `{"layout":"sheepdog"}`,
			home + "/layouts/sheepdog.json": string(wantLayout),
		}, shown: "sheepdog", docked: true},
		{name: "sheepdog layout resized is still current", files: map[string]string{
			home + "/shared.json":           `{"layout":"sheepdog"}`,
			home + "/layouts/sheepdog.json": `{"id":"root","type":"row","active":"panel","children":[{"id":"panel","type":"block","size":{"px":420},"hidden":true,"content":{"mod":"sheepdog"}}]}`,
		}, shown: "sheepdog", docked: true},
		{name: "sheepdog layout different", files: map[string]string{
			home + "/shared.json":           `{"layout":"work"}`,
			home + "/layouts/work.json":     notDocked,
			home + "/layouts/sheepdog.json": `{"id":"root","type":"row"}`,
		}, shown: "work"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &fakeProbe{
				goos: "linux", home: "/fake/home",
				env:   map[string]string{"HERDR_APP_HOME": home},
				paths: map[string]bool{"herdr-app": true},
				files: tc.files,
			}
			got := Detect(config.Config{Herdr: testHerdr()}, probe.probe(), testPanel(nil))
			if got.ShownLayout != tc.shown || got.PanelDocked != tc.docked {
				t.Errorf("layout detection = shown %q docked %v, want %q %v",
					got.ShownLayout, got.PanelDocked, tc.shown, tc.docked)
			}
		})
	}
}

func TestAdviseBackend(t *testing.T) {
	old := Presence{Installed: true, Answers: true}
	core := Presence{Installed: true, Answers: true}
	installedOld := Presence{Installed: true}
	installedCore := Presence{Installed: true}
	for _, tc := range []struct {
		name    string
		backend string
		env     Environment
		want    BackendAdvice
	}{
		{name: "already herdr", backend: config.HerdrBackendHerdr, env: Environment{OldHerdr: old, HerdrCore: core}},
		{name: "already hc", backend: config.HerdrBackendHC, env: Environment{OldHerdr: old, HerdrCore: core}},
		{name: "auto both default old", env: Environment{OldHerdr: old, HerdrCore: core}, want: BackendAdvice{Ask: true, Default: config.HerdrBackendHerdr, Why: "Both are running, and auto would pick herdr-tui."}},
		{name: "auto both with app default core", env: Environment{OldHerdr: old, HerdrCore: core, HerdrApp: true}, want: BackendAdvice{Ask: true, Default: config.HerdrBackendHC, Why: "Both are running, and auto would pick herdr-tui."}},
		{name: "auto core answers", env: Environment{HerdrCore: core, OldHerdr: installedOld}, want: BackendAdvice{Set: config.HerdrBackendHC, Why: "Only herdr-core is running, so Sheepdog uses it."}},
		{name: "auto old answers with app and core installed", env: Environment{OldHerdr: old, HerdrCore: installedCore, HerdrApp: true}, want: BackendAdvice{Set: config.HerdrBackendHerdr, Why: "Only herdr-tui is running, so Sheepdog uses it."}},
		{name: "auto old answers alone", env: Environment{OldHerdr: old}, want: BackendAdvice{Set: config.HerdrBackendHerdr, Why: "Only herdr-tui is running, so Sheepdog uses it."}},
		{name: "auto neither core installed", env: Environment{HerdrCore: installedCore}, want: BackendAdvice{Set: config.HerdrBackendHC, Why: "Only herdr-core is installed, so Sheepdog uses it."}},
		{name: "auto neither old installed", env: Environment{OldHerdr: installedOld}, want: BackendAdvice{Set: config.HerdrBackendHerdr, Why: "Only herdr-tui is installed, so Sheepdog uses it."}},
		{name: "auto neither both installed is left to auto", env: Environment{OldHerdr: installedOld, HerdrCore: installedCore, HerdrApp: true}, want: BackendAdvice{Why: "Both are installed and neither is running: Sheepdog uses whichever starts first."}},
		{name: "auto nothing"},
		{name: "empty both is auto", env: Environment{OldHerdr: old, HerdrCore: core}, want: BackendAdvice{Ask: true, Default: config.HerdrBackendHerdr, Why: "Both are running, and auto would pick herdr-tui."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{Herdr: config.Herdr{Backend: tc.backend}}
			if got := AdviseBackend(cfg, tc.env); got != tc.want {
				t.Errorf("AdviseBackend() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestInstallPanel(t *testing.T) {
	panel := testPanel(map[string]string{
		"mods/sheepdog/main.js":     "version one",
		"mods/sheepdog/ui/panel.js": "panel one",
		"mods/sheepdog/mod.json":    `{"place":"right"}`,
		"mods/sheepdog/logo.svg":    "<svg/>",
	})
	home := t.TempDir()
	if err := InstallPanel(home, panel); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"mods/sheepdog/main.js":     "version one",
		"mods/sheepdog/ui/panel.js": "panel one",
	} {
		got, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"mods", "mods/sheepdog", "mods/sheepdog/ui"} {
		st, err := os.Stat(filepath.Join(home, filepath.FromSlash(name)))
		if err != nil || st.Mode().Perm() != 0o755 {
			t.Errorf("%s mode = %v, %v; want 0755", name, st.Mode().Perm(), err)
		}
	}
	st, err := os.Stat(filepath.Join(home, "mods/sheepdog/main.js"))
	if err != nil || st.Mode().Perm() != 0o644 {
		t.Errorf("main.js mode = %v, %v; want 0644", st.Mode().Perm(), err)
	}

	extra := filepath.Join(home, "mods/sheepdog/README.md")
	if err := os.WriteFile(extra, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	panel["mods/sheepdog/main.js"].Data = []byte("version two")
	if err := InstallPanel(home, panel); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(home, "mods/sheepdog/main.js")); string(got) != "version two" {
		t.Errorf("updated main.js = %q", got)
	}
	if got, _ := os.ReadFile(extra); string(got) != "mine" {
		t.Errorf("extra file = %q", got)
	}

	p := Probe{
		GOOS: "linux", Home: home,
		Getenv: func(k string) string {
			if k == "HERDR_APP_HOME" {
				return home
			}
			return ""
		},
		LookPath: func(name string) (string, error) {
			if name == "herdr-app" {
				return "/fake/herdr-app", nil
			}
			return "", fs.ErrNotExist
		},
		Stat:          os.Stat,
		ReadFile:      os.ReadFile,
		SocketAnswers: func(string) bool { return false },
	}
	if got := Detect(config.Config{Herdr: testHerdr()}, p, panel).Panel; got != PanelCurrent {
		t.Errorf("panel after install = %v, want current", got)
	}
}

func TestDoctorWarnsOnEnvOverridesAndMinimalServicePATH(t *testing.T) {
	cfg := config.Default()
	cfg.Herdr = testHerdr()
	cfg.Push.Mode = config.PushModeOff
	cfg.Web.Port = -1
	env := Environment{
		OS:           "darwin",
		HerdrApp:     true,
		HerdrAppHome: "/tmp/custom-app",
		ShownLayout:  "sheepdog",
		PanelDocked:  true,
		Panel:        PanelCurrent,
		SheepdogApp:  true,
	}
	rs := Doctor(context.Background(), cfg, DoctorOptions{
		Environment:      &env,
		Home:             "/Users/dev",
		HerdrAppHomeEnv:  "/tmp/custom-app",
		HCSessionEnv:     "scratch",
		ServiceInstalled: true,
		ServicePATH:      "/usr/bin:/bin",
	})
	byName := map[string]Result{}
	for _, r := range rs {
		byName[r.Name] = r
	}
	if r := byName["HERDR_APP_HOME"]; r.Status != Warn || !strings.Contains(r.Detail, "/tmp/custom-app") {
		t.Errorf("HERDR_APP_HOME check = %+v", r)
	}
	if r := byName["HC_SESSION"]; r.Status != Warn || !strings.Contains(r.Detail, "scratch") {
		t.Errorf("HC_SESSION check = %+v", r)
	}
	if r := byName["login service"]; r.Status != Warn || !strings.Contains(r.Fix, "sheepdog service install") {
		t.Errorf("login service check = %+v", r)
	}
}

func TestDoctorEnvironmentResults(t *testing.T) {
	cfg := config.Default()
	cfg.Herdr = testHerdr()
	cfg.Push.Mode = config.PushModeOff
	cfg.Gemini.APIKeys = nil
	cfg.Web.Port = -1 // make the port check fail locally without dialing a real daemon
	env := Environment{
		OS: "darwin", OldHerdr: Presence{Installed: true, Answers: true},
		HerdrCore: Presence{Installed: true, Answers: true}, HerdrApp: true, ShownLayout: "main", Panel: PanelMissing,
	}
	byName := map[string]Result{}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Environment: &env}) {
		byName[r.Name] = r
	}
	if r := byName["herdr-app panel"]; r.Status != Warn || r.Fix != "sheepdog setup installs it" {
		t.Errorf("missing panel = %+v", r)
	}
	if r, ok := byName["herdr-app layout"]; ok {
		t.Errorf("missing panel produced a layout check: %+v", r)
	}
	if r := byName["Sheepdog.app"]; r.Status != Warn || r.Fix != "brew install --cask kccarlos/tap/sheepdog-app" {
		t.Errorf("missing app = %+v", r)
	}
	if r := byName["herdr backend"]; r.Status != Warn || r.Fix != "run sheepdog setup to choose" {
		t.Errorf("backend advice = %+v", r)
	}
	// Under auto, one herdr running (or installed) needs no pin: the daemon
	// takes it, so doctor does not warn.
	oneEnv := Environment{OS: "linux", OldHerdr: Presence{Installed: true, Answers: true}}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Environment: &oneEnv}) {
		if r.Name == "herdr backend" {
			t.Errorf("only herdr-tui running produced backend advice: %+v", r)
		}
	}

	env.Panel, env.SheepdogApp = PanelCurrent, true
	cfg.Herdr.Backend = config.HerdrBackendHC
	byName = map[string]Result{}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Environment: &env}) {
		byName[r.Name] = r
	}
	if r := byName["herdr-app panel"]; r.Status != OK || !strings.Contains(r.Detail, "matches") {
		t.Errorf("current panel = %+v", r)
	}
	if r := byName["Sheepdog.app"]; r.Status != OK {
		t.Errorf("installed app = %+v", r)
	}
	if r := byName["herdr-app layout"]; r.Status != Warn ||
		r.Detail != "the panel is installed but not docked in the layout herdr-app shows (main)" ||
		r.Fix != "sheepdog setup switches to the Sheepdog layout, or open the panel and choose Copy my layout" {
		t.Errorf("undocked panel = %+v", r)
	}
	if r, ok := byName["herdr backend"]; ok {
		t.Errorf("explicit backend produced advice: %+v", r)
	}

	env.PanelDocked = true
	byName = map[string]Result{}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Environment: &env}) {
		byName[r.Name] = r
	}
	if r, ok := byName["herdr-app layout"]; ok {
		t.Errorf("docked panel produced a layout warning: %+v", r)
	}

	env = Environment{OS: "linux", Panel: PanelNotApplicable}
	byName = map[string]Result{}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Environment: &env}) {
		byName[r.Name] = r
	}
	if r := byName["herdr-app panel"]; r.Status != Skip || r.Detail != "herdr-app not found" {
		t.Errorf("not applicable panel = %+v", r)
	}
	if r, ok := byName["Sheepdog.app"]; ok {
		t.Errorf("linux produced Sheepdog.app result: %+v", r)
	}
}

// TestSystemLingerTimesOut: a stuck loginctl (dbus not answering) must end at
// the timeout with an error, not hang doctor.
func TestSystemLingerTimesOut(t *testing.T) {
	stuck := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := systemLinger(context.Background(), 20*time.Millisecond, stuck)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want the deadline", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("systemLinger did not return after its timeout")
	}
}

// TestDoctorWarnsWhenLingerIsOff: on Linux with the login service installed,
// a user whose systemd lingering is off loses the daemon at logout. The
// reader is injected, so no systemd is needed; macOS and a machine where
// lingering is on or unreadable get no result.
func TestDoctorWarnsWhenLingerIsOff(t *testing.T) {
	cfg := config.Default()
	cfg.Herdr = testHerdr()
	cfg.Push.Mode = config.PushModeOff
	cfg.Web.Port = -1
	run := func(goos string, installed bool, linger func(context.Context) (bool, string, error)) (Result, bool) {
		env := Environment{OS: goos}
		for _, r := range Doctor(context.Background(), cfg, DoctorOptions{
			Environment: &env, Home: "/home/dev", ServiceInstalled: installed,
			ServicePATH: "/home/dev/.local/bin:/usr/bin", Linger: linger,
		}) {
			if r.Name == "systemd linger" {
				return r, true
			}
		}
		return Result{}, false
	}
	off := func(context.Context) (bool, string, error) { return false, "dev", nil }

	r, ok := run("linux", true, off)
	if !ok || r.Status != Warn || r.Fix != "run: loginctl enable-linger dev" || !strings.Contains(r.Detail, "log out") {
		t.Errorf("linger off on linux = %+v (present=%v)", r, ok)
	}
	for name, got := range map[string]func() (Result, bool){
		"macOS":              func() (Result, bool) { return run("darwin", true, off) },
		"service not set up": func() (Result, bool) { return run("linux", false, off) },
		"linger on": func() (Result, bool) {
			return run("linux", true, func(context.Context) (bool, string, error) { return true, "dev", nil })
		},
		"unreadable": func() (Result, bool) {
			return run("linux", true, func(context.Context) (bool, string, error) { return false, "", errors.New("no loginctl") })
		},
		"no reader": func() (Result, bool) { return run("linux", true, nil) },
	} {
		if r, ok := got(); ok {
			t.Errorf("%s: unexpected linger result %+v", name, r)
		}
	}

	for in, want := range map[string]bool{"yes\n": true, "no\n": false} {
		if got, err := ParseLinger(in); err != nil || got != want {
			t.Errorf("ParseLinger(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseLinger(""); err == nil {
		t.Error("ParseLinger of empty output did not fail")
	}
}
