package herdr

import (
	"path"
	"regexp"
	"slices"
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
)

// agyTitle is the row of the title over the menu that starts at first, a few
// rows up, or -1.
func agyTitle(lines []string, first int) int {
	for i := first - 1; i >= max(0, first-4); i-- {
		if reAgyTitle.MatchString(lines[i]) {
			return i
		}
	}
	return -1
}

// agyTicks reports whether opts, the options at the end of lines, are agy's
// boxes to tick. A digit ticks one and does not submit (1.6.4), so no option
// is an answer.
func agyTicks(lines []string, opts []Option) bool {
	return slices.ContainsFunc(opts, func(o Option) bool { return reAgyTick.MatchString(o.Label) }) &&
		endsWith(lines, reAgyKeys)
}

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
// boxes to tick, a dialog of its own that findCursorMenu does not know, or a
// subagent's approval, a ┃ panel that stands right on the input box.
func agyAsks(lines []string) bool {
	opts, _, _, _ := findOptions(lines)
	if agyTicks(lines, opts) {
		return true
	}
	if _, _, _, known := findCursorMenu(lines); !known && endsWith(lines, reAgyKeyboard) {
		return true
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

// ShowsInput reports whether agy's input box, a marked line between two rules,
// is on the screen, whatever stands below it. A message the user sent has a
// rule above it only.
func ShowsInput(screen string) bool {
	lines := tailLines(strings.TrimRight(screen, " \t\r\n"), promptTailLines)
	for i := 1; i < len(lines); i++ {
		if !isRuleLine(lines[i-1]) || !reInputLine.MatchString(lines[i]) {
			continue
		}
		for _, line := range lines[i+1:] {
			if isRuleLine(line) {
				return true
			}
			if strings.TrimSpace(line) == "" {
				break
			}
		}
	}
	return false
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
