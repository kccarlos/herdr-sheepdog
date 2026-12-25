package herdr

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// agyRun and agyCreate are the questions under agy's command and new file.
const (
	agyRun    = "Run this command?"
	agyCreate = "Allow creation of this file?"
)

// lastRow is the last row of lines with text, trimmed.
func lastRow(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if row := strings.TrimSpace(lines[i]); row != "" {
			return row
		}
	}
	return ""
}

// agyRow is the row that opens the text of a dialog, "Command", a rule, an
// empty line and "Requesting permission for:", or -1. The agent chooses what
// stands below it and in the options, so -1 too when the row is on the screen
// more than once.
func agyRow(all []string, heading string, re *regexp.Regexp) int {
	at := -1
	for i, line := range all {
		if !re.MatchString(line) {
			continue
		}
		if at >= 0 || i < 3 || strings.TrimSpace(all[i-1]) != "" || !isRuleLine(all[i-2]) || strings.TrimRight(all[i-3], " ") != heading {
			return -1
		}
		at = i
	}
	return at
}

// readAgy reads what agy asks, above its options at row first of the screen.
// A command that is not whole is Unread. ok is false for a question that
// cannot be read whole: half of one can say the opposite.
func (p *Prompt) readAgy(all []string, first int) (ok bool) {
	p.Question, p.Command, p.Reason = lastRow(all[:first]), "", ""
	switch at := agyRow(all, "Question", reAgyQuestion); {
	case p.Question == agyRun:
		p.Command = agyCommand(all, first)
		p.Unread = p.Command == ""
	case p.Question == agyCreate:
		if p.File, p.Reason = agyNewFile(all, first); p.File != "" {
			p.Question = "Allow creation of " + p.File + "?"
			if p.Reason != "" {
				p.Question = "Allow creation of " + p.File + " (" + p.Reason + ")?"
			}
		}
	case at >= 0 && at < first:
		p.Question = ""
		for _, line := range all[at:first] {
			if row := strings.TrimSpace(line); row != "" {
				p.Question = joinLines(p.Question, row)
			}
		}
	case slices.ContainsFunc(all, reAgyQuestion.MatchString), slices.Contains(all[:first], "Question"):
		return false
	}
	return true
}

// agyCommand is the command agy asks to run, in the rows it is drawn in: its
// lines three columns in, a wrapped one back at the first. "" when it is not
// whole on the screen; agy itself hides the end of one of many lines.
func agyCommand(all []string, first int) string {
	at := agyRow(all, "Command", reAgyRequest)
	if at < 0 || at >= first {
		return ""
	}
	var rows []string
	for _, line := range all[at+1 : first] {
		if reAgyHidden.MatchString(line) {
			return ""
		}
		rows = append(rows, strings.TrimRight(strings.TrimPrefix(line, "   "), " "))
	}
	command, _ := strings.CutSuffix(strings.TrimSpace(strings.Join(rows, "\n")), agyRun)
	return strings.TrimSpace(command)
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
	// reAgyRequest and reAgyQuestion open the command and the question,
	// reAgyHidden stands for the lines of a command that agy leaves out.
	reAgyRequest  = regexp.MustCompile(`^Requesting permission for:\s*$`)
	reAgyQuestion = regexp.MustCompile(`^Question \d+/\d+:`)
	reAgyHidden   = regexp.MustCompile(`^\s*⋯`)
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

// agyLive reports whether a question of agy's is open, its keys row under it.
func (k Screens) agyLive(lines []string) bool { return k.reads("agy") && agyKeysRow(lines) >= 0 }

// agyAsks reports a question of agy's, without that row, that has to be answered
// in its terminal: a dialog of its own that ParsePrompt gives no options for,
// or a subagent's approval, a ┃ panel that stands right on the input box.
func (k Screens) agyAsks(screen string, lines []string) bool {
	if agyDialog(lines) {
		_, read := k.ParsePrompt(screen)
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

// agyNewFile reads the file agy asks to create, the row under the "Create file"
// heading, its rule and an empty line, and the reason, the last row over the
// question. The file's own text stands between them behind line numbers. The
// row ends in the count of added lines ("+1"); without it, or in a row as wide
// as the pane, the path is cut and then ends in "…". Both are "" when the
// heading is off the screen or there more than once.
func agyNewFile(all []string, first int) (file, reason string) {
	at, cols := -1, 0
	for i, line := range all {
		if strings.TrimRight(line, " ") != "Create file" {
			continue
		}
		if at >= 0 || i+3 >= first || !isRuleLine(all[i+1]) {
			return "", ""
		}
		at, cols = i+2, displayWidth(strings.TrimRight(all[i+1], " "))
	}
	if at < 0 {
		return "", ""
	}
	for at < first && strings.TrimSpace(all[at]) == "" {
		at++
	}
	body := strings.TrimSuffix(strings.TrimSpace(strings.Join(all[at:first], "\n")), agyCreate)
	if m := reReason.FindStringSubmatch(lastRow(strings.Split(body, "\n"))); m != nil {
		reason = m[1]
	}
	file = strings.TrimSpace(all[at])
	if whole := reAgyAdded.ReplaceAllString(file, ""); whole != file && displayWidth(strings.TrimRight(all[at], " ")) < cols-1 { // a wide character can leave one cell
		return whole, reason
	}
	return strings.TrimRight(file, " +") + "…", reason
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
