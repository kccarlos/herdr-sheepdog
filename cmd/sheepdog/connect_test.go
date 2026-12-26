package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

type terminalCommand func(context.Context, []string, *prompter, io.Writer, io.Writer) int

// atTerminal runs a command as a person at a terminal who types typed.
func atTerminal(ctx context.Context, cmd terminalCommand, typed string, out, errb io.Writer, args ...string) int {
	in := newPrompter(strings.NewReader(typed), errb)
	in.tty = os.Stdin // only marks a terminal; the answers come from typed
	return cmd(ctx, args, in, out, errb)
}

func terminalOut(t *testing.T, on bool) {
	orig := stdoutIsTerminal
	t.Cleanup(func() { stdoutIsTerminal = orig })
	stdoutIsTerminal = func(io.Writer) bool { return on }
}

// fakeGateway is a gateway that opens sign-ins: whoever gets the link presses Allow.
func fakeGateway(t *testing.T) (url string, opens *atomic.Int32) {
	opens = &atomic.Int32{}
	allow := make(chan struct{}, 1)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/CANARYLINK") {
			allow <- struct{}{}
			return
		}
		id, ok := strings.CutPrefix(r.URL.Path, "/v1/link/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		send := func(f map[string]any) { _ = wsjson.Write(r.Context(), c, f) }
		var hello map[string]any
		send(map[string]any{"type": "challenge", "nonce": "n"})
		_ = wsjson.Read(r.Context(), c, &hello)
		send(map[string]any{"type": "welcome", "connections": []any{}})
		asks := make(chan map[string]any, 10)
		go func() {
			defer close(asks)
			for {
				_, raw, err := c.Read(r.Context())
				if err != nil {
					return
				}
				var f map[string]any
				if json.Unmarshal(raw, &f) == nil { // a ping is not JSON
					asks <- f
				}
			}
		}()
		for {
			select {
			case <-allow:
				send(map[string]any{"type": "request", "ended": "used"})
				send(map[string]any{"type": "connections", "connections": []any{map[string]any{"id": "c1", "assistant": "claude"}}})
			case f, ok := <-asks:
				if !ok {
					return
				}
				reply := map[string]any{"type": "reply", "id": f["id"]}
				if f["do"] == "open" {
					opens.Add(1)
					reply["link"] = srv.URL + "/start/" + id + "/CANARYLINK"
				} else {
					reply["connections"] = []any{}
				}
				send(reply)
			}
		}
	})
	srv.StartTLS()
	t.Cleanup(srv.Close)
	real := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport // the daemon trusts the test's certificate
	t.Cleanup(func() { http.DefaultTransport = real })
	return srv.URL, opens
}

// With a real daemon and a fake gateway: open, allow, connected, listed, disconnected. The link
// is on the terminal and nowhere else: not on stderr, in the daemon's output or in any file.
// Without a terminal nothing is opened. A paired device is listed and removed on the way.
func TestConnectFromTheTerminal(t *testing.T) {
	noKeys(t)
	unsetWebEnv(t)
	gw, opens := fakeGateway(t)
	cfg, dataDir, port := lifeSetup(t, fmt.Sprintf("[computer]\nname = \"Studio\"\n[assistants]\ngateway_url = %q\n", gw))
	env := filepath.Join(filepath.Dir(cfg), "x.env")
	paired := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	seed, _ := json.Marshal([]web.Device{{ID: "dev-1", Name: "Old \x1b[2Jphone", Kind: web.DeviceIOS, Created: paired}, {ID: "dev-2", Name: "Tablet", Kind: web.DeviceIPadOS, Created: paired}})
	if err := errors.Join(os.WriteFile(env, nil, 0o600), os.MkdirAll(dataDir, 0o700), os.WriteFile(filepath.Join(dataDir, "devices.json"), seed, 0o600)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served, done := &syncBuffer{}, make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve", "--config", cfg, "--env-file", env, "--voice", "off", "--herdr", "mock", "--verbose"}, served, served)
	}()
	defer func() { cancel(); <-done }()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitFor(t, func() bool {
		info, _ := daemon.Running(dataDir) // it answers a moment before it writes its address
		_, err := daemon.GetHello(ctx, base)
		return err == nil && info.URL == base
	})
	files := []string{"--config", cfg, "--env-file", env}
	claude := append([]string{"claude"}, files...)

	// No terminal on one side or the other: refused before a sign-in is opened.
	var piped, said syncBuffer
	brief, stop := context.WithTimeout(ctx, 5*time.Second) // else a sign-in opened by mistake is waited for
	defer stop()
	terminalOut(t, false)
	if code := atTerminal(brief, runConnectWith, "", &piped, &said, claude...); code != 1 || !strings.Contains(said.String(), "Run it in your own terminal") {
		t.Errorf("into a pipe: exit %d: %s", code, said.String())
	}
	terminalOut(t, true)
	if code := runConnect(brief, claude, strings.NewReader(""), &piped, &said); code != 1 || opens.Load() != 0 || piped.String() != "" {
		t.Errorf("no person: exit %d, %d opened: %s", code, opens.Load(), piped.String())
	}

	origPoll := pairPoll
	pairPoll = 5 * time.Millisecond
	defer func() { pairPoll = origPoll }()
	var out, errb syncBuffer
	ended := make(chan int, 1)
	go func() { ended <- atTerminal(ctx, runConnectWith, "", &out, &errb, claude...) }()
	shown := regexp.MustCompile(`(?m)^https://\S+/CANARYLINK$`)
	waitFor(t, func() bool {
		return shown.MatchString(out.String()) && strings.Contains(out.String(), "Waiting for Claude")
	})
	if s := out.String(); strings.Contains(s, "Claude is connected.") || !strings.Contains(s, "computer, Studio.") || !strings.Contains(s, "▀") ||
		!strings.Contains(s, "No form opens? Claude Free allows one custom connector") {
		t.Errorf("before Allow:\n%s", s)
	}
	resp, err := http.Get(shown.FindString(out.String())) // the person's browser
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	select {
	case code := <-ended:
		if code != 0 || !strings.Contains(out.String(), "Claude is connected.") {
			t.Errorf("exit %d:\n%s%s", code, out.String(), errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("still waiting:\n%s", out.String())
	}

	cli := func(cmd terminalCommand, typed string, args ...string) string {
		var o strings.Builder
		atTerminal(ctx, cmd, typed, &o, &o, append(args, files...)...)
		return o.String()
	}
	if s := cli(runConnectWith, ""); !strings.Contains(s, "Claude     connected since") || !strings.Contains(s, "sheepdog connect grok") {
		t.Errorf("the list:\n%s", s)
	}
	if s := cli(runConnectWith, "", "--remove", "claude"); !strings.Contains(s, "Claude is disconnected") {
		t.Errorf("--remove:\n%s", s)
	}
	if s := cli(runConnectWith, ""); strings.Contains(s, "connected since") {
		t.Errorf("the list after --remove:\n%s", s)
	}

	if s := cli(runDevicesWith, ""); !strings.Contains(s, "Old [2Jphone") || strings.Contains(s, "\x1b") || !strings.Contains(s, "id dev-2") {
		t.Errorf("devices: %q", s)
	}
	if s := cli(runDevicesWith, "y\n", "--remove", "dev-1"); !strings.Contains(s, "[y/N]") || !strings.Contains(s, "is removed") {
		t.Errorf("devices --remove: %q", s)
	}
	if s := cli(runDevicesWith, ""); strings.Contains(s, "dev-1") || !strings.Contains(s, "dev-2") {
		t.Errorf("devices after --remove: %q", s)
	}

	if s := served.String() + errb.String(); strings.Contains(s, "CANARYLINK") {
		t.Errorf("the link was logged:\n%s", s)
	}
	// The runtime log at its default level says who came and went, and nothing else about it.
	runtime, err := os.ReadFile(daemon.LogFile(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"daemon.assistant_connected", "daemon.assistant_disconnected"} {
		if line := "INFO " + event + ` {"assistant":"Claude"}` + "\n"; strings.Count(string(runtime), line) != 1 {
			t.Errorf("want once %q:\n%s", line, runtime)
		}
	}
	logged := false
	if err := filepath.WalkDir(filepath.Dir(cfg), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), "CANARYLINK") {
			t.Errorf("the link is in %s", path)
		}
		logged = logged || strings.Contains(string(b), "web.assistants") // the event log is among them
		return err
	}); err != nil || !logged {
		t.Errorf("the event log was not looked at: %v", err)
	}
}

// How a fake daemon stands to the data folder of the person's config.
const (
	theirs   = "runs with it"
	noDaemon = "nobody does"
	starting = "one that has no address yet"
	moved    = "one at another address"
)

// fakeDaemon answers as h on the port of the config that files name.
func fakeDaemon(t *testing.T, owner string, h http.HandlerFunc) (files []string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	cfg, env := filepath.Join(dir, "config.toml"), filepath.Join(dir, "x.env")
	if err := errors.Join(os.WriteFile(cfg, fmt.Appendf(nil, "data_dir = %q\n[web]\nport = %s\n", dir, srv.URL[strings.LastIndex(srv.URL, ":")+1:]), 0o600), os.WriteFile(env, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	unsetWebEnv(t)
	if owner != noDaemon {
		lock, err := daemon.Acquire(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(lock.Release)
		url := map[string]string{theirs: srv.URL, moved: "http://127.0.0.1:1"}[owner]
		if err := lock.Write(daemon.Info{PID: os.Getpid(), URL: url}); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"--config", cfg, "--env-file", env}
}

// fakeAssistants opens link and then answers with states in turn, the last again.
func fakeAssistants(link, code string, states ...string) http.HandlerFunc {
	var looks atomic.Int32
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case code != "" && (r.Method == http.MethodPost || code == "off"):
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "error": "the daemon's words"})
		case r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]string{"link": link})
		default:
			more := ""
			if len(states) > 0 {
				more = "," + states[min(int(looks.Add(1)), len(states))-1]
			}
			_, _ = fmt.Fprintf(w, `{"computer":"Studio","host":"gateway.example","offers":["claude","grok"]%s}`, more)
		}
	}
}

// Both commands ask nothing of a daemon that is not the person's own, or that may not be.
func TestOnlyTheOwnDaemonIsAsked(t *testing.T) {
	terminalOut(t, true)
	for owner, want := range map[string]string{noDaemon: "no sheepdog runs with the data folder", starting: "still starting. Try again", moved: "your sheepdog runs at http://127.0.0.1:1"} {
		for name, cmd := range map[string]terminalCommand{"connect claude": runConnectWith, "connect": runConnectWith, "devices": runDevicesWith, "devices --remove Tablet": runDevicesWith} {
			t.Run(name+", "+owner, func(t *testing.T) {
				asked := atomic.Int32{}
				files := fakeDaemon(t, owner, func(w http.ResponseWriter, _ *http.Request) {
					asked.Add(1)
					_, _ = io.WriteString(w, `{"offers":["claude"],"devices":[{"id":"c","name":"Tablet"}]}`)
				})
				var out strings.Builder
				code := atTerminal(context.Background(), cmd, "y\n", &out, &out, append(strings.Fields(name)[1:], files...)...)
				if code != 1 || asked.Load() != 0 || !strings.Contains(out.String(), want) {
					t.Errorf("exit %d, asked %d times, want %q:\n%s", code, asked.Load(), want, out.String())
				}
			})
		}
	}
}

// What a daemon says cannot move the cursor, wherever it stands: an error, an id, a problem.
func TestDaemonTextIsPrintable(t *testing.T) {
	terminalOut(t, true)
	const esc = "\x1b[2JX"
	for name, tc := range map[string]struct {
		cmd    terminalCommand
		status int
		answer map[string]any
	}{
		"connect":               {runConnectWith, 500, map[string]any{"code": "x", "error": esc}},
		"devices":               {runDevicesWith, 500, map[string]any{"error": esc}},
		"connect, the list":     {runConnectWith, 200, map[string]any{"computer": esc, "problem": esc, "offers": []string{esc}}},
		"connect claude":        {runConnectWith, 200, map[string]any{"offers": []string{esc}}},
		"devices, the list":     {runDevicesWith, 200, map[string]any{"devices": []web.Device{{ID: esc, Name: esc, Kind: esc}}}},
		"devices --remove [2JX": {runDevicesWith, 200, map[string]any{"devices": []web.Device{{ID: esc, Name: esc, Kind: esc}}}},
	} {
		t.Run(name, func(t *testing.T) {
			files := fakeDaemon(t, theirs, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(tc.answer)
			})
			args, _, _ := strings.Cut(name, ",")
			var out strings.Builder
			atTerminal(context.Background(), tc.cmd, "\n", &out, &out, append(strings.Fields(args)[1:], files...)...)
			if s := out.String(); strings.Contains(s, "\x1b") || !strings.Contains(s, "[2JX") {
				t.Errorf("%q", s)
			}
		})
	}
}

// A person who presses Ctrl+C while a sign-in is opened is not told that sheepdog is down; nor
// is one whose daemon is slow, or refuses.
func TestDaemonFailureNamesTheCause(t *testing.T) {
	terminalOut(t, true)
	ctx, interrupt := context.WithCancel(context.Background())
	files := fakeDaemon(t, theirs, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = io.Copy(io.Discard, r.Body) // the server sees the client go only after the body
			interrupt()
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, `{"offers":["claude"]}`)
	})
	var out strings.Builder
	if code := atTerminal(ctx, runConnectWith, "", &out, &out, append([]string{"claude"}, files...)...); code != 1 || !strings.Contains(out.String(), "stopped before") || strings.Contains(out.String(), "not answering") {
		t.Errorf("Ctrl+C: exit %d: %s", code, out.String())
	}
	for want, err := range map[string]error{
		"did not answer in time":  &url.Error{Op: "Get", URL: "x", Err: context.DeadlineExceeded},
		"not answering on port 9": &url.Error{Op: "Get", URL: "x", Err: errors.New("refused")},
		"Tailscale Funnel":        &daemonError{text: "loopback_only"},
		"the disk is full":        &daemonError{text: "the disk is full"},
	} {
		if got := daemonFailure(context.Background(), err, 9); !strings.Contains(got, want) {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
	files = fakeDaemon(t, theirs, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":"loopback_only"}`)
	})
	out.Reset()
	if code := atTerminal(context.Background(), runDevicesWith, "", &out, &out, files...); code != 1 || !strings.Contains(out.String(), "tailscale funnel reset") || strings.Contains(out.String(), "not answering") {
		t.Errorf("devices refused: exit %d: %s", code, out.String())
	}
}

// A removal that fails ends the daemon's words before the next sentence.
func TestDevicesRemoveFailureIsTwoSentences(t *testing.T) {
	terminalOut(t, true)
	files := fakeDaemon(t, theirs, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such device"}`)
			return
		}
		_, _ = io.WriteString(w, `{"devices":[{"id":"c","name":"Tablet"}]}`)
	})
	var out strings.Builder
	atTerminal(context.Background(), runDevicesWith, "y\n", &out, &out, append([]string{"--remove", "c"}, files...)...)
	if !strings.Contains(out.String(), "no such device. sheepdog devices shows") {
		t.Errorf("%q", out.String())
	}
}

// Each way a sign-in can fail or end says so in plain words with the next step, and none of
// them says connected. A link that is not the gateway's, or that holds an escape code, is not shown.
func TestConnectSaysWhatHappened(t *testing.T) {
	terminalOut(t, true)
	origPoll, origFinish := pairPoll, connectFinish
	t.Cleanup(func() { pairPoll, connectFinish = origPoll, origFinish })
	pairPoll, connectFinish = time.Millisecond, time.Millisecond
	const good = "https://gateway.example/start/k/CANARYLINK"
	const before = `"connections":[{"id":"old","assistant":"claude"}]`
	now := time.Now()
	request := func(opened time.Time, ended string) string {
		return before + fmt.Sprintf(`,"request":{"assistant":"claude","opened_at":%q,"ended":%q}`, opened.Format(time.RFC3339Nano), ended)
	}
	open := request(now, "")
	for _, tc := range []struct {
		name, link, code string
		states           []string
		want             string
		shown            bool // the link
	}{
		{name: "off", code: "off", want: "then run sheepdog restart"},
		{name: "damaged", code: "files_damaged", want: "Run sheepdog doctor"},
		{name: "gateway away", code: "gateway_away", want: "Check this computer's internet connection"},
		{name: "refused", code: "gateway_refused", want: "Run sheepdog update"},
		{name: "key", code: "key_refused", want: "did not accept this computer's key"},
		{name: "too many", code: "too_many", want: "Wait 15 minutes"},
		{name: "another code", code: "new", want: "the daemon's words"},
		{name: "another host's link", link: "https://evil.example/start/k/CANARYLINK", want: "no usable link"},
		{name: "a link without encryption", link: strings.Replace(good, "https", "http", 1), want: "no usable link"},
		{name: "an escape code in the link", link: good + "\x1b]0;x\a", want: "no usable link"},
		{name: "text that turns around in the link", link: good + "\xe2\x80\xae", want: "no usable link"},
		{name: "declined", link: good, states: []string{before, open, request(now, "declined")}, want: "Nothing was connected. For a new link: sheepdog connect claude", shown: true},
		{name: "another sign-in opened", link: good, states: []string{before, open, request(now.Add(time.Second), "")}, want: "another one was opened", shown: true},
		{name: "expired", link: good, states: []string{before, request(now.Add(-16*time.Minute), "")}, want: "The link has expired", shown: true},
		{name: "allowed, not finished", link: good, states: []string{before, open, request(now, "used")}, want: "Claude did not finish", shown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fakeDaemon(t, theirs, fakeAssistants(tc.link, tc.code, tc.states...))
			var out strings.Builder
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			code := atTerminal(ctx, runConnectWith, "", &out, &out, append([]string{"claude"}, files...)...)
			s := out.String()
			if code != 1 || !strings.Contains(s, tc.want) || strings.Contains(s, "CANARYLINK") != tc.shown || strings.Contains(s, "Claude is connected.") {
				t.Errorf("exit %d, want %q, link shown %v:\n%s", code, tc.want, tc.shown, s)
			}
		})
	}
}

// Only a typed yes removes a device, and only one that is meant without doubt.
func TestDevicesRemoveAsksFirst(t *testing.T) {
	for _, tc := range []struct {
		name, which, typed string
		noTTY              bool
		removed, want      string
	}{
		{name: "yes, by name", which: "tablet", typed: "y\n", removed: "/api/devices/c", want: "Tablet is removed"},
		{name: "yes, by id, though another has it for a name", which: "a", typed: "y\n", removed: "/api/devices/a", want: "Phone is removed"},
		{name: "Enter", which: "c", typed: "\n", want: "Nothing was removed"},
		{name: "input ends", which: "c", want: "Nothing was removed"},
		{name: "two of that name", which: "Phone", typed: "y\n", want: "2 devices have this name"},
		{name: "unknown", which: "x", typed: "y\n", want: "no paired device"},
		{name: "a script", which: "c", typed: "y\n", noTTY: true, want: "in your own terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			removed := ""
			files := fakeDaemon(t, theirs, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					removed += r.URL.Path
				}
				_, _ = io.WriteString(w, `{"devices":[{"id":"d","name":"a"},{"id":"a","name":"Phone"},{"id":"b","name":"Phone"},{"id":"c","name":"Tablet"}]}`)
			})
			var out strings.Builder
			args, code := append([]string{"--remove", tc.which}, files...), 0
			if tc.noTTY {
				code = runDevices(context.Background(), args, strings.NewReader(tc.typed), &out, &out)
			} else {
				code = atTerminal(context.Background(), runDevicesWith, tc.typed, &out, &out, args...)
			}
			if removed != tc.removed || (code == 0) != (tc.removed != "") || !strings.Contains(out.String(), tc.want) {
				t.Errorf("exit %d, removed %q, want %q and %q:\n%s", code, removed, tc.removed, tc.want, out.String())
			}
		})
	}
}
