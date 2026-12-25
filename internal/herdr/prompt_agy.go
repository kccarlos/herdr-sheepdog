package herdr

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// agyCommand reads the command agy draws, indented, between "Requesting
// permission for:" and "Run this command?". The first such line below the
// box's rule is agy's own; a later one is the command's text.
func agyCommand(lines []string) string {
	start, end := -1, len(lines)-1
	for end >= 0 && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	if end < 0 || strings.TrimSpace(lines[end]) != "Run this command?" {
		return ""
	}
	for i := end - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "───") {
			if start < 0 {
				return ""
			}
			return joinBlock(lines[start+1:end], "\n")
		}
		if strings.TrimRight(lines[i], " ") == "Requesting permission for:" {
			start = i
		}
	}
	return ""
}

// agy's dialogs, as captured from 1.5.25 to 1.6.4 (testdata/herdr/agy-*).
var (
	// reAgyKeys and reAgyKeyboard are the keys row under a question and under
	// a dialog of agy's own, reAgyTitle the row that names such a dialog.
	reAgyKeys     = regexp.MustCompile(`^\s*↑/↓ Navigate\b`)
	reAgyKeyboard = regexp.MustCompile(`^Keyboard:\s`)
	reAgyTitle    = regexp.MustCompile(`^Antigravity CLI\s{2,}\S`)
	reAgyTick     = regexp.MustCompile(`^\[.\]\s`)
	reAgyApprove  = regexp.MustCompile(`^\s*┃\s+ctrl\+k approve\b`)
	reAgyAdded    = regexp.MustCompile(`\s+\+\d+$`)
	// reAgyOption is an option's first row, its number always in the third
	// column; reAgyNumber a number after any marker, wherever it stands.
	reAgyOption = regexp.MustCompile(`^([> ]) (\d+)\.(?:\s+(\S.*?))?\s*$`)
	reAgyNumber = regexp.MustCompile(`^\s*>?\s*\d+\.(?:\s|$)`)
)

// agyBelowKeys is how many rows may stand below a question's keys row, which a
// narrow pane wraps.
const agyBelowKeys = 6

// agyKeysRow is the row of the keys under an open question of agy's, or -1.
// Above an input line such a row is conversation.
func agyKeysRow(lines []string) int {
	for i, below := len(lines)-1, 0; i >= 0 && below <= agyBelowKeys; i-- {
		switch {
		case strings.TrimSpace(lines[i]) == "":
		case reAgyKeys.MatchString(lines[i]):
			return i
		case reInputLine.MatchString(lines[i]):
			return -1
		default:
			below++
		}
	}
	return -1
}

// agyOptions reads the numbered options right above agy's keys row. agy wraps a
// label back to the first column, and puts one that does not fit beside its
// number all below it. The labels quote text the agent chose, which may look
// like an option, so the rows must be exactly agy's: numbers in their column,
// counting from one without a gap or a repeat, everything else at the first
// column, one cursor. Otherwise opts is nil: no card is better than a key that
// answers something else. numbered is false when the rows have no numbers.
func agyOptions(lines []string) (opts []Option, first, cursor int, numbered bool) {
	end := agyKeysRow(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	top := end
	for top > 0 && strings.TrimSpace(lines[top-1]) != "" {
		top--
	}
	if end <= 0 || !slices.ContainsFunc(lines[top:end], reAgyNumber.MatchString) {
		return nil, 0, 0, false
	}
	first = top
	for first < end && !reAgyOption.MatchString(lines[first]) {
		first++
	}
	cursor = -1
	var labels []string
	for _, line := range lines[first:end] {
		m := reAgyOption.FindStringSubmatch(line)
		switch {
		case m != nil:
			if m[2] != strconv.Itoa(len(labels)+1) || m[1] == ">" && cursor >= 0 {
				return nil, 0, 0, true
			}
			if m[1] == ">" {
				cursor = len(labels)
			}
			labels = append(labels, m[3])
		case line[0] == ' ' || isRuleLine(line):
			return nil, 0, 0, true
		default:
			labels[len(labels)-1] = joinLines(labels[len(labels)-1], strings.TrimSpace(line))
		}
	}
	// A digit is one key, and a second cursor above means these rows may be
	// quoted. A message the user sent has its cursor under a rule.
	if len(labels) < 2 || len(labels) > 9 || cursor < 0 || slices.ContainsFunc(labels, reAgyTick.MatchString) || slices.Contains(labels, "") {
		return nil, 0, 0, true
	}
	for i, line := range lines[:first] {
		if m := reAgyOption.FindStringSubmatch(line); m != nil && m[1] == ">" && (i == 0 || !isRuleLine(lines[i-1])) {
			return nil, 0, 0, true
		}
	}
	for i, label := range labels {
		// Never a key named in the label: the agent wrote it.
		opts = append(opts, recommended(Option{Number: i + 1, Label: truncate(label, promptMaxOptionLabel), Keys: []string{strconv.Itoa(i + 1)}}))
	}
	return opts, first, cursor, true
}

// agyTitle is the row that names a dialog of agy's own, or -1. The input box
// stands above it, so a rule below it means the dialog is gone.
func agyTitle(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if reAgyTitle.MatchString(lines[i]) {
			return i
		}
		if isRuleLine(lines[i]) || strings.HasPrefix(lines[i], "›") || strings.HasPrefix(lines[i], "❯") {
			break // another agent's input line: it only quotes agy
		}
	}
	return -1
}

// agyDialog reports whether a dialog of agy's own is open.
func agyDialog(lines []string) bool { return agyTitle(lines) >= 0 || endsWith(lines, reAgyKeyboard) }

// endsWith reports whether re matches one of the last non-blank rows of lines.
func endsWith(lines []string, re *regexp.Regexp) bool {
	for i, seen := len(lines)-1, 0; i >= 0 && seen < cursorMenuTrailer; i-- {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if seen++; re.MatchString(lines[i]) {
			return true
		}
	}
	return false
}

// agyAsks reports a question of agy's that has to be answered in its terminal:
// one ParsePrompt gives no options for (boxes to tick, where a digit does not
// submit in 1.6.4, or rows that could be read two ways), or a subagent's
// approval, a ┃ panel that stands right on the input box.
func agyAsks(screen string, lines []string) bool {
	if agyKeysRow(lines) >= 0 || agyDialog(lines) {
		_, read := ParsePrompt(screen)
		return !read
	}
	for i := len(lines) - 3; i >= 0; i-- {
		if reAgyApprove.MatchString(lines[i]) {
			return isRuleLine(lines[i+1]) && reInputLine.MatchString(lines[i+2])
		}
	}
	return false
}

func isRuleLine(line string) bool {
	return strings.HasPrefix(line, "──") && reRule.MatchString(line)
}

// ShowsInput reports whether agy's input box is on the screen, whatever stands
// below it.
func ShowsInput(screen string) bool {
	return inputBox(tailLines(strings.TrimRight(screen, " \t\r\n"), promptTailLines)) >= 0
}

// inputBox is the first row of the last input box marked ">", which stands
// between two rules, or -1. A draft may have empty lines, with its text
// indented below them. A message the user sent has a rule above it only, and
// what follows its empty line starts at the first column.
func inputBox(lines []string) int {
	for i := len(lines) - 2; i > 0; i-- {
		if !isRuleLine(lines[i-1]) || !reInputLine.MatchString(lines[i]) || !strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
			continue
		}
		blank := false
		for _, line := range lines[i+1:] {
			if isRuleLine(line) {
				return i
			}
			if blank = blank || strings.TrimSpace(line) == ""; blank && strings.TrimLeft(line, " ") == line && line != "" {
				break
			}
		}
	}
	return -1
}

// agyNewFile reads the file named over "Allow creation of this file?": the
// first row under the "Create file" heading and its rule. The file's own text
// stands below it behind line numbers. The row ends in the count of added lines
// ("+1"); without it the pane cut the path, which then ends in "…". "" when
// this is another question or the heading is off the screen.
func agyNewFile(lines []string) string {
	end := len(lines) - 1
	for end >= 0 && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	if end < 0 || strings.TrimSpace(lines[end]) != "Allow creation of this file?" {
		return ""
	}
	for i := end - 1; i > 0; i-- {
		if !isRuleLine(lines[i]) {
			continue
		}
		if strings.TrimSpace(lines[i-1]) != "Create file" {
			return ""
		}
		for _, line := range lines[i+1 : end] {
			if file := strings.TrimSpace(line); file != "" {
				if whole := reAgyAdded.ReplaceAllString(file, ""); whole != file {
					return whole
				}
				return strings.TrimRight(file, " +") + "…"
			}
		}
		return ""
	}
	return ""
}

// fileSummary is SummaryIn for a file agy asks to create: its name, or none
// when the screen cuts the path, and that it is outside the workspace.
func (p Prompt) fileSummary(alias string, zh bool) string {
	name, outside := path.Base(p.File), p.Reason == "outside workspace"
	if strings.HasSuffix(p.File, "…") {
		name = ""
	}
	if zh {
		line := alias + " 请求新建文件"
		if name != "" {
			line += " " + name
		}
		if outside {
			line += "，在工作区之外"
		}
		return line + "。"
	}
	if name == "" {
		name = "a file"
	}
	if outside {
		name += ", outside its workspace"
	}
	return alias + " asks to create " + name + "."
}
