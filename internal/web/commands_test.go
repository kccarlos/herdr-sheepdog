package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// Catches: the list open to nobody's device or behind a switched-off shell,
// offered for a session that takes no words, and the user's files read with
// Files off.
func TestAgentCommandsAccess(t *testing.T) {
	h, id, ticket, file := carrying(t, func(o *harnessOpts) {
		o.term = &TermDeps{Shells: carrierShells{}, Check: func(context.Context) error { return nil }}
	})
	if !slices.Contains(h.srv.features(), wsproto.FeatureSlashCommands) {
		t.Error("the clients are not told that there is a list")
	}
	mine := filepath.Join(filepath.Dir(filepath.Dir(file)), "commands", "mine.md")
	if err := os.MkdirAll(filepath.Dir(mine), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.srv.term.shells.Open(context.Background(), carrierShells{}, "/work"); err != nil {
		t.Fatal(err)
	}
	get := func(pane, ticket string) (int, []string, map[string]any) {
		var body struct {
			Commands []supervisor.AgentCommand `json:"commands"`
		}
		var raw map[string]any
		code, _ := h.do(h.authedRequest("GET", windowPath(pane, "commands"), ticket, nil, nil), &raw)
		_, _ = h.do(h.authedRequest("GET", windowPath(pane, "commands"), ticket, nil, nil), &body)
		var names []string
		for _, c := range body.Commands {
			names = append(names, c.Name)
		}
		return code, names, raw
	}
	h.srv.shellOn.Store(true)
	for _, on := range []bool{true, false} {
		h.srv.deps.Files = on
		if code, names, _ := get("t1", ticket); code != http.StatusOK || !slices.Contains(names, "/model") || slices.Contains(names, "/mine") != on {
			t.Errorf("files %v: %d %v", on, code, names)
		}
	}
	if code, _, raw := get(id, ticket); code != http.StatusForbidden || raw["reason"] != "view_only" {
		t.Errorf("a session = %d %v", code, raw)
	}
	if code, _, _ := get("t1", ""); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	if code, _, raw := get("gone:1", ticket); code != http.StatusNotFound || raw["reason"] != "no_agent" {
		t.Errorf("no such agent = %d %v", code, raw)
	}
	h.srv.shellOn.Store(false)
	if code, _, raw := get("t1", ticket); code != http.StatusForbidden || raw["error"] != shellOffWords {
		t.Errorf("shell off = %d %v", code, raw)
	}
}
