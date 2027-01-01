package supervisor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// commandsWorld has a Claude agent in a project folder; put writes a file
// under the test's folder, where claude/ is Claude Code's home and shop/ the
// project.
func commandsWorld(t *testing.T, kind string) (h *harness, put func(path, text string), list func(own bool) []AgentCommand) {
	t.Helper()
	h = newHarness(t)
	put = func(path, text string) {
		t.Helper()
		path = filepath.Join(h.dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.addAgent("w5:p1", "w5", kind, herdr.StateIdle)
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) { a.Cwd = filepath.Join(h.dir, "shop") }); err != nil {
		t.Fatal(err)
	}
	list = func(own bool) []AgentCommand {
		t.Helper()
		got, err := h.sup.AgentCommands(context.Background(), "w5:p1", own)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	return h, put, list
}

// Catches: Codex given a menu entry that would only open a picker, and a menu
// pick for Claude Code without its words.
func TestOnlyClaudeCodeHasMenuPicks(t *testing.T) {
	var got []string
	for kind, list := range builtinCommands {
		for _, c := range list {
			if c.Menu != "" && len(c.Args) > 0 {
				got = append(got, kind+" "+c.Name)
			}
		}
	}
	if want := []string{"claude /model", "claude /effort"}; !slices.Equal(got, want) {
		t.Errorf("menu picks = %v, want %v", got, want)
	}
}

// Catches: a command that ends or wipes the conversation in the fixed list, a
// kind without its models, and another kind given the commands of these.
func TestBuiltinCommands(t *testing.T) {
	for kind, list := range builtinCommands {
		if i := slices.IndexFunc(list, func(c AgentCommand) bool { return c.Name == "/model" }); i < 0 || !slices.Equal(list[i].Args, modelChoices[kind]) || len(list[i].Args) == 0 {
			t.Errorf("%s: /model does not offer %v", kind, modelChoices[kind])
		}
		for _, c := range list {
			if slices.Contains([]string{"/clear", "/new", "/reset", "/exit", "/quit", "/logout", "/rewind", "/resume"}, c.Name) || !commandWord.MatchString(c.Name[1:]) || c.About == "" {
				t.Errorf("%s offers %+v", kind, c)
			}
		}
	}
	_, _, list := commandsWorld(t, "grok")
	if got := list(true); got == nil || len(got) != 0 {
		t.Errorf("grok = %#v, want an empty list", got)
	}
}

// Catches: the user's own commands missing, under a wrong name or twice; text
// of a file that is not its description; a skill that is not for the user.
func TestOwnCommands(t *testing.T) {
	_, put, list := commandsWorld(t, "claude")
	put("claude/skills/deploy/SKILL.md", "---\nname: Deploy it\ndescription: >-\n  Ship the shop\n  to staging\n---\nThe body\n")
	put("claude/skills/background/SKILL.md", "---\nuser-invocable: false\n---\n")
	put("claude/commands/diff.md", "---\ndescription: \"My own diff\"\n---\n")
	put("shop/.claude/skills/deploy/SKILL.md", "---\ndescription: of the project\n---\n")
	put("shop/.claude/commands/web/翻译.md", "Private words, no description\n")
	put("shop/.claude/commands/two words.md", "---\ndescription: cannot be typed\n---\n")
	put("shop/.claude/commands/notes.txt", "")
	builtin := list(false)
	if !reflect.DeepEqual(builtin, builtinCommands["claude"]) {
		t.Errorf("without the user's own = %+v", builtin)
	}
	want := slices.DeleteFunc(slices.Clone(builtin), func(c AgentCommand) bool { return c.Name == "/diff" })
	want = append(want, AgentCommand{Name: "/deploy", About: "Ship the shop to staging"}, AgentCommand{Name: "/diff", About: "My own diff"}, AgentCommand{Name: "/web:翻译"})
	if got := list(true); !reflect.DeepEqual(got, want) {
		t.Errorf("commands = %+v\nwant %+v", got, want)
	}
}

// Catches: a link followed, a secret name shown, and a
// folder of any size read whole.
func TestOwnCommandsStayInTheirFolders(t *testing.T) {
	h, put, list := commandsWorld(t, "claude")
	put("elsewhere/SKILL.md", "---\ndescription: outside\n---\n")
	put("elsewhere/linked.md", "---\ndescription: outside\n---\n")
	put("shop/.claude/commands/credentials/key.md", "")
	put("shop/.claude/commands/id_rsa.md", "")
	put("shop/.claude/commands/long.md", "---\ndescription: "+strings.Repeat("é", 9000)+"\n---\n")
	put("claude/skills/real/SKILL.md", "")
	for link, to := range map[string]string{
		"claude/commands":              "elsewhere",
		"claude/skills/linked":         "elsewhere",
		"shop/.claude/commands/out.md": "elsewhere/linked.md",
	} {
		if err := os.Symlink(filepath.Join(h.dir, to), filepath.Join(h.dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	// One that stays in the project, where os.Root alone would go along.
	put("shop/docs/secret/SKILL.md", "")
	if err := os.Symlink("../docs", filepath.Join(h.dir, "shop/.claude/skills")); err != nil {
		t.Fatal(err)
	}
	own := func() []AgentCommand { return list(true)[len(builtinCommands["claude"]):] }
	got := own()
	if len(got) != 2 || got[0].Name != "/real" || got[1].Name != "/long" || len([]rune(got[1].About)) > commandAboutMax+1 {
		t.Errorf("own = %+v", got)
	}
	for i := range ownCommandsMax + 5 {
		put(fmt.Sprintf("claude/skills/s%03d/SKILL.md", i), "")
	}
	if n := len(own()); n != ownCommandsMax {
		t.Errorf("%d own commands, want %d", n, ownCommandsMax)
	}
	// An agent whose folder is private is not looked into, as in Files.
	if err := os.RemoveAll(filepath.Join(h.dir, "claude")); err != nil {
		t.Fatal(err)
	}
	put(".ssh/.claude/commands/x.md", "")
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) { a.Cwd = filepath.Join(h.dir, ".ssh") }); err != nil {
		t.Fatal(err)
	}
	if got := own(); len(got) != 0 {
		t.Errorf("in a private folder = %+v", got)
	}
}
