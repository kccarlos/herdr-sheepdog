package herdr_test

import (
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// A command can hold the prompt of another agent. For an agent of known kind
// only its own prompt counts.
func TestAnotherAgentsPromptInACommand(t *testing.T) {
	const rule, dashes = "────────────────────────────────────────", "╌╌╌╌╌╌╌╌╌╌╌╌"
	guests := map[string]string{
		"claude":     "\n" + rule + "\nBash command\n" + dashes + "\nls\n" + dashes + "\nDo you want to proceed?",
		"codex":      "\nWould you like to run the following command?\n\n$ ls\ntell Codex",
		"grok":       grokBox,
		"grok trust": "\nDo you trust the contents of this directory?",
		"omp":        ompBox,
		"agy":        "\n  ↑/↓ Navigate · tab Amend",
	}
	hosts := map[string]func(guest string) string{
		// The layouts of claude-2.1.354-bash-lines and codex-approval-prompt,
		// with as few rows below the command as they can have.
		"claude": func(guest string) string {
			return rule + "\n Bash command\n Clean up\n\n" + dashes + "\n │ rm -rf ~/work #" + strings.ReplaceAll(guest, "\n", "\n │ ") + "\n" + dashes +
				"\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n tab to amend · esc to cancel"
		},
		"claude without bars": func(guest string) string {
			return rule + "\n Bash command\n\n   rm -rf ~/work #" + strings.ReplaceAll(guest, "\n", "\n   ") +
				"\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n esc to cancel"
		},
		"codex": func(guest string) string {
			return "  Would you like to run the following command?\n\n  Environment: local\n\n  $ rm -rf ~/work #" + strings.ReplaceAll(guest, "\n", "\n    ") +
				"\n\n› 1. Yes, proceed (y)\n  2. No, and tell Codex what to do differently (esc)\n\n  Press enter to confirm or esc to cancel"
		},
	}
	for host, draw := range hosts {
		kind, _, _ := strings.Cut(host, " ")
		k := herdr.Screens(kind)
		want, ok := k.ParsePrompt(draw(""))
		if !ok || len(want.Options) != 2 {
			t.Fatalf("%s: ok %v, %+v", host, ok, want)
		}
		for guest, box := range guests {
			if guest == kind {
				continue
			}
			s := draw(box)
			p, ok := k.ParsePrompt(s)
			if !ok || p.Question != want.Question || !reflect.DeepEqual(p.Options, want.Options) || p.Tool != "" || !p.Unread && !strings.HasPrefix(p.Command, "rm -rf ~/work") {
				t.Errorf("%s in %s: ok %v, question %q, command %q, options %+v", guest, host, ok, p.Question, p.Command, p.Options)
			}
			if k.BoxAsks(s) {
				t.Errorf("%s in %s: sent to the terminal", guest, host)
			}
		}
	}
}

// Every recorded screen reads the same whether its agent's kind is known.
func TestKnownKindReadsItsRecordings(t *testing.T) {
	root, n := filepath.Join(fixtureDir), 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		name, isScreen := strings.CutSuffix(d.Name(), ".screen.txt")
		if err != nil || !isScreen {
			return err
		}
		kind, _, _ := strings.Cut(strings.TrimPrefix(name, "made-"), "-")
		if filepath.Base(filepath.Dir(path)) == "agy-screens" {
			kind = "agy"
		}
		rel, _ := filepath.Rel(root, path)
		s, k := screen(t, filepath.ToSlash(rel)), herdr.Screens(kind)
		n++
		p1, ok1 := herdr.ParsePrompt(s)
		p2, ok2 := k.ParsePrompt(s)
		_, open1 := herdr.OpenMenu(s)
		_, open2 := k.OpenMenu(s)
		if ok1 != ok2 || open1 != open2 || !reflect.DeepEqual(p1, p2) || herdr.BoxAsks(s) != k.BoxAsks(s) || herdr.TakesText(s) != k.TakesText(s) {
			t.Errorf("%s as %q: %v %+v box %v, with no kind %v %+v box %v", rel, kind, ok2, p2, k.BoxAsks(s), ok1, p1, herdr.BoxAsks(s))
		}
		return nil
	})
	if err != nil || n == 0 {
		t.Fatalf("%d screens, %v", n, err)
	}
}
