package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// The daemon passes the config's argv templates to the runner, so with no
// config of the user's own it must build the same commands as internal/cli's
// defaults; a claude_cmd written in config.toml is used as written.
func TestBuildQuerierCommands(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "fakebin.sh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	argv := func(t *testing.T, r *cli.Runner, q cli.Query) []string {
		t.Helper()
		q.Workspace, q.Question = dir, "why"
		res, err := r.Run(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		return res.Argv
	}
	wired := func(t *testing.T, cfg config.Config) *cli.Runner {
		t.Helper()
		cfg.CLI.CodexBin, cfg.CLI.ClaudeBin = bin, bin
		r, err := (&App{cfg: cfg, log: logging.NopLogger{}}).buildQuerier()
		if err != nil || r == nil {
			t.Fatalf("buildQuerier: runner=%v err=%v", r, err)
		}
		return r
	}

	t.Run("defaults", func(t *testing.T) {
		got := wired(t, config.Default())
		base := cli.Config{CodexBin: bin, ClaudeBin: bin}
		want, err := cli.NewRunner(base, cli.Detect(base, logging.NopLogger{}))
		if err != nil {
			t.Fatal(err)
		}
		for name, q := range map[string]cli.Query{
			"claude":        {Backend: cli.Claude},
			"claude resume": {Backend: cli.Claude, Session: "s1"},
			"codex":         {Backend: cli.Codex},
			"codex resume":  {Backend: cli.Codex, Session: "s1"},
		} {
			if g, w := argv(t, got, q), argv(t, want, q); !slices.Equal(g, w) {
				t.Errorf("%s:\n daemon %q\n cli    %q", name, g, w)
			}
		}
	})

	t.Run("claude_cmd from config.toml", func(t *testing.T) {
		path := filepath.Join(dir, "config.toml")
		if err := os.WriteFile(path, []byte("[cli]\nclaude_cmd = [\"claude\", \"mine\", \"{question}\"]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if g := argv(t, wired(t, cfg), cli.Query{Backend: cli.Claude}); !slices.Equal(g, []string{bin, "mine", "why"}) {
			t.Errorf("argv = %q", g)
		}
	})
}
