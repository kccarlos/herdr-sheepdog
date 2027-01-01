package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

const projectTestKey = "p3k9.t2.c5n8r2vd6j4p"

// projectRun runs `sheepdog project --run <key>` with args and checks what
// holds for every answer: the exit code, and that the key is not repeated.
func projectRun(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs strings.Builder
	code = run(context.Background(), append([]string{"project", "--run", projectTestKey}, args...), &out, &errs)
	if said := out.String() + errs.String(); strings.Contains(said, projectTestKey) || strings.Contains(said, "c5n8r2vd6j4p") {
		t.Errorf("%q repeats the key: %s", args, said)
	}
	return code, out.String(), errs.String()
}

// projectDaemon is a daemon on loopback, in a home of its own.
func projectDaemon(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHEEPDOG_WEB_PORT", u.Port())
}

// Guards against words that reach the daemon as others than the agent wrote,
// such as a title taken for the value of --write, and against a refusal that
// looks like a success to the agent's shell.
func TestProjectCommand(t *testing.T) {
	var got projects.Command
	reply, status := projects.Reply{OK: true, Say: "Noted."}, http.StatusOK
	projectDaemon(t, func(w http.ResponseWriter, r *http.Request) {
		got = projects.Command{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || r.Method != http.MethodPost || r.URL.Path != "/api/projects/report" {
			t.Errorf("%s %s: %v", r.Method, r.URL.Path, err)
		}
		if status != http.StatusOK {
			http.Error(w, "404 page not found", status)
			return
		}
		_ = json.NewEncoder(w).Encode(reply)
	})
	type flags = map[string][]string
	for _, c := range []struct {
		args []string
		want projects.Command
	}{
		{[]string{"status"}, projects.Command{Verb: "status", Flags: flags{}}},
		{[]string{"start", "--write", "New header", "--file", "a.html", "--brief=Do -- it", "--file", "b.html"},
			projects.Command{Verb: "start", Text: "New header", Flags: flags{"write": {"true"}, "file": {"a.html", "b.html"}, "brief": {"Do -- it"}}}},
		{[]string{"tell", "t2", "Skip the archive"}, projects.Command{Verb: "tell", Target: "t2", Text: "Skip the archive", Flags: flags{}}},
		{[]string{"close", "t2"}, projects.Command{Verb: "close", Target: "t2", Flags: flags{}}},
		{[]string{"step", "1"}, projects.Command{Verb: "step", Text: "1", Flags: flags{}}},
		{[]string{"result", "Two dead links.", "--point", "--old is a flag", "--not-done", "-"},
			projects.Command{Verb: "result", Text: "Two dead links.", Flags: flags{"point": {"--old is a flag"}, "not-done": {"-"}}}},
	} {
		code, out, errs := projectRun(t, c.args...)
		c.want.Key = projectTestKey
		if !regexp.MustCompile(`^c-[0-9a-f]{16}$`).MatchString(got.ID) {
			t.Errorf("%q has the id %q", c.args, got.ID)
		}
		got.ID = ""
		if code != 0 || out != "Noted.\n" || errs != "" || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q = %d %q %q and sent\n%+v, want\n%+v", c.args, code, out, errs, got, c.want)
		}
	}

	got = projects.Command{}
	for _, args := range [][]string{
		{"result", "Two", "dead links"}, {"result", "x", "--point"}, {"result", "x", "--point", "--path", "a"},
		{"start", "x", "--force"}, {"start", "x", "--write=no"}, {"state", "--" + projectTestKey},
	} {
		if code, _, errs := projectRun(t, args...); code != 1 || errs == "" || got.Verb != "" {
			t.Errorf("%q = %d %q and sent %+v, want a refusal that sends nothing", args, code, errs, got)
		}
	}

	reply = projects.Reply{Code: projects.CodeHeld, Why: "The owner stopped this project.", Fix: "Wait."}
	if code, out, errs := projectRun(t, "status"); code != 1 || out != "" || errs != "The owner stopped this project.\nWait.\n" {
		t.Errorf("a refusal = %d %q %q", code, out, errs)
	}
	status = http.StatusNotFound // a daemon from before projects
	if code, _, errs := projectRun(t, "status"); code != 1 || !strings.Contains(errs, "does not know projects") {
		t.Errorf("an old daemon = %d %q", code, errs)
	}
}

// Guards against a Codex agent in its sandbox that cannot report, and against a
// command that is done twice: the mailbox is only for a connection that was
// never made, and a command nobody answered is taken back.
func TestProjectMailbox(t *testing.T) {
	var heard atomic.Int32
	projectDaemon(t, func(w http.ResponseWriter, _ *http.Request) {
		heard.Add(1)
		if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = c.Close()
		}
	})
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	dial, pause, wait := netDial, mailPause, daemonRestartWait
	t.Cleanup(func() { netDial, mailPause, daemonRestartWait = dial, pause, wait })
	daemonRestartWait = 0
	blocked := func(errno syscall.Errno) {
		netDial = func(_ context.Context, network, _ string) (net.Conn, error) {
			return nil, &net.OpError{Op: "dial", Net: network, Err: os.NewSyscallError("connect", errno)}
		}
	}
	box := filepath.Join(cfg.DataDir, "projects", "p3k9", "mail", "t2")
	var mail projects.Command
	var waited time.Duration
	pauses, answerAt := 0, 2
	mailPause = func(_ context.Context, d time.Duration) {
		pauses++
		waited += d
		files, _ := filepath.Glob(filepath.Join(box, "in", "*"))
		if len(files) != 1 || filepath.Ext(files[0]) != ".json" {
			t.Fatalf("the mailbox has %v, want one whole request", files)
		}
		raw, err := os.ReadFile(files[0])
		if err != nil || json.Unmarshal(raw, &mail) != nil || filepath.Base(files[0]) != mail.ID+".json" {
			t.Fatalf("request %s = %s (%v)", files[0], raw, err)
		}
		out := filepath.Join(box, "out")
		if err := os.MkdirAll(out, 0o700); err != nil {
			t.Fatal(err)
		}
		switch pauses {
		case answerAt - 1: // the daemon is in the middle of writing
			_ = os.WriteFile(filepath.Join(out, mail.ID+".json"), []byte(`{"ok":tr`), 0o600)
		case answerAt:
			_ = os.WriteFile(filepath.Join(out, mail.ID+".json"), []byte(`{"ok":true,"say":"The lead gets it."}`), 0o600)
			_ = os.Remove(files[0])
		}
	}

	blocked(syscall.EPERM)
	if code, _, errs := projectRun(t, "ask", "Which logo?"); code != 1 || pauses != 0 || !strings.Contains(errs, "not permitted") {
		t.Errorf("without a mailbox = %d %q after %d looks", code, errs, pauses)
	}
	if err := os.MkdirAll(box, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, errno := range []syscall.Errno{syscall.EPERM, syscall.EACCES, syscall.ECONNREFUSED} {
		blocked(errno)
		pauses, mail = 0, projects.Command{}
		code, out, errs := projectRun(t, "ask", "Which logo?")
		if code != 0 || out != "The lead gets it.\n" || mail.Key != projectTestKey || mail.Verb != "ask" || mail.Text != "Which logo?" {
			t.Errorf("%v: %d %q %q, mailed %+v", errno, code, out, errs, mail)
		}
	}

	pauses, answerAt, waited = 0, -1, 0
	code, _, errs := projectRun(t, "ask", "Which logo?")
	if code != 1 || errs != "Sheepdog did not answer. Is it running?\nIt may still be done. Run status before you send it again.\n" || waited != projects.MailWait {
		t.Errorf("no answer = %d %q after %s", code, errs, waited)
	}
	if left, _ := filepath.Glob(filepath.Join(box, "*", "*")); len(left) != 0 {
		t.Errorf("left in the mailbox: %v", left)
	}

	netDial, pauses = dial, 0
	if code, _, errs := projectRun(t, "ask", "Which logo?"); code != 1 || heard.Load() != 1 || pauses != 0 {
		t.Errorf("a connection that broke = %d %q, sent %d times, %d looks at the mailbox; the daemon may have the command", code, errs, heard.Load(), pauses)
	}
	if code, _, errs := projectRun(t, "state", strings.Repeat("x", projects.MailMaxBytes)); code != 1 || heard.Load() != 1 || !strings.Contains(errs, "64 KiB") {
		t.Errorf("a command above 64 KiB = %d %q", code, errs)
	}
}

// Guards against a key that leads the command to a folder outside the project's mail.
func TestProjectMailboxStaysInside(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "projects", "p3k9", "mail", "t2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if projectMailbox(dir, projectTestKey) == "" {
		t.Error("the run's own mailbox is not found")
	}
	for _, key := range []string{"", "p3k9", "p3k9.t2", "p3k9...x", "p3k9/mail.t2.x", "../projects/p3k9.t2.x", "p3k9.t2/../t2.x", "p3k9.t3.x"} {
		if got := projectMailbox(dir, key); got != "" {
			t.Errorf("the key %q leads to %s", key, got)
		}
	}
}

// Without a key or a verb nothing is sent, and the help says what to do next.
func TestProjectHelp(t *testing.T) {
	var out, errs strings.Builder
	if code := run(t.Context(), []string{"project", "--help"}, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Errorf("--help = %d %s", code, errs.String())
	}
	for _, verb := range []string{"status", "start", "tell", "accept", "stop", "close", "decide", "state", "steps", "step", "ask", "blocked", "result", "note"} {
		if !regexp.MustCompile(`(?m)^  .*\b` + verb + `\b`).MatchString(out.String()) {
			t.Errorf("the help does not name %s", verb)
		}
	}
	for name := range projectFlags {
		if !strings.Contains(out.String(), "--"+name) {
			t.Errorf("the help does not name --%s", name)
		}
	}
	for _, args := range [][]string{{"project"}, {"project", "status"}, {"project", "--run", projectTestKey}} {
		if code := run(t.Context(), args, &out, &errs); code != 2 {
			t.Errorf("%q = %d, want 2 and the usage", args, code)
		}
	}
}
