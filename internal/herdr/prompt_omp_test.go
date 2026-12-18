package herdr_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// TestParsePromptOmpAsk covers the single-select Ask form of omp
// (oh-my-pi 19.8.1, captures from a Tart VM): the keys come from the
// cursor row, the "Other: type your own" row is not an answer (Enter on it
// empty closes the form with no answer), and Enter on an option row
// selects and submits at once.
func TestParsePromptOmpAsk(t *testing.T) {
	colors := []wantOption{{"Red", "enter"}, {"Green", "down enter"}, {"Blue", "down down enter"}}
	threeRows := screen(t, "omp-single-select-120.screen.txt")
	cases := []struct {
		name     string
		screen   string
		question string
		options  []wantOption
	}{
		{"120 columns", threeRows, "Which color for the test marker?", colors},
		{"60 columns, row 1 already selected", screen(t, "omp-single-select-60.screen.txt"), "Which color for the test marker?", colors},
		{
			// A cursor that is not on row 1 moves up as well as down.
			"cursor on row 2", strings.Replace(strings.Replace(threeRows, "❯ ○ Red", "  ○ Red", 1), "  ○ Green", "❯ ○ Green", 1),
			"Which color for the test marker?",
			[]wantOption{{"Red", "up enter"}, {"Green", "enter"}, {"Blue", "down enter"}},
		},
		{
			// Yes/No is a single-select (derived from the capture: no Blue row).
			"yes or no", regexp.MustCompile("(?m)^│   ○ Blue.*\n").ReplaceAllString(strings.Replace(strings.Replace(threeRows, "Red", "Yes", 1), "Green", "No", 1), ""),
			"Which color for the test marker?", []wantOption{{"Yes", "enter"}, {"No", "down enter"}},
		},
		{
			// The shape the issue shows: a header line under the question.
			"header line", "╭─ Ask ──────\n│ Which color for the test marker?\n│\n│ Test marker color\n│ ❯ ○ Red\n│   ○ Green\n│   ○ Other: type your own\n│\n│   Submit\n╰──────\n",
			"Which color for the test marker?", []wantOption{{"Red", "enter"}, {"Green", "down enter"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, ok := herdr.ParsePrompt(c.screen)
			if !ok {
				t.Fatal("not parsed as a prompt")
			}
			if p.Question != c.question {
				t.Errorf("question = %q, want %q", p.Question, c.question)
			}
			if len(p.Options) != len(c.options) {
				t.Fatalf("options = %+v, want %d (the Other row is not one)", p.Options, len(c.options))
			}
			for i, w := range c.options {
				o := p.Options[i]
				if o.Label != w.label || strings.Join(o.Keys, " ") != w.keys || o.Number != i+1 || o.Meta {
					t.Errorf("option %d = %+v, want %q keys %q", i, o, w.label, w.keys)
				}
			}
			if len(p.Answers()) != len(c.options) {
				t.Errorf("answers = %+v", p.Answers())
			}
			if c.name == "yes or no" && (strings.Join(p.YesKeys, " ") != "enter" || strings.Join(p.NoKeys, " ") != "down enter") {
				t.Errorf("yes %v, no %v", p.YesKeys, p.NoKeys)
			}
			if p.Default != 0 && c.name != "cursor on row 2" || c.name == "cursor on row 2" && p.Default != 1 {
				t.Errorf("default = %d", p.Default)
			}
		})
	}
}

// TestParsePromptOmpAskStaleBox: an old omp form above a later prompt of
// another agent (omp died with the form open, then Claude Code ran in the
// pane) does not hide that prompt.
func TestParsePromptOmpAskStaleBox(t *testing.T) {
	// The last 12 lines of the capture: short enough that the box stays inside the parser's window.
	cl := strings.Split(strings.TrimRight(screen(t, "claude-bash-prompt.screen.txt"), "\n"), "\n")
	claude := strings.Join(cl[len(cl)-12:], "\n")
	p, ok := herdr.ParsePrompt(screen(t, "omp-single-select-120.screen.txt") + "\n" + claude)
	if !ok || len(p.Options) != 3 || p.Options[0].Label != "Yes" || strings.Join(p.Options[0].Keys, " ") != "1" {
		t.Fatalf("want the Claude prompt, got %+v ok=%v", p, ok)
	}
}

// TestParsePromptOmpAskUnrecognisedStaysUnparsed: an open omp form that is
// not recognised must not fall through to the generic parsers. A
// multi-select whose rows lack the box borders (a narrow redraw), so the cursor-menu parser
// alone would read them (and send keys that toggle nothing useful).
func TestParsePromptOmpAskUnrecognisedStaysUnparsed(t *testing.T) {
	borderless := "╭─ Ask ─────\nWhich toppings?\n❯ ☐ Cheese\n  ☐ Ham\n  ☐ Olives\n  ☐ Other: type your own\n\n  Submit\n"
	if p, ok := herdr.ParsePrompt(borderless); ok {
		t.Errorf("parsed as a prompt: %+v", p)
	}
}

// TestParsePromptOmpAskNotSingleSelect: the omp forms that need other
// keys, or whose state is unclear, stay unparsed (the user answers in the
// terminal): multi-select, free text, several questions in one form, and a
// form whose cursor left the rows (after Esc).
func TestParsePromptOmpAskNotSingleSelect(t *testing.T) {
	for _, name := range []string{
		"omp-multi-select-120.screen.txt",
		"omp-free-text-ask-120.screen.txt",
		"omp-two-questions-120.screen.txt",
		"omp-single-select-escape-120.screen.txt",
	} {
		t.Run(name, func(t *testing.T) {
			if p, ok := herdr.ParsePrompt(screen(t, name)); ok {
				t.Errorf("parsed as a prompt: %+v", p)
			}
		})
	}
}
