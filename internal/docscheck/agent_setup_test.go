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

// TestAgentSetupGuideRules checks the guide's own rules that the code cannot
// enforce for an agent: which herdr and architectures it names, where it
// installs from, and that it never opens phone access itself.
func TestAgentSetupGuideRules(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs/agent-setup.md"))
	if err != nil {
		t.Fatal(err)
	}
	g := string(b)
	for _, want := range []string{"herdr-app", "herdr-core", "Linux x86-64", "ARM64", "SHEEPDOG_VERSION", "sheepdog factory doctor --json", "Show a code", "sheepdog pair"} {
		if !strings.Contains(g, want) {
			t.Errorf("docs/agent-setup.md lacks %q", want)
		}
	}
	// The setup command the guide gives is never run with --phone-access.
	for _, line := range strings.Split(g, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "sheepdog setup --non-interactive") && strings.Contains(line, "--phone-access") {
			t.Errorf("the guide's setup command passes --phone-access: %q", line)
		}
	}
	if strings.Contains(g, "install.sh | sh") && !strings.Contains(g, "SHEEPDOG_VERSION=") {
		t.Error("the guide's installer line is not pinned with SHEEPDOG_VERSION")
	}
	if strings.Contains(g, "herdr-sheepdog/main/scripts/install.sh") {
		t.Error("the guide installs from main")
	}
	if strings.Contains(g, "recommend herdr-tui") {
		t.Error("the guide recommends herdr-tui to a person with no herdr yet")
	}
}
