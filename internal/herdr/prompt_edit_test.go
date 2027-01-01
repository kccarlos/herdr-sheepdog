package herdr

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
)

func capture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "herdr", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Regression: an edit is not known as one, so that words approve what nobody saw,
// or a box that is cut counts as whole.
func TestEditAsk(t *testing.T) {
	prices := capture(t, "claude-2.1.354-edit.screen.txt")
	box := edit.Ask{File: "prices.txt", Path: "prices.txt", Whole: true, Rows: []edit.Row{{N: 1, Sign: '-', Text: "apple 2"}, {N: 1, Sign: '+', Text: "apple 3"}, {N: 2, Sign: ' ', Text: "pear 4"}}}
	part := box
	part.Path, part.Whole = "", false
	bottom := part
	bottom.Rows = box.Rows[1:]
	wrapped := box
	wrapped.Whole, wrapped.Rows = false, []edit.Row{box.Rows[0], {N: 1, Sign: '+', Text: "apple3"}, box.Rows[2]}
	after := func(text, mark string) string {
		_, rest, ok := strings.Cut(text, mark)
		if !ok {
			t.Fatalf("the capture has no %q", mark)
		}
		return rest
	}
	for name, tc := range map[string]struct {
		kind   Screens
		screen string
		want   *edit.Ask
	}{
		"an edit":                 {"claude", prices, &box},
		"its title is gone":       {"claude", after(prices, " Edit file\n"), &part},
		"its first row too":       {"claude", after(prices, " 1 -apple 2\n"), &bottom},
		"a row that wraps":        {"claude", strings.Replace(prices, " 1 +apple 3", " 1 +apple\n    3", 1), &wrapped},
		"the question wraps":      {"claude", strings.Replace(prices, "make this edit to prices", "make this edit to\n prices", 1), &box},
		"another box":             {"claude", strings.Replace(prices, " 1 -apple", " 1 *apple", 1), &edit.Ask{File: "prices.txt"}},
		"only the answers":        {"claude", after(prices, "prices.txt?\n"), &edit.Ask{}},
		"a new file":              {"claude", capture(t, "claude-2.1.354-write.screen.txt"), &edit.Ask{File: "hello.txt", Path: "hello.txt", New: true, Whole: true, Rows: []edit.Row{{N: 1, Sign: '+', Text: "hello from the shop"}, {N: 2, Sign: '+'}, {N: 3, Sign: '+', Text: "open at nine"}}}},
		"a command":               {"claude", capture(t, "claude-2.1.354-bash.screen.txt"), nil},
		"a read":                  {"claude", capture(t, "claude-2.1.354-read.screen.txt"), nil},
		"agy's edit":              {"agy", capture(t, "agy-edit-prompt.screen.txt"), &edit.Ask{}},
		"agy's command":           {"agy", capture(t, "agy-approval-prompt.screen.txt"), nil},
		"Codex's command":         {"codex", capture(t, "codex-approval-prompt.screen.txt"), nil},
		"Codex's edit":            {"codex", strings.Replace(capture(t, "codex-git-prompt.screen.txt"), codexQuestion, codexEdit, 1), &edit.Ask{}},
		"another kind's edit":     {"grok", prices, nil},
		"an edit, kind not known": {"", prices, &box},
	} {
		p, ok := tc.kind.ParsePrompt(tc.screen)
		if tc.kind == "grok" {
			ok = true
		}
		if !ok || !reflect.DeepEqual(p.Edit, tc.want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", name, ok, p.Edit, tc.want)
		}
	}
}
