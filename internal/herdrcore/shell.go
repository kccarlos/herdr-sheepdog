package herdrcore

import (
	"context"
	"fmt"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// ShellWorkspace returns the existing space working in cwd, or "" when the
// phone shell needs a new one. PaneInDir uses the same PaneDirs matcher as
// agent spawning.
func (b *Backend) ShellWorkspace(snap herdr.Snapshot, cwd string) string {
	if p, ok := herdr.PaneInDir(snap, cwd); ok {
		return p.WorkspaceID
	}
	return ""
}

// IsShellPane reports whether p carries sheepdog=shell.
func (b *Backend) IsShellPane(p herdr.PaneInfo, _ string) bool {
	return !hc.IsRemote(p.PaneID) && p.PhoneShell
}

// OpenShell opens a phone shell in workspaceID, or in a new space when
// workspaceID is empty. It uses the agent spawn path and labels the kept
// terminal as a shell, which keeps the shell reusable and closable here.
func (b *Backend) OpenShell(ctx context.Context, workspaceID, cwd string) (herdr.PaneInfo, error) {
	if workspaceID == "" {
		workspaceID = newID()
	}
	return b.openShell(ctx, cwd, workspaceID, shellValue, nil)
}

// CloseShell kills paneID only when it carries sheepdog=shell.
func (b *Backend) CloseShell(ctx context.Context, paneID string) error {
	if hc.IsRemote(paneID) {
		return fmt.Errorf("herdrcore: terminal %s runs on another machine", paneID)
	}
	t, err := b.client.Get(ctx, paneID)
	if err != nil {
		return translate(paneID, err)
	}
	if hc.IsRemote(t.Address) || t.Labels[spawnLabel] != shellValue {
		return fmt.Errorf("herdrcore: terminal %s is not a phone shell", paneID)
	}
	_, err = b.client.Kill(ctx, paneID)
	b.logEvent("herdr.close_shell", paneID, map[string]any{"error": errString(err)})
	return translate(paneID, err)
}
