package herdr_test

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Claude Code 2.1.358's question with several answers was read as a single
// choice of "[ ] Cheese", …: a tap ticked a box and nothing went on.
func TestTicksAreReadAtEveryCursor(t *testing.T) {
	for name, want := range map[string]struct {
		cursor int
		ticked string
	}{
		"toppings":          {0, ""},
		"toppings-ticked":   {0, "Cheese Ham"},
		"toppings-text-row": {3, ""},
		"toppings-next":     {4, ""},
	} {
		p, ok := herdr.Screens("claude").ParsePrompt(screen(t, "claude-2.1.358-ask-"+name+".screen.txt"))
		var labels, ticked []string
		for _, o := range p.Answers() {
			labels = append(labels, o.Label)
			if o.Ticked {
				ticked = append(ticked, o.Label)
			}
		}
		if !ok || p.Question != "Which toppings?" || p.Button != "Next" || p.Default != want.cursor || strings.Join(labels, " ") != "Cheese Ham Olives" ||
			strings.Join(ticked, " ") != want.ticked || p.Options[1].Description != "Add ham" || p.YesKeys != nil {
			t.Errorf("%s: %v %+v", name, ok, p)
		}
	}
}

// Anything unexpected is for the terminal, never a single choice.
func TestTicksNotAsExpectedAreForTheTerminal(t *testing.T) {
	shot := screen(t, "claude-2.1.358-ask-toppings.screen.txt")
	for name, edit := range map[string][2]string{
		"another word":   {"       Next\n", "       Done\n"},
		"no last row":    {"       Next\n", ""},
		"text typed":     {"[ ] Type something else", "[✔] Anchovies"},
		"another glyph":  {"[ ] Ham", "[~] Ham"},
		"two cursors":    {"    2. [", "  ❯ 2. ["},
		"no cursor here": {"  ❯ 1. [ ] Cheese", "    1. [ ] Ch❯ese"},
	} {
		s := strings.Replace(shot, edit[0], edit[1], 1)
		if p, ok := herdr.Screens("claude").ParsePrompt(s); ok || !herdr.Screens("claude").BoxAsks(s) || s == shot {
			t.Errorf("%s: read as %+v", name, p)
		}
	}
	// The form of one question ends in the other word.
	if p, _ := herdr.Screens("claude").ParsePrompt(strings.Replace(shot, "       Next\n", "       Submit\n", 1)); p.Button != "Submit" {
		t.Errorf("one question: %+v", p)
	}
	// A list in a message, above the input line, asks nothing.
	quoted := strings.TrimRight(shot, "\n") + "\n" + strings.Repeat("─", 120) + "\n❯ \n" + strings.Repeat("─", 120) + "\n"
	if _, ok := herdr.Screens("claude").OpenMenu(quoted); ok || herdr.Screens("claude").BoxAsks(quoted) {
		t.Error("a quoted question is open")
	}
}

// A single choice of the same form is read as before, and its "Type something
// else" is no choice, as "Type something." never was: a tap on it waits for text.
func TestFormSingleChoiceOffersNoFreeText(t *testing.T) {
	p, ok := herdr.Screens("claude").ParsePrompt(screen(t, "claude-2.1.358-ask-colour.screen.txt"))
	if got := p.Answers(); !ok || p.Button != "" || p.Question != "Which colour?" || len(got) != 3 || got[2].Label != "Blue" || got[2].Keys[0] != "3" {
		t.Errorf("%v %+v", ok, p)
	}
}

// The last page used to ask "Size: Small".
func TestReviewPageNamesEveryAnswer(t *testing.T) {
	p, ok := herdr.Screens("claude").ParsePrompt(screen(t, "claude-2.1.358-ask-review.screen.txt"))
	if got := p.Summary("auth"); !ok || got != "auth is asking to submit these answers: Colour: Red; Toppings: Cheese, Ham; Size: Small." || p.Options[0].Keys[0] != "1" {
		t.Errorf("%v %q %+v", ok, got, p)
	}
}
