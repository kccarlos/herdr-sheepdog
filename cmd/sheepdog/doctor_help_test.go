package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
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

// The styled view must not hide a check: every detail, fix and command is
// there, the failures first, and the help link last.
func TestShowDoctorKeepsEveryCheck(t *testing.T) {
	results := []onboard.Result{
		{Name: "config", Detail: "loaded /c/config.toml"},
		{Name: "push", Status: onboard.Skip, Detail: "no phone yet"},
		{Name: "bind", Status: onboard.Warn, Detail: "this machine only", Fix: "turn phone access on", Command: "sheepdog setup --phone-access on"},
		{Name: "deepseek balance", Detail: "4.20 USD left"},
		{Name: "gemini key", Status: onboard.Fail, Detail: "rejected (HTTP 400)", Fix: "get a key at https://example.com/key", Command: "sheepdog keys set gemini"},
		{Name: "voice", Status: onboard.Fail, Detail: "starts on gemini", Fix: "fix gemini key first", Command: "sheepdog keys set gemini", CausedBy: "gemini key"},
		{Name: "web port", Status: onboard.Fail, Detail: "127.0.0.1:1 is taken by another program", Fix: "stop that program"},
	}
	code := 0
	out := shown(func(o style.Out) { code = showDoctor(o, results) })
	if code != 1 || !strings.Contains(out, "3 errors, 1 warning") || !strings.HasSuffix(out, "Help: "+onboard.HelpURL(results, version)) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	for _, r := range results {
		for _, want := range []string{r.Name, r.Detail, r.Fix, r.Command} {
			if !strings.Contains(strings.ToLower(out), strings.ToLower(want)) {
				t.Errorf("%s: no %q in:\n%s", r.Name, want, out)
			}
		}
	}
	last := -1
	for _, want := range []string{"✗ gemini key", "✗ voice", "✗ web port", "! bind", "✓ config", "✓ deepseek balance", "- push"} {
		at := strings.Index(out, want)
		if at <= last {
			t.Errorf("%q is missing or out of order:\n%s", want, out)
		}
		last = at
	}
	if !strings.Contains(out, "fix gemini key first; this one goes away with it") || strings.Count(out, "sheepdog keys set gemini") != 1 {
		t.Errorf("a check that fails because of another:\n%s", out)
	}
	if out := shown(func(o style.Out) { code = showDoctor(o, results[:1]) }); code != 0 || !strings.Contains(out, "Everything is fine") || strings.Contains(out, "Help:") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}
