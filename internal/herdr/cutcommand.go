package herdr

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A Claude Code command taller than the screen pushes the top of its approval
// box off it: only the command's last rows are left, so the prompt is Unread.
// The worker's transcript holds the whole command (workerlog.PendingCommand);
// it is shown only when it ends in exactly the rows on the screen. In doubt the
// prompt stays Unread: a wrong command on the card is worse than none.

const (
	// cutMinRows and cutMinText (characters without the spaces) are the least
	// that must be on the screen: "fi" and "done" end many commands.
	cutMinRows = 5
	cutMinText = 60
	// cutMaxRunes is the longest command taken from a transcript.
	cutMaxRunes = 8 << 10
	// cutWrapSlack is how far from the edge Claude Code may wrap a row.
	cutWrapSlack = 4
)

// reGutterRow is a row of a command of several rows: the gutter, one space,
// the text. A wrapped row keeps the space it wrapped at.
var reGutterRow = regexp.MustCompile(`^ │(?: (.*))?$`)

// claudeCut returns the rows of a command whose top is off the screen, and the
// box's width. lines are those above the options. Every line from the top of
// the read to the box's closing rule must be a row of the command.
func claudeCut(lines []string) (rows []string, cols int) {
	end := closingRule(lines)
	if end < 0 {
		return nil, 0
	}
	text := 0
	for _, line := range lines[:end] {
		m := reGutterRow.FindStringSubmatch(strings.TrimRight(line, " "))
		if m == nil {
			return nil, 0
		}
		rows = append(rows, m[1])
		text += utf8.RuneCountInString(strings.ReplaceAll(m[1], " ", ""))
	}
	if len(rows) < cutMinRows || text < cutMinText {
		return nil, 0
	}
	return rows, displayWidth(strings.TrimRight(lines[end], " "))
}

// Cut reports whether the screen shows only the end of the command.
func (p Prompt) Cut() bool { return len(p.cut) > 0 }

// Whole is p, a Cut prompt, with its whole command.
func (p Prompt) Whole(command string) Prompt {
	p.Command, p.Unread = command, false
	return p
}

// EndsCommand reports whether command ends in the rows a Cut prompt shows:
// the same characters, with a line break where the screen has one, and a row
// that goes on only where the box's edge made it wrap.
func (p Prompt) EndsCommand(command string) bool {
	rest := strings.TrimRight(command, " \n")
	if !p.Cut() || utf8.RuneCountInString(rest) > cutMaxRunes || strings.ContainsFunc(rest, unseen) {
		return false
	}
	for i, row := range slices.Backward(p.cut) {
		var ok bool
		if rest, ok = strings.CutSuffix(rest, row); !ok {
			return false
		}
		upper := strings.TrimRight(rest, " ") // a row's end spaces are not on the screen
		if line, isBreak := strings.CutSuffix(upper, "\n"); isBreak {
			rest = strings.TrimRight(line, " ")
			continue
		}
		if i == 0 && upper == "" {
			return rest == ""
		}
		above := upper[strings.LastIndex(upper, "\n")+1:]
		if i > 0 {
			above = p.cut[i-1]
		}
		if !p.wraps(above, rest[len(upper):]+row) {
			return false
		}
		rest = upper
	}
	return true
}

// wraps reports whether next, the text after the row above, had to go to a new
// row: its first word did not fit, or, inside a word, not one more character.
func (p Prompt) wraps(above, next string) bool {
	word := strings.TrimLeft(next, " ")
	spaces := len(next) - len(word)
	if i := strings.IndexByte(word, ' '); i >= 0 {
		word = word[:i]
	}
	if spaces == 0 {
		_, n := utf8.DecodeRuneInString(word)
		word = word[:n]
	}
	return word != "" && displayWidth(" │ "+above)+spaces+displayWidth(word) > p.cutCols-cutWrapSlack
}

// unseen is a character a reader of the command would not see.
func unseen(r rune) bool { return r != '\n' && r != '\t' && !unicode.IsGraphic(r) }
