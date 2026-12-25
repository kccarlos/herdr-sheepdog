package herdr

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// cutScreen is a real approval of 45 command lines whose first n are off the
// top of the screen, with everything above them.
func cutScreen(t *testing.T, n int) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/herdr/claude-bash-prompt-long.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), fmt.Sprintf(" │ echo step-%02d >> steps.txt\n", n))
	if !ok {
		t.Fatalf("no line %d", n)
	}
	return rest
}

// steps is that command, its first n lines writing to file.
func steps(n int, file string) string {
	var out []string
	for i := 1; i <= 45; i++ {
		to := "steps.txt"
		if i <= n {
			to = file
		}
		out = append(out, fmt.Sprintf("echo step-%02d >> %s", i, to))
	}
	return strings.Join(out, "\n")
}

// Regression: a screen that shows too little of a command, or shows something
// else too, is taken for the end of a long one.
func TestCutOnlyWithEnoughOfTheCommand(t *testing.T) {
	long := cutScreen(t, 20)
	for name, tc := range map[string]struct {
		screen string
		cut    bool
	}{
		"cut":                {long, true},
		"four rows":          {cutScreen(t, 41), false},
		"short rows":         {" │ fi\n │ done\n │ fi\n │ done\n │ fi\n" + cutScreen(t, 45), false},
		"other text above":   {"some output\n" + long, false},
		"header still there": {" Shell request\n╌╌╌╌\n" + long, false},
	} {
		p, ok := ParsePrompt(tc.screen)
		if !ok || !p.Unread || p.Command != "" || p.Cut() != tc.cut {
			t.Errorf("%s: ok=%v unread=%v command=%q cut=%v, want an unread prompt with cut=%v", name, ok, p.Unread, p.Command, p.Cut(), tc.cut)
		}
	}
	whole, err := os.ReadFile("../../testdata/herdr/claude-bash-prompt-long.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := ParsePrompt(string(whole)); p.Cut() || p.Unread {
		t.Errorf("a command wholly on the screen reads as cut: %+v", p)
	}
}

// Regression: a command that is not the one on the screen is accepted.
func TestEndsCommand(t *testing.T) {
	p, _ := ParsePrompt(cutScreen(t, 20))
	whole := steps(0, "")
	for name, tc := range map[string]struct {
		command string
		want    bool
	}{
		"the whole command":       {whole, true},
		"a last newline":          {whole + "\n", true},
		"another top":             {steps(10, "other.txt"), true}, // two that match are the caller's to refuse
		"goes on below":           {whole + "\nrm -rf build", false},
		"one letter differs":      {strings.Replace(whole, "step-30", "step-3O", 1), false},
		"lines joined":            {strings.Replace(whole, "steps.txt\necho step-30", "steps.txt echo step-30", 1), false},
		"first row inside a line": {strings.Replace(whole, "steps.txt\necho step-21", "steps.txt; echo step-21", 1), false},
		"less than the screen":    {whole[strings.Index(whole, "echo step-22"):], false},
		"a hidden escape":         {string(rune(0x1b)) + "[2K" + whole, false},
		"a hidden direction mark": {string(rune(0x202e)) + whole, false},
		"too long":                {strings.Repeat("x", cutMaxRunes) + "\n" + whole, false},
		"empty":                   {"", false},
	} {
		if got := p.EndsCommand(tc.command); got != tc.want {
			t.Errorf("%s: EndsCommand = %v, want %v", name, got, tc.want)
		}
	}
	if (Prompt{}).EndsCommand(whole) {
		t.Error("a prompt that is not cut ends a command")
	}
}

// Regression: rows that Claude Code wrapped are not joined as it broke them (the
// long rows are a real 200-column capture's), or a line break is read as a wrap.
func TestEndsCommandWrapped(t *testing.T) {
	b, err := os.ReadFile("../../testdata/herdr/claude-2.1.354-bash-wrapped.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	screen := string(b)
	from := strings.Index(screen, " │ go test")
	if from < 0 {
		t.Fatal("no command in the capture")
	}
	p, ok := ParsePrompt(" │ cd shop\n │\n │ make clean\n" + screen[from:])
	if !ok || !p.Cut() {
		t.Fatalf("ok=%v prompt=%+v, want a cut one", ok, p)
	}
	const run = "go test -race -count=1 -timeout 120s -run 'TestCheckoutTotals|TestCheckoutDiscounts|TestCheckoutShipping' ./internal/checkout ./internal/basket ./internal/catalogue ./internal/payments ./internal/shipping ./internal/warehouse ./internal/reports && rm -rf ./build/cache ./build/old-reports && echo finished"
	for command, want := range map[string]bool{
		"set -e\ncd shop\n\nmake clean\n" + run:                                                    true,
		"set -e\ncd shop\nmake clean\n" + run:                                                      false, // the empty line is missing
		"set -e\ncd shop\n\nmake clean " + run:                                                     false, // the row had room, so the screen's break is a real one
		"set -e\ncd shop\n\nmake clean\n" + strings.Replace(run, "payments ./", "payments\n./", 1): false,
		"set -e\ncd shop\n\nmake clean\n" + strings.Replace(run, "payments ./", "payments./", 1):   false,
	} {
		if got := p.EndsCommand(command); got != want {
			t.Errorf("EndsCommand(%q) = %v, want %v", command, got, want)
		}
	}

	// A word longer than the box is cut at its edge, with no space.
	word := strings.Repeat("abcdefghi/", 12)
	rows := ""
	for w := word; w != ""; {
		n := min(37, len(w))
		rows, w = rows+" │ "+w[:n]+"\n", w[n:]
	}
	p, ok = ParsePrompt(" │ ls\n" + rows + strings.Repeat("╌", 40) + "\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n")
	if !ok || !p.Cut() || !p.EndsCommand("cd x\nls\n"+word) {
		t.Errorf("a long word: ok=%v cut=%v, want the command to match", ok, p.Cut())
	}
	if p.EndsCommand("cd x\nls" + word) {
		t.Error("a word glued to the row above it matches")
	}
}
