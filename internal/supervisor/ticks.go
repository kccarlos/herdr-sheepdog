package supervisor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// A question with several answers (state.PendingAction.Button: Claude Code's
// AskUserQuestion). Its answer is the set of options that are to have a tick, as
// their digits; a yes, a no or a single option's keys mean nothing here. Each key
// goes out only after the screen shows what the one before it did.

// errTicks stops an answer whose screen is not as expected: what is ticked by
// then stays ticked, and the question stays open.
var errTicks = errors.New("the question on the screen is not as expected")

const (
	// tickWaitDefault is how long a key may take to show on the screen, and
	// tickLook how often to look.
	tickWaitDefault = 2 * time.Second
	tickLook        = 50 * time.Millisecond
)

// picks reports whether keys are the digits of p's own options, each once.
func picks(p state.PendingAction, keys []string) bool {
	for i, k := range keys {
		if slices.Contains(keys[:i], k) || !slices.ContainsFunc(answerOptions(p), func(o state.Option) bool { return slices.Equal(o.Keys, []string{k}) }) {
			return false
		}
	}
	return len(keys) > 0
}

// picked are the labels of the options that keys tick, in the screen's order.
func picked(p state.PendingAction, keys []string) []string {
	var labels []string
	for _, o := range answerOptions(p) {
		if slices.Contains(keys, strings.Join(o.Keys, " ")) {
			labels = append(labels, o.Label)
		}
	}
	return labels
}

// sendAnswer presses the answer to p. Caller holds s.paneSend(p.PaneID), not s.mu.
func (s *Supervisor) sendAnswer(ctx context.Context, p state.PendingAction, keys []string) error {
	if p.PayloadText != "" {
		return s.typeAnswer(ctx, p)
	}
	if p.Button == "" {
		return s.herdr.SendKeys(ctx, p.PaneID, keys...)
	}
	// press sends one key and waits for a screen where done says it worked.
	press := func(key string, done func(now herdr.Prompt, same bool) bool) (herdr.Prompt, error) {
		if err := s.herdr.SendKeys(ctx, p.PaneID, key); err != nil {
			return herdr.Prompt{}, err
		}
		return s.waitAnswer(ctx, p, func(now herdr.Prompt, same bool, _ string) bool { return done(now, same) })
	}
	ticks := func(now herdr.Prompt) []bool {
		var out []bool
		for _, o := range now.Options {
			out = append(out, o.Ticked)
		}
		return out
	}
	now, same, _, err := s.lookAnswer(ctx, p)
	if err != nil {
		return err
	}
	if !same {
		return errTicks
	}
	move := func(key string, to int) (err error) {
		was := ticks(now)
		now, err = press(key, func(next herdr.Prompt, same bool) bool {
			return same && next.Default == to && slices.Equal(ticks(next), was)
		})
		return err
	}
	button := len(p.Options)
	text := button - 1 // the row where a digit is typed as text
	for i, o := range p.Options[:text] {
		want := ticks(now)
		if want[i] == slices.Contains(keys, o.Keys[0]) {
			continue
		}
		for now.Default >= text {
			if err := move("up", now.Default-1); err != nil {
				return err
			}
		}
		want[i] = !want[i]
		now, err = press(o.Keys[0], func(next herdr.Prompt, same bool) bool {
			return same && next.Default < text && slices.Equal(ticks(next), want)
		})
		if err != nil {
			return err
		}
	}
	for now.Default < button {
		if err := move("down", now.Default+1); err != nil {
			return err
		}
	}
	_, err = press("enter", func(_ herdr.Prompt, same bool) bool { return !same })
	return err
}

// lookAnswer reads the screen while p is being answered: what it asks now, and
// whether that is still p's question.
func (s *Supervisor) lookAnswer(ctx context.Context, p state.PendingAction) (now herdr.Prompt, same bool, screen string, err error) {
	read, err := s.herdr.Read(ctx, p.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		return now, false, "", err
	}
	now, ok := s.parsePrompt(ctx, p.PaneID, read.Text)
	return now, ok && now.Button == p.Button && s.promptSignature(now) == pendingSignature(p), read.Text, nil
}

// waitAnswer looks until done says that the screen is as expected.
func (s *Supervisor) waitAnswer(ctx context.Context, p state.PendingAction, done func(now herdr.Prompt, same bool, screen string) bool) (herdr.Prompt, error) {
	for end := time.Now().Add(s.cfg.tickWait); ; {
		if now, same, screen, err := s.lookAnswer(ctx, p); err == nil && done(now, same, screen) {
			return now, nil
		}
		if time.Now().After(end) {
			return herdr.Prompt{}, errTicks
		}
		select {
		case <-ctx.Done():
			return herdr.Prompt{}, ctx.Err()
		case <-time.After(tickLook):
		}
	}
}

// retickLocked takes the ticks on the screen into the open question p. The
// answer names every tick it wants, so words said before stay good. Caller holds
// s.mu.
func (s *Supervisor) retickLocked(p state.PendingAction, now herdr.Prompt) {
	cur, slot, has := s.questionByID(p.ID)
	same := func(a state.Option, b herdr.Option) bool { return a.Ticked == b.Ticked }
	if !has || pendingSignature(cur) != s.promptSignature(now) || slices.EqualFunc(cur.Options, now.Options, same) {
		return
	}
	cur.Options = slices.Clone(cur.Options)
	for i, o := range now.Options {
		cur.Options[i].Ticked = o.Ticked
	}
	s.updateQuestionLocked(cur, slot)
}
