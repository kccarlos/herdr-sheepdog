package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// Setup on the page and setup --non-interactive looked at the port only when the
// daemon was started, after the login service and the layout had changed.
func TestSetupRefusesATakenPort(t *testing.T) {
	for name, args := range map[string][]string{
		"browser":         nil,
		"non-interactive": {"--non-interactive", "--card", "recommended", "--skip-validate", "--herdr", "hc", "--service", "on"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, calls := setupNIEnv(t)
			t.Setenv("GEMINI_API_KEY", initGeminiKey)
			t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-test-0123456789")
			srv := httptest.NewServer(http.NotFoundHandler()) // another program
			t.Cleanup(srv.Close)
			t.Setenv("SHEEPDOG_WEB_PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:])
			origDisplay, origOpen := hasDisplay, openBrowser
			t.Cleanup(func() { hasDisplay, openBrowser = origDisplay, origOpen })
			hasDisplay = func() bool { return true }
			opened := false
			openBrowser = func(string) error { opened = true; return nil }
			var out, errb strings.Builder
			code := runSetup(context.Background(), append([]string{"--config", filepath.Join(dir, "config.toml")}, args...), strings.NewReader(""), &out, &errb)
			if code != 1 || !strings.Contains(errb.String(), "in use by another program") || strings.Contains(out.String(), "Your setup:") || opened || len(*calls) != 0 {
				t.Errorf("exit %d, opened %v, calls %q\n%s\n%s", code, opened, *calls, out.String(), errb.String())
			}
			if written, err := os.ReadDir(dir); err != nil || len(written) != 0 {
				t.Errorf("written before the refusal: %v %v", written, err)
			}
		})
	}
}

// Turning something off needs no port: it was refused when another program had it.
func TestSetupTurnsOffOnATakenPort(t *testing.T) {
	for _, flag := range []string{"--service", "--phone-access"} {
		t.Run(flag, func(t *testing.T) {
			dir, calls := setupNIEnv(t)
			t.Setenv("GEMINI_API_KEY", initGeminiKey)
			t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-test-0123456789")
			srv := httptest.NewServer(http.NotFoundHandler())
			t.Cleanup(srv.Close)
			t.Setenv("SHEEPDOG_WEB_PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:])
			cfg := filepath.Join(dir, "config.toml")
			if err := os.WriteFile(cfg, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errb strings.Builder
			code := runSetup(context.Background(), []string{"--non-interactive", "--config", cfg, flag, "off"}, strings.NewReader(""), &out, &errb)
			started := strings.Contains(strings.Join(*calls, "\n"), "start sheepdog")
			if code != 0 || started || !strings.Contains(out.String(), "Not starting sheepdog: another program has its port.") {
				t.Errorf("exit %d, calls %q\n%s\n%s", code, *calls, out.String(), errb.String())
			}
		})
	}
}

// The login service starts its own config: start, stop, restart and status
// with another --config for the same data folder used it and said nothing.
func TestLifecycleSaysConfigIsIgnored(t *testing.T) {
	const saying = "The login service for this data folder runs "
	commands := map[string]func(context.Context, []string) (int, string, string){}
	for _, name := range []string{"start", "stop", "restart", "status"} {
		commands[name] = func(ctx context.Context, args []string) (int, string, string) {
			var out, errb strings.Builder
			code := run(ctx, append([]string{name}, args...), &out, &errb)
			return code, out.String(), errb.String()
		}
	}
	for name, command := range commands {
		for _, other := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, another config %v", name, other), func(t *testing.T) {
				dir, _ := setupNIEnv(t)
				dataDir := filepath.Join(dir, "data")
				mine, theirs := filepath.Join(dir, "mine.toml"), filepath.Join(dir, "theirs.toml")
				body := fmt.Appendf(nil, "data_dir = %q\n", dataDir)
				if err := errors.Join(os.WriteFile(mine, body, 0o600), os.WriteFile(theirs, body, 0o600)); err != nil {
					t.Fatal(err)
				}
				runs := mine
				if other {
					runs = theirs
				}
				home, _ := serviceHome()
				spec := service.Spec{OS: runtimeGOOS, Home: home, Binary: "/usr/local/bin/sheepdog", EnvFile: filepath.Join(dir, ".env"), ConfigPath: runs}
				unit, err := spec.Render()
				if err := errors.Join(err, os.MkdirAll(filepath.Dir(spec.UnitPath()), 0o755), os.WriteFile(spec.UnitPath(), unit, 0o644)); err != nil {
					t.Fatal(err)
				}
				hello := helloServer(t)
				up := false
				serviceRunner = func(_ context.Context, _ string, args ...string) (string, error) { // setupNIEnv puts it back
					if !up && (slices.Contains(args, "start") || slices.Contains(args, "restart")) {
						up = true
						heldBy(t, dataDir, daemon.Info{Background: true, URL: hello})
					}
					return "", nil
				}
				code, out, errb := command(context.Background(), []string{"--config", mine})
				if said := strings.Contains(errb, saying+theirs+", not "+mine); said != other || strings.Contains(errb, saying) != other {
					t.Errorf("exit %d, said %v\n%s\n%s", code, said, out, errb)
				}
			})
		}
	}
}
