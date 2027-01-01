package supervisor

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// blocked -> blocked is a block (dev/archive/history/issues-2026-09-18.md, dev/reference/roles.md
// "Not yet"): herdr reports a pane's status only on change, so a worker
// that answers one approval prompt and is already showing the next
// within herdr's own poll window never leaves `blocked` — there is no
// transition for the user to hear about. Two mechanisms close the
// gap, both ending the same way: a synthetic blocked -> blocked
// herdr.Transition through the normal HandleTransition path, so the new
// prompt gets a pending action and a push exactly like a real block
// (source tells the two apart: "reprompt" or "reconcile").
//
//   - pollReprompt watches one pane directly for Config.RepromptPoll
//     after keys go to it (tools.go's answerKeys): the next prompt,
//     if there is one, is usually seconds away.
//   - reconcileReprompts sweeps every blocked pane with nothing pending,
//     answered or not (a form can go on by way of a screen that shows no
//     question), on every periodic snapshot and once at startup (Run) —
//     this also catches a prompt that appeared while the daemon was down,
//     which no poll ever ran for.
//
// Both compare a freshly parsed prompt against s.lastPrompt[paneID], the
// signature of the prompt behind the pane's last answer_prompt pending
// action (set in newAnswerPrompt, the one place every such action is
// built, real block or synthetic): unchanged means nothing new to say,
// whichever mechanism is asking.

// defaultRepromptPollInterval is the poll's cadence
// (dev/archive/history/issues-2026-09-18.md: 1 s). Config.RepromptPollInterval exists
// only so tests can shrink it; production always gets this value.
const defaultRepromptPollInterval = time.Second

// startReprompt launches the post-answer poll for paneID in the
// background. answerKeys calls it right after keys went to a blocked
// pane, whichever path sent them (the orchestrator's send_keys, the bare-answer
// fast path, or a tap). Detached from the caller's context, which ends
// long before the poll should (a web request, an orchestrator turn, a voice tool
// call), but tracked and bound to s.life: shutdown ends it and waits for
// it, so a reprompt it raises never runs an orchestrator turn against a
// closing orchestrator.
func (s *Supervisor) startReprompt(paneID string) {
	if s.cfg.RepromptPoll <= 0 {
		return
	}
	if !s.track() {
		return
	}
	go func() {
		defer s.replies.Done()
		s.pollReprompt(paneID)
	}()
}

// startRepromptLocked is startReprompt for a caller that holds s.mu
// (answerKeys).
func (s *Supervisor) startRepromptLocked(paneID string) {
	if s.cfg.RepromptPoll <= 0 || s.shut {
		return
	}
	s.replies.Add(1)
	go func() {
		defer s.replies.Done()
		s.pollReprompt(paneID)
	}()
}

// pollReprompt is the post-answer poll: every Config.RepromptPollInterval,
// for up to Config.RepromptPoll, read the pane and compare what it is
// asking now against s.lastPrompt[paneID] (the prompt just answered,
// unless something else has already raised a newer one). It stops at the
// first tick that finds the pane no longer blocked or a genuinely new
// prompt (which it raises); a tick that finds the same prompt, no
// prompt, or a failed read keeps waiting.
func (s *Supervisor) pollReprompt(paneID string) {
	interval := s.cfg.RepromptPollInterval
	maxPolls := int(s.cfg.RepromptPoll / interval)
	start := time.Now()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	polls, outcome, sawSamePrompt := 0, "timeout", false
	for polls < maxPolls {
		select {
		case <-ticker.C:
		case <-s.life.Done():
			outcome = "shutdown"
			s.log.Log(logSource, "supervisor.reprompt_poll", paneID, map[string]any{"polls": polls, "outcome": outcome})
			return
		}
		polls++
		row, ok := s.store.Get(paneID)
		if !ok || row.State != herdr.StateBlocked || herdr.IsFactoryQuiet(row.Labels, herdr.StateBlocked) {
			outcome = "left_blocked"
			break
		}
		read, err := s.herdr.Read(s.life, paneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
		if err != nil {
			if s.life.Err() != nil {
				return
			}
			continue
		}
		prompt, ok := s.parsePrompt(s.life, paneID, read.Text)
		if !ok {
			continue
		}
		sig, prev, claimed := s.claimPrompt(paneID, prompt)
		if !claimed {
			sawSamePrompt = true
			continue
		}
		if !s.raiseReprompt(s.life, row, prompt, "reprompt", time.Since(start)) {
			s.releasePromptClaim(paneID, sig, prev)
			if s.life.Err() != nil {
				return
			}
			continue
		}
		outcome = "raised"
		break
	}
	if outcome == "timeout" && sawSamePrompt {
		outcome = "same_prompt"
	}
	s.log.Log(logSource, "supervisor.reprompt_poll", paneID, map[string]any{"polls": polls, "outcome": outcome})
}

// reconcileReprompts sweeps every blocked pane with nothing pending: a
// prompt the post-answer poll's window closed on, one that came after a
// screen with no question to read, or one that appeared while the
// daemon was down, which no poll ever ran for. Called once at startup
// (Run, after the roster is loaded from the state file) and on every
// Config.SnapshotInterval afterwards.
func (s *Supervisor) reconcileReprompts(ctx context.Context) {
	open := map[string]state.PendingAction{}
	for _, q := range s.store.Questions() {
		open[q.PaneID] = q
	}
	for _, row := range s.store.List() {
		if p, has := s.store.Pending(); has && p.PaneID == row.PaneID {
			if p.Kind == state.PendingAnswerPrompt {
				s.checkOpenPrompt(ctx, row, p)
			}
			continue
		}
		if q, ok := open[row.PaneID]; ok {
			s.checkQuestion(ctx, row, q)
			continue
		}
		if row.State != herdr.StateBlocked && row.LastBlock != nil && row.LastBlock.Unread {
			s.checkUnread(ctx, row)
			continue
		}
		if row.State != herdr.StateBlocked || herdr.IsFactoryQuiet(row.Labels, herdr.StateBlocked) {
			continue
		}
		read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
		if err != nil {
			s.log.Log(logSource, "supervisor.reconcile_error", row.PaneID, map[string]any{"error": err.Error()})
			continue
		}
		prompt, ok := s.parsePrompt(ctx, row.PaneID, read.Text)
		if !ok {
			continue
		}
		sig, prev, claimed := s.claimPrompt(row.PaneID, prompt)
		if !claimed {
			continue
		}
		if !s.raiseReprompt(ctx, row, prompt, "reconcile", 0) {
			s.releasePromptClaim(row.PaneID, sig, prev)
		}
	}
}

// checkUnread takes the notice of an unread screen back once a finished agent
// is at its input box again. A failed read keeps it.
func (s *Supervisor) checkUnread(ctx context.Context, row state.Agent) {
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.reconcile_error", row.PaneID, map[string]any{"error": err.Error()})
		return
	}
	if stopsAtQuestion(row.Kind, read.Text) || stopsUnread(row.Kind, read.Text) {
		return
	}
	if s.cfg.Marker != nil {
		s.seedAttention(ctx, row) // after a restart: the group it leaves
	}
	now, err := s.store.Update(row.PaneID, func(a *state.Agent) {
		if a.StateSince.Equal(row.StateSince) && a.LastBlock != nil {
			a.LastBlock.Unread = false
		}
	})
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", row.PaneID, map[string]any{"error": err.Error()})
		return
	}
	s.attentionAfterTransition(ctx, now)
}

// checkOpenPrompt is the open answer_prompt's lifetime check, on every
// reconcile tick (dev/archive/history/bench-2026-10-03.md #8): the pending action lives
// while its pane is at the same prompt. A transition off blocked ends it
// (transitions.go); here the screen decides: no prompt ends it
// (pending.cancelled {prompt_gone}), and a different prompt replaces it
// like a reprompt does on a blocked pane, or ends it on one herdr
// reports done or idle (agy's prompts, a finish that asks). A tap on the
// old card must never send its keys into a question it was not about. A
// failed read keeps it.
func (s *Supervisor) checkOpenPrompt(ctx context.Context, row state.Agent, p state.PendingAction) {
	gone := func() {
		s.mu.Lock()
		if cur, has := s.store.Pending(); has && cur.ID == p.ID {
			s.promptGoneLocked(cur, true)
		}
		s.mu.Unlock()
	}
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.reconcile_error", row.PaneID, map[string]any{"error": err.Error()})
		return
	}
	prompt, ok := s.parsePrompt(ctx, row.PaneID, read.Text)
	if !ok {
		gone()
		return
	}
	if s.sameQuestion(p, prompt) {
		s.mu.Lock()
		s.rekeyLocked(p, prompt)
		s.mu.Unlock()
		return
	}
	if s.completionOnly(p, prompt) {
		s.mu.Lock()
		s.replaceUnreadLocked(row, p, prompt)
		s.mu.Unlock()
		return
	}
	if row.State != herdr.StateBlocked {
		gone()
		return
	}
	sig, prev, claimed := s.claimPrompt(row.PaneID, prompt)
	if !claimed {
		return
	}
	if !s.raiseReprompt(ctx, row, prompt, "reconcile", 0) {
		s.releasePromptClaim(row.PaneID, sig, prev)
	}
}

// checkQuestion is checkOpenPrompt for an open question the voice moved
// past: no prompt on screen ends it, the same prompt keeps it (on a pane
// herdr reports done or idle too: agy's prompts, a finish that asks), and
// a different prompt replaces it quietly on a blocked pane (the voice
// stays where it is) or ends it on any other. A failed read keeps it. The
// replacement is held when the question was or its space is muted now
// (read here, outside s.mu): a mute after the question was asked holds
// its next prompt too.
func (s *Supervisor) checkQuestion(ctx context.Context, row state.Agent, q state.PendingAction) {
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.reconcile_error", row.PaneID, map[string]any{"error": err.Error()})
		return
	}
	prompt, ok := s.parsePrompt(ctx, row.PaneID, read.Text)
	if ok && s.putOff(q.PaneID, q.ID) && s.asksAnother(ctx, row, q, prompt) {
		return // a new question comes at once (later.go)
	}
	muted := ok && row.State == herdr.StateBlocked && !s.sameQuestion(q, prompt) && s.paneMuted(ctx, row.PaneID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, has := s.store.Question(q.ID); !has || cur.PaneID != q.PaneID {
		return
	}
	switch {
	case ok && s.sameQuestion(q, prompt):
		s.rekeyLocked(q, prompt)
		return
	case ok && s.completionOnly(q, prompt):
		s.replaceUnreadLocked(row, q, prompt)
	case !ok || row.State != herdr.StateBlocked:
		s.promptGoneLocked(q, false)
	default:
		s.replaceQuestionLocked(row, q, prompt, muted, false)
	}
}

// replaceQuestionLocked puts prompt, now on q's pane, in the place of q without
// saying it. slot says q is the one the voice is on. Caller holds s.mu.
func (s *Supervisor) replaceQuestionLocked(row state.Agent, q state.PendingAction, prompt herdr.Prompt, muted, slot bool) state.PendingAction {
	p := s.newAnswerPrompt(row.PaneID, prompt, aliasOr(state.Say(row)), row.StateSince)
	held := (q.Held || s.heldQuestion(q.ID)) && !s.putOff(q.PaneID, q.ID) || muted
	s.attMu.Lock()
	delete(s.held, q.ID)
	s.attMu.Unlock()
	if held {
		p.Held = true
		s.holdQuestion(p.ID)
	}
	s.installedLocked(p) // displaced.go
	if slot {
		if err := s.store.SetPending(p); err != nil {
			s.log.Log(logSource, "supervisor.state_error", p.PaneID, map[string]any{"error": err.Error()})
		}
	}
	if err := s.store.SetQuestion(p); err != nil {
		s.log.Log(logSource, "supervisor.state_error", p.PaneID, map[string]any{"error": err.Error()})
	}
	if _, err := s.store.Update(row.PaneID, func(a *state.Agent) {
		if a.LastBlock == nil {
			a.LastBlock = &state.Block{SeenAt: s.cfg.Now()}
		}
		a.LastBlock.Question = p.Question
		a.LastBlock.Answered = false
		a.LastBlock.Unread = false
	}); err != nil {
		s.log.Log(logSource, "supervisor.state_error", row.PaneID, map[string]any{"error": err.Error()})
	}
	s.invalidateBriefingLocked()
	s.log.Log(logSource, "pending.cancelled", q.PaneID, map[string]any{"id": q.ID, "kind": q.Kind, "reason": "superseded"})
	created := s.pendingCreated(p)
	if held {
		created["held"] = true
	}
	s.log.Log(logSource, "pending.created", p.PaneID, created)
	return p
}

// sameUnread reports whether q and now are unread prompts with the same
// options: the screen may be the same one, with another command, or none,
// found in the transcript.
func (s *Supervisor) sameUnread(q state.PendingAction, now herdr.Prompt) bool {
	return q.Unread && now.Unread && slices.EqualFunc(q.Options, now.Options, func(a state.Option, b herdr.Option) bool { return a.Label == s.cfg.Redactor.String(b.Label) })
}

// completionOnly is sameUnread when only the transcript's command came or went:
// the same question, so nobody is told again.
func (s *Supervisor) completionOnly(q state.PendingAction, now herdr.Prompt) bool {
	return s.sameUnread(q, now) && (q.Command == "") != (now.Command == "")
}

// replaceUnreadLocked puts now in the place of the open question q, as a card of
// its own: an answer to the old one never reaches the pane. Caller holds s.mu.
func (s *Supervisor) replaceUnreadLocked(row state.Agent, q state.PendingAction, now herdr.Prompt) {
	if cur, slot, has := s.questionByID(q.ID); has && pendingSignature(cur) == pendingSignature(q) {
		s.replacePutOffLocked(row, cur, now, slot) // later.go
	}
}

// stillAsking reads p's pane and reports whether it is still at p's
// prompt. Only a working pane or a screen without that prompt ends it:
// agy reports done at its prompts, a finish that asks leaves the pane done
// or idle, and a menu shows on an idle pane (revivePrompt reads them the
// same way). known is false when the screen could not be read: nothing is
// decided then. Call it without s.mu: it reads herdr.
func (s *Supervisor) stillAsking(ctx context.Context, p state.PendingAction) (asking, known bool) {
	_, asking, known = s.askingNow(ctx, p)
	return asking, known
}

// askingNow is stillAsking with the prompt that is there now.
func (s *Supervisor) askingNow(ctx context.Context, p state.PendingAction) (prompt herdr.Prompt, asking, known bool) {
	row, ok := s.store.Get(p.PaneID)
	if !ok || row.State == herdr.StateWorking {
		return prompt, false, true
	}
	read, err := s.herdr.Read(ctx, p.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.reconcile_error", p.PaneID, map[string]any{"error": err.Error(), "for": "tap"})
		return prompt, false, false
	}
	prompt, parsed := s.parsePrompt(ctx, p.PaneID, read.Text)
	if !parsed {
		return prompt, false, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.sameQuestion(p, prompt) {
		if s.sameUnread(p, prompt) {
			s.replaceUnreadLocked(row, p, prompt) // the new card is there at once
		}
		return prompt, false, true
	}
	s.rekeyLocked(p, prompt)
	return prompt, true, true
}

// rekeyLocked takes now's keys into the open question p when they differ: the
// cursor moved in a dialog answered by moving it. The question keeps its ID,
// nothing is announced, and words said before this may not answer it
// (railInputLocked). now has p's signature. It reports whether p's keys differ.
// Caller holds s.mu.
func (s *Supervisor) rekeyLocked(p state.PendingAction, now herdr.Prompt) bool {
	s.takeEditLocked(p, now)
	if now.Button != "" {
		s.retickLocked(p, now) // the cursor is no part of its answer
		return false
	}
	same := func(a state.Option, b herdr.Option) bool { return slices.Equal(a.Keys, b.Keys) }
	if slices.EqualFunc(p.Options, now.Options, same) {
		return false
	}
	cur, slot, has := s.questionByID(p.ID)
	if !has || pendingSignature(cur) != s.promptSignature(now) || slices.EqualFunc(cur.Options, now.Options, same) {
		return true
	}
	cur.Options = slices.Clone(cur.Options)
	for i, o := range now.Options {
		cur.Options[i].Keys, cur.Options[i].Default = o.Keys, i == now.Default
	}
	cur.YesKeys, cur.NoKeys = now.YesKeys, now.NoKeys
	if s.rekeyed == nil {
		s.rekeyed = map[string]uint64{}
	}
	s.rekeyed[cur.ID] = s.inputSeq
	s.updateQuestionLocked(cur, slot)
	return true
}

// updateQuestionLocked stores the open question cur, changed in place. slot says
// it is the one the voice is on. Caller holds s.mu.
func (s *Supervisor) updateQuestionLocked(cur state.PendingAction, slot bool) {
	var err error
	if slot {
		err = s.store.SetPending(cur)
	}
	if _, open := s.store.Question(cur.ID); open && err == nil {
		err = s.store.SetQuestion(cur)
	}
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", cur.PaneID, map[string]any{"error": err.Error()})
	}
}

// promptGoneLocked ends the open question p, whose prompt left the screen.
// slot says it is the one the voice is on. The same prompt may come back, and
// is then a new question (reconcileReprompts). Caller holds s.mu.
func (s *Supervisor) promptGoneLocked(p state.PendingAction, slot bool) {
	if sameWords(s.lastPrompt[p.PaneID], pendingSignature(p)) {
		delete(s.lastPrompt, p.PaneID)
	}
	if slot {
		s.clearPending(p, "prompt_gone")
		return
	}
	s.dropQuestionLocked(p)
	s.log.Log(logSource, "pending.cancelled", p.PaneID, map[string]any{"id": p.ID, "kind": p.Kind, "reason": "prompt_gone"})
}

// dropDismissed ends p when its pane is done or idle and the screen is
// known not to show the prompt: the user dismissed it there, which no
// transition reports. A blocked pane reports it by leaving blocked. Call
// it without s.mu: it reads herdr.
func (s *Supervisor) dropDismissed(ctx context.Context, p state.PendingAction) bool {
	if row, ok := s.store.Get(p.PaneID); !ok || row.State == herdr.StateBlocked {
		return false
	}
	if asking, known := s.stillAsking(ctx, p); asking || !known {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, slot, has := s.questionByID(p.ID); has {
		s.promptGoneLocked(cur, slot)
	}
	return true
}

// claimPrompt atomically compares sig against s.lastPrompt[paneID] and,
// if it differs, claims it before the caller releases the lock to go
// raise it: without this, the poll and the reconciler can both read the
// same stale signature, both decide the prompt is new, and both raise
// it — two pending.created events and two pushes for one prompt (audit
// B5). prev is what this call claimed over, for releasePromptClaim to
// restore if the raise turns out not to have created anything.
func (s *Supervisor) claimPrompt(paneID string, prompt herdr.Prompt) (sig, prev string, claimed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	words := s.promptSignature(prompt)
	sig, prev = editSig(words, prompt.Change), s.lastPrompt[paneID]
	another := false // an edit in the words of the open one
	if prompt.Edit != nil {
		for _, q := range s.openOnPaneLocked(paneID) {
			if s.sameQuestion(q, prompt) {
				s.takeEditLocked(q, prompt)
				return sig, prev, false
			}
			another = another || pendingSignature(q) == words
		}
	}
	if sameSig(prev, sig) && !another {
		return sig, prev, false
	}
	s.lastPrompt[paneID] = sig
	return sig, prev, true
}

// openOnPaneLocked are the open questions of a pane: one, which the voice may be
// on too. Caller holds s.mu.
func (s *Supervisor) openOnPaneLocked(paneID string) []state.PendingAction {
	var out []state.PendingAction
	if p, ok := s.store.Pending(); ok && p.Kind == state.PendingAnswerPrompt && p.PaneID == paneID {
		out = append(out, p)
	}
	for _, q := range s.store.Questions() {
		if q.PaneID == paneID && !slices.ContainsFunc(out, func(p state.PendingAction) bool { return p.ID == q.ID }) {
			out = append(out, q)
		}
	}
	return out
}

// releasePromptClaim restores paneID's signature to prev when a claimed
// raise did not end up producing the pending action it was meant to —
// the pane's screen had already moved on again by the time
// HandleTransition re-read it, say — so a later poll or reconcile tick
// can still raise whatever prompt is really there. It never disturbs a
// newer claim (or a real pending action's own signature) made meanwhile.
func (s *Supervisor) releasePromptClaim(paneID, claimed, prev string) {
	s.mu.Lock()
	if s.lastPrompt[paneID] == claimed {
		s.lastPrompt[paneID] = prev
	}
	s.mu.Unlock()
}

// raiseReprompt hands a newly observed prompt to HandleTransition as a
// synthetic blocked -> blocked transition: from herdr's point of view
// nothing changed, so this is the only way the new question reaches a
// pending action and a push. after is how long since the answer that
// started the poll (0 from the reconciler, which has no such anchor).
// It reports whether that pending action actually came to exist with
// prompt's own signature: HandleTransition re-reads the pane itself, so
// the screen may have moved on again (answered, or blocked at something
// with no question) by the time it looks — the caller's claim on
// prompt's signature is released in that case.
func (s *Supervisor) raiseReprompt(ctx context.Context, row state.Agent, prompt herdr.Prompt, source string, after time.Duration) bool {
	s.log.Log(logSource, "supervisor.reprompt", row.PaneID, map[string]any{
		"after_ms": after.Milliseconds(), "question": prompt.Phrase(), "source": source,
	})
	t := herdr.Transition{
		PaneID: row.PaneID, From: herdr.StateBlocked, To: herdr.StateBlocked, At: s.cfg.Now(),
		Agent: row.Kind, Name: row.Name, WorkspaceID: row.Workspace, WorkspaceLabel: row.WorkspaceLabel, Source: source,
		Labels: maps.Clone(row.Labels),
	}
	s.log.Log(logSource, "herdr.state", row.PaneID, map[string]any{"state": herdr.StateBlocked, "source": source, "agent": row.Kind})
	s.log.Log(logSource, "herdr.transition", row.PaneID, t)
	open := func() []state.PendingAction {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.openOnPaneLocked(row.PaneID)
	}
	before := open()
	s.HandleTransition(ctx, t)
	return slices.ContainsFunc(open(), func(q state.PendingAction) bool {
		// Another change in the same words is known by its id alone.
		old := prompt.Edit != nil && slices.ContainsFunc(before, func(b state.PendingAction) bool { return b.ID == q.ID })
		return !old && pendingSignature(q) == s.promptSignature(prompt)
	})
}

// promptSignature is what tells one parsed prompt from another for this
// feature: the question, the command it is about (Codex's "$ …" line;
// empty for agents that do not show one) and each option's label, in
// order — never the spoken summary, which the daemon composes fresh
// every time and would never compare equal.
func (s *Supervisor) promptSignature(p herdr.Prompt) string {
	labels := make([]string, len(p.Options))
	for i, o := range p.Options {
		if labels[i] = s.cfg.Redactor.String(o.Label); o.Meta {
			labels[i] = textRow
		}
	}
	return s.cfg.Redactor.String(p.Phrase()) + "\x00" + s.cfg.Redactor.String(p.Command) + "\x00" + strings.Join(labels, "\x00")
}

// textRow stands for the label of the row that takes text: words typed there do
// not make it another question.
const textRow = "\x01"

// pendingSignature is promptSignature's counterpart for an already-built
// answer_prompt pending action, so raiseReprompt can tell whether the
// pending action HandleTransition ended up creating (if any) is really
// the prompt it set out to raise.
func pendingSignature(p state.PendingAction) string {
	labels := make([]string, len(p.Options))
	for i, o := range p.Options {
		if labels[i] = o.Label; o.Meta {
			labels[i] = textRow
		}
	}
	return p.Question + "\x00" + p.Command + "\x00" + strings.Join(labels, "\x00")
}
