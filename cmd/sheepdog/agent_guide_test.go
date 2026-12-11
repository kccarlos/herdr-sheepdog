package main

import (
	"strings"
	"testing"
)

// agent-guide prints docs/agent-setup.md from the binary, and that guide
// sends keys through `sheepdog keys set` and the rest through setup
// --non-interactive: never a hand edit of the env file.
func TestAgentGuide(t *testing.T) {
	var out, errb strings.Builder
	if code := runAgentGuide(nil, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	s := out.String()
	for _, want := range []string{"# Set up Sheepdog", "sheepdog keys set gemini", "sheepdog setup --non-interactive", "sheepdog doctor --json", "caused_by"} {
		if !strings.Contains(s, want) {
			t.Errorf("the guide lacks %q", want)
		}
	}
	if strings.Contains(s, "This is the one file edit this page allows") {
		t.Error("the guide still has the agent edit the env file")
	}
	if code := runAgentGuide([]string{"extra"}, &out, &errb); code != 2 {
		t.Errorf("extra argument: exit %d", code)
	}
}
