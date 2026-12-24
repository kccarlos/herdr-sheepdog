package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

// fakePairDaemon answers GET /api/pair on loopback like a running daemon
// and returns a config file that points at it.
func fakePairDaemon(t *testing.T, addrs []pair.Address, errText string) (cfgPath, envPath, code string) {
	t.Helper()
	code = "one-time-code-unprinted" // as long as a real one, and the pin below
	link := pair.Link(pair.LinkInfo{DaemonID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Studio Mac", Pin: strings.Repeat("p", 43), Code: code, Addresses: addrs})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pair" || r.URL.Query().Get("new") != "1" {
			http.NotFound(w, r)
			return
		}
		exp := time.Date(2026, 10, 21, 12, 10, 0, 0, time.UTC)
		resp := map[string]any{"addresses": addrs, "link": link, "expires": exp, "opens": pair.Front(addrs, pair.KindLAN)}
		if errText != "" {
			resp = map[string]any{"addresses": []pair.Address{}, "error": errText}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	dir := t.TempDir()
	cfgPath = filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(fmt.Sprintf("[web]\nbind = \"0.0.0.0\"\nport = %s\n", port)), 0o600); err != nil {
		t.Fatal(err)
	}
	envPath = filepath.Join(dir, "x.env")
	_ = os.WriteFile(envPath, nil, 0o600)
	unsetWebEnv(t)
	return cfgPath, envPath, code
}

var twoAddrs = []pair.Address{{URL: "https://100.101.102.103:7777", Kind: pair.KindTailscale}, {URL: "https://192.168.1.20:7777", Kind: pair.KindLAN}}

// The code comes from the running daemon and lists both addresses; the
// one-time code is in the text only at a terminal, never in a pipe or a log.
func TestPair(t *testing.T) {
	cfg, env, code := fakePairDaemon(t, twoAddrs, "")
	var out, errb strings.Builder
	if c := run(context.Background(), []string{"pair", "--config", cfg, "--env-file", filepath.Join(filepath.Dir(cfg), "none.env")}, &out, &errb); c == 0 {
		t.Fatal("a missing --env-file was accepted")
	}
	out.Reset()
	if c := run(context.Background(), []string{"pair", "--config", cfg, "--env-file", env}, &out, &errb); c != 0 {
		t.Fatalf("exit %d: %s", c, errb.String())
	}
	text := out.String()
	for _, want := range []string{"lan        192.168.1.20:7777", "tailscale  100.101.102.103:7777", "works once", "▀", "Have the Sheepdog app? Scan the code there."} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, code) || strings.Contains(errb.String(), code) {
		t.Error("the code was printed")
	}
	// Only a terminal gets the link as text, for a browser with no camera.
	orig := stdoutIsTerminal
	t.Cleanup(func() { stdoutIsTerminal = orig })
	stdoutIsTerminal = func(io.Writer) bool { return true }
	out.Reset()
	if c := run(context.Background(), []string{"pair", "--config", cfg, "--env-file", env}, &out, &errb); c != 0 || !strings.Contains(out.String(), "/voice#pair=1&") || !strings.Contains(out.String(), code) {
		t.Errorf("exit %d, no link at a terminal:\n%s", c, out.String())
	}
}

// No reachable address, or no daemon: a plain error.
func TestPairNoAddressOrNoDaemon(t *testing.T) {
	cfg, env, _ := fakePairDaemon(t, nil, "the daemon listens on 127.0.0.1 only, so a phone cannot reach it: set web.bind")
	var out, errb strings.Builder
	if c := run(context.Background(), []string{"pair", "--config", cfg, "--env-file", env}, &out, &errb); c != 1 || !strings.Contains(errb.String(), "web.bind") {
		t.Errorf("exit %d: %q", c, errb.String())
	}
	dir := t.TempDir()
	none := filepath.Join(dir, "config.toml")
	_ = os.WriteFile(none, []byte("[web]\nport = 1\n"), 0o600)
	errb.Reset()
	if c := run(context.Background(), []string{"pair", "--config", none, "--env-file", env}, &out, &errb); c != 1 || !strings.Contains(errb.String(), "not answering") {
		t.Errorf("no daemon: exit %d: %q", c, errb.String())
	}
}

// With phone access off, pair asks at a terminal and turns it on only on a
// yes; it then waits for the restarted daemon and shows the code. Enter, no,
// the end of the input or no terminal leave the daemon as it is.
func TestPairOffersPhoneAccess(t *testing.T) {
	origWait := daemonRestartWait
	t.Cleanup(func() { daemonRestartWait = origWait })
	link := pair.Link(pair.LinkInfo{DaemonID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Studio Mac", Pin: "pin", Code: "c", Addresses: twoAddrs})
	const declined = "Nothing was changed"
	for _, tc := range []struct {
		name, typed     string
		noTTY           bool
		stuck, envWins  bool // after the save: the old daemon stays; the new one has access off
		meanwhile       bool // access was turned on elsewhere while the question waited
		turnedOn, shown bool
		stderr          string
	}{
		{name: "yes", typed: "y\n", turnedOn: true, shown: true, stderr: "my config.toml' --env-file /"},
		{name: "Enter", typed: "\n", stderr: declined},
		{name: "no", typed: "n\n", stderr: declined},
		{name: "input ended", typed: "", stderr: declined},
		{name: "no terminal", typed: "y\n", noTTY: true, stderr: "in your own terminal"},
		{name: "never comes back", typed: "y\n", stuck: true, turnedOn: true, stderr: "has not come back"},
		{name: "the environment keeps it off", typed: "y\n", envWins: true, turnedOn: true, stderr: "SHEEPDOG_WEB_BIND set where sheepdog is started"},
		{name: "turned on meanwhile", typed: "y\n", meanwhile: true, shown: true, stderr: "Phone access is on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts, asks, asksAfter atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && r.URL.Path == "/api/setup/phone" {
					if r.Header.Get("Content-Type") != "application/json" { // as localProblem in internal/web/setup.go
						w.WriteHeader(http.StatusForbidden)
						return
					}
					if b, _ := io.ReadAll(r.Body); string(b) != `{"enable":true}` {
						t.Errorf("posted %s", b)
					}
					posts.Add(1)
					_, _ = io.WriteString(w, `{"ok":true}`)
					return
				}
				// The old daemon still answers once after the save. Only the
				// first question finds access off when it is turned on meanwhile.
				restarted := posts.Load() > 0 && !tc.stuck && asksAfter.Add(1) > 1
				on := restarted && !tc.envWins || tc.meanwhile && asks.Add(1) > 1
				resp := map[string]any{"addresses": twoAddrs, "link": link}
				if r.URL.Path == "/api/setup/state" {
					resp = map[string]any{"boot": fmt.Sprint("boot ", restarted), "phone": map[string]any{"enabled": on}}
				} else if !on {
					resp = map[string]any{"error": "127.0.0.1 only", "phone_access_off": true}
				}
				_ = json.NewEncoder(w).Encode(resp)
			}))
			defer srv.Close()
			daemonRestartWait = 20 * time.Second // the tests' default is no wait
			if tc.stuck {
				daemonRestartWait = 0
			}
			_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
			cfg, env := filepath.Join(t.TempDir(), "my config.toml"), filepath.Join(t.TempDir(), "x.env")
			if err := errors.Join(os.WriteFile(cfg, []byte("[web]\nport = "+port+"\n"), 0o600), os.WriteFile(env, nil, 0o600)); err != nil {
				t.Fatal(err)
			}
			unsetWebEnv(t)
			var out, errb strings.Builder
			in := newPrompter(strings.NewReader(tc.typed), &errb)
			if !tc.noTTY {
				in.tty = os.Stdin // only marks a terminal; the answers come from typed
			}
			code := runPairWith(context.Background(), []string{"--config", cfg, "--env-file", env}, in, &out, &errb)
			if on := posts.Load() == 1; on != tc.turnedOn || posts.Load() > 1 {
				t.Errorf("phone access posts = %d, want turned on %v", posts.Load(), tc.turnedOn)
			}
			if shown := strings.Contains(out.String(), "▀"); shown != tc.shown || shown != (code == 0) {
				t.Errorf("exit %d, code shown %v:\n%s", code, shown, errb.String())
			}
			if asked := strings.Contains(errb.String(), "paired devices only? [y/N]"); asked == tc.noTTY || !strings.Contains(errb.String(), tc.stderr) {
				t.Errorf("asked %v, want %q in:\n%s", asked, tc.stderr, errb.String())
			}
		})
	}
}

// With phone access off, a browser on this computer is paired without turning
// it on: Enter is that choice, only a terminal sees the link, and the plugin's
// popup and a script are not asked.
func TestPairThisComputersBrowser(t *testing.T) {
	orig := stdoutIsTerminal
	t.Cleanup(func() { stdoutIsTerminal = orig })
	const question, link = "What do you want to pair", "/voice#pair=1&d=AAAA&e="
	for _, tc := range []struct {
		name, typed string
		args        []string
		pipe        bool
		runs        string // the daemon in the data folder: "" is the one that answers
		want, not   string
	}{
		{name: "another data folder", args: []string{"--browser", "here"}, runs: "none", want: "does not use the data folder", not: link},
		{name: "another port", args: []string{"--browser", "here"}, runs: "http://127.0.0.1:1", want: "does not use the data folder", not: link},
		{name: "Enter", typed: "\n", want: link, not: "paired devices only?"},
		{name: "a phone", typed: "2\n\n", want: "Nothing was changed", not: link},
		{name: "input ends", want: "input ended", not: link},
		{name: "--browser here", args: []string{"--browser", "here"}, want: link, not: question},
		{name: "into a pipe", args: []string{"--browser", "here"}, pipe: true, want: "only in a terminal", not: link},
		{name: "the plugin's window", typed: "\n", args: []string{"--compact"}, want: "Nothing was changed", not: question},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("%s %s", r.Method, r.URL)
				}
				if r.URL.Path == "/api/hello" {
					_, _ = io.WriteString(w, `{"computer":{"id":"AAAA","name":"Linux box"}}`)
					return
				}
				_, _ = io.WriteString(w, `{"error":"127.0.0.1 only","phone_access_off":true}`)
			}))
			defer srv.Close()
			dir := t.TempDir()
			cfg, env := filepath.Join(dir, "config.toml"), filepath.Join(dir, "x.env")
			if err := errors.Join(os.WriteFile(cfg, []byte(fmt.Sprintf("data_dir = %q\n[web]\nport = %s\n", dir, srv.URL[strings.LastIndex(srv.URL, ":")+1:])), 0o600), os.WriteFile(env, nil, 0o600)); err != nil {
				t.Fatal(err)
			}
			unsetWebEnv(t)
			if tc.runs != "none" {
				lock, err := daemon.Acquire(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Release()
				if err := lock.Write(daemon.Info{PID: os.Getpid(), URL: cmp.Or(tc.runs, srv.URL)}); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			in := newPrompter(strings.NewReader(tc.typed), &out)
			in.tty = os.Stdin
			stdoutIsTerminal = func(io.Writer) bool { return !tc.pipe }
			runPairWith(context.Background(), append(tc.args, "--config", cfg, "--env-file", env), in, &out, &out)
			if s := out.String(); !strings.Contains(s, tc.want) || strings.Contains(s, tc.not) {
				t.Errorf("want %q and not %q in:\n%s", tc.want, tc.not, s)
			}
			if _, err := os.Stat(filepath.Join(dir, "browser-code")); (err == nil) != (tc.want == link) {
				t.Errorf("code file: %v", err)
			}
		})
	}
}

// A daemon that does not answer had nothing saved, and says so; one that names
// no boot is asked to restart once, not on every look.
func TestSetPhoneAccessAsksOnce(t *testing.T) {
	orig := daemonRestartWait
	t.Cleanup(func() { daemonRestartWait = orig })
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		_, _ = io.WriteString(w, `{"phone":{"enabled":true}}`)
	}))
	daemonRestartWait = 500 * time.Millisecond // two or three looks
	if err := setPhoneAccess(context.Background(), srv.URL, false, io.Discard); err == nil || posts.Load() != 1 {
		t.Errorf("asked %d times, error %v", posts.Load(), err)
	}
	srv.Close()
	daemonRestartWait = 0
	if err := setPhoneAccess(context.Background(), srv.URL, false, io.Discard); err == nil || !strings.Contains(err.Error(), "nothing was saved") {
		t.Errorf("no daemon: %v", err)
	}
}

// A bind the CLI read from the env file is not passed on to the daemon it
// starts: the environment wins over the file, so phone access turned off
// would stay on. One from the shell is passed on, and so is one from another
// file (./.env) that the daemon does not read.
func TestDaemonReadsTheBindFromItsEnvFile(t *testing.T) {
	for _, tc := range []struct {
		name, shell, otherFile, want string
	}{
		{name: "from the env file"},
		{name: "from the shell", shell: "0.0.0.0", want: "0.0.0.0"},
		{name: "from ./.env only", otherFile: "0.0.0.0", want: "0.0.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unsetWebEnv(t)
			bindFromEnvFile = false
			if tc.shell != "" {
				t.Setenv("SHEEPDOG_WEB_BIND", tc.shell)
			}
			cfg, _, _ := lifeSetup(t, "")
			env := filepath.Join(filepath.Dir(cfg), ".env")
			if err := onboard.SetPhoneAccess(env, true); err != nil {
				t.Fatal(err)
			}
			l, _, ok := loadLifecycle(context.Background(), "setup", cfg, env, io.Discard, io.Discard)
			if !ok {
				t.Fatal("not loaded")
			}
			if tc.otherFile != "" {
				if err := os.WriteFile(env, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := onboard.SetPhoneAccess(env, false); err != nil {
				t.Fatal(err)
			}
			l.mgr.Spec.EnvFile = env
			got, started := "", false
			origSpawn := spawnDetached
			t.Cleanup(func() { spawnDetached = origSpawn })
			spawnDetached = func(_, environ []string, _, _ string) (<-chan error, error) {
				started = true
				for _, kv := range environ {
					if v, found := strings.CutPrefix(kv, "SHEEPDOG_WEB_BIND="); found {
						got = v
					}
				}
				return nil, errors.New("not started in this test")
			}
			if l.start(context.Background()); !started {
				t.Fatal("start did not start a daemon")
			}
			if got != tc.want {
				t.Errorf("the daemon gets SHEEPDOG_WEB_BIND=%q, want %q", got, tc.want)
			}
		})
	}
}

// unsetWebEnv clears the web overrides for the test (an empty value
// still counts as set).
func unsetWebEnv(t *testing.T) {
	for _, k := range []string{"SHEEPDOG_WEB_BIND", "SHEEPDOG_WEB_PORT"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
}

// The herdr plugin opens `pair --compact` in a popup of 72 columns by 42
// rows (herdr-plugin.toml), less 2 each for the frame, and its wrapper
// adds 2 rows (a blank line and the "press Enter" prompt). With three
// addresses the output must still fit, the code included.
func TestPairCompactFitsThePluginPopup(t *testing.T) {
	addrs := []pair.Address{
		{URL: "https://100.101.102.103:7777", Kind: pair.KindTailscale},
		{URL: "https://192.168.100.200:7777", Kind: pair.KindLAN},
		{URL: "https://10.20.30.40:7777", Kind: pair.KindLAN},
	}
	cfg, env, _ := fakePairDaemon(t, addrs, "")
	var out, errb strings.Builder
	if c := run(context.Background(), []string{"pair", "--compact", "--plain", "--config", cfg, "--env-file", env}, &out, &errb); c != 0 {
		t.Fatalf("exit %d: %s", c, errb.String())
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	width := 0
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > width {
			width = n
		}
	}
	t.Logf("compact pair output: %d columns x %d rows", width, len(lines))
	if width > 70 || len(lines) > 40 {
		t.Errorf("%d x %d does not fit the 72 x 42 popup", width, len(lines))
	}
	// It opens the Wi-Fi address, so it must not say that the code works anywhere.
	if text := strings.Join(strings.Fields(out.String()), " "); !strings.Contains(text, "The browser uses this Wi-Fi. Away from home too: run sheepdog pair --browser tailscale") || strings.Contains(text, "Uses your Tailscale address") {
		t.Errorf("which address it opens:\n%s", text)
	}
}

// One code serves the app and the browser, and the phone decides: at a terminal
// pair asks only which address a browser opens, and only when there are two.
// --browser and a script are not asked. The app is named first, and the certificate
// warning is said before the phone shows it. A person is told who came in.
func TestPairAsksOnlyWhichAddress(t *testing.T) {
	origTTY, origPoll := stdoutIsTerminal, pairPoll
	t.Cleanup(func() { stdoutIsTerminal, pairPoll = origTTY, origPoll })
	pairPoll = time.Millisecond
	const question, warning = "Where will the phone's browser", "warns you first"
	const app, needs = "Have the Sheepdog app? Scan the code there.", "the phone needs the Tailscale app, switched on"
	both, wifi := []string{"lan", "tailscale"}, []string{"lan"}
	for _, tc := range []struct {
		name, typed string
		args        []string
		noTTY, pipe bool // stdin or stdout is not a terminal
		ways        []string
		addrs       []pair.Address // twoAddrs when nil
		trusted     bool
		old         bool   // a daemon from before ?via=
		asks        string // what the daemon was asked for the code
		want        []string
		not         string
	}{
		{name: "Wi-Fi", typed: "1\n", ways: both, asks: "new=1 via=lan", want: []string{question, app, "The browser opens 192.168.1.20:7777, only while the phone is on this Wi-Fi", warning, "Firefox:", "Safari:", "tailscale  100.101.102.103:7777", "Old phone is connected."}, not: "Laptop"},
		{name: "Wi-Fi, on Enter", typed: "\n", ways: both, asks: "new=1 via=lan", want: []string{"Anywhere: " + needs, "The browser opens 192.168.1.20:7777"}, not: "at home and away"},
		{name: "Tailscale", typed: "2\n", ways: both, asks: "new=1 via=tailscale", want: []string{app, "The browser opens 100.101.102.103:7777, at home and away: " + needs, warning}, not: "tailscale.com/download"},
		{name: "Tailscale certificate, on Enter", typed: "\n", ways: []string{"tailscale", "lan"}, trusted: true, asks: "new=1 via=tailscale", want: []string{app, "point the phone's camera"}, not: warning},
		{name: "one address", ways: wifi, asks: "new=1", want: []string{app, "tailscale.com/download", "The browser opens 192.168.1.20:7777", "Old phone is connected."}, not: question},
		{name: "an address of web.advertise", addrs: []pair.Address{{URL: "https://203.0.113.5:7777", Kind: pair.KindAdvertised}}, asks: "new=1", want: []string{app, "The browser opens 203.0.113.5:7777.\n"}, not: "on this Wi-Fi"},
		{name: "input ends", typed: "", ways: both, asks: "new=1", want: []string{question, "input ended"}, not: "▀"},
		{name: "--browser", args: []string{"--browser", "tailscale"}, ways: both, asks: "new=1 via=tailscale", want: []string{"opens 100.101.102.103:7777"}, not: question},
		{name: "--browser in a script", args: []string{"--browser", "lan"}, noTTY: true, pipe: true, ways: both, asks: "new=1 via=lan", want: []string{"opens 192.168.1.20:7777"}, not: "Waiting"},
		{name: "--browser wrong", args: []string{"--browser", "wifi"}, want: []string{"want lan, tailscale or here"}, not: "▀"},
		{name: "an older daemon", typed: "2\n", old: true, asks: "new=1", want: []string{app}, not: question},
		{name: "an older daemon, --browser", args: []string{"--browser", "lan"}, old: true, asks: "new=1", want: []string{app, "sheepdog restart"}, not: "The browser opens"},
		{name: "to a file", pipe: true, ways: both, asks: "new=1", want: []string{app}, not: question},
		{name: "a script", noTTY: true, ways: both, asks: "new=1", want: []string{app}, not: question},
		{name: "the plugin's window", args: []string{"--compact"}, ways: both, asks: "new=1", want: []string{"Works once"}, not: question},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asks []string
			looks := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/devices" {
					// The phone was paired before, and scans again; a laptop came in by another code.
					devs := []map[string]string{{"id": "a", "name": "Old phone"}, {"id": "b", "name": "Laptop"}}
					used := map[string]string{"code_id": "before", "device_id": "b", "name": "Laptop"}
					if looks++; looks > 2 {
						used = map[string]string{"code_id": "now", "device_id": "a", "name": "Old phone"}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"devices": devs, "paired": used})
					return
				}
				asks = append(asks, r.URL.RawQuery)
				addrs := twoAddrs
				if len(tc.ways) == 1 {
					addrs = twoAddrs[1:]
				} else if tc.addrs != nil {
					addrs = tc.addrs
				}
				front := pair.Front(addrs, r.URL.Query().Get("via"))
				if front == "" {
					front = pair.HostPort(addrs[0].URL)
				}
				resp := map[string]any{
					"link": pair.Link(pair.LinkInfo{DaemonID: "d", Pin: "p", Code: "c", Addresses: addrs, Host: front}), "expires": time.Now().Add(5 * time.Second), // so a missed phone fails soon
					"addresses": addrs, "opens": front, "trusted": tc.trusted, "via": tc.ways, "code_id": "now",
				}
				if tc.old {
					for _, k := range []string{"opens", "trusted", "via", "code_id"} {
						delete(resp, k)
					}
				}
				_ = json.NewEncoder(w).Encode(resp)
			}))
			defer srv.Close()
			_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
			cfg, env := filepath.Join(t.TempDir(), "config.toml"), filepath.Join(t.TempDir(), "x.env")
			if err := errors.Join(os.WriteFile(cfg, []byte("[web]\nport = "+port+"\n"), 0o600), os.WriteFile(env, nil, 0o600)); err != nil {
				t.Fatal(err)
			}
			unsetWebEnv(t)
			var out strings.Builder
			in := newPrompter(strings.NewReader(tc.typed), &out)
			if !tc.noTTY {
				in.tty = os.Stdin // only marks a terminal; the answers come from typed
			}
			stdoutIsTerminal = func(io.Writer) bool { return !tc.pipe }
			runPairWith(context.Background(), append(tc.args, "--config", cfg, "--env-file", env), in, &out, &out)
			if got := strings.Join(asks, " "); got != tc.asks {
				t.Errorf("asked the daemon for %q, want %q", got, tc.asks)
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("no %q in:\n%s", want, out.String())
				}
			}
			if tc.not != "" && strings.Contains(out.String(), tc.not) {
				t.Errorf("%q in:\n%s", tc.not, out.String())
			}
		})
	}
}
