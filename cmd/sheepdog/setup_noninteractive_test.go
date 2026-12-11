package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// setup --non-interactive is what an agent runs: no question is asked,
// the models come from the environment, and each choice is a flag that
// lands in the env file or the login service.
func TestSetupNonInteractive(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	_, calls := fakeService(t)
	origExe := osExecutable
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	t.Cleanup(func() { osExecutable = origExe })
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	// Loading the env file sets these in the process: keep them in this test.
	unsetEnv(t, "SHEEPDOG_HERDR_BACKEND", "SHEEPDOG_WEB_BIND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_VOICE_PROVIDER")
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--herdr", "hc", "--phone-access", "on", "--service", "on", "--start=false"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Errorf("no config written: %v", err)
	}
	env, err := onboard.ReadEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if env["SHEEPDOG_HERDR_BACKEND"] != "hc" || env["SHEEPDOG_WEB_BIND"] != onboard.PhoneBind || env["GEMINI_API_KEY"] != initGeminiKey {
		t.Errorf("env file: backend %q bind %q key saved %v", env["SHEEPDOG_HERDR_BACKEND"], env["SHEEPDOG_WEB_BIND"], env["GEMINI_API_KEY"] != "")
	}
	if !strings.Contains(strings.Join(*calls, "\n"), "enable") && !strings.Contains(strings.Join(*calls, "\n"), "bootstrap") {
		t.Errorf("the login service was not installed: %v", *calls)
	}
	s := out.String()
	for _, want := range []string{"Start at login: on.", "sheepdog doctor --json", "sheepdog pair"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s+errb.String(), initGeminiKey) {
		t.Error("the key was printed")
	}

	// Run again with no model flags: the config is kept, phone access off.
	unsetEnv(t, "SHEEPDOG_WEB_BIND")
	out.Reset()
	if code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--phone-access", "off", "--start=false"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("second run exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	env, _ = onboard.ReadEnvFile(filepath.Join(dir, ".env"))
	if env["SHEEPDOG_WEB_BIND"] != "127.0.0.1" || !strings.Contains(out.String(), "Models: keeping") || strings.Contains(out.String(), "sheepdog pair") {
		t.Errorf("bind %q\n%s", env["SHEEPDOG_WEB_BIND"], out.String())
	}
}

// With no key anywhere it stops without asking (an agent cannot type one)
// and names the command the person runs.
func TestSetupNonInteractiveMissingKey(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	fakeService(t)
	// Loading the env file sets these in the process: keep them in this test.
	unsetEnv(t, "SHEEPDOG_HERDR_BACKEND", "SHEEPDOG_WEB_BIND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_VOICE_PROVIDER")
	dir := t.TempDir()
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", filepath.Join(dir, "config.toml"), "--start=false"}, strings.NewReader(""), &out, &errb)
	if code == 0 || !strings.Contains(errb.String(), "sheepdog keys set gemini") {
		t.Errorf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if strings.Contains(out.String(), "Gemini API key:") {
		t.Error("it asked for a key")
	}
}

// The choice flags and init's flags only go with --non-interactive.
func TestSetupChoiceFlagsNeedNonInteractive(t *testing.T) {
	for _, args := range [][]string{{"--phone-access", "on"}, {"--card", "recommended"}, {"--non-interactive", "--herdr", "tmux"}, {"--non-interactive", "--service", "yes"}} {
		var out, errb strings.Builder
		if code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb); code != 2 {
			t.Errorf("%v: exit %d\n%s", args, code, errb.String())
		}
	}
}
