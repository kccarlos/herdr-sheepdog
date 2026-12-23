package state

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Agents of another computer carry its name, and never change what the
// agents of this one are called.
func TestSpokenNamesOnAnotherComputer(t *testing.T) {
	ag := func(pane, kind, project string) Agent {
		return Agent{PaneID: pane, Kind: kind, WorkspaceLabel: project, State: herdr.StateWorking, AliasAuto: true, Alias: pane}
	}
	here := []Agent{ag("t1", "claude", "shop"), ag("t2", "codex", "shop"), ag("t3", "codex", "docs")}
	want := SpokenNames(here)
	named, pinned := ag("studio~t3", "codex", "api"), ag("studio~t4", "claude", "web")
	named.Name = "backend"
	pinned.Spoken, pinned.SpokenPinned = "web Claude on studio", true
	all := SpokenNames(append(here, ag("studio~t1", "claude", "shop"), ag("box~t1", "claude", "shop"), named, pinned))
	maps.Copy(want, map[string]string{"studio~t1": "Claude on studio", "box~t1": "Claude on box", "studio~t3": "backend on studio", "studio~t4": "web Claude on studio"})
	if !maps.Equal(all, want) {
		t.Errorf("got  %v\nwant %v", all, want)
	}
}

// Unreachable is what the watcher found out in this run: a restart must not
// keep it for a computer that is back.
func TestUnreachableEndsWithTheRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Apply(herdr.Transition{PaneID: "studio~t1", Agent: "claude", To: herdr.StateIdle}); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.SetUnreachable("studio", true); err != nil || len(rows) != 1 || !rows[0].Unreachable {
		t.Fatalf("SetUnreachable = %+v, %v", rows, err)
	}
	if s, err = Open(path, Options{}); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Get("studio~t1"); a.Unreachable || a.Computer != "studio" {
		t.Errorf("after a restart: computer %q, unreachable %v", a.Computer, a.Unreachable)
	}
}
