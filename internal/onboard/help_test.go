package onboard

import "testing"

// The link is for the first failure, not a warning, at the release's tag.
func TestHelpURL(t *testing.T) {
	const repo, page = "https://github.com/kccarlos/herdr-sheepdog/blob/", "/docs/troubleshooting.md"
	for _, c := range []struct{ name, version, want string }{
		{"herdr-core", "v1.2.3", "v1.2.3" + page + "#herdr"},
		{"my-llm key", "v1.2.3-4-gabc1234", "main" + page + "#keys-and-models"},
		{"a new check", "dev", "main" + page},
	} {
		rs := []Result{{Name: "push", Status: Warn}, {Name: c.name, Status: Fail}, {Name: "push", Status: Fail}}
		if got := HelpURL(rs, c.version); got != repo+c.want {
			t.Errorf("%s at %s: %q, want %q", c.name, c.version, got, repo+c.want)
		}
	}
	if got := HelpURL([]Result{{Name: "voice", Status: Warn}}, "dev"); got != "" {
		t.Errorf("no failure, but %q", got)
	}
}
