package herdr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
)

// What a prompt shows of a change to a file (Prompt.Edit). Recorded from Claude
// Code 2.1.354 (testdata/herdr/claude-2.1.354-edit, -write):
//
//	──────────────
//	 Edit file
//	 prices.txt
//
//	╌╌╌╌╌╌╌╌╌╌╌╌╌╌
//	 1 -apple 2
//	 1 +apple 3
//	 2  pear 4
//	╌╌╌╌╌╌╌╌╌╌╌╌╌╌
//
//	 Do you want to make this edit to prices.txt?
//
// A new file ("Create file") has its lines without a sign. agy's and Codex's
// questions are known as edits, and not read: agy draws no rule under the change,
// cuts a long path and offers the "full diff", and there is no record of Codex's.
// So what they ask is unknown, never half a change.

var (
	reEditAsk = regexp.MustCompile(`^Do you want to (make this edit to|create|overwrite) (.+)\?$`)
	// reEditRow is a numbered row of the box. A row without a number goes on
	// with the one above.
	reEditRow = regexp.MustCompile(`^( *\d+)(?: (.*))?$`)
)

const (
	agyEdit   = "Accept this file edit?"
	codexEdit = "Would you like to make the following edits?"
	// editMode is in the second answer to every edit of Claude Code.
	editMode = "accept edits (auto-approve file edits"
)

// editAsk is what the prompt p, whose text above its options is lines, shows of a
// change; nil when it is about none.
func (k Screens) editAsk(p Prompt, lines []string) *edit.Ask {
	if k.reads("agy") && p.Question == agyEdit || k.reads("codex") && p.Question == codexEdit {
		return &edit.Ask{}
	}
	if !k.reads("claude") {
		return nil
	}
	end := closingRule(lines)
	m := reEditAsk.FindStringSubmatch(joinBlock(lines[end+1:], " "))
	if end < 0 {
		m = reEditAsk.FindStringSubmatch(p.Question)
	}
	if m == nil {
		if slices.ContainsFunc(p.Options, func(o Option) bool { return strings.Contains(o.Label, editMode) }) {
			return &edit.Ask{}
		}
		return nil
	}
	ask := &edit.Ask{File: m[2], New: m[1] == "create"}
	if end < 0 {
		return ask
	}
	top := end - 1
	for top >= 0 && !dashed(lines[top]) && !isRuleLine(lines[top]) {
		top--
	}
	rows := lines[top+1 : end]
	ask.Whole = top >= 0 && dashed(lines[top]) && len(rows) > 0
	if ask.Whole {
		head := top - 1
		for head >= 0 && !isRuleLine(lines[head]) {
			head--
		}
		about := strings.Split(joinBlock(lines[head+1:top], "\n"), "\n")
		if len(about) == 2 && head >= 0 {
			ask.Path = about[1]
		}
		ask.Whole = ask.Path != ""
	}
	column := 0 // where the numbers end; text that wraps starts further right
	for _, line := range rows {
		if m := reEditRow.FindStringSubmatch(strings.TrimRight(line, " ")); m != nil && (column == 0 || len(m[1]) < column) {
			column = len(m[1])
		}
	}
	for _, line := range rows {
		m := reEditRow.FindStringSubmatch(strings.TrimRight(line, " "))
		if m == nil || len(m[1]) != column {
			ask.Whole = false // it wraps, or has a row of another kind
			if n := len(ask.Rows); n > 0 {
				ask.Rows[n-1].Text += strings.TrimSpace(line)
			}
			continue
		}
		row := edit.Row{Sign: '+', Text: m[2]}
		row.N, _ = strconv.Atoi(strings.TrimSpace(m[1]))
		if !ask.New {
			if row.Sign = ' '; m[2] != "" {
				row.Sign, row.Text = m[2][0], m[2][1:]
			}
			if row.Sign != '+' && row.Sign != '-' && row.Sign != ' ' {
				return &edit.Ask{File: ask.File} // not the box that was recorded
			}
		}
		ask.Rows = append(ask.Rows, row)
	}
	return ask
}
