package docscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// guideSiteURL is the website's copy of docs/agent-setup.md. Each site deploy
// rebuilds it from the newest release and stamps that tag under the title
// (scripts/site/build.py stamp_guide), so a prompt that points at it never
// needs an edit after a release and still installs the release the page
// belongs to.
const guideSiteURL = "https://kccarlos.github.io/herdr-sheepdog/docs/agent-setup.md"

// TestAgentSetupPrompt checks the copy-paste prompt in README.md: it points at
// the website's copy of the guide. Not at main, whose guide changes with the
// code and breaks for a person who installs an older release; and not at a
// raw tag address, which would need a bump after every release.
func TestAgentSetupPrompt(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Set up Sheepdog on this computer for me: "+guideSiteURL) {
		t.Errorf("README.md has no agent-setup prompt pointing at %s", guideSiteURL)
	}
	re := regexp.MustCompile(`raw\.githubusercontent\.com/kccarlos/herdr-sheepdog/([^/\s]+)/docs/agent-setup\.md`)
	for _, x := range re.FindAllStringSubmatch(string(b), -1) {
		t.Errorf("README.md links the guide at %q: use %s, which follows the newest release", x[1], guideSiteURL)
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
