package herdr

import (
	"strings"
	"testing"
)

func TestTypedInputUnclearWithoutPromptStyling(t *testing.T) {
	for _, screen := range []string{
		"❯ Try asking something\n────────",
		"\x1b[31mold output\x1b[0m\n❯ Try asking something\n────────",
		"❯ \n────────\nold output",
		"no prompt here",
	} {
		if typed, known := TypedInput(screen); typed || known {
			t.Errorf("%q: typed=%v known=%v", screen, typed, known)
		}
	}
}

func TestTypedInputLiveRegion(t *testing.T) {
	for _, tc := range []struct {
		name, screen string
		typed, known bool
	}{
		{"dim placeholder", "❯ \x1b[2mTry asking something\x1b[0m\n────────", false, true},
		{"typed before dim", "❯ fix \x1b[2mthe tests\x1b[0m\n────────", true, true},
		{"wrapped codex ruled", "\x1b[0m› hello\n  world\n────────", true, true},
		{"truecolor typed after history", "previous ❯ text\n❯ \x1b[38;2;10;20;30mtyped\x1b[0m", true, true},
		{"nbsp", "────────\n\x1b[0m❯\u00a0typed\n────────\nstatus", true, true},
		{"empty", "────────\n\x1b[0m❯\n────────\nstatus", false, true},
		{"history", "\x1b[0m❯ old command\nworking\n\nstatus", false, false},
		{"history separated", "\x1b[0m› old command\n\nworking\n  status", false, false},
		{"live after history", "\x1b[0m❯ old command\n────────\n\x1b[0m❯\u00a0\x1b[2mplaceholder\x1b[0m\n────────\nstatus", false, true},
		{"single rule history", "\x1b[0m❯ old command\nworking on it\n────────\nstatus", false, false},
		{"boxed paragraphs", "────────\n\x1b[0m❯ \n\n  paragraph\n────────\nstatus", true, true},
		{"wrapped codex", "\x1b[0m› line 1\n  line 2\n  line 3\n\n  footer", true, true},
		{"colon color dim", "\x1b[2m\x1b[38:5:240m❯ placeholder\n────────", false, true},
		{"private csi", "\x1b[0m\x1b[>4;2m❯ typed\n────────", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := TypedInput(tc.screen)
			if a != tc.typed || b != tc.known {
				t.Errorf("got %v %v", a, b)
			}
		})
	}
}

// Words with no colour around them are somebody's: a suggestion is dim. A
// message that nobody waits beside must not go after them.
func TestUnsentInput(t *testing.T) {
	for screen, want := range map[string][2]bool{
		"❯ fix the tests\n────────":                 {true, true},
		"❯ \n────────":                              {false, true},
		"\x1b[0m❯ \x1b[2mTry this\x1b[0m\n────────": {false, true},
		"Loading": {false, false},
	} {
		if typed, line := UnsentInput(screen); [2]bool{typed, line} != want {
			t.Errorf("%q: typed=%v line=%v", screen, typed, line)
		}
	}
}

// Guards against the key of a voice call that lands on a half-written line of
// agy, and a hint of agy's own that keeps everybody from calling it.
func TestUnsentInputOfAgy(t *testing.T) {
	rule := strings.Repeat("─", 40)
	box := func(rows string) string { return "● Done\n" + rule + "\n" + rows + "\n" + rule + "\n? for shortcuts" }
	for name, c := range map[string]struct {
		screen      string
		typed, line bool
	}{
		"empty":                     {box(">"), false, true},
		"words":                     {box("> fix the"), true, true},
		"words below an empty line": {box(">\n  fix the"), true, true},
		"a dim suggestion":          {box("> \x1b[2mTry something\x1b[0m"), false, true},
		"its hint":                  {box("> Auto mode: edits & safe commands auto-approved (shift+tab to cycle)"), false, true},
		"a quote, and no box":       {"> fix the\n? for shortcuts", false, false},
	} {
		if typed, line := Screens("agy").UnsentInput(c.screen); typed != c.typed || line != c.line {
			t.Errorf("%s: typed %v, line %v", name, typed, line)
		}
	}
}
