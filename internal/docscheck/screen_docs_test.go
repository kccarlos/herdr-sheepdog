package docscheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScreenSharingDocs keeps the docs honest about the Show screen (Mac)
// feature: the review notes must not say the app is not a screen mirror, the
// privacy policy must say where screen content and the Mac credentials stay,
// and the user guide must list the Mac-side requirements.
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
	has := func(rel, doc string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(doc, w) {
				t.Errorf("%s is missing %q", rel, w)
			}
		}
	}

	review := read("docs/dev/app-store-review.md")
	if strings.Contains(review, "Not a screen mirror") {
		t.Error("docs/dev/app-store-review.md still says \"Not a screen mirror\"")
	}
	has("docs/dev/app-store-review.md", review,
		"remote-desktop client that connects only to the user's own paired computers")

	has("docs/privacy.md", read("docs/privacy.md"),
		"Show screen",
		"never goes to an AI service",
		"daemon or the push relay",
		"Keychain",
		"Face ID or passcode")

	guide := read("docs/iphone-app.md")
	has("docs/iphone-app.md", guide,
		"## Show screen (Mac)",
		"next app version",
		"Screen Sharing",
		"Apple silicon",
		"macOS 14",
		"UDP 5900")
}
