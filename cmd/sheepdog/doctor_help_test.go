package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A failed doctor ends with the link, as text and as the help field.
func TestDoctorEndsWithHelpLink(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfg, []byte("not toml ="), 0o600); err != nil {
		t.Fatal(err)
	}
	const link = "/docs/troubleshooting.md#install-and-setup"
	for flag, end := range map[string]string{"--json=false": link + "\n", "--json": link + "\"\n}\n"} {
		var out, errOut bytes.Buffer
		code := runDoctor(context.Background(), []string{"--config", cfg, flag}, &out, &errOut)
		if code != 1 || !strings.HasSuffix(out.String(), end) || strings.Count(out.String(), link) != 1 {
			t.Errorf("%s: exit %d, stderr %q, output:\n%s", flag, code, errOut.String(), out.String())
		}
	}
}
