package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// setupNIEnv isolates a setup --non-interactive run: the fake key API and
// login service, a closed web port (no daemon on this machine is asked),
// and the env settings a run loads into the process put back afterwards.
func setupNIEnv(t *testing.T) (dir string, calls *[]string) {
	t.Helper()
	api := fakeKeyAPI(t)
	noOnboardKeys(t)
	_, calls = fakeService(t)
	origExe, origOS := osExecutable, runtimeGOOS
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	runtimeGOOS = "linux" // systemd: the fake service answers at once (launchd's install waits for the job)
	t.Cleanup(func() { osExecutable, runtimeGOOS = origExe, origOS })
	unsetEnv(t, "GEMINI_API_KEY", "DEEPSEEK_API_KEY", "SHEEPDOG_BRAIN_MODEL", "SHEEPDOG_HERDR_BACKEND", "SHEEPDOG_WEB_BIND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_VOICE_PROVIDER", "SHEEPDOG_VOICE_ENABLED")
	t.Setenv("SHEEPDOG_WEB_PORT", strconv.Itoa(freePort(t)))
	t.Setenv("SHEEPDOG_DEEPSEEK_BASE_URL", api) // the fake, which rejects any DeepSeek key: none leaves this machine
	t.Setenv("PATH", t.TempDir())               // no herdr of this machine's
	// Nor its running herdr-core, which answers on its default socket.
	t.Setenv("HC_SOCKET", filepath.Join(t.TempDir(), "no-hc.sock"))
	return t.TempDir(), calls
}

// setup --non-interactive is what an agent runs: no question is asked,
// the key comes from the environment (the person saved it), init's model
// flags pass through, and each choice is a flag that lands in the env
// file or the login service. A run without --card keeps the models, and
// one without --phone-access or --service leaves both as they are.
func TestSetupNonInteractive(t *testing.T) {
	dir, calls := setupNIEnv(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-test-0123456789")
	bin := t.TempDir() // herdr-core installed, not running
	if err := os.WriteFile(filepath.Join(bin, "hc"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cfgPath := filepath.Join(dir, "config.toml")
	port := os.Getenv("SHEEPDOG_WEB_PORT")
	fakePhoneDaemon(t, filepath.Join(dir, ".env"), "") // the service's
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--card", "recommended", "--skip-validate", "--herdr", "hc", "--phone-access", "on", "--service", "on"}, strings.NewReader(""), &out, &errb)
	t.Setenv("SHEEPDOG_WEB_PORT", port) // no daemon below
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	env, err := onboard.ReadEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if env["SHEEPDOG_HERDR_BACKEND"] != "hc" || env["SHEEPDOG_WEB_BIND"] != onboard.PhoneBind || env["GEMINI_API_KEY"] != initGeminiKey {
		t.Errorf("env file: backend %q bind %q key saved %v", env["SHEEPDOG_HERDR_BACKEND"], env["SHEEPDOG_WEB_BIND"], env["GEMINI_API_KEY"] != "")
	}
	if c := strings.Join(*calls, "\n"); !strings.Contains(c, "enable") && !strings.Contains(c, "bootstrap") {
		t.Errorf("the login service was not installed: %v", *calls)
	}
	s := out.String()
	if strings.Contains(s+errb.String(), "no herdr-tui on PATH") {
		t.Errorf("--herdr hc, but init checked herdr-tui:\n%s%s", s, errb.String())
	}
	for _, want := range []string{"will be saved without checking it", "Start at login: on.", "sheepdog doctor --json", "sheepdog pair"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s+errb.String(), initGeminiKey) {
		t.Error("the key was printed")
	}

	for _, run := range []struct {
		args       []string
		bind, pair string
	}{
		{[]string{"--skip-validate", "--start=false"}, onboard.PhoneBind, "sheepdog pair"},
		{[]string{"--phone-access", "off", "--start=false", "--env-file", filepath.Join(dir, ".env")}, "127.0.0.1", ""},
	} {
		unsetEnv(t, "SHEEPDOG_WEB_BIND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_BRAIN_MODEL")
		before := len(*calls)
		out.Reset()
		if code := runSetup(context.Background(), append([]string{"--non-interactive", "--config", cfgPath}, run.args...), strings.NewReader(""), &out, &errb); code != 0 {
			t.Fatalf("%v: exit %d\n%s\n%s", run.args, code, out.String(), errb.String())
		}
		env, _ = onboard.ReadEnvFile(filepath.Join(dir, ".env"))
		s := out.String()
		if env["SHEEPDOG_BRAIN_PROVIDER"] != "deepseek" || !strings.Contains(s, "Models: keeping") || env["SHEEPDOG_WEB_BIND"] != run.bind || len(*calls) != before || strings.Contains(s, "sheepdog pair") != (run.pair != "") {
			t.Errorf("%v: brain %q bind %q service calls %v\n%s", run.args, env["SHEEPDOG_BRAIN_PROVIDER"], env["SHEEPDOG_WEB_BIND"], (*calls)[before:], s+errb.String())
		}
	}
	// --test-tools tests the models it writes: alone there are none.
	errb.Reset()
	if code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--test-tools", "--start=false"}, strings.NewReader(""), &out, &errb); code != 2 || !strings.Contains(errb.String(), "--test-tools") {
		t.Errorf("--test-tools alone: exit %d\n%s", code, errb.String())
	}
}

// A kept setup still needs the keys it uses: a missing one stops the
// run and names the command the person runs. A key it does not use, even
// a rejected one, does not (doctor reports a rejected key).
func TestSetupNonInteractiveKeptModelsNeedTheirKeys(t *testing.T) {
	for _, tc := range []struct {
		name, card, drop, set, want string // want "": exit 0
	}{
		{"free, its gemini key missing", "free", "GEMINI_API_KEY", "", "sheepdog keys set gemini"},
		{"recommended, its deepseek key missing", "recommended", "DEEPSEEK_API_KEY", "", "sheepdog keys set deepseek"},
		{"recommended, its gemini key missing", "recommended", "GEMINI_API_KEY", "", "sheepdog keys set gemini"},
		{"free, an unused deepseek key rejected", "free", "", "DEEPSEEK_API_KEY", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
			t.Setenv("GEMINI_API_KEY", initGeminiKey)
			t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-test-0123456789")
			var out, errb strings.Builder
			if code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--card", tc.card, "--skip-validate", "--start=false"}, strings.NewReader(""), &out, &errb); code != 0 {
				t.Fatalf("first run exit %d\n%s\n%s", code, out.String(), errb.String())
			}
			env, err := os.ReadFile(envPath)
			if err != nil {
				t.Fatal(err)
			}
			var kept []string
			for _, line := range strings.Split(string(env), "\n") {
				if tc.drop == "" || !strings.HasPrefix(line, tc.drop+"=") {
					kept = append(kept, line)
				}
			}
			if err := os.WriteFile(envPath, []byte(strings.Join(kept, "\n")), 0o600); err != nil {
				t.Fatal(err)
			}
			unsetEnv(t, "GEMINI_API_KEY", "DEEPSEEK_API_KEY", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_BRAIN_MODEL")
			if tc.set != "" {
				t.Setenv(tc.set, "sk-rejected-0123456789") // the fake key API rejects it
			}
			out.Reset()
			errb.Reset()
			code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--start=false"}, strings.NewReader(""), &out, &errb)
			if (code == 0) != (tc.want == "") || !strings.Contains(errb.String(), tc.want) || strings.Contains(out.String()+errb.String(), initGeminiKey) {
				t.Errorf("exit %d, want %q\n%s\n%s", code, tc.want, out.String(), errb.String())
			}
		})
	}
}

// The setup page saves a choice to the env file and may write no config:
// that choice and its model are kept too.
func TestSetupNonInteractiveKeepsAChoiceSavedByThePage(t *testing.T) {
	for _, tc := range []struct{ name, env, provider, model string }{
		{"orchestrator", "SHEEPDOG_BRAIN_PROVIDER=deepseek\nSHEEPDOG_BRAIN_MODEL=deepseek-v4-pro\n", "deepseek", "deepseek-v4-pro"},
		{"voice only", "SHEEPDOG_VOICE_PROVIDER=gemini\n", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
			saved := "GEMINI_API_KEY=" + initGeminiKey + "\nDEEPSEEK_API_KEY=sk-deepseek-test-0123456789\n" + tc.env
			if err := os.WriteFile(envPath, []byte(saved), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errb strings.Builder
			code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--skip-validate", "--start=false"}, strings.NewReader(""), &out, &errb)
			env, err := onboard.ReadEnvFile(envPath)
			if err != nil {
				t.Fatal(err)
			}
			if code != 0 || env["SHEEPDOG_BRAIN_PROVIDER"] != tc.provider || env["SHEEPDOG_BRAIN_MODEL"] != tc.model || !strings.Contains(out.String(), "Models: keeping "+envPath) {
				t.Errorf("exit %d, orchestrator %q, model %q\n%s\n%s", code, env["SHEEPDOG_BRAIN_PROVIDER"], env["SHEEPDOG_BRAIN_MODEL"], out.String(), errb.String())
			}
		})
	}
}

// With no key anywhere, setup by an agent ends well without a voice: for
// --card none, for no card, and over a config file that chooses nothing.
func TestSetupNonInteractiveNoVoice(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		toml string
	}{
		"card none": {args: []string{"--card", "none"}}, "no card": {}, "a config that chooses nothing": {toml: "[web]\nshell = true\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			cfgPath := filepath.Join(dir, "config.toml")
			if tc.toml != "" {
				if err := os.WriteFile(cfgPath, []byte(tc.toml), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out, errb strings.Builder
			code := runSetup(context.Background(), append([]string{"--non-interactive", "--config", cfgPath, "--start=false"}, tc.args...), strings.NewReader(""), &out, &errb)
			env, _ := onboard.ReadEnvFile(filepath.Join(dir, ".env"))
			if code != 0 || env["SHEEPDOG_VOICE_ENABLED"] != "false" || len(env) != 1 {
				t.Errorf("exit %d, saved %v\n%s\n%s", code, names(env), out.String(), errb.String())
			}
		})
	}
}

// Setup run where the keys are not seen (another folder, an agent's shell)
// must not turn off the voice of someone who has one: it stops as without a
// key and saves nothing. --card none still turns it off, and says so.
func TestSetupNonInteractiveKeepsAVoiceItCannotSee(t *testing.T) {
	const wanted = "sheepdog keys set gemini"
	for _, tc := range []struct {
		name, record, state string // the last daemon's record; what the running one answers
		args                []string
		says                string // "" for a new install: exit 0
	}{
		{name: "the last run had its keys in another file", record: `{"path":"/project/.env","had_keys":true}`, says: wanted},
		{name: "running with a voice", state: `{"voice":{"mode":"gemini"}}`, says: wanted},
		{name: "running with an orchestrator only", state: `{"voice":{"mode":"off"},"brain":{"provider":"deepseek"}}`, says: wanted},
		{name: "running, and it does not say", state: "?", says: wanted},
		{name: "running without a key", state: `{"voice":{"mode":"gemini","setup_needed":true}}`},
		{name: "running with both off", state: `{"voice":{"mode":"off"}}`},
		{name: "card none", state: `{"voice":{"mode":"gemini"}}`, args: []string{"--card", "none"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			t.Setenv("SHEEPDOG_DATA_DIR", dir)
			if tc.record != "" {
				if err := os.WriteFile(daemon.EnvRecordFile(dir), []byte(tc.record), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.state != "" {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/api/hello" {
						_, _ = io.WriteString(w, `{"name":"sheepdog"}`)
						return
					}
					_, _ = io.WriteString(w, tc.state)
				}))
				defer srv.Close()
				t.Setenv("SHEEPDOG_WEB_PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:])
			}
			envPath := filepath.Join(dir, ".env")
			var out, errb strings.Builder
			args := append([]string{"--non-interactive", "--config", filepath.Join(dir, "config.toml"), "--start=false"}, tc.args...)
			code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb)
			env, _ := onboard.ReadEnvFile(envPath)
			if tc.says != "" {
				if code != 1 || len(env) != 0 || !strings.Contains(errb.String(), tc.says) {
					t.Errorf("exit %d, saved %v\n%s\n%s", code, names(env), out.String(), errb.String())
				}
				return
			}
			off := strings.Contains(out.String(), "this turns the voice off") && strings.Contains(out.String(), "The orchestrator is off")
			if code != 0 || env["SHEEPDOG_VOICE_ENABLED"] != "false" || off != (tc.args != nil) {
				t.Errorf("exit %d, saved %v, says what goes off %v\n%s\n%s", code, names(env), off, out.String(), errb.String())
			}
		})
	}
}

// A voice card with no key anywhere stops without asking (an agent cannot type
// one) and names the command the person runs; it writes no config.
func TestSetupNonInteractiveMissingKey(t *testing.T) {
	dir, _ := setupNIEnv(t)
	cfgPath := filepath.Join(dir, "config.toml")
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--card", "free", "--config", cfgPath, "--start=false"}, strings.NewReader(""), &out, &errb)
	if code == 0 || !strings.Contains(errb.String(), "sheepdog keys set gemini") || strings.Contains(out.String(), "Gemini API key:") {
		t.Errorf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if _, err := os.Stat(cfgPath); err == nil {
		t.Error("a config was written without a key")
	}
}

// Phone access alone needs no key and picks no models. With no daemon running
// it is saved in the very file the next sheepdog start reads: the last
// daemon's, else the default one, never one beside --config that start ignores.
func TestSetupNonInteractivePhoneAccessAlone(t *testing.T) {
	for _, tc := range []struct {
		name, recorded string // the last daemon's env file; "" for the default one
		args           []string
	}{
		{name: "never started"},
		{name: "last daemon on the default file", recorded: config.DefaultEnvPath()},
		{name: "last daemon on another file", recorded: filepath.Join(t.TempDir(), "x.env")},
		{name: "with another choice", args: []string{"--service", "off"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			t.Setenv("DEEPSEEK_API_KEY", "x") // for the other choice, which keeps the models
			t.Setenv("GEMINI_API_KEY", "x")
			cfgPath, dataDir := filepath.Join(dir, "config.toml"), filepath.Join(dir, "data")
			envPath := cmp.Or(tc.recorded, config.DefaultEnvPath())
			t.Cleanup(func() { _ = os.Remove(config.DefaultEnvPath()) })
			origDefault := configEnvPath // off in these tests: TestMain
			configEnvPath = config.DefaultEnvPath
			t.Cleanup(func() { configEnvPath = origDefault })
			if err := errors.Join(os.WriteFile(cfgPath, []byte(fmt.Sprintf("data_dir = %q\n", dataDir)), 0o600), onboard.SetPhoneAccess(envPath, true)); err != nil {
				t.Fatal(err)
			}
			if tc.recorded != "" {
				if err := daemon.WriteEnvRecord(dataDir, daemon.EnvRecord{Path: tc.recorded}); err != nil {
					t.Fatal(err)
				}
			}
			var out, errb strings.Builder
			args := append([]string{"--non-interactive", "--phone-access", "off", "--config", cfgPath, "--start=false"}, tc.args...)
			code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb)
			if env, _ := onboard.ReadEnvFile(envPath); code != 0 || env["SHEEPDOG_BRAIN_PROVIDER"] != "" || !strings.Contains(out.String(), "saved as off in "+envPath) {
				t.Errorf("exit %d, brain %q\n%s\n%s", code, env["SHEEPDOG_BRAIN_PROVIDER"], out.String(), errb.String())
			}
			orig := spawnDetached
			t.Cleanup(func() { spawnDetached = orig })
			next := ""
			spawnDetached = func(argv, _ []string, _, _ string) (<-chan error, error) {
				if i := slices.Index(argv, "--env-file"); i >= 0 {
					next = argv[i+1]
				}
				return nil, errors.New("not started in this test")
			}
			runStart(context.Background(), []string{"--config", cfgPath}, io.Discard, io.Discard)
			if env, _ := onboard.ReadEnvFile(next); env["SHEEPDOG_WEB_BIND"] != "127.0.0.1" {
				t.Errorf("the next start reads %s with bind %q", next, env["SHEEPDOG_WEB_BIND"])
			}
		})
	}
}

// fakePhoneDaemon is a running daemon on this test's web port that reads
// phone access from envFile when it starts and after each change it is asked
// for; bind, when set, is its environment's, which wins. posts counts changes;
// restart starts it afresh, without that bind.
func fakePhoneDaemon(t *testing.T, envFile, bind string) (posts *atomic.Int32, restart func()) {
	t.Helper()
	origWait := daemonRestartWait
	daemonRestartWait = 20 * time.Second // the tests' default is no wait
	t.Cleanup(func() { daemonRestartWait = origWait })
	posts = new(atomic.Int32)
	var on atomic.Bool
	load := func(bind string) {
		env, _ := onboard.ReadEnvFile(envFile)
		on.Store(cmp.Or(bind, env["SHEEPDOG_WEB_BIND"]) == onboard.PhoneBind)
	}
	load(bind)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/hello":
			_, _ = io.WriteString(w, `{"name":"sheepdog"}`)
		case "/api/setup/phone":
			b, _ := io.ReadAll(r.Body)
			if err := onboard.SetPhoneAccess(envFile, string(b) == `{"enable":true}`); err != nil {
				t.Error(err)
			}
			posts.Add(1)
			load(bind)
			_, _ = io.WriteString(w, `{"ok":true,"restarting":true}`)
		case "/api/setup/state":
			_, _ = fmt.Fprintf(w, `{"boot":"b%d","phone":{"enabled":%t}}`, posts.Load(), on.Load())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("SHEEPDOG_WEB_PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:])
	return posts, func() { load("") }
}

// runUnderService has the login service run the daemon on this test's port,
// with dir/config.toml; a restart through the service calls restart.
func runUnderService(t *testing.T, dir string, restart func()) {
	t.Helper()
	dataDir := filepath.Join(dir, "data")
	home, err := serviceHome()
	if err != nil {
		t.Fatal(err)
	}
	unit := service.Spec{OS: runtimeGOOS, Home: home}.UnitPath()
	lock, lockErr := daemon.Acquire(dataDir)
	if err := errors.Join(lockErr, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(fmt.Sprintf("data_dir = %q\n", dataDir)), 0o600), os.MkdirAll(filepath.Dir(unit), 0o755), os.WriteFile(unit, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Release() })
	old := exec.Command("/bin/sleep", "30") // its pid: a wrong signal hits only this
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = old.Process.Kill(); _ = old.Wait() })
	info := daemon.Info{PID: old.Process.Pid, URL: "http://127.0.0.1:" + os.Getenv("SHEEPDOG_WEB_PORT")}
	if err := lock.Write(info); err != nil {
		t.Fatal(err)
	}
	serviceRunner = func(_ context.Context, _ string, args ...string) (string, error) { // setupNIEnv puts it back
		if slices.Contains(args, "restart") {
			restart()
			info.PID++
			return "", lock.Write(info)
		}
		return "active\n", nil
	}
}

// Setup says phone access is off only when the running daemon says so. The
// daemon saves it in its own env file, which may not be setup's; a bind in its
// environment wins over any file, unless only the running one has it: a full
// restart sheds that; and --start=false leaves it listening.
func TestSetupPhoneAccessIsWhatTheDaemonSays(t *testing.T) {
	for _, tc := range []struct {
		name, bind string
		args       []string
		posts      int32
		service    bool   // the login service runs it, so setup can restart it fully
		stillOn    string // the reason in the failure; "" when it is off
	}{
		{name: "another env file", posts: 1},
		{name: "the environment wins", bind: onboard.PhoneBind, posts: 1, stillOn: "SHEEPDOG_WEB_BIND set where sheepdog is started"},
		{name: "only the running daemon has the bind", bind: onboard.PhoneBind, service: true, posts: 1},
		{name: "not restarted", args: []string{"--start=false"}, stillOn: "without --start=false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := setupNIEnv(t)
			daemonEnvFile := filepath.Join(dir, "x.env")
			if err := onboard.SetPhoneAccess(daemonEnvFile, true); err != nil {
				t.Fatal(err)
			}
			posts, restart := fakePhoneDaemon(t, daemonEnvFile, tc.bind)
			if tc.service {
				runUnderService(t, dir, restart)
			}
			var out, errb strings.Builder
			args := append([]string{"--non-interactive", "--phone-access", "off", "--config", filepath.Join(dir, "config.toml")}, tc.args...)
			code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb)
			if saidOff := strings.Contains(out.String(), "Phone access: off."); saidOff != (tc.stillOn == "") || saidOff != (code == 0) || posts.Load() != tc.posts {
				t.Errorf("exit %d, said off %v, asked the daemon %d times", code, saidOff, posts.Load())
			}
			if e := errb.String(); tc.stillOn != "" && (!strings.Contains(e, "still on") || !strings.Contains(e, tc.stillOn)) || strings.Contains(e, "start at login") {
				t.Errorf("the reason: %s", e)
			}
		})
	}
}

// The choice flags and init's model flags go only with --non-interactive,
// and take only their own values.
func TestSetupChoiceFlagsNeedNonInteractive(t *testing.T) {
	setupNIEnv(t)
	for _, args := range [][]string{
		{"--phone-access", "on"},
		{"--start=false"},
		{"--card", "recommended"},
		{"--skip-validate"},
		{"--non-interactive", "--herdr", "tmux"},
		{"--non-interactive", "--service", "yes"},
		{"--non-interactive", "stray"},
		{"--non-interactive", "--service", "on", "--start=false"}, // the login service starts it anyway
	} {
		var out, errb strings.Builder
		if code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb); code != 2 {
			t.Errorf("%v: exit %d\n%s", args, code, errb.String())
		}
	}
}

// A prompt with no terminal behind it (an agent's shell) says so and
// names what to run instead, rather than "input ended".
func TestPromptWithoutATerminal(t *testing.T) {
	p := newPrompter(strings.NewReader(""), &strings.Builder{})
	_, err := p.readLine()
	if err == nil || !strings.Contains(err.Error(), "no terminal to ask in") || !strings.Contains(err.Error(), "sheepdog setup --non-interactive") {
		t.Errorf("err = %v", err)
	}
}

// With no terminal, setup's questions and init stop before they print
// anything and name the command that asks nothing and keeps a saved choice
// (setup's, not init's), with the paths given; that command still runs there.
func TestSetupWithoutATerminalStopsBeforeTheMenu(t *testing.T) {
	setupNIEnv(t)
	orig := hasDisplay
	hasDisplay = func() bool { return false }
	t.Cleanup(func() { hasDisplay = orig })
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	devNull := func(t *testing.T) *os.File {
		f, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	pipe := func(t *testing.T) *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		return r
	}
	for _, tc := range []struct {
		name  string
		run   func(context.Context, []string, io.Reader, io.Writer, io.Writer) int
		args  []string
		stdin func(*testing.T) *os.File
		stops bool
	}{
		{"setup over SSH", runSetup, nil, devNull, true},
		{"setup --terminal, a pipe", runSetup, []string{"--terminal"}, pipe, true},
		{"init", runInit, nil, devNull, true},
		{"init --non-interactive", runInit, []string{"--non-interactive", "--skip-validate"}, devNull, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "my dir") // a space: the named command must quote it
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, "keys.env")
			want := "run sheepdog setup --non-interactive --config '" + cfgPath + "' --env-file '" + envPath + "' ("
			in := tc.stdin(t)
			defer func() { _ = in.Close() }()
			var out, errb strings.Builder
			code := tc.run(context.Background(), append([]string{"--config", cfgPath, "--env-file", envPath}, tc.args...), in, &out, &errb)
			_, statErr := os.Stat(cfgPath)
			if !tc.stops {
				if code != 0 || statErr != nil {
					t.Fatalf("exit %d, config: %v\n%s", code, statErr, errb.String())
				}
				return
			}
			if code != 1 || out.String() != "" || !strings.Contains(errb.String(), want) || strings.Count(errb.String(), "\n") != 1 || statErr == nil {
				t.Errorf("exit %d, want one line naming %q and no config\nout: %s\nerr: %s", code, want, out.String(), errb.String())
			}
		})
	}
}

// init --non-interactive on its own still says herdr is missing; only a
// herdr that is installed but not running is a skip (setup starts with it).
func TestInitNonInteractiveHerdrLine(t *testing.T) {
	for _, tc := range []struct{ bin, want string }{
		{"", "install herdr-app (https://herdr.dev/download/) or herdr-tui ("},
		{"hc", "skip"},
	} {
		setupNIEnv(t)
		t.Setenv("GEMINI_API_KEY", initGeminiKey)
		bin := t.TempDir()
		if tc.bin != "" {
			if err := os.WriteFile(filepath.Join(bin, tc.bin), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		code, out := runInitTest(t, "", "--non-interactive", "--config", filepath.Join(t.TempDir(), "config.toml"), "--skip-validate")
		if line, _, _ := strings.Cut(out, "\n"); code != 0 || !strings.Contains(line, tc.want) {
			t.Errorf("%q on PATH: exit %d, first line %q, want %q", tc.bin, code, line, tc.want)
		}
	}
}

// The unit is there but the daemon is one `sheepdog start` ran (the service is
// stopped): setup stops it, as it did, and the install is not refused.
func TestSetupServiceOnOverABackgroundDaemon(t *testing.T) {
	dir, _ := setupNIEnv(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-test-0123456789")
	dataDir := filepath.Join(dir, "data")
	cfgPath := filepath.Join(dir, "config.toml")
	home, err := serviceHome()
	if err != nil {
		t.Fatal(err)
	}
	unit := service.Spec{OS: runtimeGOOS, Home: home}.UnitPath()
	if err := errors.Join(os.WriteFile(cfgPath, []byte(fmt.Sprintf("data_dir = %q\n", dataDir)), 0o600), os.MkdirAll(filepath.Dir(unit), 0o755), os.WriteFile(unit, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	_, _, gone := heldBy(t, dataDir, daemon.Info{Background: true})
	serviceRunner = func(_ context.Context, _ string, args ...string) (string, error) { // setupNIEnv puts it back
		if slices.Contains(args, "print") {
			return "", errors.New("exit status 113")
		}
		return "", nil
	}
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--card", "recommended", "--skip-validate", "--service", "on"}, strings.NewReader(""), &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "Start at login: on.") {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	exited(t, gone)
}
