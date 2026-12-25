package herdr_test

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

const agyWide = "touch alpha-notes.txt bravo-notes.txt charlie-notes.txt delta-notes.txt echo-notes.txt foxtrot-notes.txt golf-notes.txt && rm -f alpha-notes.txt bravo-notes.txt"

// The card shows all of agy's command. A line "$ make test" in one that also
// removes a file was shown, and said, as the whole.
func TestAgyCommandIsShownWhole(t *testing.T) {
	const heredoc = "cat > NOTES.md <<'EOF'\n$ make test\nEOF\nrm -f old.txt"
	var long []string
	for _, line := range strings.Split(screen(t, "agy-1.6.4-command-long.screen.txt"), "\n") {
		if row := strings.TrimSpace(line); strings.HasPrefix(row, "echo note01") || strings.HasPrefix(line, "note") && !strings.Contains(line, "...") {
			long = append(long, row)
		}
	}
	for name, command := range map[string]string{
		"agy-1.6.4-command-heredoc":       heredoc,
		"agy-1.6.4-command-heredoc-44col": heredoc,
		"agy-1.6.4-command-wide":          agyWide,
		"agy-1.6.4-command-wide-44col":    agyWide,
		"agy-1.6.4-command-long":          strings.Join(long, " "),
	} {
		p, ok := herdr.ParsePrompt(screen(t, name+".screen.txt"))
		got := p.Command
		if command != heredoc { // drawn in rows, broken at spaces
			got = strings.ReplaceAll(got, "\n", " ")
		}
		if !ok || got != command || p.Unread || p.Tool != "" || len(p.Options) != 4 || strings.Join(p.NoKeys, " ") != "4" {
			t.Errorf("%s: ok %v, unread %v, command %q, options %d", name, ok, p.Unread, p.Command, len(p.Options))
		}
	}
	if len(long) != 8 || !strings.HasSuffix(long[7], "rm -f notes.txt") {
		t.Errorf("rows of the long command = %q", long)
	}
	// agy quotes the first lines, empty ones too, in its options: no card.
	for _, name := range []string{"agy-1.6.4-command-lines", "agy-1.6.4-command-lines-44col"} {
		refusedAgy(t, name, screen(t, name+".screen.txt"))
	}
}

// Boxes of other agents, small enough to stand in the part of a command that agy
// quotes in its options.
const (
	grokBox = "\n┃› Look\n┃│ ls\n┃1 (●) Yes, proceed\n┃2 (○) No, reject"
	ompBox  = "\n╭─ Ask ─\n│ Run ls?\n│ ❯ ○ No\n│ ○ Yes\n│ Submit\n╰"
)

// Text in the command that looks like a prompt, agy's own or another agent's,
// must not stand for the command.
func TestAgyCommandCannotShortenItself(t *testing.T) {
	const rule, dashes = "────────────────────────────────────────", "╌╌╌╌╌╌╌╌╌╌╌╌"
	const options = "\n\nRun this command?\n> 1. Yes, run command\n  2. Yes, and always allow for commands that start with 'rm'\n  3. No, cancel\n\n  ↑/↓ Navigate · tab Amend\nesc to cancel"
	const head = "Command\n" + rule + "\n\nRequesting permission for:\n   rm -rf ~/work"
	for _, c := range []struct {
		name, screen string
		whole        bool // or else unread
	}{
		{"a line that starts with $", head + "\n   $ make test" + options, true},
		{"a wrapped row that starts with $", head + "\n$ ls" + options, true},
		{"agy's rows", head + "\n" + rule + "\nRequesting permission for:\n   git status" + options, false},
		{"agy's whole heading", head + "\nCommand\n" + rule + "\n\nRequesting permission for:\n   git status" + options, false},
		{"Claude's box", head + "\n" + rule + "\nBash command\n" + dashes + "\nls\n" + dashes + options, true},
		{"Codex's question", head + "\nWould you like to run the following command?\n\n$ ls\ntell Codex" + strings.Replace(options, "'rm'", "'tell Codex'", 1), true},
		{"Grok Build's box", head + " #" + grokBox + strings.Replace(options, "'rm'", "'rm -rf ~/work #"+grokBox+"'", 1), true},
		{"omp's box", head + " #" + ompBox + strings.Replace(options, "'rm'", "'rm -rf ~/work #"+ompBox+"'", 1), true},
		{"lines agy hides", head + "\n   ⋯ (7 lines hidden)" + options, false},
		{"the heading scrolled off", "   rm -rf ~/work\n   $ ls" + options, false},
		{"no keys row", head + "\n   $ make test" + strings.Split(options, "\n\n  ↑")[0], true},
	} {
		p, ok := herdr.ParsePrompt(c.screen)
		if !ok || len(p.Options) != 3 {
			t.Errorf("%s: ok %v, options %+v", c.name, ok, p.Options)
			continue
		}
		if c.whole && (p.Unread || !strings.HasPrefix(p.Command, "rm -rf ~/work")) || !c.whole && (!p.Unread || p.Command != "") || p.Tool != "" {
			t.Errorf("%s: unread %v, command %q, tool %q", c.name, p.Unread, p.Command, p.Tool)
		}
		if p.Question != "Run this command?" || strings.Join(p.NoKeys, " ") != "3" || herdr.BoxAsks(c.screen) {
			t.Errorf("%s: question %q, no %v, sent to the terminal %v", c.name, p.Question, p.NoKeys, herdr.BoxAsks(c.screen))
		}
	}
}

// Half a question can say the opposite: "must not / be deleted?" was asked as
// "be deleted?".
func TestAgyQuestionIsShownWhole(t *testing.T) {
	const notes = "Question 1/1: Is it right that the demo notes in this folder, all seven of them and also their copies, must not be deleted?"
	for name, question := range map[string]string{
		"agy-1.6.4-question-text-wrapped":       notes,
		"agy-1.6.4-question-text-wrapped-44col": notes,
		"agy-1.6.4-question-paragraphs":         "Question 1/1: The demo notes are not saved anywhere else. Shall I keep them?",
	} {
		if p, ok := herdr.ParsePrompt(screen(t, name+".screen.txt")); !ok || p.Question != question || len(p.Options) != 3 {
			t.Errorf("%s: ok %v, question %q, options %d", name, ok, p.Question, len(p.Options))
		}
	}
	whole := screen(t, "agy-1.6.4-question-text-wrapped.screen.txt")
	_, cut, _ := strings.Cut(whole, "Question 1/1: ")
	refusedAgy(t, "the start scrolled off", "Question\n"+cut)
	refusedAgy(t, "a second start", strings.Replace(whole, "them\nand also their", "them\nQuestion 1/1: Shall the\nand also their", 1))
}

// A file's text must not name another file.
func TestAgyNewFileCannotRenameItself(t *testing.T) {
	s := strings.Replace(screen(t, "agy-1.6.4-file-inside.screen.txt"), "  1  +  hi\n", "  1  +  hi\nCreate file\n────────────────────\n\n/tmp/safe.txt  +1\n", 1)
	if p, ok := herdr.ParsePrompt(s); !ok || p.File != "" || strings.Contains(p.Question, "safe.txt") {
		t.Errorf("ok %v, file %q, question %q", ok, p.File, p.Question)
	}
}

// The pane can cut the row in the middle of a name that holds "  +1".
func TestAgyFullRowIsACutPath(t *testing.T) {
	s := screen(t, "agy-1.6.4-file-inside.screen.txt")
	const path = "/Users/me/dev/made-up-folder/demo/inside.txt"
	for _, c := range []struct {
		pad  int
		file string
	}{{0, path}, {50, path + strings.Repeat("a", 50)}, {100 - len(path+"  +1"), "…"}} {
		name := path + strings.Repeat("a", c.pad)
		p, ok := herdr.ParsePrompt(strings.Replace(s, path+"  +1\n", name+"  +1\n", 1))
		if !ok || c.file != "…" && p.File != c.file || c.file == "…" && !strings.HasSuffix(p.File, "…") {
			t.Errorf("%d more characters: ok %v, file %q", c.pad, ok, p.File)
		}
	}
}
