package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// keys set with --stdin: a key that passes is saved in the env file beside
// the config (0600); --skip-validate saves it unchecked and says so; a
// rejected key saves nothing and leaves the saved one. No key is ever
// printed.
func TestKeysSetStdin(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	// A port nothing listens on: the daemon check must never reach a
	// sheepdog running on this machine.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	if err := os.WriteFile(cfgPath, []byte("[web]\nport = "+strconv.Itoa(port)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		args  []string
		key   string
		code  int
		saved string // GEMINI_API_KEY in the env file afterwards
		says  string
	}{
		{"good key", []string{"set", "gemini", "--config", cfgPath, "--stdin"}, initGeminiKey, 0, initGeminiKey, "Saved GEMINI_API_KEY"},
		{"rejected key, flags first", []string{"set", "--config", cfgPath, "--stdin", "gemini"}, "AIza-wrong", 1, initGeminiKey, "Nothing was saved"},
		{"unchecked", []string{"set", "gemini", "--config", cfgPath, "--stdin", "--skip-validate"}, "AIza-unchecked", 0, "AIza-unchecked", "Not checked (--skip-validate)"},
	} {
		var out, errb strings.Builder
		code := runKeys(context.Background(), tc.args, strings.NewReader(tc.key+"\n"), &out, &errb)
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
	}
	if st, err := os.Stat(envPath); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("env file: %v", err)
	}
}

// Without a terminal and without --stdin it refuses and saves nothing: an
// agent's pipe must not be where a person types a key.
func TestKeysSetNeedsATerminal(t *testing.T) {
	dir := t.TempDir()
	var out, errb strings.Builder
	code := runKeys(context.Background(), []string{"set", "deepseek", "--config", filepath.Join(dir, "config.toml")}, strings.NewReader("sk-typed-into-a-pipe\n"), &out, &errb)
	if code != 1 || !strings.Contains(errb.String(), "no terminal") {
		t.Errorf("exit %d\n%s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
		t.Error("an env file was written")
	}
}

// Wrong use exits 2; --help names where to get each key.
func TestKeysSetUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{}, 2, "usage: sheepdog keys set"},
		{[]string{"get"}, 2, "unknown command"},
		{[]string{"set"}, 2, "name one provider"},
		{[]string{"set", "nope"}, 2, "unknown provider"},
		{[]string{"set", "gemini", "deepseek"}, 2, "name one provider"},
		{[]string{"--help"}, 0, "aistudio.google.com"},
	} {
		var out, errb strings.Builder
		if code := runKeys(context.Background(), tc.args, strings.NewReader(""), &out, &errb); code != tc.code || !strings.Contains(errb.String(), tc.says) {
			t.Errorf("%v: exit %d\n%s", tc.args, code, errb.String())
		}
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
