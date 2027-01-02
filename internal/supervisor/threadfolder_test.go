package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
)

const (
	goneCopy     = "Its copy of the folder is gone."
	goneFolder   = "Its folder is gone."
	otherBranch  = "Its copy is on another branch now."
	unreadBranch = "The branch of its copy could not be read."
)

// threadWorld has a thread that wrote in a worktree outside the project roots
// and was closed, so that no terminal is in it.
type threadWorld struct {
	*endedWorld
	trees, tree string // the folder of worktrees, and the thread's own
	run         projects.Run
}

func newThreadWorld(t *testing.T, kind string) *threadWorld {
	t.Helper()
	w := &threadWorld{endedWorld: newEndedWorld(t)}
	w.seesStarts(kind)
	gitRepo(t, w.bench)
	w.trees = filepath.Join(herdr.RealDir(t.TempDir()), "trees")
	w.tree = filepath.Join(w.trees, "t2")
	w.git(w.bench, "worktree", "add", "-q", "-b", "sheepdog/p3k9/t2", w.tree)
	w.run = projects.Run{
		ID: "t2", Role: projects.RoleThread, Kind: kind, Key: "p3k9.t2.h7w2m4qk9x3c", Pane: "w5:p1", Session: endedID(1),
		Cwd: w.tree, Title: "New header", Write: true, Branch: "sheepdog/p3k9/t2", Args: []string{"--engine"},
	}
	return w
}

func (w *threadWorld) git(dir string, args ...string) {
	w.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		w.t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func (w *threadWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// ends has an agent with the thread's conversation end in folder.
func (w *threadWorld) ends(folder string) {
	w.endedWorld.run("w5:p1", w.run.Kind, endedID(1), func(t *herdr.Transition) { t.Cwd = folder })()
}

func (w *threadWorld) reopen() (projects.Started, error) {
	return w.sup.ProjectHost().Reopen(context.Background(), w.run)
}

func (w *threadWorld) place() error {
	return w.sup.ProjectHost().Place(context.Background(), w.run)
}

// wantRefused: Reopen says why with code, and no terminal was opened.
func (w *threadWorld) wantRefused(code, why string) {
	w.t.Helper()
	_, err := w.reopen()
	var r projects.ErrReopen
	if !errors.As(err, &r) || r.Code != code || !strings.Contains(r.Why, why) {
		w.t.Errorf("Reopen = %#v, want %s: %s", err, code, why)
	}
	if n := len(w.startParams()) + len(w.params("workspace.create")) + len(w.params("tab.create")) + len(w.params("pane.split")); n != 0 {
		w.t.Errorf("it opened something: %d calls", n)
	}
}

// Catches: a closed thread that writes can never be opened again, or opens with
// another model, effort, permission, folder or name than it had.
func TestAThreadOpensInItsOwnWorktree(t *testing.T) {
	for kind, c := range map[string]struct {
		model, effort string
		args          []any
	}{
		"claude": {"opus", "high", []any{"--resume", endedID(1), "--model", "opus", "--effort", "high", "--engine"}},
		"codex":  {"gpt-6-luna", "low", []any{"resume", endedID(1), "-m", "gpt-6-luna", "-c", "model_reasoning_effort=low", "--engine"}},
	} {
		for from, set := range map[string]func(w *threadWorld){
			"the list of ended agents": func(w *threadWorld) {
				w.ends(w.tree)
				w.must(errors.Join(os.RemoveAll(w.claude), os.RemoveAll(w.codex))) // ends wrote empty ones
				w.record(kind, endedID(1), w.tree, time.Hour)
			},
			"the program's own record": func(w *threadWorld) { w.record(kind, endedID(1), w.tree, time.Hour) },
		} {
			t.Run(kind+" from "+from, func(t *testing.T) {
				w := newThreadWorld(t, kind)
				set(w)
				w.run.Model, w.run.Effort = c.model, c.effort
				if err := w.place(); err != nil {
					t.Errorf("Place = %v", err)
				}
				got, err := w.reopen()
				if err != nil || got != (projects.Started{Pane: "w20:p1", Cwd: w.tree}) {
					t.Fatalf("Reopen = %+v, %v", got, err)
				}
				if p := w.startParams(); len(p) != 1 || p[0]["kind"] != kind || !reflect.DeepEqual(p[0]["args"], c.args) {
					t.Errorf("agent.start = %v, want the arguments %v", p, c.args)
				}
				if p := w.params("workspace.create"); len(p) != 1 || p[0]["cwd"] != w.tree || p[0]["label"] != "New header" {
					t.Errorf("workspace.create = %v", p)
				}
				if n := len(w.params("worktree.create")) + len(w.promptRequests()); n != 0 {
					t.Errorf("it made a worktree or typed: %d calls", n)
				}
				waitFor(t, func() bool { a, _ := w.store.Get("w20:p1"); return a.Name == "New header" }, "the title as its name")
				// The next message must not open a second one.
				w.fgBusy = func() bool { return true }
				var second projects.ErrReopen
				if _, err := w.reopen(); !errors.As(err, &second) || second.Code != projects.CodeThreadOpen || len(w.startParams()) != 1 {
					t.Errorf("a second Reopen = %v, %d starts", err, len(w.startParams()))
				}
			})
		}
	}
}

// Catches every way to another folder than the thread's own worktree on its own
// branch. Place and Reopen must say the same, and no terminal opens.
func TestAThreadOpensNowhereElse(t *testing.T) {
	for _, c := range []struct {
		name, why string
		do        func(w *threadWorld)
	}{
		{"the copy is gone", goneCopy, func(w *threadWorld) { w.must(os.RemoveAll(w.tree)) }},
		{"the folder above it", goneCopy, func(w *threadWorld) { w.run.Cwd = w.trees }},
		{"a folder in it", goneCopy, func(w *threadWorld) {
			w.run.Cwd = filepath.Join(w.tree, "sub")
			w.must(os.Mkdir(w.run.Cwd, 0o755))
		}},
		{"a new folder in its place", goneCopy, func(w *threadWorld) {
			w.must(os.RemoveAll(w.tree))
			w.must(os.Mkdir(w.tree, 0o755))
		}},
		{"a repository in its place", goneCopy, func(w *threadWorld) {
			w.must(os.RemoveAll(w.tree))
			w.must(os.Mkdir(w.tree, 0o755))
			gitRepo(w.t, w.tree)
			w.git(w.tree, "checkout", "-q", "-b", w.run.Branch)
		}},
		{"its repository is gone", goneCopy, func(w *threadWorld) { w.must(os.RemoveAll(w.bench)) }},
		{"a link to it", goneCopy, func(w *threadWorld) {
			w.run.Cwd = filepath.Join(w.trees, "link")
			w.must(os.Symlink(w.tree, w.run.Cwd))
		}},
		{"a link in its place", goneCopy, func(w *threadWorld) {
			w.must(os.Rename(w.tree, w.tree+"-moved"))
			w.must(os.Symlink(w.tree+"-moved", w.tree))
		}},
		{"a link on the way to it", goneCopy, func(w *threadWorld) {
			w.must(os.Rename(w.trees, w.trees+"-moved"))
			w.must(os.Symlink(w.trees+"-moved", w.trees))
		}},
		{"another folder with its .git file", goneCopy, func(w *threadWorld) {
			b, err := os.ReadFile(filepath.Join(w.tree, ".git"))
			w.must(err)
			w.run.Cwd = filepath.Join(w.trees, "other")
			w.write(filepath.Join(w.run.Cwd, ".git"), string(b))
		}},
		{"another branch", otherBranch, func(w *threadWorld) { w.git(w.tree, "checkout", "-q", "-b", "mine") }},
		{"a branch whose name goes on", otherBranch, func(w *threadWorld) { w.git(w.tree, "checkout", "-q", "-b", w.run.Branch+"2") }},
		{"no branch", otherBranch, func(w *threadWorld) { w.git(w.tree, "checkout", "-q", "--detach") }},
		{"the worktree of another thread", otherBranch, func(w *threadWorld) { w.run.ID = "t3" }},
		{"the worktree of another project", otherBranch, func(w *threadWorld) { w.run.Key = "p4aa.t2.h7w2m4qk9x3c" }},
		{"a worktree of the user", otherBranch, func(w *threadWorld) {
			w.git(w.tree, "checkout", "-q", "-b", "mine")
			w.run.Branch = "mine"
		}},
		{"a run without a folder", goneCopy, func(w *threadWorld) { w.run.Cwd = "" }},
		{"no worktree, and the folder is gone", goneFolder, func(w *threadWorld) {
			w.run.Branch, w.run.Cwd = "", filepath.Join(w.root, "app")
			w.must(os.Remove(w.run.Cwd))
		}},
		{"no worktree, and a link to another project", goneFolder, func(w *threadWorld) {
			w.run.Branch, w.run.Cwd = "", filepath.Join(w.root, "app")
			w.must(os.Remove(w.run.Cwd))
			w.must(os.Symlink(w.bench, w.run.Cwd))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			c.do(w)
			w.ends(w.run.Cwd)
			var r *factory.Refusal
			if err := w.place(); !errors.As(err, &r) || r.Code != projects.CodeFolder || r.Why != c.why || r.Fix != "Ask the lead for a new thread." {
				t.Errorf("Place = %#v, want %s", err, c.why)
			}
			w.wantRefused(projects.CodeFolder, c.why)
		})
	}
}

// Catches a door for everyone in the one for a thread's worktree: without its
// branch in the record, for a lead, and for the user's own Open again the folder
// rule is that of New agent.
func TestTheFolderRuleStaysForAllOthers(t *testing.T) {
	const outside = "only inside your project folders"
	w := newThreadWorld(t, "claude")
	w.ends(w.tree)
	w.run.Branch = ""
	w.wantRefused(projects.CodeStartFailed, outside)
	w.run.Branch, w.run.Role = "sheepdog/p3k9/t2", projects.RoleLead
	w.wantRefused(projects.CodeStartFailed, outside)
	if _, err := w.endedWorld.reopen(endedID(1)); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("the user's Open again: %v", err)
	}
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: w.tree}); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("New agent: %v", err)
	}
}

// Catches a folder that changed after the first look: the check is made again
// where the agent is started.
func TestTheFolderIsCheckedAtTheStart(t *testing.T) {
	for name, c := range map[string]struct {
		why    string
		change func(w *threadWorld)
	}{
		"with a branch": {otherBranch, func(w *threadWorld) { w.git(w.tree, "checkout", "-q", "--detach") }},
		"without one":   {goneFolder, func(w *threadWorld) { w.swap(w.bench) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			if c.why == goneFolder {
				w.reads(w.bench)
			}
			w.ends(w.run.Cwd)
			look, done := lookPath, false
			lookPath = func(name string) (string, error) { // between the two
				if !done {
					done = true
					c.change(w)
				}
				return look(name)
			}
			w.wantRefused(projects.CodeFolder, c.why)
		})
	}
}

// reads makes the thread one without a worktree, in folder.
func (w *threadWorld) reads(folder string) {
	w.run.Branch, w.run.Write, w.run.Cwd = "", false, folder
}

// swap puts a link to another project in the place of dir.
func (w *threadWorld) swap(dir string) {
	w.must(os.Rename(dir, dir+"-moved"))
	w.must(os.Symlink(filepath.Join(w.root, "app"), dir))
}

// Catches an agent that starts in a terminal which is somewhere else than the
// thread, because the folder was exchanged while herdr opened it or herdr chose
// another one.
func TestATerminalThatOpenedElsewhere(t *testing.T) {
	for _, branch := range []bool{true, false} {
		for name, open := range map[string]func(w *threadWorld, asked string) (is string){
			"herdr says so":            func(w *threadWorld, _ string) string { return filepath.Join(w.root, "app") },
			"the folder was exchanged": func(w *threadWorld, asked string) string { w.swap(asked); return asked },
		} {
			t.Run(name+map[bool]string{true: ", a worktree", false: ""}[branch], func(t *testing.T) {
				w := newThreadWorld(t, "claude")
				if !branch {
					w.reads(w.bench)
				}
				w.ends(w.run.Cwd)
				w.srv.Handle("workspace.create", func(p json.RawMessage) (any, error) {
					var in struct {
						Cwd string `json:"cwd"`
					}
					_ = json.Unmarshal(p, &in)
					pane := herdr.PaneInfo{PaneID: "w20:p1", WorkspaceID: "w20", Cwd: open(w, in.Cwd), Status: herdr.StateUnknown}
					w.srv.SetPane(pane)
					w.srv.SetScreen(pane.PaneID, "app ❯ ")
					return map[string]any{"type": "workspace_created", "root_pane": pane}, nil
				})
				_, err := w.reopen()
				var r projects.ErrReopen
				if !errors.As(err, &r) || r.Code != projects.CodeFolder {
					t.Errorf("Reopen = %#v", err)
				}
				if got := w.params("pane.close"); len(w.startParams()) != 0 || len(got) != 1 || got[0]["pane_id"] != "w20:p1" {
					t.Errorf("%d agents started, pane.close = %v", len(w.startParams()), got)
				}
			})
		}
	}
}

// Catches an owner who is told that work is gone when it only could not be read
// now, and an agent that starts where nobody could look.
func TestWhatCannotBeReadIsNotGone(t *testing.T) {
	for err, want := range map[error]bool{
		fs.ErrNotExist: true, syscall.ENOTDIR: true, syscall.EISDIR: true, errNoWorktree: true,
		syscall.EMFILE: false, syscall.EIO: false, syscall.ESTALE: false, syscall.EACCES: false, syscall.ELOOP: false,
	} {
		if notThere(&fs.PathError{Op: "open", Path: "x", Err: err}) != want {
			t.Errorf("%v proves that it is gone: %v", err, !want)
		}
	}
	loop := func(w *threadWorld, path string) { // a link to itself: an error that is neither
		w.must(os.RemoveAll(path))
		w.must(os.Symlink(path, path))
	}
	for name, c := range map[string]struct {
		why string
		do  func(w *threadWorld)
	}{
		"its .git file":         {unreadBranch, func(w *threadWorld) { loop(w, filepath.Join(w.tree, ".git")) }},
		"its folder":            {"Its folder could not be read.", func(w *threadWorld) { loop(w, w.tree) }},
		"a folder, no worktree": {"Its folder could not be read.", func(w *threadWorld) { w.reads(filepath.Join(w.root, "app")); loop(w, w.run.Cwd) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			w.ends(w.tree)
			c.do(w)
			var r *factory.Refusal
			if err := w.place(); err == nil || errors.As(err, &r) {
				t.Errorf("Place = %v, want that it is not known", err)
			}
			w.wantRefused(projects.CodeFolder, c.why)
		})
	}
}

// Catches a daemon that hangs or fills its memory on a file that the agent put
// in the place of one of Git's.
func TestFilesThatTheAgentPutThere(t *testing.T) {
	its := func(w *threadWorld, name string) string {
		return filepath.Join(w.bench, ".git", "worktrees", "t2", name)
	}
	pipe := func(w *threadWorld, path string) { w.must(os.Remove(path)); w.must(syscall.Mkfifo(path, 0o600)) }
	zero := func(w *threadWorld, path string) { w.must(os.Remove(path)); w.must(os.Symlink("/dev/zero", path)) }
	for name, do := range map[string]func(w *threadWorld){
		"a pipe as .git":   func(w *threadWorld) { pipe(w, filepath.Join(w.tree, ".git")) },
		"a pipe as gitdir": func(w *threadWorld) { pipe(w, its(w, "gitdir")) },
		"a pipe as HEAD":   func(w *threadWorld) { pipe(w, its(w, "HEAD")) },
		"no end in .git":   func(w *threadWorld) { zero(w, filepath.Join(w.tree, ".git")) },
		"no end in HEAD":   func(w *threadWorld) { zero(w, its(w, "HEAD")) },
		"a HEAD that is long": func(w *threadWorld) {
			w.write(its(w, "HEAD"), "ref: refs/heads/"+w.run.Branch+strings.Repeat("\n", gitFileMost))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			w.ends(w.tree)
			do(w)
			done := make(chan error, 1)
			go func() { done <- w.place() }()
			select {
			case err := <-done:
				var r *factory.Refusal
				if !errors.As(err, &r) || r.Why != goneCopy {
					t.Errorf("Place = %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("it hangs")
			}
			w.wantRefused(projects.CodeFolder, goneCopy)
		})
	}
}

// Catches an honest thread that is refused for good because its folder has
// another text: herdr reports it through a link, or a program writes it in the
// case of the disk.
func TestAFolderInOtherWords(t *testing.T) {
	t.Run("through a link", func(t *testing.T) {
		w := newThreadWorld(t, "claude")
		w.ends(w.tree)
		link := filepath.Join(w.t.TempDir(), "link")
		w.must(os.Symlink(w.trees, link))
		w.run.Cwd = filepath.Join(link, "t2")
		if err := w.place(); err != nil {
			t.Errorf("Place = %v", err)
		}
		if got, err := w.reopen(); err != nil || got.Cwd != w.tree {
			t.Errorf("Reopen = %+v, %v", got, err)
		}
	})
	t.Run("in another case", func(t *testing.T) {
		w := newThreadWorld(t, "codex")
		other := filepath.Join(w.root, "BENCH")
		if !sameDir(other, w.bench) {
			t.Skip("this file system tells upper from lower case")
		}
		w.reads(w.bench)
		w.ends(other)
		w.record("codex", endedID(1), other, time.Hour)
		if _, err := w.reopen(); err != nil {
			t.Errorf("Reopen = %v", err)
		}
	})
}

// Catches an agent that opens in the thread's folder with a conversation of
// another one, where its sandbox may write.
func TestAConversationOfAnotherFolder(t *testing.T) {
	for _, kind := range []string{"claude", "codex"} {
		for name, set := range map[string]func(w *threadWorld){
			"in the list":           func(w *threadWorld) { w.ends(w.bench) },
			"in the record":         func(w *threadWorld) { w.record(kind, endedID(1), w.bench, time.Hour) },
			"in the record, listed": func(w *threadWorld) { w.ends(w.tree); w.record(kind, endedID(1), w.bench, time.Hour) },
		} {
			t.Run(kind+" "+name, func(t *testing.T) {
				w := newThreadWorld(t, kind)
				set(w)
				if name == "in the record, listed" { // ends wrote one for each program
					w.must(os.RemoveAll(map[string]string{"claude": w.codex, "codex": w.claude}[kind]))
				}
				w.wantRefused(projects.CodeFolder, projects.SayOtherFolder)
			})
		}
	}
}

// Catches two agents that write to one conversation, and a terminal that the
// user opened being taken for the thread's.
func TestNeverTwoAgentsInOneConversation(t *testing.T) {
	const unknown = "Another Codex is open in this folder, and its conversation is not known. Close it and try again."
	for _, c := range []struct {
		name, kind string
		do         func(w *threadWorld)
		why        string // "" for SayMayBeOpen
	}{
		{"after a restart the table has no session of a Codex there", "codex", func(w *threadWorld) {
			w.ends(w.tree)
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.tree, Agent: "codex"})
			w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w7:p1", To: herdr.StateIdle, At: w.clock.Now(), Agent: "codex", Cwd: w.tree})
		}, unknown},
		{"a Codex there whose process does not tell", "codex", func(w *threadWorld) {
			w.record("codex", endedID(1), w.tree, time.Hour)
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.tree, Agent: "codex"})
			w.fgBusy = func() bool { return true }
		}, unknown},
		{"a Codex in another folder whose command line has it", "codex", func(w *threadWorld) {
			w.ends(w.tree)
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.bench, Agent: "codex"})
			w.runs(4242, "codex", "resume", endedID(1))
		}, ""},
		{"herdr knows who has it, the table does not", "codex", func(w *threadWorld) {
			w.ends(w.tree)
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.bench, Agent: "codex", Session: &herdr.AgentSession{Kind: herdr.SessionKindID, Value: endedID(1)}})
		}, ""},
		{"its own agent is there still", "claude", func(w *threadWorld) {
			w.endedWorld.run("w5:p1", "claude", endedID(1), func(t *herdr.Transition) { t.Cwd = w.tree })
			w.record("claude", endedID(1), w.tree, time.Hour)
		}, ""},
		{"the user opened it in another terminal", "claude", func(w *threadWorld) {
			w.ends(w.tree)
			w.endedWorld.run("w6:p1", "claude", endedID(1), func(t *herdr.Transition) { t.Cwd = w.tree })
		}, ""},
		{"Claude Code has it outside herdr", "claude", func(w *threadWorld) {
			w.ends(w.tree)
			w.write(filepath.Join(w.claude, "sessions", "77.json"), `{"sessionId":"`+endedID(1)+`","procStart":"141"}`)
			w.starts[77] = "141"
		}, ""},
		{"somebody writes to it outside herdr", "codex", func(w *threadWorld) {
			w.ends(w.tree)
			w.must(os.RemoveAll(w.claude))
			w.clock.Advance(time.Hour)
			w.record("codex", endedID(1), w.tree, time.Minute)
		}, ""},
		{"it was written to a moment ago", "codex", func(w *threadWorld) { w.record("codex", endedID(1), w.tree, time.Minute) }, ""},
		{"another Reopen is on its way", "claude", func(w *threadWorld) {
			w.ends(w.tree)
			w.sup.reopening = map[string]bool{endedID(1): true}
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newThreadWorld(t, c.kind)
			c.do(w)
			w.wantRefused(projects.CodeThreadOpen, cmp.Or(c.why, projects.SayMayBeOpen))
			if n := len(w.promptRequests()) + len(w.params("pane.close")); n != 0 {
				t.Errorf("it touched a terminal: %d calls", n)
			}
		})
	}
}

// runs has herdr report one process in every terminal.
func (w *threadWorld) runs(pid int, argv ...string) {
	w.srv.Handle("pane.process_info", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "pane_process_info", "process_info": map[string]any{"shell_pid": 100, "foreground_process_group_id": pid,
			"foreground_processes": []map[string]any{{"pid": pid, "name": argv[0], "argv": argv}}}}, nil
	})
}

// Catches a thread that is refused for a Claude Code in its folder that says it
// has another conversation, and one that opens beside a Claude Code that says
// nothing.
func TestAnEmptyClaudeCodeInTheFolder(t *testing.T) {
	for _, c := range []struct{ name, file, why string }{
		{"it has another one", `{"sessionId":"` + endedID(7) + `","procStart":"141"}`, ""},
		{"its file is not whole", `{"sessionId":`, "Another Claude is open in this folder"},
		{"it has no file", "", "Another Claude is open in this folder"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			w.reads(w.bench)
			w.ends(w.bench)
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.bench, Agent: "claude"})
			w.runs(4242, "claude")
			w.starts[4242] = "141"
			if c.file != "" {
				w.write(filepath.Join(w.claude, "sessions", "4242.json"), c.file)
			}
			if c.why != "" {
				w.wantRefused(projects.CodeThreadOpen, c.why)
				return
			}
			open := false
			w.srv.Handle("pane.split", func(p json.RawMessage) (any, error) {
				open = true
				return nil, errors.New("enough")
			})
			var r projects.ErrReopen
			if _, err := w.reopen(); errors.As(err, &r) && r.Code == projects.CodeThreadOpen || !open {
				t.Errorf("Reopen = %v, it came to a terminal: %v", err, open)
			}
		})
	}
}

// Catches a wait of five minutes after each Stop: a program writes its last
// lines when its terminal is closed already.
func TestTheLastLinesOfAClosedThread(t *testing.T) {
	w := newThreadWorld(t, "codex")
	w.ends(w.tree)
	w.must(os.RemoveAll(w.claude))
	w.clock.Advance(3 * time.Second)
	w.record("codex", endedID(1), w.tree, time.Second)
	if _, err := w.reopen(); err != nil {
		t.Errorf("Reopen = %v", err)
	}
}

// Every other refusal has its code and words for the page.
func TestWhyAThreadIsNotOpened(t *testing.T) {
	for _, c := range []struct {
		name, code, why string
		do              func(w *threadWorld)
	}{
		{"no session", projects.CodeStartFailed, projects.SayNotKept, func(w *threadWorld) { w.run.Session = "" }},
		{"not an id", projects.CodeStartFailed, projects.SayNotKept, func(w *threadWorld) { w.run.Session = "--dangerously-skip-permissions" }},
		{"the program deleted it", projects.CodeStartFailed, projects.SayNotKept, func(w *threadWorld) { w.must(os.RemoveAll(w.claude)) }},
		{"a conversation nobody knows", projects.CodeStartFailed, projects.SayNotKept, func(w *threadWorld) { w.run.Session = endedID(9) }},
		{"a conversation of another program", projects.CodeStartFailed, projects.SayNotKept, func(w *threadWorld) { w.run.Kind = "codex" }},
		{"not installed", projects.CodeNotKind, "Claude is not installed on this computer.", func(*threadWorld) {
			lookPath = func(string) (string, error) { return "", errors.New("not found") }
		}},
		{"a model that is an option", projects.CodeStartFailed, "is not a model name", func(w *threadWorld) { w.run.Model = "x --dangerously" }},
		{"herdr is down", projects.CodeStartFailed, "Could not list herdr's agents", func(w *threadWorld) { w.srv.Close() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			w.ends(w.tree)
			c.do(w)
			w.wantRefused(c.code, c.why)
		})
	}
}

// Guards against an agent that comes up in a terminal that no record knows.
func TestAThreadThatDoesNotStartLeavesNoTerminal(t *testing.T) {
	w := newThreadWorld(t, "claude")
	w.ends(w.tree)
	w.srv.Handle("agent.start", func(json.RawMessage) (any, error) { return nil, errors.New("no such program") })
	_, err := w.reopen()
	var r projects.ErrReopen
	if !errors.As(err, &r) || r.Code != projects.CodeStartFailed || !strings.Contains(r.Why, "Could not start Claude") {
		t.Errorf("Reopen = %#v", err)
	}
	if got := w.params("pane.close"); len(got) != 1 || got[0]["pane_id"] != "w20:p1" {
		t.Errorf("pane.close = %v", got)
	}
	w.wantListed("it can be tried again", endedID(1))
}

// A thread that only read opens beside its lead.
func TestAThreadWithoutAWorktreeOpensBesideItsLead(t *testing.T) {
	w := newThreadWorld(t, "claude")
	w.ends(w.bench)
	w.run.Branch, w.run.Write, w.run.Cwd = "", false, w.bench
	w.run.Beside = "w9:p1"
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w9:p1", WorkspaceID: "w9", Cwd: w.root})
	w.srv.Handle("tab.create", func(json.RawMessage) (any, error) {
		pane := herdr.PaneInfo{PaneID: "w9:p8", WorkspaceID: "w9", Cwd: w.bench, Status: herdr.StateUnknown}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "bench ❯ ")
		return map[string]any{"type": "tab_created", "root_pane": pane}, nil
	})
	got, err := w.reopen()
	if err != nil || got != (projects.Started{Pane: "w9:p8", Cwd: w.bench}) {
		t.Fatalf("Reopen = %+v, %v", got, err)
	}
	if p := w.params("tab.create"); len(p) != 1 || p[0]["workspace_id"] != "w9" || p[0]["cwd"] != w.bench || p[0]["label"] != "New header" {
		t.Errorf("tab.create = %v", p)
	}
	if p := w.startParams(); len(p) != 1 || !reflect.DeepEqual(p[0]["args"], []any{"--resume", endedID(1), "--engine"}) {
		t.Errorf("agent.start = %v", p)
	}
}

// Git can keep HEAD where only git reads it. Then the page shows the field, and
// the start asks git: what it does not know opens nothing.
func TestABranchThatTheFilesDoNotSay(t *testing.T) {
	for _, c := range []struct{ name, git, why string }{
		{"its own", "echo refs/heads/sheepdog/p3k9/t2", ""},
		{"another", "echo refs/heads/main", otherBranch},
		{"none", "exit 1", otherBranch},
		{"git fails", "exit 128", unreadBranch},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newThreadWorld(t, "claude")
			w.ends(w.tree)
			w.write(filepath.Join(w.bench, ".git", "worktrees", "t2", "HEAD"), "ref: refs/heads/.invalid\n")
			bin := t.TempDir()
			asked := filepath.Join(bin, "asked")
			w.must(os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho \"$@\" > "+asked+"\n"+c.git+"\n"), 0o755))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			var r *factory.Refusal
			if err := w.place(); errors.As(err, &r) {
				t.Errorf("Place = %v", err)
			}
			if c.why != "" {
				w.wantRefused(projects.CodeFolder, c.why)
			} else if got, err := w.reopen(); err != nil || got.Cwd != w.tree {
				t.Errorf("Reopen = %+v, %v", got, err)
			}
			if b, _ := os.ReadFile(asked); !strings.HasSuffix(string(b), " --git-dir "+filepath.Join(w.tree, ".git")+" symbolic-ref -q HEAD\n") {
				t.Errorf("git was asked %q", b)
			}
		})
	}
}

// The same with the real thing.
func TestAWorktreeWithReftable(t *testing.T) {
	w := newThreadWorld(t, "claude")
	repo := filepath.Join(w.root, "app")
	if out, err := exec.Command("git", "init", "-q", "--ref-format=reftable", repo).CombinedOutput(); err != nil {
		t.Skipf("this git has no reftable: %s", out)
	}
	w.git(repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "start")
	w.must(os.RemoveAll(w.tree))
	w.git(repo, "worktree", "add", "-q", "-b", w.run.Branch, w.tree)
	w.ends(w.tree)
	if got, err := w.reopen(); err != nil || got.Cwd != w.tree {
		t.Errorf("Reopen = %+v, %v", got, err)
	}
	w.git(w.tree, "checkout", "-q", "--detach")
	if _, err := threadDir(context.Background(), threadSpec(w.run)); err == nil {
		t.Error("a detached HEAD is taken for its branch")
	}
}

// Git writes relative paths with worktree.useRelativePaths.
func TestAWorktreeWithRelativePaths(t *testing.T) {
	w := newThreadWorld(t, "claude")
	w.ends(w.tree)
	its := filepath.Join(w.bench, ".git", "worktrees", "t2")
	there, err := filepath.Rel(w.tree, its)
	w.must(err)
	back, err := filepath.Rel(its, filepath.Join(w.tree, ".git"))
	w.must(err)
	w.write(filepath.Join(w.tree, ".git"), "gitdir: "+there+"\n")
	w.write(filepath.Join(its, "gitdir"), back+"\n")
	if got, err := w.reopen(); err != nil || got.Cwd != w.tree {
		t.Errorf("Reopen = %+v, %v", got, err)
	}
}

// The lead's page says what it says today.
func TestALeadThatIsNotOpenedKeepsItsWords(t *testing.T) {
	w := newThreadWorld(t, "claude")
	w.ends(w.bench)
	w.run.Role, w.run.ID, w.run.Branch, w.run.Cwd = projects.RoleLead, "l1", "", w.bench
	w.must(os.RemoveAll(w.bench))
	_, err := w.reopen()
	if want := "the folder of Login fix is gone: " + w.bench; err == nil || err.Error() != want {
		t.Errorf("Reopen = %v, want %s", err, want)
	}
}
