package herdr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// reTickRow is an option row of a question with several answers.
	reTickRow = regexp.MustCompile(`^\s*[›❯]?\s*\d+\.\s+\[.\]\s`)
	// reTickGo is the row under the options that goes on.
	reTickGo = regexp.MustCompile(`^\s*([›❯])?\s+(Next|Submit)\s*$`)
	// reReviewTabs is the form's row of tabs, which ends in its review page.
	reReviewTabs = regexp.MustCompile(`^\s.*\sSubmit\s*$`)
)

// parseTicks reads Claude Code's AskUserQuestion with several answers, at the
// end of the screen (from 2.1.358):
//
//	❯ 1. [✔] Cheese
//	         Add cheese
//	  2. [ ] Ham
//	         Add ham
//	  3. [ ] Type something else
//	     Next
//
// A digit ticks or unticks its box and leaves the cursor where it is, but on
// the "Type something else" row it is typed as text, and on the last row it does
// nothing. Enter on the last row goes on. live says that such a question is
// open; p has Options only when every row is as expected, and then Button too.
// The cursor on the last row is Default == len(Options).
func parseTicks(lines []string) (p Prompt, live bool) {
	first, last := -1, -1
	for i := len(lines) - 1; i >= 0 && first < 0; i-- {
		tick := reTickRow.MatchString(lines[i])
		if tick && last < 0 {
			last = i
		}
		if m := reOption.FindStringSubmatch(lines[i]); m != nil && m[2] == "1" {
			if !tick {
				return Prompt{}, false // the last question on the screen has no boxes
			}
			first = i
		}
	}
	marked := func(line string) bool { return strings.ContainsAny(line, "›❯") }
	if first < 0 || slices.ContainsFunc(lines[last+1:], reInputLine.MatchString) || !slices.ContainsFunc(lines[first:], marked) {
		return Prompt{}, false // text above an input line
	}
	end := last + 1
	if end >= len(lines) {
		return Prompt{}, true
	}
	button := reTickGo.FindStringSubmatch(lines[end])
	opts, cursor, cursors, n := parseOptions(lines[first:end], screenCols(lines))
	if button == nil || n != end-first || len(opts) < 2 || len(opts) > 9 {
		return Prompt{}, true
	}
	if button[1] != "" {
		cursor, cursors = len(opts), cursors+1
	}
	below := slices.DeleteFunc(slices.Clone(lines[end+1:]), func(l string) bool { return strings.TrimSpace(l) == "" })
	if cursors != 1 || len(below) > cursorMenuTrailer {
		return Prompt{}, true
	}
	for i, o := range opts {
		box, label, ok := strings.Cut(o.Label, "] ")
		if !ok || box != "[ " && box != "[✔" {
			return Prompt{}, true
		}
		opts[i] = recommended(Option{Number: i + 1, Label: strings.TrimSpace(label), Keys: []string{strconv.Itoa(i + 1)}, Description: o.Description, Ticked: box == "[✔"})
		opts[i].Meta = isMetaOption(opts[i].Label)
	}
	// Only the last option takes text, and nothing is typed in it yet.
	free := len(opts) - 1
	if slices.IndexFunc(opts, func(o Option) bool { return o.Meta }) != free || opts[free].Ticked || opts[free].Description != "" {
		return Prompt{}, true
	}
	p = Prompt{Options: opts, Default: cursor, Button: button[2]}
	p.Question, _, _ = above(lines[:first])
	return p, true
}

// reviewAsks opens the question of the form's last page; the answers follow.
const reviewAsks = "to submit these answers"

// reviewQuestion is the question of the last page of Claude Code's form, whose
// options are "Submit answers" and "Cancel", with the answers that stand between
// its row of tabs and the options; "" on any other screen. Without the row of
// tabs, which a narrow pane may wrap, it names no answers.
func reviewQuestion(lines []string, opts []Option) string {
	if len(opts) != 2 || opts[0].Label != "Submit answers" || opts[1].Label != "Cancel" {
		return ""
	}
	var answers []string
	for i := len(lines) - 1; i > 0; i-- {
		if reReviewTabs.MatchString(lines[i]) && strings.Contains(lines[i-1], "──") {
			slices.Reverse(answers)
			return reviewAsks + ": " + strings.Join(answers, "; ")
		}
		if t := strings.Join(strings.Fields(lines[i]), " "); t != "" {
			answers = append(answers, t)
		}
	}
	return reviewAsks
}
