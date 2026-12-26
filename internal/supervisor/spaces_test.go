package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// spacesWorld is a spawn world with the bench project open as space w3
// (a git checkout on main, a Claude in w3:p1 and a shell in w3:p2).
func spacesWorld(t *testing.T) *spawnWorld {
	t.Helper()
	w := newSpawnWorld(t)
	if err := os.MkdirAll(filepath.Join(w.bench, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.bench, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w3", Label: "bench"})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w3:p1", WorkspaceID: "w3", Cwd: w.bench, Agent: "claude"})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w3:p2", WorkspaceID: "w3", Cwd: w.bench})
	w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w3:p1", To: herdr.StateIdle, At: w.clock.Now(), Agent: "claude", WorkspaceID: "w3", WorkspaceLabel: "bench", Cwd: w.bench})
	for _, m := range []string{"workspace.rename", "workspace.close", "worktree.remove"} {
		w.srv.Handle(m, func(json.RawMessage) (any, error) { return map[string]any{"type": "ok"}, nil })
	}
	return w
}

func TestSpacesListsSpacesFoldersAndKinds(t *testing.T) {
	w := spacesWorld(t)
	v, err := w.sup.Spaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Spaces) != 1 {
		t.Fatalf("spaces = %+v", v.Spaces)
	}
	sp := v.Spaces[0]
	if sp.ID != "w3" || sp.Name != "bench" || sp.Path != w.bench || !sp.Git || sp.Branch != "main" || sp.Repo != "bench" || sp.Worktree {
		t.Errorf("space = %+v", sp)
	}
	if len(sp.Agents) != 1 || sp.Agents[0].PaneID != "w3:p1" || sp.Agents[0].Name != "Claude" || sp.Agents[0].Kind != "claude" {
		t.Errorf("agents = %+v", sp.Agents)
	}
	if len(sp.Shells) != 1 || sp.Shells[0] != "w3:p2" {
		t.Errorf("shells = %v", sp.Shells)
	}
	if len(v.Folders) != 1 || v.Folders[0].Name != "app" || v.Folders[0].Git {
		t.Errorf("folders = %+v", v.Folders)
	}
	if kindList(v.Kinds) != "claude:Claude codex:Codex agy:Antigravity" || !v.Worktrees {
		t.Errorf("kinds = %v, worktrees = %v", v.Kinds, v.Worktrees)
	}
	if v.NeedsAccess == nil || len(v.NeedsAccess) != 0 {
		t.Errorf("needs_access = %#v, want []", v.NeedsAccess)
	}
}

// An agent started with plain hc run is in no space: its repository is a free
// folder. A shell somewhere else, and a space's second folder, are not.
func TestSpacesListsTheRepositoryOfAnAgentInNoSpace(t *testing.T) {
	w := spacesWorld(t)
	dir := t.TempDir()
	repo, home, inSpace := filepath.Join(dir, "shop"), filepath.Join(dir, "home"), filepath.Join(dir, "lib")
	blog, labelled, data := filepath.Join(dir, "blog"), filepath.Join(dir, "labelled"), filepath.Join(dir, "data")
	for _, d := range []string{filepath.Join(repo, "web"), filepath.Join(blog, "src")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{repo, inSpace, blog, labelled, filepath.Join(data, "wt")} {
		if err := os.MkdirAll(filepath.Join(d, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:a1", Cwd: repo, Agent: "codex"})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:s1", Cwd: home})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w3:p3", WorkspaceID: "w3", Cwd: inSpace})
	// Below the top of a repository, one of them already listed.
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:a2", Cwd: filepath.Join(repo, "web"), Agent: "codex"})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:a3", Cwd: filepath.Join(blog, "src"), Agent: "codex"})
	// The factory's own: a labelled agent, and a worktree in the data folder.
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:f1", Cwd: labelled, Agent: "codex"})
	w.srv.SetAgent(herdr.AgentInfo{PaneID: "hc:f1", Agent: "codex", Cwd: labelled, Labels: map[string]string{"sheepdog.project": "p"}})
	w.sup.cfg.DataDir = data
	w.srv.SetPane(herdr.PaneInfo{PaneID: "hc:f2", Cwd: filepath.Join(data, "wt"), Agent: "codex"})
	v, err := w.sup.Spaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range v.Folders {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if strings.Join(names, " ") != "app blog shop" {
		t.Errorf("folders = %+v", v.Folders)
	}
}

// A space's folder is the path GET /api/spaces lists; an unknown space is
// ErrNoSuchSpace.
func TestSpaceFolder(t *testing.T) {
	w := spacesWorld(t)
	if dir, err := w.sup.SpaceFolder(context.Background(), "w3"); err != nil || dir != w.bench {
		t.Errorf("SpaceFolder(w3) = %q, %v; want %q", dir, err, w.bench)
	}
	if _, err := w.sup.SpaceFolder(context.Background(), "w404"); !errors.Is(err, ErrNoSuchSpace) {
		t.Errorf("SpaceFolder(w404) = %v", err)
	}
}

// A project root the system refuses to list is reported in needs_access
// and does not fail or stall the listing.
func TestSpacesReportsAFolderItCannotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	w := spacesWorld(t)
	if err := os.Chmod(w.root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(w.root, 0o755) })
	v, err := w.sup.Spaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(v.NeedsAccess) != 1 || v.NeedsAccess[0].Path != w.root || v.NeedsAccess[0].Reason != "denied" {
		t.Fatalf("needs_access = %+v", v.NeedsAccess)
	}
	if len(v.Spaces) != 1 || v.Spaces[0].Path != w.bench || v.Spaces[0].Git || len(v.Spaces[0].Agents) != 1 {
		t.Errorf("space = %+v", v.Spaces)
	}
	if len(v.Folders) != 0 {
		t.Errorf("folders = %+v", v.Folders)
	}
}

// A new agent starts in an open space (split from its first pane) or, in
// a folder no space works in, in a new space.
func TestUserNewAgentInASpaceOrANewOne(t *testing.T) {
	w := spacesWorld(t)
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Space: "w3"}); err != nil {
		t.Fatal(err)
	}
	if split := w.params("pane.split"); len(split) != 1 || split[0]["target_pane_id"] != "w3:p1" || split[0]["cwd"] != w.bench {
		t.Fatalf("pane.split = %v", split)
	}
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "app"}); err != nil {
		t.Fatal(err)
	}
	if created := w.params("workspace.create"); len(created) != 1 || created[0]["cwd"] != filepath.Join(w.root, "app") {
		t.Fatalf("workspace.create = %v", created)
	}
	for name, req := range map[string]NewAgentRequest{
		"no space":           {Kind: "codex", Space: "w9"},
		"both":               {Kind: "codex", Space: "w3", Dir: "bench"},
		"neither":            {Kind: "codex"},
		"worktree in space":  {Kind: "codex", Space: "w3", Worktree: "fix"},
		"outside the roots":  {Kind: "codex", Dir: "/etc"},
		"kind not installed": {Kind: "gemini", Space: "w3"},
	} {
		if _, err := w.sup.UserNewAgent(context.Background(), req); err == nil {
			t.Errorf("%s: started", name)
		}
	}
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Space: "w9"}); !errors.Is(err, ErrNoSuchSpace) {
		t.Errorf("unknown space = %v", err)
	}
}

// A folder a space already works in is joined, not opened twice: the
// agent is split from that space's pane. A path with a trailing slash or
// through a symlink is the same folder; a folder with no space and a
// fresh worktree open a new space.
func TestUserNewAgentInAFolderJoinsItsSpace(t *testing.T) {
	for _, name := range []string{"name", "path", "slash", "symlink"} {
		t.Run(name, func(t *testing.T) {
			w := spacesWorld(t)
			dir := "bench"
			switch name {
			case "path":
				dir = w.bench
			case "slash":
				dir = w.bench + "/"
			case "symlink":
				// Outside the project roots: only the space's own folder.
				dir = filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(w.bench, dir); err != nil {
					t.Fatal(err)
				}
			}
			res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if res.Spoken != "Codex is ready in bench." {
				t.Errorf("spoken = %q", res.Spoken)
			}
			// Any pane of the space will do: the folder's pane is the
			// first the snapshot lists, whose order the fake leaves open.
			if split := w.params("pane.split"); len(split) != 1 || !strings.HasPrefix(split[0]["target_pane_id"].(string), "w3:") || split[0]["cwd"] != w.bench {
				t.Fatalf("pane.split = %v", split)
			}
			if created := w.params("workspace.create"); len(created) != 0 {
				t.Fatalf("workspace.create = %v", created)
			}
			ev := w.log.ofType("supervisor.spawn")
			if len(ev) != 1 || ev[0].Payload.(map[string]any)["joined"] != true {
				t.Fatalf("supervisor.spawn = %+v", ev)
			}
		})
	}
	t.Run("no space", func(t *testing.T) {
		w := spacesWorld(t)
		if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "app"}); err != nil {
			t.Fatal(err)
		}
		if split := w.params("pane.split"); len(split) != 0 {
			t.Fatalf("pane.split = %v", split)
		}
		if ev := w.log.ofType("supervisor.spawn"); len(ev) != 1 || ev[0].Payload.(map[string]any)["joined"] != false {
			t.Fatalf("supervisor.spawn = %+v", ev)
		}
	})
	t.Run("worktree", func(t *testing.T) {
		w := spacesWorld(t)
		if err := os.RemoveAll(filepath.Join(w.bench, ".git")); err != nil {
			t.Fatal(err)
		}
		gitRepo(t, w.bench)
		w.srv.Handle("worktree.create", func(json.RawMessage) (any, error) {
			pane := herdr.PaneInfo{PaneID: "w30:p1", WorkspaceID: "w30", Cwd: w.bench + "-fix", Status: herdr.StateUnknown}
			w.srv.SetPane(pane)
			w.srv.SetScreen(pane.PaneID, "❯ ")
			return map[string]any{"type": "worktree_created", "root_pane": pane}, nil
		})
		if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "bench", Worktree: "fix"}); err != nil {
			t.Fatal(err)
		}
		if len(w.params("pane.split")) != 0 || len(w.params("worktree.create")) != 1 {
			t.Fatalf("split = %v, worktree = %v", w.params("pane.split"), w.params("worktree.create"))
		}
	})
}

// A space with no agent: a workspace in the folder, or a fresh worktree;
// a worktree outside git is refused with its reason.
func TestNewSpace(t *testing.T) {
	w := newSpawnWorld(t)
	space, pane, err := w.sup.NewSpace(context.Background(), "bench", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if space == "" || pane == "" {
		t.Errorf("space %q pane %q", space, pane)
	}
	created := w.params("workspace.create")
	if len(created) != 1 || created[0]["cwd"] != w.bench || created[0]["label"] != "bench" {
		t.Fatalf("workspace.create = %v", created)
	}
	if len(w.startParams()) != 0 {
		t.Error("an agent was started")
	}
	if _, _, err := w.sup.NewSpace(context.Background(), "app", "", "fix-app"); err == nil {
		t.Error("a worktree outside git opened")
	} else if re := (*ReasonError)(nil); !errors.As(err, &re) || re.Reason != ReasonNotGit {
		t.Errorf("err = %v", err)
	}
	if _, _, err := w.sup.NewSpace(context.Background(), "/etc", "", ""); err == nil {
		t.Error("a space opened outside the project roots")
	}
}

// Regression: a new space in the home folder, given no name, is named after the
// account.
func TestNewSpaceAtHomeIsNotNamedAfterTheAccount(t *testing.T) {
	w := newSpawnWorld(t)
	t.Setenv("HOME", w.bench)
	if _, _, err := w.sup.NewSpace(context.Background(), "bench", "", ""); err != nil {
		t.Fatal(err)
	}
	if c := w.params("workspace.create"); len(c) != 1 || c[0]["label"] != herdr.HomeName {
		t.Errorf("workspace.create = %v, want the label %q", c, herdr.HomeName)
	}
}

func reasonOf(err error) string {
	var re *ReasonError
	if errors.As(err, &re) {
		return re.Reason
	}
	return ""
}

func TestRenameAndCloseSpace(t *testing.T) {
	w := spacesWorld(t)
	if _, err := w.sup.RenameSpace(context.Background(), "w3", " "); !errors.Is(err, ErrUserAction) {
		t.Errorf("empty name = %v", err)
	}
	if _, err := w.sup.RenameSpace(context.Background(), "w3", "bench  tests"); err != nil {
		t.Fatal(err)
	}
	if r := w.params("workspace.rename"); len(r) != 1 || r[0]["workspace_id"] != "w3" || r[0]["label"] != "bench tests" {
		t.Errorf("workspace.rename = %v", r)
	}

	// Refused while its agent works or waits for an answer.
	for _, st := range []herdr.State{herdr.StateWorking, herdr.StateBlocked} {
		w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w3:p1", To: st, At: w.clock.Now(), Agent: "claude", WorkspaceID: "w3", WorkspaceLabel: "bench"})
		if _, err := w.sup.CloseSpace(context.Background(), "w3"); !errors.Is(err, ErrSpaceBusy) || reasonOf(err) != ReasonBusy {
			t.Errorf("close while %s = %v", st, err)
		}
	}
	w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w3:p1", To: herdr.StateDone, At: w.clock.Now(), Agent: "claude", WorkspaceID: "w3", WorkspaceLabel: "bench"})
	w.sup.cfg.OwnPane = "w3:p2"
	if _, err := w.sup.CloseSpace(context.Background(), "w3"); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("close of sheepdog's own space = %v", err)
	}
	w.sup.cfg.OwnPane = ""
	if len(w.params("workspace.close")) != 0 {
		t.Fatal("a refused close reached herdr")
	}
	if _, err := w.sup.CloseSpace(context.Background(), "w3"); err != nil {
		t.Fatal(err)
	}
	if c := w.params("workspace.close"); len(c) != 1 || c[0]["workspace_id"] != "w3" {
		t.Errorf("workspace.close = %v", c)
	}
	if _, err := w.sup.CloseSpace(context.Background(), "w9"); !errors.Is(err, ErrNoSuchSpace) {
		t.Errorf("unknown space = %v", err)
	}
}

// herdr closes a repository's main space last: the refusal names the spaces
// to close first, not herdr's own words.
func TestCloseSpaceNamesItsOpenWorktrees(t *testing.T) {
	w := spacesWorld(t)
	w.srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w4", Label: "bench-fix"})
	w.srv.Handle("workspace.close", func(json.RawMessage) (any, error) {
		return nil, &herdr.Error{Code: "workspace_group_close_required", Message: "use --group"}
	})
	w.srv.Handle("worktree.list", func(json.RawMessage) (any, error) {
		return herdr.WorktreeList{Worktrees: []herdr.Worktree{{Path: w.bench, OpenWorkspace: "w3"}, {Path: "/x", OpenWorkspace: "w4"}, {Path: "/y"}}}, nil
	})
	_, err := w.sup.CloseSpace(context.Background(), "w3")
	if reasonOf(err) != ReasonOpenWorktrees || err.Error() != "first close bench-fix, then bench" {
		t.Errorf("close with an open worktree = %v", err)
	}
}

// Only a linked worktree is removed, and not with uncommitted changes
// unless forced.
func TestRemoveWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	w := spacesWorld(t)
	if _, err := w.sup.RemoveWorktree(context.Background(), "w3", true); !errors.Is(err, ErrUserAction) {
		t.Errorf("removing the main checkout = %v", err)
	}
	wt := filepath.Join(w.root, "bench-fix")
	if err := os.Mkdir(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", wt}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "fix")
	w.srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w4", Label: "bench-fix", Worktree: &herdr.WorkspaceWorktree{RepoName: "bench", RepoRoot: w.bench, CheckoutPath: wt, Linked: true}})
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w4:p1", WorkspaceID: "w4", Cwd: wt})
	if err := os.WriteFile(filepath.Join(wt, "notes.txt"), []byte("draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.sup.RemoveWorktree(context.Background(), "w4", false); !errors.Is(err, ErrDirtyWorktree) || reasonOf(err) != ReasonDirty {
		t.Fatalf("dirty remove = %v", err)
	}
	if len(w.params("worktree.remove")) != 0 {
		t.Fatal("a refused removal reached herdr")
	}
	// A busy agent stops even a forced removal, and says it is that.
	turn := func(to herdr.State) {
		w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w4:p1", To: to, At: w.clock.Now(), Agent: "claude", WorkspaceID: "w4", WorkspaceLabel: "bench-fix"})
	}
	turn(herdr.StateWorking)
	if _, err := w.sup.RemoveWorktree(context.Background(), "w4", true); reasonOf(err) != ReasonBusy {
		t.Errorf("remove while working = %v", err)
	}
	turn(herdr.StateDone)
	if _, err := w.sup.RemoveWorktree(context.Background(), "w4", true); err != nil {
		t.Fatal(err)
	}
	if r := w.params("worktree.remove"); len(r) != 1 || r[0]["workspace_id"] != "w4" || r[0]["force"] != true {
		t.Errorf("worktree.remove = %v", r)
	}
}

// Wrap-up commands are kept per space folder in the data dir, listed
// with the space, and run in a new tab of it.
func TestWrapUpCommands(t *testing.T) {
	w := spacesWorld(t)
	ctx := context.Background()
	if _, err := w.sup.SaveCommand(ctx, "w3", "", "Run tests", "go test ./...\nrm -rf /"); !errors.Is(err, ErrUserAction) {
		t.Errorf("two lines = %v", err)
	}
	c, err := w.sup.SaveCommand(ctx, "w3", "", "Run tests", "go test ./...")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.dir, "wrapups.json")); err != nil {
		t.Errorf("not stored in the data dir: %v", err)
	}
	if _, err := w.sup.SaveCommand(ctx, "w3", c.ID, "Tests", "go test -race ./..."); err != nil {
		t.Fatal(err)
	}
	v, _ := w.sup.Spaces(ctx)
	if cmds := v.Spaces[0].Commands; len(cmds) != 1 || cmds[0].Name != "Tests" || cmds[0].Command != "go test -race ./..." {
		t.Fatalf("commands = %+v", cmds)
	}
	w.srv.Handle("tab.create", func(p json.RawMessage) (any, error) {
		pane := herdr.PaneInfo{PaneID: "w3:p7", WorkspaceID: "w3", Cwd: w.bench}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "bench ❯ ")
		return map[string]any{"type": "tab_created", "root_pane": pane}, nil
	})
	w.srv.Handle("pane.send_input", func(json.RawMessage) (any, error) { return map[string]any{"type": "ok"}, nil })
	pane, err := w.sup.RunCommand(ctx, "w3", c.ID)
	if err != nil || pane != "w3:p7" {
		t.Fatalf("run = %q, %v", pane, err)
	}
	tabs := w.params("tab.create")
	if len(tabs) != 1 || tabs[0]["workspace_id"] != "w3" || tabs[0]["cwd"] != w.bench || tabs[0]["label"] != "Tests" {
		t.Errorf("tab.create = %v", tabs)
	}
	in := w.params("pane.send_input")
	if len(in) != 1 || in[0]["pane_id"] != "w3:p7" || in[0]["text"] != "go test -race ./..." {
		t.Errorf("pane.send_input = %v", in)
	}
	if err := w.sup.DeleteCommand(ctx, "w3", c.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.sup.DeleteCommand(ctx, "w3", c.ID); !errors.Is(err, ErrNoSuchCommand) {
		t.Errorf("second delete = %v", err)
	}
	if list, _ := w.sup.SpaceCommands(ctx, "w3"); len(list) != 0 {
		t.Errorf("after delete = %+v", list)
	}

	// A one-off line runs the same way, named after its first word, and
	// is not saved.
	if _, err := w.sup.RunLine(ctx, "w3", "", "make lint\nrm -rf /"); !errors.Is(err, ErrUserAction) {
		t.Errorf("two lines = %v", err)
	}
	pane, err = w.sup.RunLine(ctx, "w3", "", "  make lint ")
	if err != nil || pane != "w3:p7" {
		t.Fatalf("run line = %q, %v", pane, err)
	}
	tabs = w.params("tab.create")
	if len(tabs) != 2 || tabs[1]["label"] != "make" {
		t.Errorf("tab.create = %v", tabs)
	}
	in = w.params("pane.send_input")
	if len(in) != 2 || in[1]["text"] != "make lint" {
		t.Errorf("pane.send_input = %v", in)
	}
	if list, _ := w.sup.SpaceCommands(ctx, "w3"); len(list) != 0 {
		t.Errorf("a one-off line was saved: %+v", list)
	}
}

// kindList is kinds as "kind:Name" words.
func kindList(kinds []Kind) string {
	var out []string
	for _, k := range kinds {
		out = append(out, k.Kind+":"+k.Name)
	}
	return strings.Join(out, " ")
}
