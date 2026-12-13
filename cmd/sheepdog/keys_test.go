package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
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
