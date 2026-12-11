package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// keys set with --stdin: the key is checked, saved in the env file
// beside the config (0600) and never printed; a rejected key saves
// nothing.
func TestKeysSetStdin(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	envPath := filepath.Join(dir, ".env")
	var out, errb strings.Builder
	code := runKeys(context.Background(), []string{"set", "gemini", "--config", cfgPath, "--stdin"}, strings.NewReader(initGeminiKey+"\n"), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	env, err := onboard.ReadEnvFile(envPath)
	if err != nil || env["GEMINI_API_KEY"] != initGeminiKey {
		t.Fatalf("env file: %v %v", err, env["GEMINI_API_KEY"] != "")
	}
	if st, _ := os.Stat(envPath); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if strings.Contains(out.String()+errb.String(), initGeminiKey) {
		t.Error("the key was printed")
	}
	if !strings.Contains(out.String(), "Saved GEMINI_API_KEY") || !strings.Contains(out.String(), "not running") {
		t.Errorf("output:\n%s", out.String())
	}

	// A rejected key: exit 1 with the fix, and the saved key stays.
	out.Reset()
	errb.Reset()
	if code := runKeys(context.Background(), []string{"set", "--config", cfgPath, "--stdin", "gemini"}, strings.NewReader("AIza-wrong\n"), &out, &errb); code != 1 || !strings.Contains(errb.String(), "Nothing was saved") {
		t.Errorf("wrong key: exit %d\n%s", code, errb.String())
	}
	if env, _ := onboard.ReadEnvFile(envPath); env["GEMINI_API_KEY"] != initGeminiKey {
		t.Error("a rejected key replaced the saved one")
	}
	if strings.Contains(out.String()+errb.String(), "AIza-wrong") {
		t.Error("the rejected key was printed")
	}
}

// Without a terminal and without --stdin it refuses: an agent's pipe
// must not be where a person types a key.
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

func TestKeysSetUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"get"}, {"set"}, {"set", "nope"}, {"set", "gemini", "deepseek"}} {
		var out, errb strings.Builder
		if code := runKeys(context.Background(), args, strings.NewReader(""), &out, &errb); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	var out, errb strings.Builder
	if code := runKeys(context.Background(), []string{"--help"}, strings.NewReader(""), &out, &errb); code != 0 || !strings.Contains(errb.String(), "aistudio.google.com") {
		t.Errorf("help: %d %s", code, errb.String())
	}
}
