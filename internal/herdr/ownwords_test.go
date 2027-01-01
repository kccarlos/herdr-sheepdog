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
