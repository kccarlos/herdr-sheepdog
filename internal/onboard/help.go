package onboard

import (
	"regexp"
	"strings"
)

// HelpAnchors is the docs/troubleshooting.md heading of each check that can
// fail, by name (internal/docscheck checks them). A provider's key checks are
// under Keys and models; any other check gets the page itself.
var HelpAnchors = map[string]string{
	"config": "install-and-setup", "env file": "install-and-setup", "web port": "install-and-setup",
	"herdr-tui": "herdr", "herdr-core": "herdr", "push": "iphone-and-ipad-app",
	"voice": "keys-and-models", "orchestrator": "keys-and-models", "vertex": "keys-and-models",
}

var reRelease = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// HelpURL is the link for the first failed check ("": none failed). A release
// links to the page at its own tag, so a later renamed heading breaks nothing.
func HelpURL(rs []Result, version string) string {
	if !reRelease.MatchString(version) {
		version = "main"
	}
	for _, r := range rs {
		if r.Status != Fail {
			continue
		}
		a := HelpAnchors[r.Name]
		for _, kind := range []string{" key", " balance", " tools", " models"} {
			if strings.HasSuffix(r.Name, kind) {
				a = "keys-and-models"
			}
		}
		if a != "" {
			a = "#" + a
		}
		return "https://github.com/kccarlos/herdr-sheepdog/blob/" + version + "/docs/troubleshooting.md" + a
	}
	return ""
}
