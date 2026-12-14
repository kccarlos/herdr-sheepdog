package docscheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScreenSharingDocs pins the facts about Show screen (Mac), not the
// wording: the review notes no longer call the app "not a screen mirror", the
// privacy policy says where screen content and the Mac credentials stay, and
// the user guide says what High Performance needs and that there is no
// Standard fallback.
func TestScreenSharingDocs(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// section returns the text from the line starting with start up to the
	// next heading of the same or a higher level.
	section := func(rel, doc, start string) string {
		t.Helper()
		i := strings.Index(doc, start)
		if i < 0 {
			t.Fatalf("%s has no %q", rel, start)
		}
		rest := doc[i+len(start):]
		if j := strings.Index(rest, "\n## "); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	mentions := func(rel, text string, wants ...string) {
		t.Helper()
		low := strings.ToLower(text)
		for _, w := range wants {
			if !strings.Contains(low, strings.ToLower(w)) {
				t.Errorf("%s should mention %q", rel, w)
			}
		}
	}

	review := read("docs/dev/app-store-review.md")
	if strings.Contains(strings.ToLower(review), "not a screen mirror") {
		t.Error("docs/dev/app-store-review.md still says the app is not a screen mirror")
	}
	mentions("docs/dev/app-store-review.md", review, "remote-desktop")

	privacy := read("docs/privacy.md")
	mentions("docs/privacy.md", section("docs/privacy.md", privacy, "**Show screen"),
		"AI service", "daemon", "relay", "Keychain")

	guideRel := "docs/iphone-app.md"
	guide := section(guideRel, read(guideRel), "## Show screen (Mac)")
	mentions(guideRel, guide, "Screen Sharing", "High Performance", "Apple silicon", "macOS 14", "UDP", "5900")
	if strings.Contains(guide, "Standard") {
		t.Errorf("%s offers a Standard mode, but Show screen is High Performance only", guideRel)
	}
}
