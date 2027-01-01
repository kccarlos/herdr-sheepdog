package herdr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// OwnWords is how a question of Claude Code takes the user's own words.
type OwnWords string

const (
	// OwnAnswer: they are typed on the row "Type something".
	OwnAnswer OwnWords = "answer"
	// OwnDecline: its plain No, and then they are the agent's next message.
	OwnDecline OwnWords = "decline"
)

// rePlainNo is the No of a permission question, and not "No, exit" of a dialog
// that ends the agent.
var rePlainNo = regexp.MustCompile(`^No(, and tell Claude what to do differently)?$`)

// openTextRow is what the line of keys says only while the cursor's row takes
// text ("ctrl+g to edit in Vim"), without its spaces: a narrow pane wraps it.
const openTextRow = "ctrl+gtoedit"

// readTextRow sets Typing, and Meta on the row that takes text: words typed
// there are its label now, and no choice to offer.
func (p *Prompt) readTextRow(lines []string) {
	end := len(lines)
	for end > 0 && !reOption.MatchString(lines[end-1]) {
		end--
	}
	last := len(p.Options) - 1
	if p.Default == last && strings.Contains(squash(strings.Join(lines[end:], "")), openTextRow) {
		p.Typing = p.Options[last].Meta
		p.Options[last].Meta = true
	}
}

// OwnWords is how p, a question of Claude Code's, takes the user's own words; ""
// when it does not, or not in a way that is known to be safe.
func (p Prompt) OwnWords() OwnWords {
	starts := func(word string) bool {
		return slices.ContainsFunc(p.Options, func(o Option) bool { return strings.HasPrefix(o.Label, word) })
	}
	switch {
	case p.Button != "" || len(p.Options) == 0:
	case p.Options[len(p.Options)-1].Meta:
		return OwnAnswer
	case starts("Yes") && slices.ContainsFunc(p.Options, func(o Option) bool { return IsPlainNo(o.Label) }):
		return OwnDecline
	}
	return ""
}

// IsPlainNo reports whether an option's label is the No of a permission question.
func IsPlainNo(label string) bool { return rePlainNo.MatchString(label) }

// ShowsTyped reports whether the screen still asks p's question and its cursor
// stands on option number, which now reads words: all of them, however wrapped.
func (p Prompt) ShowsTyped(screen string, number int, words string) bool {
	s := squash(screen)
	at := strings.LastIndex(s, squash(p.Question))
	return at >= 0 && strings.Contains(s[at:], "❯"+strconv.Itoa(number)+"."+squash(words))
}

// squash is s without its white space.
func squash(s string) string { return strings.Join(strings.Fields(s), "") }
