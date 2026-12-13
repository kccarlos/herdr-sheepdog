package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// setupNIEnv isolates a setup --non-interactive run: the fake key API and
// login service, a closed web port (no daemon on this machine is asked),
// and the env settings a run loads into the process put back afterwards.
func setupNIEnv(t *testing.T) (dir string, calls *[]string) {
	t.Helper()
	fakeKeyAPI(t)
	noOnboardKeys(t)
	_, calls = fakeService(t)
	origExe, origOS := osExecutable, runtimeGOOS
	osExecutable = func() (string, error) { return "/usr/local/bin/sheepdog", nil }
	runtimeGOOS = "linux" // systemd: the fake service answers at once (launchd's install waits for the job)
	t.Cleanup(func() { osExecutable, runtimeGOOS = origExe, origOS })
	unsetEnv(t, "GEMINI_API_KEY", "SHEEPDOG_HERDR_BACKEND", "SHEEPDOG_WEB_BIND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_VOICE_PROVIDER")
	t.Setenv("SHEEPDOG_WEB_PORT", strconv.Itoa(freePort(t)))
	t.Setenv("PATH", t.TempDir()) // no herdr of this machine's
	return t.TempDir(), calls
}

// setup --non-interactive is what an agent runs: no question is asked,
// the key comes from the environment (the person saved it), init's model
// flags pass through, and each choice is a flag that lands in the env
// file or the login service. A second run keeps the models.
func TestSetupNonInteractive(t *testing.T) {
	dir, calls := setupNIEnv(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	cfgPath := filepath.Join(dir, "config.toml")
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--card", "free", "--skip-validate", "--herdr", "hc", "--phone-access", "on", "--service", "on", "--start=false"}, strings.NewReader(""), &out, &errb)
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

	unsetEnv(t, "SHEEPDOG_WEB_BIND")
	out.Reset()
	if code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--phone-access", "off", "--start=false"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("second run exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	env, _ = onboard.ReadEnvFile(filepath.Join(dir, ".env"))
	if env["SHEEPDOG_WEB_BIND"] != "127.0.0.1" || !strings.Contains(out.String(), "Models: keeping") || strings.Contains(out.String(), "sheepdog pair") {
		t.Errorf("bind %q\n%s", env["SHEEPDOG_WEB_BIND"], out.String()+errb.String())
	}
}

// With no key anywhere it stops without asking (an agent cannot type one)
// and names the command the person runs; it writes no config.
func TestSetupNonInteractiveMissingKey(t *testing.T) {
	dir, _ := setupNIEnv(t)
	cfgPath := filepath.Join(dir, "config.toml")
	var out, errb strings.Builder
	code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfgPath, "--start=false"}, strings.NewReader(""), &out, &errb)
	if code == 0 || !strings.Contains(errb.String(), "sheepdog keys set gemini") || strings.Contains(out.String(), "Gemini API key:") {
		t.Errorf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if _, err := os.Stat(cfgPath); err == nil {
		t.Error("a config was written without a key")
	}
}

// The choice flags and init's model flags go only with --non-interactive,
// and take only their own values.
func TestSetupChoiceFlagsNeedNonInteractive(t *testing.T) {
	for _, args := range [][]string{
		{"--phone-access", "on"},
		{"--start=false"},
		{"--card", "recommended"},
		{"--skip-validate"},
		{"--non-interactive", "--herdr", "tmux"},
		{"--non-interactive", "--service", "yes"},
		{"--non-interactive", "stray"},
	} {
		var out, errb strings.Builder
		if code := runSetup(context.Background(), args, strings.NewReader(""), &out, &errb); code != 2 {
			t.Errorf("%v: exit %d\n%s", args, code, errb.String())
		}
	}
}

// Every one of init's model flags passes through setup: the list comes
// from init's own flags, so a new init flag cannot be forgotten.
func TestSetupTakesInitsFlags(t *testing.T) {
	names := initModelFlags()
	if !slices.Contains(names, "card") || !slices.Contains(names, "skip-validate") || slices.Contains(names, "config") || slices.Contains(names, "non-interactive") {
		t.Fatalf("init's model flags: %v", names)
	}
	for _, name := range names {
		var errb strings.Builder
		// --herdr tmux stops it right after the flags are read.
		runSetup(context.Background(), []string{"--non-interactive", "--" + name + "=true", "--herdr", "tmux"}, strings.NewReader(""), &strings.Builder{}, &errb)
		if strings.Contains(errb.String(), "not defined") {
			t.Errorf("setup lacks init's --%s: %s", name, errb.String())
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
