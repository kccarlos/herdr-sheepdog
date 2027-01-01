package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// The user's own words as the answer to a question of Claude Code
// (state.PendingAction.OwnWords), typed on one of their own screens. No tool of
// the voice, the orchestrator or an assistant comes here.

// maxOwnAnswer is how long an answer typed into a question may be: Claude Code
// shows a longer paste as "[Pasted text]", which cannot be checked.
const maxOwnAnswer = 800

// TextTyper is a Herdr that can type text without Enter.
type TextTyper interface {
	// CanType says whether TypeText works for the pane.
	CanType(paneID string) bool
	TypeText(ctx context.Context, paneID, text string) error
}

var _ TextTyper = (*herdr.Client)(nil)

// ownWords is how prompt, on paneID, takes the user's own words here.
func (s *Supervisor) ownWords(paneID string, prompt herdr.Prompt) string {
	if row, ok := s.store.Get(paneID); !ok || row.Kind != "claude" || row.Labels["sheepdog.project"] != "" {
		return "" // only Claude Code, and nothing types into a factory coordinator's terminal
	}
	way := prompt.OwnWords()
	if t, ok := s.herdr.(TextTyper); way == herdr.OwnAnswer && (!ok || !t.CanType(paneID)) {
		return ""
	}
	return string(way)
}

// AnswerWords answers the open question id with the user's own words. Whatever
// it refuses, it types nothing more; the result's Spoken then says what to do.
func (s *Supervisor) AnswerWords(ctx context.Context, id, text string) (voice.ToolResult, error) {
	s.mu.Lock()
	p, _, has := s.questionByID(id)
	s.mu.Unlock()
	if !has {
		return voice.ToolResult{}, ErrPendingGone
	}
	refuse := func(why string) (voice.ToolResult, error) {
		return voice.ToolResult{Spoken: why}, fmt.Errorf("%w: %s", ErrNotSent, why)
	}
	text = strings.TrimSpace(text)
	switch {
	case p.OwnWords == "":
		return refuse("This question takes no words of your own here. Answer it in the terminal.")
	case text == "":
		return refuse("Write something first.")
	case s.typingShut != nil && s.typingShut(p.PaneID):
		return refuse("The shell is off on this computer, so nothing was typed.")
	case p.OwnWords == string(herdr.OwnDecline):
		return s.declineWith(ctx, p, text)
	}
	// On one line: no line break can send it early.
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > maxOwnAnswer {
		return refuse(fmt.Sprintf("That is over %d characters. Make it shorter, or answer in the terminal.", maxOwnAnswer))
	}
	if strings.ContainsFunc(text, unicode.IsControl) {
		return refuse("There is a character in it that cannot be typed. Nothing was sent.")
	}
	return s.answerTap(ctx, id, nil, false, text)
}

// declineWith presses No, and nothing else, on p. Claude Code then stops its
// turn, and the words are its next message: they are held first, so that they
// cannot get lost, and go as any held message does, never into a question.
func (s *Supervisor) declineWith(ctx context.Context, p state.PendingAction, text string) (voice.ToolResult, error) {
	no := slices.IndexFunc(p.Options, func(o state.Option) bool { return herdr.IsPlainNo(o.Label) })
	var why string
	if no < 0 {
		why = "This question has no plain No. Answer it in the terminal."
	} else if strings.HasPrefix(text, "!") || isSlashCommand(text) {
		why = "Claude Code runs what starts with ! or / as a command. Start with a word."
	}
	if why != "" {
		return voice.ToolResult{Spoken: why}, fmt.Errorf("%w: %s", ErrNotSent, why)
	}
	held, err := s.hold(p.PaneID, text, true)
	if err != nil {
		return voice.ToolResult{Spoken: "Not sent. " + err.Error()}, fmt.Errorf("%w: %w", ErrNotSent, err)
	}
	res, err := s.answerTap(ctx, p.ID, []int{p.Num(no)}, false, "")
	if err != nil {
		_, takeErr := s.TakeHeld(p.PaneID, held)
		return res, errors.Join(err, takeErr)
	}
	s.mu.Lock()
	zh := s.ceoChineseLocked()
	s.mu.Unlock()
	res.Spoken = pickLang(zh, strings.TrimSpace(res.Spoken)+" Your words are its next message.", strings.TrimSpace(res.Spoken)+"你的话会作为下一条消息发给它。")
	return res, nil
}

// typeAnswer types p.PayloadText on the row of p that takes text, and sends it.
// Each step goes out only after the screen shows that the one before it did what
// it should. Caller holds s.paneSend(p.PaneID), not s.mu.
func (s *Supervisor) typeAnswer(ctx context.Context, p state.PendingAction) error {
	t, ok := s.herdr.(TextTyper)
	row := len(p.Options) - 1
	if !ok || row < 0 || !p.Options[row].Meta {
		return errTicks
	}
	now, same, _, err := s.lookAnswer(ctx, p)
	if err != nil {
		return err
	}
	if !same || now.Default < 0 {
		return errTicks
	}
	if down := row - now.Default; down > 0 {
		if err := s.herdr.SendKeys(ctx, p.PaneID, slices.Repeat([]string{"down"}, down)...); err != nil {
			return err
		}
	}
	// Digits and letters choose options while the row is not open.
	if now, err = s.waitAnswer(ctx, p, func(now herdr.Prompt, same bool, _ string) bool { return same && now.Typing }); err != nil {
		return err
	}
	if err := t.TypeText(ctx, p.PaneID, p.PayloadText); err != nil {
		return err
	}
	typed := func(screen string) bool { return now.ShowsTyped(screen, row+1, p.PayloadText) }
	if _, err := s.waitAnswer(ctx, p, func(_ herdr.Prompt, _ bool, screen string) bool { return typed(screen) }); err != nil {
		return err
	}
	if err := s.herdr.SendKeys(ctx, p.PaneID, "enter"); err != nil {
		return err
	}
	_, err = s.waitAnswer(ctx, p, func(_ herdr.Prompt, same bool, screen string) bool { return !same && !typed(screen) })
	return err
}
