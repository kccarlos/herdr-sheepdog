package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
)

// A Software factory mod copied from the gallery (old, no marker) is brought to
// this version and recorded by setup, so the daemon keeps it current; setup
// never creates one.
func TestSetupFactoryModRefreshesAndRecordsAGalleryCopy(t *testing.T) {
	panel := fstest.MapFS{
		"mods/sheepdog/main.js":  {Data: []byte("new main")},
		"mods/sheepdog/mod.js":   {Data: []byte(`export const MOD = "sheepdog";`)},
		"mods/sheepdog/mod.json": {Data: []byte(`{"title":"Sheepdog"}`)},
	}
	home := t.TempDir()
	var out bytes.Buffer
	setupFactoryMod(home, setupEnvironmentOptions{Panel: panel, Out: &out})
	dir := filepath.Join(home, "mods", "sheepdog-factory")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("setup created the factory mod: %v", err)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte("gallery main"), 0o644); err != nil {
		t.Fatal(err)
	}
	setupFactoryMod(home, setupEnvironmentOptions{Panel: panel, Out: &out})
	if b, _ := os.ReadFile(filepath.Join(dir, "main.js")); string(b) != "new main" {
		t.Fatalf("main.js = %q, want this version's", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "mod.js")); !strings.Contains(string(b), `"sheepdog-factory"`) {
		t.Fatalf("mod.js = %q", b)
	}
	if _, err := panelsync.ReadMarker(dir); err != nil {
		t.Fatalf("no marker, so the daemon would never update it: %v", err)
	}
}
