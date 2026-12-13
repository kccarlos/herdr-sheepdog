package docscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAgentSetupPrompt checks the copy-paste prompt in README.md. It names a
// release tag, never main: main's guide changes with the code, so a prompt
// that follows it breaks for a person who installs an older release. The
// release checklist (docs/dev/signing.md) bumps the tag.
func TestAgentSetupPrompt(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`raw\.githubusercontent\.com/kccarlos/herdr-sheepdog/([^/\s]+)/docs/agent-setup\.md`)
	m := re.FindAllStringSubmatch(string(b), -1)
	if len(m) == 0 {
		t.Fatal("README.md has no agent-setup prompt")
	}
	tag := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	for _, x := range m {
		if !tag.MatchString(x[1]) {
			t.Errorf("README.md prompt points at %q: pin it to a release tag such as v0.1.36, not a branch", x[1])
		}
	}
}

// TestAgentSetupGuideRules checks what the guide gives the agent to run: the
// installer line is pinned to the guide's tag and stops before its own
// interactive setup, and no command block passes --phone-access (only the
// person turns phone access on; the guide may name the flag in prose, for the
// person's own terminal).
func TestAgentSetupGuideRules(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs/agent-setup.md"))
	if err != nil {
		t.Fatal(err)
	}
	in, installs := false, 0
	for _, line := range strings.Split(string(b), "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "```") {
			in = !in
			continue
		}
		if !in {
			continue
		}
		if strings.Contains(l, "--phone-access") {
			t.Errorf("a command block passes --phone-access: %q", l)
		}
		if strings.HasPrefix(l, "curl ") && strings.Contains(l, "scripts/install.sh") {
			installs++
			if !strings.HasSuffix(l, "| SHEEPDOG_VERSION=$TAG SHEEPDOG_NO_SETUP=1 sh") {
				t.Errorf("the installer line is not pinned to $TAG with SHEEPDOG_NO_SETUP=1: %q", l)
			}
		}
	}
	if installs == 0 {
		t.Error("the guide has no installer line")
	}
}
