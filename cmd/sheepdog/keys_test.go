package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// keys set from a pipe (--stdin): a key that passes is saved in the env
// file beside the config (0600); --skip-validate saves it unchecked and
// says so; a rejected key saves nothing and leaves the saved one; an
// unreachable provider names --skip-validate. Without --stdin a pipe is
// refused: an agent's pipe is not where a person types a key. Each row
// starts from its own env file; no key is ever printed.
func TestKeysSetStdin(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	for _, tc := range []struct {
		name        string
		args        []string
		key         string
		before      string // GEMINI_API_KEY saved before the row
		code        int
		saved       string // GEMINI_API_KEY in the env file afterwards
		says        string
		unreachable bool
	}{
		{"good key", []string{"set", "gemini", "--stdin"}, initGeminiKey, "", 0, initGeminiKey, "Saved GEMINI_API_KEY", false},
		{"rejected key, flags first", []string{"set", "--stdin", "gemini"}, "AIza-wrong", "AIza-saved-before", 1, "AIza-saved-before", "Nothing was saved", false},
		{"unchecked", []string{"set", "gemini", "--stdin", "--skip-validate"}, "AIza-unchecked", "", 0, "AIza-unchecked", "Not checked (--skip-validate)", false},
		{"provider unreachable", []string{"set", "gemini", "--stdin"}, "AIza-offline", "", 1, "", "--skip-validate saves it unchecked", true},
		{"a pipe without --stdin", []string{"set", "gemini"}, "AIza-typed-into-a-pipe", "", 1, "", "no terminal", false},
	} {
		cfgPath, _, _ := lifeSetup(t, "")
		envPath := filepath.Join(filepath.Dir(cfgPath), ".env")
		if tc.before != "" {
			if err := onboard.EditEnvFile(envPath, map[string]string{"GEMINI_API_KEY": tc.before}, nil); err != nil {
				t.Fatal(err)
			}
		}
		if tc.unreachable {
			old := onboardEndpoints
			onboardEndpoints = func() onboard.Endpoints {
				return onboard.Endpoints{GeminiBase: "http://127.0.0.1:" + strconv.Itoa(freePort(t))}
			}
			t.Cleanup(func() { onboardEndpoints = old })
		}
		var out, errb strings.Builder
		code := runKeys(context.Background(), append(tc.args, "--config", cfgPath), strings.NewReader(tc.key+"\n"), &out, &errb)
		all := out.String() + errb.String()
		env, _ := onboard.ReadEnvFile(envPath)
		if code != tc.code || env["GEMINI_API_KEY"] != tc.saved || !strings.Contains(all, tc.says) {
			t.Errorf("%s: exit %d, saved %v, output:\n%s", tc.name, code, env["GEMINI_API_KEY"] == tc.saved, all)
		}
		if strings.Contains(all, tc.key) {
			t.Errorf("%s: the key was printed", tc.name)
		}
		if code == 0 && !strings.Contains(all, "not running") {
			t.Errorf("%s: no word about the daemon:\n%s", tc.name, all)
		}
		if st, err := os.Stat(envPath); code == 0 && (err != nil || st.Mode().Perm() != 0o600) {
			t.Errorf("%s: env file: %v", tc.name, err)
		}
	}
}

// At the hidden prompt Ctrl+C (the command's context ending) ends it, and
// --stdin at a terminal still hides the key.
func TestReadKeyPrompt(t *testing.T) {
	notATTY, err := os.CreateTemp(t.TempDir(), "tty") // stty fails on it; the prompt path is the same
	if err != nil {
		t.Fatal(err)
	}
	p, _ := onboard.KeyProviderByID("gemini")
	for _, fromStdin := range []bool{false, true} {
		r, w := io.Pipe() // input that never comes
		var out strings.Builder
		in := newPrompter(r, &out)
		in.tty = notATTY
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		done := make(chan error, 1)
		go func() { _, err := readKey(ctx, p, in, fromStdin); done <- err }()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(out.String(), "not shown") {
				t.Errorf("--stdin %v: err %v, prompt %q", fromStdin, err, out.String())
			}
		case <-time.After(5 * time.Second):
			t.Errorf("--stdin %v: Ctrl+C did not end the prompt", fromStdin)
		}
		_ = w.Close()
	}
}

// Wrong use exits 2 and never repeats what was typed (it may be a key);
// --help names where to get each key.
func TestKeysSetUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{}, 2, "usage: sheepdog keys set"},
		{[]string{"set", "AIzaSyPASTED-IN-THE-WRONG-PLACE"}, 2, "unknown provider"},
		{[]string{"AIzaSyPASTED-IN-THE-WRONG-PLACE"}, 2, "unknown command"},
		{[]string{"--help"}, 0, "aistudio.google.com"},
	} {
		var out, errb strings.Builder
		code := runKeys(context.Background(), tc.args, strings.NewReader(""), &out, &errb)
		if code != tc.code || !strings.Contains(errb.String(), tc.says) || strings.Contains(errb.String(), "PASTED") {
			t.Errorf("%v: exit %d\n%s", tc.args, code, errb.String())
		}
	}
}

// After "No voice for now" a key turns on only the orchestrator that uses it:
// keys set says who then reads the agents' text, or that it stays off.
func TestKeysSetWithoutAVoice(t *testing.T) {
	for provider, says := range map[string]string{
		"gemini":   "The orchestrator is on: what you type and what your agents write goes to Gemini.",
		"deepseek": "The orchestrator is off",
	} {
		t.Run(provider, func(t *testing.T) {
			noOnboardKeys(t)
			unsetEnv(t, "GEMINI_API_KEY", "DEEPSEEK_API_KEY") // saved keys load into this process
			cfgPath, _, _ := lifeSetup(t, "[voice]\nenabled = false\n")
			var out, errb strings.Builder
			code := runKeys(context.Background(), []string{"set", provider, "--config", cfgPath, "--stdin", "--skip-validate"}, strings.NewReader("AIza-none-test\n"), &out, &errb)
			if code != 0 || !strings.Contains(out.String(), "the voice stays off") || !strings.Contains(out.String(), says) {
				t.Errorf("exit %d\n%s%s", code, out.String(), errb.String())
			}
		})
	}
}

// With a daemon running under the login service, keys set restarts it so
// it uses the key, through the service; --no-restart only says how.
func TestKeysSetRestartsTheDaemon(t *testing.T) {
	unsetEnv(t, "GEMINI_API_KEY") // the restart loads the saved key into this process
	cfgPath, dataDir, _ := lifeSetup(t, "")
	home, _ := fakeService(t)
	origExe := osExecutable
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	defer func() { osExecutable = origExe }()
	old := exec.Command("sleep", "30") // the "daemon": a child of this test
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Process.Kill(); _ = old.Wait() }()
	unit := service.Spec{OS: runtimeGOOS, Home: home}.UnitPath()
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("unit"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name":"sheepdog"}`))
	}))
	defer srv.Close()
	lock, err := daemon.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	for _, tc := range []struct {
		name      string
		extra     []string
		restarted bool
		says      string
	}{
		{"restart", nil, true, "sheepdog started again by the login service"},
		{"--no-restart", []string{"--no-restart"}, false, "uses the key after a restart: sheepdog restart"},
	} {
		if err := lock.Write(daemon.Info{PID: old.Process.Pid, URL: srv.URL}); err != nil {
			t.Fatal(err)
		}
		restarted := false
		serviceRunner = func(_ context.Context, name string, args ...string) (string, error) {
			cmd := name + " " + strings.Join(args, " ")
			switch {
			case strings.Contains(cmd, "kickstart -k") || strings.Contains(cmd, "--user restart"):
				restarted = true
				return "", lock.Write(daemon.Info{PID: old.Process.Pid + 1, URL: srv.URL})
			case strings.Contains(cmd, "launchctl print"):
				return fmt.Sprintf("state = running\n\tpid = %d\n", old.Process.Pid), nil
			case strings.Contains(cmd, "is-active"):
				return "active\n", nil
			}
			return "", nil
		}
		var out, errb strings.Builder
		args := append([]string{"set", "gemini", "--config", cfgPath, "--stdin", "--skip-validate"}, tc.extra...)
		code := runKeys(context.Background(), args, strings.NewReader("AIza-restart-test\n"), &out, &errb)
		if code != 0 || restarted != tc.restarted || !strings.Contains(out.String(), tc.says) {
			t.Errorf("%s: exit %d restarted %v\n%s%s", tc.name, code, restarted, out.String(), errb.String())
		}
	}
}
