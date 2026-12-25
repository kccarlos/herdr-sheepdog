package herdr_test

import (
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// ShowsInput decides whether agy finished: a false no says a finished agent is
// stuck, a false yes says one at a question finished.
func TestShowsInput(t *testing.T) {
	const rule = "────────────────────"
	for name, s := range map[string]string{
		"idle":                       screen(t, "agy-1.6.4-idle.screen.txt"),
		"a list":                     screen(t, "agy-screens/idle-list.screen.txt"),
		"a list, 60 cols":            screen(t, "agy-screens/idle-list-60col.screen.txt"),
		"started":                    screen(t, "agy-screens/startup-box.screen.txt"),
		"started, with hint":         screen(t, "agy-screens/startup-ready.screen.txt"),
		"a panel below":              screen(t, "agy-screens/skills-panel.screen.txt"),
		"a draft of 2 lines":         "Done.\n\n" + rule + "\n> now fix\n  the docs\n" + rule + "\n? for shortcuts",
		"a draft with an empty line": "Done.\n\n" + rule + "\n> now fix\n\n  the docs\n" + rule + "\n? for shortcuts",
	} {
		if !herdr.ShowsInput(s) {
			t.Errorf("%s: no input box", name)
		}
	}
	if herdr.ShowsInput(rule + "\n> clean up\n\n● Ran (ls)\n\nNew dialog\n" + rule + "\n\nPick one") {
		t.Error("a sent message above a dialog: an input box")
	}
	for _, name := range []string{"agy-screens/question", "agy-screens/approval", "agy-screens/trust-folder", "agy-1.6.4-multi-select", "agy-1.6.4-file-outside", "agy-1.6.4-command-wrapped"} {
		if herdr.ShowsInput(screen(t, name+".screen.txt")) {
			t.Errorf("%s: an input box", name)
		}
	}
}
