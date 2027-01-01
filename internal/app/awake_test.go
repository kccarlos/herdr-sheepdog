package app

import (
	"context"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

type snapshotBackend struct {
	herdr.Backend
	agents []herdr.AgentInfo
}

func (b snapshotBackend) Snapshot(context.Context) (herdr.Snapshot, error) {
	return herdr.Snapshot{Agents: b.agents}, nil
}

// An agent that works on an added machine, or waits for an answer here, is no
// reason to keep this computer awake.
func TestOnlyAgentsWorkingHereKeepTheComputerAwake(t *testing.T) {
	waiting := herdr.AgentInfo{PaneID: "w1:p1", Status: herdr.StateBlocked}
	away := herdr.AgentInfo{PaneID: "studio/w1:p1", Status: herdr.StateWorking}
	here := herdr.AgentInfo{PaneID: "w1:p2", Status: herdr.StateWorking}
	if worksHere(t.Context(), snapshotBackend{agents: []herdr.AgentInfo{waiting, away}}) {
		t.Error("held awake for an agent that waits or works elsewhere")
	}
	if !worksHere(t.Context(), snapshotBackend{agents: []herdr.AgentInfo{waiting, away, here}}) {
		t.Error("not held awake while an agent works here")
	}
}
