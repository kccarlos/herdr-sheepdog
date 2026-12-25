package supervisor

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
)

// MisreadAbout is what the supervisor does not know of the computer.
type MisreadAbout struct {
	Sheepdog   string // its version and platform
	Herdr      string // herdr-tui or herdr-core, with its version
	Cols, Rows int
	Me         redact.Me
}

var reBackticks = regexp.MustCompile("`+")

// Misread is what a person pastes into an issue when Sheepdog read an agent's
// screen wrong: the screen, what Sheepdog made of it, and the versions. The
// secrets, names and addresses in it are masked. Who may see the window may ask
// for it (windowAgent). It goes to that person only: nothing of it is logged.
func (s *Supervisor) Misread(ctx context.Context, paneID string, about MisreadAbout) (string, error) {
	row, _, ok := s.windowAgent(paneID, true)
	if !ok {
		return "", ErrNoSuchAgent
	}
	read, err := s.herdr.Read(ctx, paneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		return "", err
	}
	raw := reANSI.ReplaceAllString(read.Text, "")
	if machine, _, remote := strings.Cut(paneID, "~"); remote {
		about.Me.Names = append(about.Me.Names, machine)
	}
	screen, hidden := s.cfg.Redactor.Screen(raw, about.Me)
	clean := func(text string) string {
		text, _ = s.cfg.Redactor.Screen(strings.Join(strings.Fields(text), " "), about.Me, hidden...)
		return text
	}

	var b strings.Builder
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", name, value)
		}
	}
	line("Sheepdog", about.Sheepdog)
	line("herdr", about.Herdr)
	line("Agent", strings.Trim(row.Kind+", "+string(row.State), ", "))
	if about.Cols > 0 && about.Rows > 0 {
		line("Size", fmt.Sprintf("%d columns, %d rows", about.Cols, about.Rows))
	}
	screens := herdr.Screens(row.Kind)
	prompt, asks := screens.ParsePrompt(read.Text)
	switch {
	case asks:
		line("Read as", fmt.Sprintf("a question with %d options", len(prompt.Options)))
	case screens.BoxAsks(read.Text):
		line("Read as", "a question that only the agent's terminal can answer")
	case row.State == herdr.StateBlocked || row.State != herdr.StateWorking && stopsUnread(row.Kind, read.Text):
		line("Read as", "a screen that Sheepdog cannot read")
	default:
		line("Read as", "no question")
	}
	if asks {
		line("Question", clean(prompt.Question))
		line("Tool", clean(prompt.Tool))
		line("Command", clean(prompt.Command))
		line("Folder", clean(prompt.Folder))
		line("File", clean(prompt.File))
		for _, o := range prompt.Options {
			text := clean(o.Label)
			if o.Description != "" {
				text += " (" + clean(o.Description) + ")"
			}
			line(fmt.Sprintf("Option %d", o.Number), text+", keys: "+strings.Join(o.Keys, " "))
		}
	}
	fence := "```"
	for _, run := range reBackticks.FindAllString(screen, -1) {
		if len(run) >= len(fence) {
			fence = run + "`"
		}
	}
	rows := strings.Split(screen, "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " \t")
	}
	fmt.Fprintf(&b, "\n%stext\n%s\n%s\n", fence, strings.Trim(strings.Join(rows, "\n"), "\n"), fence)
	return b.String(), nil
}
