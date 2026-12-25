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
// it is shown only when it ends in exactly the rows on the screen, and only to be
// looked at: the prompt stays Unread, so a person has to tap the card. In doubt
// nothing is shown: a wrong command on the card is worse than none.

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

// reLongGap is a gap that moves the rest of a command out of a reader's sight:
// more than three empty lines, or more than 80 spaces.
var reLongGap = regexp.MustCompile(`(\n[ \t]*){5}|[ \t]{81}`)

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

// Whole is p, a Cut prompt, with its whole command. It stays Unread: the
// command comes from the transcript, not from the screen.
func (p Prompt) Whole(command string) Prompt {
	p.Command = command
	return p
}

// MayShow reports whether text, some words of a waiting tool call, could be
// what a Cut prompt shows the end of. It leaves out all that a terminal may
// draw in another way, so it says yes too often rather than too seldom.
func (p Prompt) MayShow(text string) bool {
	if !p.Cut() || strings.ContainsRune(text, '\x1b') {
		return p.Cut()
	}
	bare := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || unseen(r) {
				return -1
			}
			return r
		}, s)
	}
	return strings.HasSuffix(bare(text), bare(strings.Join(p.cut, "")))
}

// EndsCommand reports whether command ends in the rows a Cut prompt shows:
// the same characters, with a line break where the screen has one, and a row
// that goes on only where the box's edge made it wrap.
func (p Prompt) EndsCommand(command string) bool {
	rest := strings.TrimRight(command, " \n")
	if !p.Cut() || utf8.RuneCountInString(rest) > cutMaxRunes || strings.ContainsFunc(rest, unseen) || reLongGap.MatchString(rest) {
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

// unseen is a character a reader of the command would not see, or would take
// for a plain space.
func unseen(r rune) bool {
	switch r {
	case ' ', '\n', '\t':
		return false
	}
	return !unicode.IsGraphic(r) || unicode.In(r, unicode.Zs, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}
