package docscheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDocFacts checks that user and contract docs stay aligned with the
// daemon's storage layout, auth/TLS model, setup flow, and routes.
func TestDocFacts(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	mustContain := func(rel, doc string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(doc, w) {
				t.Errorf("%s is missing %q", rel, w)
			}
		}
	}
	mustNotContain := func(rel, doc string, bads ...string) {
		t.Helper()
		for _, b := range bads {
			if strings.Contains(doc, b) {
				t.Errorf("%s still contains stale %q", rel, b)
			}
		}
	}

	// Finding #2 & #9: the storage table (docs/data.md), env vars, and init prose.
	mustContain("docs/data.md", read("docs/data.md"),
		"cards.jsonl",
		"wrapups.json",
		"tsnet.crt",
	)
	cfgDoc := read("docs/config.md")
	mustContain("docs/config.md", cfgDoc,
		"ANTHROPIC_API_KEY",
		"OPENAI_API_KEY",
	)
	mustNotContain("docs/config.md", cfgDoc,
		"A new an existing",
		"gets a long random web token",
	)

	// Finding #2 & #3/F1: docs/privacy.md storage table and file browser.
	privDoc := read("docs/privacy.md")
	mustContain("docs/privacy.md", privDoc,
		"cards.jsonl",
		"wrapups.json",
		"env-file.json",
		"tsnet.crt",
		"Files",
	)

	// Finding #3/F1: docs/remote-access.md mentions the read-only file browser when web.shell is off,
	// and documents proxy/Funnel loopback rules.
	remDoc := read("docs/remote-access.md")
	mustContain("docs/remote-access.md", remDoc, "file browser", "tailscale funnel reset")

	// Finding #4, #6, #7: docs/quick-start.md and docs/models.md.
	qsDoc := read("docs/quick-start.md")
	mustContain("docs/quick-start.md", qsDoc, "Free trial")
	mustNotContain("docs/quick-start.md", qsDoc, "install.sh | sh\nsheepdog setup")

	modDoc := read("docs/models.md")
	mustContain("docs/models.md", modDoc, "Free trial")

	// Finding #5: docs/safety.md network bullet and SECURITY.md threat model.
	safeDoc := read("docs/safety.md")
	mustContain("docs/safety.md", safeDoc, "TLS and paired devices")
	mustNotContain("docs/safety.md", safeDoc, "a token for anything else, no TLS")

	secDoc := read("SECURITY.md")
	mustContain("SECURITY.md", secDoc,
		"TLS",
		"P-256",
		"X-Forwarded-*",
		"Tailscale Funnel",
		"PinnedTrustDelegate",
		"NSAllowsArbitraryLoads",
		"kccarlos.opensource@gmail.com",
	)
	mustNotContain("SECURITY.md", secDoc,
		"It has **no TLS**",
		"without TLS**, because the daemon offers none",
		"The daemon's token is the only credential",
	)

	// Finding #8: docs/commands.md doctor entry.
	cmdDoc := read("docs/commands.md")
	mustContain("docs/commands.md", cmdDoc, "project folders")
	mustNotContain("docs/commands.md", cmdDoc, "port, bind, token, push")

	// Finding #3/F1, #10, F2, F3: the app's screen tour and the iPad guide
	// (split out of the old docs/iphone-app.md; the iPad guide is part of the tour).
	screensDoc := read("docs/app-screens.md")
	mustContain("docs/app-screens.md", screensDoc,
		"Save a command",
		"Mark this moment",
		"start over",
		"Control Center",
		"**Files**",
	)
	mustNotContain("docs/app-screens.md", screensDoc, "Add a command…")
	mustContain("docs/app-screens.md", screensDoc, "⌘K")
	phoneDoc := read("docs/phone.md")
	mustContain("docs/phone.md", phoneDoc, "Mark this moment")
	mustNotContain("docs/phone.md", phoneDoc, "Add a command…")

	// Finding F3: docs/mac.md spoken reset.
	deskDoc := read("docs/mac.md")
	mustContain("docs/mac.md", deskDoc, "start over")

	// Finding F2, F4: docs/troubleshooting.md.
	trDoc := read("docs/troubleshooting.md")
	mustContain("docs/troubleshooting.md", trDoc,
		"Mark this moment",
		"gate=off",
	)

	// Finding #11: dev/reference/ws-contract.md.
	wsDoc := read("dev/reference/ws-contract.md")
	mustContain("dev/reference/ws-contract.md", wsDoc,
		"term_unavailable",
		"/api/brain/models",
		"/api/brain/model",
		"/api/utterance",
		"/api/pending/cancel",
		"maxRemoteConns",
		"not a tracked agent",
		"hidden for safety",
	)
	mustNotContain("dev/reference/ws-contract.md", wsDoc,
		"ConstantTimeCompare",
		"There is no rate limiting",
	)
}

// Pins app-factory.md §4 and §10 PR 1: new /api/state factory list keys,
// factory.changed, TaskView keys and PendingView.factory are written into
// dev/reference/ws-contract.md with the code.
func TestDocWSContractFactoryPR1Keys(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "dev/reference/ws-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	for _, key := range []string{"coordinator_pane", "factory.changed", "run_role", "run_cli", "run_started_at", "last_actor_decision"} {
		if !strings.Contains(doc, key) {
			t.Errorf("dev/reference/ws-contract.md is missing PR 1 key %q", key)
		}
	}
}
