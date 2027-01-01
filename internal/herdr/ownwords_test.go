package herdr_test

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Own words are offered only where they have a safe way: never on "No, exit",
// or beside boxes to tick.
func TestOwnWordsByScreen(t *testing.T) {
	for file, want := range map[string]herdr.OwnWords{
		"claude-askuserquestion":      herdr.OwnAnswer, // its "No, decline" is an answer
		"claude-askuserquestion-zh":   herdr.OwnAnswer,
		"claude-2.1.358-ask-colour":   herdr.OwnAnswer,
		"claude-2.1.358-ask-size":     herdr.OwnAnswer,
		"claude-2.1.358-ask-toppings": "",
		"claude-2.1.358-ask-review":   "",
		"claude-permission-prompt":    herdr.OwnDecline,
		"claude-2.1.354-bash":         herdr.OwnDecline,
		"claude-2.1.354-fetch":        herdr.OwnDecline,
		"claude-2.1.354-mcp-44col":    herdr.OwnDecline,
		"claude-trust-dialog":         "",
		"claude-2.1.357-trust-dialog": "",
		"claude-result-then-prompt":   "",
	} {
		shot := screen(t, file+".screen.txt")
		if p, ok := herdr.Screens("claude").ParsePrompt(shot); !ok || p.OwnWords() != want || p.Typing {
			t.Errorf("%s: %v, own words %q, want %q, typing %v", file, ok, p.OwnWords(), want, p.Typing)
		}
	}
}

// Words that stand on the text row are no choice: a tap on them typed a digit.
// The line of keys may wrap.
func TestTypedWordsAreNoOption(t *testing.T) {
	shot := strings.NewReplacer("  ❯ 1.", "    1.", "    4. Type something else", "  ❯ 4. Yes, teal",
		"enter to select · esc", "enter to select · ctrl+g to\n  edit in Vim · esc").Replace(screen(t, "claude-2.1.358-ask-colour.screen.txt"))
	p, ok := herdr.Screens("claude").ParsePrompt(shot)
	if !ok || len(p.Answers()) != 3 || p.Typing || p.OwnWords() != herdr.OwnAnswer {
		t.Errorf("%v %+v", ok, p)
	}
	if !p.ShowsTyped(shot, 4, "Yes, teal") || p.ShowsTyped(shot, 4, "Yes, teal and red") || p.ShowsTyped(shot, 3, "Yes, teal") {
		t.Error("the typed words are not read as they stand")
	}
}

// The text row as Claude Code 2.1.358 draws it in a narrow pane: open and empty,
// and with an answer that wraps. Both were recorded from a real session.
func TestTextRowAsRecorded(t *testing.T) {
	const words = "Orange because it matches the rest of the page and my friends like it"
	open := screen(t, "claude-2.1.358-ask-words-open-44col.screen.txt")
	typed := screen(t, "claude-2.1.358-ask-words-typed-44col.screen.txt")
	p, ok := herdr.Screens("claude").ParsePrompt(open)
	if !ok || !p.Typing || p.Default != 3 || len(p.Answers()) != 3 || p.OwnWords() != herdr.OwnAnswer {
		t.Fatalf("open: %v %+v", ok, p)
	}
	if p.ShowsTyped(open, 4, words) || !p.ShowsTyped(typed, 4, words) {
		t.Error("the typed answer is not told from the empty row")
	}
	if p, ok = herdr.Screens("claude").ParsePrompt(typed); !ok || p.Typing || len(p.Answers()) != 3 {
		t.Errorf("typed: %v %+v", ok, p)
	}
}
