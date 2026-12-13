package main

import (
	"bytes"
	"strings"
	"testing"
)

// agent-guide prints docs/agent-setup.md as built into the binary, so an
// agent reads the guide of the installed version. The guide sends keys to
// the person (sheepdog keys set, never --stdin) and the rest through setup
// --non-interactive and doctor --json.
func TestAgentGuide(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runAgentGuide(nil, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"sheepdog keys set", "--stdin", "sheepdog setup --non-interactive", "sheepdog doctor --json", "caused_by", "sheepdog factory doctor --json", "herdr-app", "herdr-core", "SHEEPDOG_VERSION", "Linux ARM64", "Apple silicon", "Show a code"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the guide lacks %q", want)
		}
	}
	if strings.Contains(out.String(), "--phone-access on") || strings.Contains(out.String(), "--phone-access off") {
		t.Error("the guide has the agent set --phone-access: only the person turns phone access on")
	}
	for _, args := range [][]string{{"extra"}, {"--json"}} {
		if code := runAgentGuide(args, &out, &errb); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
