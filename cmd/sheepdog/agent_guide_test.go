package main

import (
	"bytes"
	"os"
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
	disk, err := os.ReadFile("../../docs/agent-setup.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), disk) {
		t.Error("agent-guide is not docs/agent-setup.md")
	}
	for _, want := range []string{"sheepdog keys set", "--stdin", "sheepdog setup --non-interactive", "sheepdog doctor --json", "caused_by", "sheepdog factory doctor --json"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the guide lacks %q", want)
		}
	}
	for _, args := range [][]string{{"extra"}, {"--json"}} {
		if code := runAgentGuide(args, &out, &errb); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
