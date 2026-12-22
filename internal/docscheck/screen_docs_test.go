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
// the user guide says what High Performance needs and what Standard, the
// fallback, gives up.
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

	review := read("dev/guides/app-store-review.md")
	if strings.Contains(strings.ToLower(review), "not a screen mirror") {
		t.Error("dev/guides/app-store-review.md still says the app is not a screen mirror")
	}
	mentions("dev/guides/app-store-review.md", review, "remote-desktop")

	privacy := read("docs/privacy.md")
	mentions("docs/privacy.md", section("docs/privacy.md", privacy, "**Show screen"),
		"AI service", "daemon", "relay", "Keychain")

	// The Show screen guide is its own short page plus the details in the
	// app's look-up page.
	guideRel := "docs/show-screen.md"
	page := read(guideRel)
	guide := page + section("docs/app-screens.md", read("docs/app-screens.md"), "\n## Show screen\n")
	mentions(guideRel, guide, "Screen Sharing", "High Performance", "Apple silicon", "macOS 14", "UDP", "5900")
	// Standard, when High Performance can't be used: slower, no sound, TCP only.
	// The warning and the sound conditions must be on the page itself.
	mentions(guideRel, page, "Standard", "no Mac sound", "TCP 5900", "people at the Mac can see")
	mentions("docs/privacy.md", section("docs/privacy.md", privacy, "**Show screen"), "Standard", "people at the Mac can see")
	// What the built app does: the gestures (with the zoomed two-finger
	// double tap caveat) and a fix for each error page.
	mentions(guideRel, guide, "two-finger double tap", "right-clicked", "Esc",
		"Face ID", "Remember", "60 seconds",
		"System Settings", "Local Network", "firewall", "Tailscale", "relayed")
	// Mac sound: off at each connect, through the silent switch, never with the voice.
	mentions(guideRel, page, "Mac sound", "off each time you connect", "silent switch", "while the voice is off")
	mentions("docs/privacy.md", section("docs/privacy.md", privacy, "**Show screen"), "sound", "only when you turn it on")
	// Clipboard: two taps, text only, and the Mac's clipboard is replaced.
	mentions(guideRel, guide, "Paste to Mac", "Copy from Mac", "replaces the Mac's clipboard")
	mentions("docs/privacy.md", section("docs/privacy.md", privacy, "**Show screen"), "only when you tap", "stays on the Mac's clipboard")
	mentions("docs/privacy.md", privacy, "port 5900", "Face ID", "show your Mac's screen")

	arch := read("dev/reference/app-architecture.md")
	mentions("dev/reference/app-architecture.md", section("dev/reference/app-architecture.md", arch, "## Remote screen"),
		"ScreenSharingProbe", "ScreenSessionMachine", "ScreenSizerDriver", "ScreenCredentialStore", "High Performance", "ScreenModeRule")
	mentions("dev/guides/app-store-review.md", review, "5.1.1", "Mac password")
}
