package herdr_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"golang.org/x/text/width"
)

func cells(s string) (n int) {
	for _, r := range s {
		n++
		if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
			n++
		}
	}
	return n
}

// agyWrap draws an option as agy does in a pane cols wide: it breaks at spaces,
// back to the first column.
func agyWrap(row string, cols int) string {
	var out []string
	line := row[:2]
	for i, word := range strings.Fields(row[2:]) {
		switch {
		case i == 0:
			line += word
		case cells(line)+1+cells(word) > cols:
			out, line = append(out, line), word
		default:
			line += " " + word
		}
	}
	return strings.Join(append(out, line), "\n")
}

func agyApproval(command string, cols int) (screen string, labels []string) {
	labels = []string{"Yes, run command",
		"Yes, and always allow in this conversation for commands that start with '" + command + "'",
		"Yes, and always allow for commands that start with '" + command + "' (Persist to settings.json)", "No, cancel"}
	return agyDialog("Command", "Requesting permission for:\n   "+command+"\n\nRun this command?\n", labels, cols), labels
}

func agyDialog(title, question string, labels []string, cols int) string {
	rows := make([]string, len(labels))
	for i, l := range labels {
		rows[i] = agyWrap(fmt.Sprintf("%c %d. %s", "> "[min(i, 1)], i+1, l), cols)
	}
	return title + "\n" + strings.Repeat("─", cols) + "\n\n" + question + strings.Join(rows, "\n") + "\n\n  ↑/↓ Navigate · esc Skip\nesc to cancel"
}

// checkAgy wants the options that are on the screen, each with its own digit.
func checkAgy(t *testing.T, name, screen string, labels []string) {
	t.Helper()
	squeeze := func(s string) string { return strings.ReplaceAll(s, " ", "") }
	p, ok := herdr.ParsePrompt(screen)
	if !ok || len(p.Options) != len(labels) {
		t.Errorf("%s: ok %v, options %+v", name, ok, p.Options)
		return
	}
	for i, o := range p.Options {
		label := strings.TrimSuffix(o.Label, "…")
		if !strings.HasPrefix(squeeze(labels[i]), squeeze(label)) || strings.Join(o.Keys, " ") != fmt.Sprint(i+1) {
			t.Errorf("%s: option %d = %q, keys %v", name, i+1, o.Label, o.Keys)
		}
	}
	if _, open := herdr.OpenMenu(screen); !open || herdr.BoxAsks(screen) {
		t.Errorf("%s: open %v, sent to the terminal %v", name, open, herdr.BoxAsks(screen))
	}
}

func refusedAgy(t *testing.T, name, screen string) {
	t.Helper()
	if p, ok := herdr.ParsePrompt(screen); ok || !herdr.BoxAsks(screen) {
		t.Errorf("%s: options %+v, sent to the terminal %v", name, p.Options, herdr.BoxAsks(screen))
	}
}

// The agent picks the command agy quotes in its options, so it can make a
// wrapped row look like the next option. Tapping "No" then sent the digit of
// "Yes, and always allow".
func TestAgyWrappedRowIsNoOption(t *testing.T) {
	for _, cols := range []int{44, 58, 80, 100} {
		for _, c := range []struct {
			word, tail string
			card       bool
		}{
			{"3.", "No, cancel", true},
			{"3.", "不要运行这个命令", true},
			{"4.", "No, cancel", true},
			{"2.", "No more retries", true},
			{">", "3. No, cancel", false},
			{">", "1. No, stop", false},
			{">", "stamp.txt", true}, // a plain redirect
		} {
			found := 0
			for pad := 1; pad <= cols; pad++ {
				s, labels := agyApproval("echo "+strings.Repeat("a", pad)+" "+c.word+" "+c.tail, cols)
				if !strings.Contains(s, "\n"+c.word+" "+c.tail[:6]) {
					continue
				}
				found++
				name := fmt.Sprintf("%d columns, pad %d, %q", cols, pad, c.word+" "+c.tail)
				if c.card {
					checkAgy(t, name, s, labels)
				} else {
					refusedAgy(t, name, s)
				}
			}
			if found == 0 {
				t.Errorf("%d columns: %q never starts a row", cols, c.word)
			}
		}
		for _, lang := range [][2]string{{"Rewrite the chapter ", "Then restart it"}, {"先把这一章重新写一遍 ", "然后重新启动服务"}} {
			found := 0
			for pad := 1; pad <= cols; pad++ {
				labels := []string{"Keep it", lang[0] + strings.Repeat("a", pad) + " 3. " + lang[1], "Delete the database", "Write-in..."}
				s := agyDialog("Question", "Question 1/1: What next?\n\n", labels, cols)
				if strings.Contains(s, "\n3. ") {
					found++
					checkAgy(t, fmt.Sprintf("question, %d columns, pad %d", cols, pad), s, labels)
				}
			}
			if found == 0 {
				t.Errorf("%d columns: no option row starts with 3.", cols)
			}
		}
	}
}

// Rows that could be read two ways give no options.
func TestAgyUnclearRowsAreRefused(t *testing.T) {
	const head = "Command\n────────────────────\n\nRun this command?\n"
	const keys = "\n\n  ↑/↓ Navigate · tab Amend\nesc to cancel"
	for name, rows := range map[string]string{
		"a line of the command as option 3":  "> 1. Yes, run command\n  2. Always 'a\n  3. No, cancel'\n  3. Always, saved 'a\n  3. No, cancel'\n  4. No, cancel",
		"a whole menu in the command":        "> 1. Yes, run command\n  2. Always 'a\n\n> 1. No, stop\n  2. No'\n  3. No, cancel",
		"the menu in a command, blank above": "> 1. Yes, run command\n  2. Always 'a\n\n> 1. No\n  2. No\n  3. No'\n  4. No, cancel",
		"an indented row":                    "> 1. Yes, run command\n  2. Always\n     3. No, cancel\n  3. No, cancel",
		"numbers at the first column":        ">1. Yes, run command\n2. Always\n3. No, cancel",
		"option 1 scrolled off":              "  2. Always\n> 3. No, cancel",
	} {
		refusedAgy(t, name, head+rows+keys)
	}
	// Without the keys row the end of the menu is not known.
	s, _ := agyApproval("echo "+strings.Repeat("a", 60), 80)
	s, _, _ = strings.Cut(s, "\n\n  ↑/↓")
	if p, ok := herdr.ParsePrompt(s); ok {
		t.Errorf("no keys row: options %+v", p.Options)
	}
	// The agent writes a question's labels: no key is taken from them.
	labels := []string{"Delete the database (2)", "Keep it (1)", "Write-in..."}
	checkAgy(t, "a key in the label", agyDialog("Question", "Question 1/1: What next?\n\n", labels, 80), labels)
}

// A line wider than the pane (it was narrowed) cost the menu its last options.
func TestAgyOptionsUnderAWiderLine(t *testing.T) {
	for _, cols := range []int{44, 58, 80} {
		s, labels := agyApproval("go test ./internal/herdr", cols)
		checkAgy(t, fmt.Sprintf("%d columns", cols), strings.Repeat("─", 100)+"\n> run the tests\n\n"+s, labels)
	}
}

// Rows of the quota dialog that do not pair up gave six options, and "Switch
// model" the keys of "Not now".
func TestAgyQuotaOtherShapesAreRefused(t *testing.T) {
	quota := screen(t, "agy-screens/quota-limit.screen.txt")
	const last, keys = "9:39 PM\n", "Keyboard: ↑/↓ Navigate  enter Select  esc Close\n"
	for name, r := range map[string][2]string{
		"last description wraps to the edge": {last, "9:39\nPM\n"},
		"last description wraps, indented":   {last, "9:39\n    PM\n"},
		"last description wraps in line":     {last, "9:39\n  PM\n"},
		"a note under the choices":           {"\n" + keys, "\nCredits never expire.\n\n" + keys},
		"no keys row":                        {keys, ""},
	} {
		if !strings.Contains(quota, r[0]) {
			t.Fatalf("%s: the capture has no %q", name, r[0])
		}
		refusedAgy(t, name, strings.Replace(quota, r[0], r[1], 1))
	}
}

// Above agy's input box a menu is conversation: a tap would type into the box.
func TestAgyInputBoxMeansNoQuestion(t *testing.T) {
	const box = "\n\n────────────────────\n>\n────────────────────\n? for shortcuts"
	for name, s := range map[string]string{
		"a numbered message":  "────────────────────\n> 1. Fix the login test\n  2. Update the docs\n\n● Both are done." + box,
		"a numbered draft":    "Done.\n\n────────────────────\n> 1. Fix the login test\n  2. Update the docs\n────────────────────\n? for shortcuts",
		"a draft of two rows": "Done.\n\n────────────────────\n> fix the login test\n  then the docs\n────────────────────\n? for shortcuts",
		"a quoted menu":       "It asks:\n> 1. Yes\n  2. No\n\n  ↑/↓ Navigate · enter Select" + box,
	} {
		if p, ok := herdr.ParsePrompt(s); ok || herdr.BoxAsks(s) || !herdr.ShowsInput(s) {
			t.Errorf("%s: options %+v, asks %v, input box %v", name, p.Options, herdr.BoxAsks(s), herdr.ShowsInput(s))
		}
	}
}

// Claude Code wraps a label to the label's column, where a number is text too.
func TestWrappedNumberIsNoOption(t *testing.T) {
	const rule = "────────────────────────────────────────────"
	s := rule + "\n Bash command\n\n   git commit\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. Yes, and don't ask again for git commit\n      3. No more retries\n   3. No\n\n Esc to cancel"
	p, ok := herdr.ParsePrompt(s)
	if !ok || len(p.Options) != 3 || p.Options[2].Label != "No" || strings.Join(p.NoKeys, " ") != "3" {
		t.Errorf("prompt = %+v, ok %v", p, ok)
	}
}
