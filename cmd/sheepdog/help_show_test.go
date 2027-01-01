package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// A command added to printUsage must reach a person too, with its line.
func TestHelpShowsEveryCommand(t *testing.T) {
	var usage strings.Builder
	printUsage(&usage)
	help := shown(func(o style.Out) { showHelp(o, true) })
	n := 0
	for _, l := range strings.Split(usage.String(), "\n") {
		if !strings.HasPrefix(l, "  ") {
			continue
		}
		n++
		if !strings.Contains(help, strings.Join(strings.Fields(l), " ")) {
			t.Errorf("the help lacks %q", strings.TrimSpace(l))
		}
	}
	if n < 20 {
		t.Errorf("only %d commands seen in printUsage", n)
	}
	for _, g := range helpGroups {
		for _, c := range g.commands {
			if !strings.Contains(usage.String(), "\n  "+c+" ") {
				t.Errorf("helpGroups names %s, which printUsage does not have", c)
			}
		}
	}
}

// `sheepdog setup` is the next step until setup has left a file, in the help
// and for `sheepdog` alone, which always names the help.
func TestHelpNamesSetupUntilItIsDone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if setupDone() {
		t.Fatal("done in an empty home")
	}
	if out := shown(func(o style.Out) { showHelp(o, setupDone()) }); !strings.HasSuffix(out, "→ sheepdog setup") {
		t.Errorf("the last line of the help:\n%s", out)
	}
	if out := shown(func(o style.Out) { showWelcome(o, setupDone()) }); !strings.HasSuffix(out, "→ sheepdog setup → sheepdog help") {
		t.Errorf("sheepdog alone:\n%s", out)
	}
	env := setupEnvPath("", "")
	if err := os.MkdirAll(filepath.Dir(env), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := shown(func(o style.Out) { showHelp(o, setupDone()) }); strings.Contains(out, "→") {
		t.Errorf("a next step after setup:\n%s", out)
	}
	if out := shown(func(o style.Out) { showWelcome(o, setupDone()) }); !strings.HasSuffix(out, "→ sheepdog status → sheepdog help") {
		t.Errorf("sheepdog alone after setup:\n%s", out)
	}
}
