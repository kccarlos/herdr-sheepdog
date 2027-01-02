package supervisor

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// HandleTransition folds one debounced herdr transition into the state
// table and reacts to it (plan §3.6). It blocks for the pane read and the
// model call on `blocked`, so callers that must not stall run it in a
// goroutine per transition.
func (s *Supervisor) HandleTransition(ctx context.Context, t herdr.Transition) {
	if t.Computer != "" {
		s.computerTransition(ctx, t)
		return
	}
	prev, hadPrev := s.store.Get(t.PaneID)
	// Asked now: once the engine is poked, the run may be over.
	ofProject, _ := s.projectRole(t.PaneID)
	quietExit := ofProject == projects.RoleThread
	labels := t.Labels
	if len(labels) == 0 {
		labels = prev.Labels
	}
	if herdr.IsFactoryQuiet(labels, t.To) {
		if !hadPrev {
			return
		}
		reason := "prompt_gone"
		if t.Closed {
			reason = "pane_closed"
		} else if t.Released || t.To == herdr.StateUnknown {
			reason = "agent_exited"
		}
		s.mu.Lock()
		s.dropPendingFor(t.PaneID, reason)
		for _, q := range s.store.Questions() {
			if q.PaneID == t.PaneID {
				s.dropQuestionLocked(q)
			}
		}
		s.forgetPrompt(t.PaneID)
		if _, _, err := s.store.Apply(herdr.Transition{PaneID: t.PaneID, Closed: true, Source: t.Source}); err != nil {
			s.log.Log(logSource, "supervisor.state_error", t.PaneID, map[string]any{"error": err.Error()})
		}
		s.syncToldLocked()
		s.mu.Unlock()
		s.cfg.WorkerLog.Forget(t.PaneID)
		s.journal.clearMissing(t.PaneID)
		s.invalidateBriefing()
		s.syncNames()
		return
	}
	if t.Released {
		s.mu.Lock()
		s.dropPendingFor(t.PaneID, "agent_exited")
		s.mu.Unlock()
	}
	var previousQuestion string
	for _, q := range s.store.Questions() {
		if q.PaneID == t.PaneID {
			previousQuestion = q.ID
			break
		}
	}
	from := t.From
	if from == "" {
		from = prev.State
	}
	pureRename := t.Renamed && !t.Closed && (t.From == "" || t.From == t.To)
	gone := t.Closed || t.Released || t.To == herdr.StateUnknown
	muted := gone && s.mutedBeforeExit(ctx, t.PaneID)
	projectName := s.coordinatorName(labels)
	s.mu.Lock()
	row, _, err := s.store.ApplyWithProjectName(t, projectName)
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", t.PaneID, map[string]any{"error": err.Error()})
	}
	// The instruction ends under the same lock as the state changes: once the
	// row reads idle, followStart or the user may send the next one, which this
	// move must not end. ended is the row with the task that did. Done -> idle
	// is the same finish seen again (the user looked) and ends nothing.
	ended := row
	seenAgain := from == herdr.StateDone && prev.State == herdr.StateDone
	if !t.Closed && !t.Released && !pureRename && !seenAgain && (t.To == herdr.StateIdle || t.To == herdr.StateDone) {
		s.dropPendingFor(t.PaneID, "finished", state.PendingSendInstruction)
		s.finishTaskLocked(t.PaneID)
	}
	// Apply drops the pane's question when it leaves blocked or closes.
	if previousQuestion != "" {
		if _, ok := s.store.Question(previousQuestion); !ok {
			s.attMu.Lock()
			delete(s.held, previousQuestion)
			s.attMu.Unlock()
		}
	}
	s.syncToldLocked() // displaced.go
	s.mu.Unlock()
	if previousQuestion != "" {
		defer func() {
			if _, _, open := s.questionByID(previousQuestion); !open {
				s.logAnswered(t.PaneID, previousQuestion, voicecall.AnsweredInCall)
			}
		}()
	}
	if !pureRename && (gone || t.To == herdr.StateWorking) {
		s.noteTurnEnd(t.PaneID, nil)
		s.noteUsageLimit(t.PaneID, nil)
	}
	s.poke(t.PaneID)
	if !pureRename && (gone || t.To != herdr.StateIdle && t.To != herdr.StateDone) {
		s.dropFinish(t.PaneID, t.To == herdr.StateWorking && !gone)
	}
	var roots workerlog.ProcessRoots
	if !t.Closed && !t.Released && t.To != herdr.StateUnknown {
		if !pureRename || row.SessionValue == "" {
			roots = s.paneRoots(ctx, row)
		}
		// The worker's own session title, read as a fact: it may
		// change the spoken names (names.go).
		s.refreshTitle(row, roots)
		if r, ok := s.store.Get(t.PaneID); ok {
			row = r
		}
	}
	defer s.syncNames()
	s.invalidateBriefing()
	if t.Closed || t.Released {
		s.rememberEnded(prev, t)
	} else {
		s.markPhoneShell(row)
		s.attentionAfterTransition(ctx, row)
	}
	if pureRename {
		// A name-only update (herdr's own rename, found by the
		// snapshot diff): the row has the new name and the voice gets
		// the names line; it is not a state change, so nothing is
		// announced, journalled or told to the orchestrator as a worker event.
		if state.Say(prev) != state.Say(row) {
			// A voice rename comes back from herdr on the next
			// snapshot with the name the row already has: no event.
			s.log.Log(logSource, "supervisor.renamed", t.PaneID, map[string]any{"from": state.Say(prev), "to": state.Say(row), "name": t.Name})
		}
		return
	}

	s.mu.Lock()
	left, leftPrompt := s.leftPrompt[t.PaneID]
	delete(s.leftPrompt, t.PaneID)
	s.mu.Unlock()
	wasBusy := from == herdr.StateWorking || from == herdr.StateBlocked || leftPrompt && s.cfg.Now().Sub(left) <= exitAfterPrompt
	if s.brain != nil {
		alias := row.Alias
		if alias == "" {
			alias = prev.Alias
		}
		s.brain.WorkerEventLinked(alias, string(from), string(t.To), t.Closed, eventLink(s.newEventID(t.PaneID)))
	}

	if t.Closed || t.Released {
		s.mu.Lock()
		if t.Closed {
			s.dropPendingFor(t.PaneID, "pane_closed")
		}
		s.forgetPrompt(t.PaneID)
		s.mu.Unlock()
		s.cfg.WorkerLog.Forget(t.PaneID)
		s.journal.clearMissing(t.PaneID)
		if wasBusy && !quietExit {
			line := aliasOr(state.Say(prev)) + " has gone away; its pane closed."
			if t.Released {
				line = exitLine(aliasOr(state.Say(prev)))
			}
			s.push(t.PaneID, line, voice.UrgencyInterrupt)
			// A pane or space that was closed is a person's doing, in herdr
			// too; a program that ended is pane_exited.
			if !t.Closed || t.Source != string(herdr.FleetPaneClosed) && t.Source != string(herdr.FleetWorkspaceClosed) {
				s.notifyExit(prev, muted)
			}
		}
		return
	}

	alias := aliasOr(state.Say(row))
	switch t.To {
	case herdr.StateBlocked:
		// From is not consulted: a synthetic blocked -> blocked
		// transition (reprompt.go) takes the same path as a real
		// working -> blocked one. onBlocked always re-reads and
		// re-announces, so a new prompt gets its own pending action and
		// push; state_since does not move (Store.Apply is a no-op when
		// the state does not change), so nothing is recorded as a
		// "started on" or a finish (dev/reference/roles.md "blocked -> blocked is
		// a block"). A new block adds a journal entry first, so its
		// announce turn hears what the worker last wrote.
		if from != herdr.StateBlocked {
			// Claude Code asks what to do at a usage limit.
			if stop := s.recordJournal(ctx, row, roots, string(herdr.StateBlocked), false); stop != nil {
				s.noteUsageLimit(t.PaneID, stop)
			}
			s.StillRuns(t.PaneID)
			if r, ok := s.store.Get(t.PaneID); ok {
				row = r
			}
		}
		s.onBlocked(ctx, row)
	case herdr.StateUnknown:
		runs := from != herdr.StateWorking && s.stillRuns(ctx, t.PaneID)
		s.mu.Lock()
		if runs {
			if from == herdr.StateBlocked {
				s.leftPrompt[t.PaneID] = s.cfg.Now()
			}
			s.dropPendingFor(t.PaneID, "prompt_gone", state.PendingAnswerPrompt)
		} else {
			s.dropPendingFor(t.PaneID, "agent_exited")
		}
		s.forgetPrompt(t.PaneID)
		s.mu.Unlock()
		if runs {
			return // OpenCode's box closed; an exit is said if the release follows
		}
		s.cfg.WorkerLog.Forget(t.PaneID)
		s.journal.clearMissing(t.PaneID)
		if wasBusy && !quietExit {
			s.push(t.PaneID, exitLine(alias), voice.UrgencyInterrupt)
			s.notifyExit(row, muted)
		}
	case herdr.StateWorking:
		s.mu.Lock()
		// Whatever the previous state, a working pane is no longer at a
		// prompt (agy reports done, not blocked, around its prompts).
		s.dropPendingFor(t.PaneID, "prompt_gone", state.PendingAnswerPrompt)
		s.forgetPrompt(t.PaneID)
		started, justSent := s.startedInstruction(t.PaneID, from)
		s.mu.Unlock()
		if started != "" {
			s.pushStarted(t.PaneID, alias+" started on "+started+".", justSent)
		}
		s.keepPromises(ctx, row, string(t.To), alias+" is working now.")
	case herdr.StateDone, herdr.StateIdle:
		s.mu.Lock()
		if from == herdr.StateBlocked {
			s.dropPendingFor(t.PaneID, "prompt_gone", state.PendingAnswerPrompt)
			s.forgetPrompt(t.PaneID)
		}
		s.mu.Unlock()
		// Was the agent running an instruction the user gave this run?
		instructed := s.runningShepherdTask(ended)
		row.CurrentTask = ended.CurrentTask // for the journal
		finish := from == herdr.StateWorking || s.finishedAfterApproval(prev, from)
		var stopErr *workerlog.TurnError
		if from != herdr.StateDone && from != "" {
			// The journal entry comes before the announce turn (onDone),
			// which carries the worker's last message; done -> idle is
			// the same finish seen again and adds none, and a pane first
			// seen at rest has no news (its transcript is history).
			stopErr = s.recordJournal(ctx, row, roots, string(t.To), finish)
			s.noteTurnEnd(t.PaneID, stopErr)
			if stopErr != nil {
				s.noteUsageLimit(t.PaneID, stopErr)
			}
			s.StillRuns(t.PaneID)
			s.poke(t.PaneID)
		}
		if !seenAgain {
			s.heldAtRest(t.PaneID, stopErr)
		}
		if r, ok := s.store.Get(t.PaneID); ok {
			row = r
		}
		// working -> done and working -> idle are both a finish: herdr
		// reports done when the user was not looking at the pane and
		// idle when it was focused when the agent finished
		// (herdr/src/pane/state.rs's "seen" bit), so either edge off
		// working means the agent just finished a turn. So is an edge
		// off a prompt sheepdog approved, with no working reported in
		// between (finishedAfterApproval).
		if finish {
			if s.recentlyInterrupted(t.PaneID) {
				// The user's cancel sent Ctrl-C: this is the
				// interrupted turn settling, not work finishing; a
				// promise to tell when it is done stays open.
				s.log.Log(logSource, "supervisor.finished_suppressed", t.PaneID, map[string]any{"reason": "interrupted"})
			} else {
				s.onDone(ctx, row, instructed, stopErr)
			}
			return
		}
		// done -> idle ("idle again") and an edge off a prompt that was
		// declined or answered outside sheepdog are never announced as
		// a finish, but a promise for idle (or any change) is still
		// kept.
		if t.To == herdr.StateIdle {
			s.keepPromises(ctx, row, string(t.To), alias+" is idle now.")
		}
	}
}

// finishedAfterApproval reports whether a blocked -> done or blocked ->
// idle edge is a finish: sheepdog answered the prompt (prev, the row
// before this transition, has its last block answered: answerKeys sets
// that, while Store.Apply sets it on the edge itself, after prev was
// read) and the answer was not a decline. The worker ran what was
// approved and stopped without herdr reporting working in between (a
// short command inside herdr's poll window, or a status event missed
// and recovered by the snapshot diff), so nothing else tells the user
// it is done (dev/eval/reports/2026-10-12-analysis-voice-news.md: 33 of 83
// missed news items in the 2026-10-11 tier-2 runs). After a decline
// (esc, "no") the worker idles with nothing finished, and the tool
// result already said so.
func (s *Supervisor) finishedAfterApproval(prev state.Agent, from herdr.State) bool {
	if from != herdr.StateBlocked || prev.LastBlock == nil || !prev.LastBlock.Answered {
		return false
	}
	s.mu.Lock()
	mark, declined := s.declined[prev.PaneID]
	s.mu.Unlock()
	return !declined || mark.at.Before(prev.LastBlock.SeenAt)
}

// startedInstruction returns the spoken form of the instruction the user
// sent to paneID when its move to working means the agent picked it up
// (a send_instruction is pending for it and it did not just leave a
// prompt), else "". justSent is set when that instruction went out
// within Config.CancelWindow — the same "instructed at" the stop
// procedure reads (stop.go). Caller holds s.mu.
func (s *Supervisor) startedInstruction(paneID string, from herdr.State) (started string, justSent bool) {
	if from == herdr.StateBlocked {
		return "", false
	}
	p, has := s.store.Pending()
	if !has || p.Kind != state.PendingSendInstruction || p.PaneID != paneID {
		return "", false
	}
	justSent = s.cfg.Now().Sub(p.CreatedAt) <= s.cfg.CancelWindow
	if t := shortTask(factory.GoalLine(withoutSignOff(p.PayloadText))); t != "" {
		return t, justSent
	}
	return "the instruction", justSent
}

// pushStarted pushes "<alias> started on …" under the chatty level
// (dev/reference/roles.md "Pushes"). When the orchestrator's own prompt went out just now
// the push is silent, context only: the tool result already told the
// user it was sent, and "started on" as well was the duplicate
// speech of 2026-09-24 00:13:02. An instruction picked up long after it
// was sent (the worker was busy) is news, spoken at idle as before.
func (s *Supervisor) pushStarted(paneID, text string, justSent bool) {
	if !justSent {
		s.pushIf(pushStarted, paneID, text)
		return
	}
	if level := s.chattiness(); !level.allows(pushStarted) {
		s.log.Log(logSource, "supervisor.push_quiet", paneID, map[string]any{"text": text, "chattiness": string(level)})
		return
	}
	s.pushTagged(paneID, text, voice.UrgencySilent, nil)
}

// finishTaskLocked moves the row's current task to last_task. Caller holds s.mu.
func (s *Supervisor) finishTaskLocked(paneID string) {
	_, err := s.store.Update(paneID, func(a *state.Agent) {
		if a.CurrentTask != "" {
			a.LastTask, a.CurrentTask = withoutSignOff(a.CurrentTask), ""
		}
	})
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
	s.invalidateBriefingLocked()
}

// onDone reads the pane of a finished agent and hands "<alias> finished."
// to announce: the finish waits for the orchestrator's line, which replaces it
// unless the turn fails, and whichever is spoken becomes last_result. It is
// spoken when the chattiness level allows it for this agent (every finish
// at chatty; at normal only agents the user dealt with within
// RecentWindow; never at quiet), with the finish's open promises kept in
// the same line. instructed is set when the agent was running an
// instruction the user gave this run (runningShepherdTask): the
// finish is then owed to them like a promise (announce.go).
//
// A screen that ends at a prompt is one of two things. agy reports done
// around its own approval prompts mid-task, so for agy it is a block and
// nothing finished; so is an agy screen without its input box, which no
// parser knows. Any other agent's real approval prompts arrive as
// blocked (testdata/herdr: claude-permission-prompt and
// codex-approval-prompt report agent_status "blocked", agy's prompts
// "done"), so a prompt on its finish is one it showed after its turn —
// unless it shows a command to approve, which stays a block for anyone
// (Claude Code's "teach auto mode about your environment?"): the finish
// is announced — what it found — together with the question, in one line
// (announceFinishAsking).
func (s *Supervisor) onDone(ctx context.Context, row state.Agent, instructed bool, stopErr *workerlog.TurnError) {
	alias := aliasOr(state.Say(row))
	kind := s.doneKind(row)
	sentence := alias + " finished."
	failed := stopErr != nil && stopErr.Kind != workerlog.StopAborted
	var stopReason, stopDetail string
	if stopErr != nil {
		stopReason = stopErr.Summary()
		stopDetail = stopErr.Message
		sentence = stopErr.Sentence(alias)
	}
	// herdr reports the finish as idle rather than done when the user
	// had the pane focused (herdr/src/pane/state.rs's "seen" bit): an
	// "idle" promise is kept by this finish too, alongside "done".
	alsoIdle := row.State == herdr.StateIdle
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.done_error", row.PaneID, map[string]any{"stage": "read", "error": err.Error()})
		s.announce(ctx, announcement{row: row, kind: kind, event: brain.PromiseEventDone, alsoIdle: alsoIdle, owed: instructed, sentence: sentence, stopReason: stopReason, stopDetail: stopDetail, failed: failed})
		return
	}
	if stopsAtQuestion(row.Kind, read.Text) {
		if prompt, ok := s.parsePrompt(ctx, row.PaneID, read.Text); ok && row.Kind != kindAgy && prompt.Command == "" && !prompt.Unread {
			s.announceFinishAsking(ctx, row, prompt, read.Text, alsoIdle, instructed, stopErr)
			return
		}
		s.log.Log(logSource, "supervisor.done_question", row.PaneID, map[string]any{"alias": alias})
		s.touch(row.PaneID)
		s.announceBlock(ctx, row, read.Text)
		return
	}
	if stopsUnread(row.Kind, read.Text) {
		// No screen goes along: a model must not guess what it asks.
		s.log.Log(logSource, "supervisor.done_unread_screen", row.PaneID, map[string]any{"alias": alias})
		s.touch(row.PaneID)
		s.recordUnread(ctx, row.PaneID, "")
		s.announce(ctx, announcement{row: row, kind: pushQuestion, event: brain.PromiseEventBlocked, sentence: alias + " stopped at a screen I can't read. Look at its terminal."})
		return
	}
	s.announce(ctx, announcement{row: row, kind: kind, event: brain.PromiseEventDone, alsoIdle: alsoIdle, owed: instructed, sentence: sentence, screen: read.Text, stopReason: stopReason, stopDetail: stopDetail, failed: failed})
}

// stopsAtQuestion tells whether a finished agent's screen asks something.
func stopsAtQuestion(kind, screen string) bool {
	screens := herdr.Screens(kind)
	return screens.EndsInQuestion(screen) || kind == kindAgy && screens.BoxAsks(screen)
}

// stopsUnread tells whether it is at something that no parser knows: agy says
// done around its questions, too, and has its input box when it is done.
func stopsUnread(kind, screen string) bool {
	return kind == kindAgy && !herdr.ShowsInput(screen)
}

// kindAgy is herdr's agent kind label for the Antigravity CLI, which
// reports done (not blocked) around its approval prompts.
const kindAgy = "agy"

// announceFinishAsking handles a finish whose screen ends at a prompt the
// agent showed after its turn: the question is recorded and made the
// pending answer_prompt exactly as a block's would be, and one announce
// turn covers both — the finish (its promises for done, idle and blocked
// are kept by it) and the question. The code sentence is "<alias>
// finished, and it's asking <question>."; a question is heard at every
// level.
func (s *Supervisor) announceFinishAsking(ctx context.Context, row state.Agent, prompt herdr.Prompt, screen string, alsoIdle, instructed bool, stopErr *workerlog.TurnError) {
	alias := aliasOr(state.Say(row))
	phrase := s.cfg.Redactor.String(prompt.Phrase())
	s.log.Log(logSource, "supervisor.done_asking", row.PaneID, map[string]any{"alias": alias, "question": phrase})
	s.touch(row.PaneID)
	s.recordBlock(row.PaneID, phrase, false)
	muted := s.paneMuted(ctx, row.PaneID)
	s.mu.Lock()
	p := s.newAnswerPrompt(row.PaneID, prompt, alias, row.StateSince)
	s.setPendingMuted(p, muted)
	s.mu.Unlock()
	p = s.editRead(ctx, p)
	verb := "finished"
	var stopReason, stopDetail string
	if stopErr != nil {
		verb = stopErr.Summary()
		stopReason = verb
		stopDetail = stopErr.Message
	}
	sentence := alias + " " + verb + ", and it's asking " + phrase + "."
	if phrase == "" {
		sentence = alias + " " + verb + ", and it's waiting at a prompt."
	}
	if p.Edit != nil {
		sentence = alias + " " + verb + ". " + p.SpokenSummary
	}
	s.announce(ctx, announcement{row: row, kind: pushQuestion, event: brain.PromiseEventDone, alsoIdle: alsoIdle, alsoBlocked: true, owed: instructed,
		sentence: sentence, asking: phrase, screen: screen, pending: p.ID, stopReason: stopReason, stopDetail: stopDetail, failed: stopErr != nil && stopErr.Kind != workerlog.StopAborted})
}

// runningShepherdTask reports whether row's current task is an
// instruction the user sent this run (sendInstruction sets the task
// and the interaction time together).
func (s *Supervisor) runningShepherdTask(row state.Agent) bool {
	return row.CurrentTask != "" && row.LastInteraction != nil && !row.LastInteraction.Before(s.startedAt)
}

// doneResult is what the record keeps of a finish the orchestrator did not
// phrase (state.Result.Spoken completes "it last …").
const doneResult = "finished"

// recordResult stores what was announced about the finish as the row's
// last_result.
func (s *Supervisor) recordResult(paneID, spoken, stopReason string) {
	now := s.cfg.Now()
	_, err := s.store.Update(paneID, func(a *state.Agent) {
		a.LastResult = &state.Result{Spoken: s.cfg.Redactor.String(spoken), At: now, StopReason: s.cfg.Redactor.String(stopReason)}
	})
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
	s.invalidateBriefing()
}

// terminalQuestion is the question shown for a box herdr.BoxAsks sees.
const terminalQuestion = "a question Sheepdog cannot answer"

// exitAfterPrompt is how soon after a prompt an agent's release is still an
// exit at that prompt: herdr can tell the state before it unlists the agent.
const exitAfterPrompt = 10 * time.Second

// stillRuns: the pane has its agent, or herdr cannot say. An unknown state is no exit.
func (s *Supervisor) stillRuns(ctx context.Context, paneID string) bool {
	agents, err := s.herdr.ListAgents(ctx)
	return err != nil || slices.ContainsFunc(agents, func(a herdr.AgentInfo) bool { return a.PaneID == paneID })
}

// onBlocked reads the pane, parses the prompt, records the question
// and — when the agent is really asking — creates the pending action and
// announces it.
func (s *Supervisor) onBlocked(ctx context.Context, row state.Agent) {
	alias := aliasOr(state.Say(row))
	s.touch(row.PaneID)
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		s.log.Log(logSource, "supervisor.block_error", row.PaneID, map[string]any{"stage": "read", "error": err.Error()})
		// It may well be a question: every level hears this.
		line := alias + " is blocked, but I could not read its screen."
		if s.paneMuted(ctx, row.PaneID) {
			s.log.Log(logSource, "supervisor.push_quiet", row.PaneID, map[string]any{"text": line, "reason": "space_muted"})
			return
		}
		s.notify(announcement{row: row, event: brain.PromiseEventBlocked, eventID: s.eventIDOf(row.PaneID)}, nil, line)
		s.push(row.PaneID, line, voice.UrgencyIdle)
		return
	}
	s.announceBlock(ctx, row, read.Text)
}

// announceBlock parses the prompt already read from the pane, records the
// question and — when the screen really is an approval prompt — creates
// the pending action whose keys the fast path and the rail answer.
// announce then keeps the block's promises and speaks the one line the
// block gets: the orchestrator's, or the parsed prompt's own sentence.
func (s *Supervisor) announceBlock(ctx context.Context, row state.Agent, screen string) {
	alias := aliasOr(state.Say(row))
	prompt, ok := s.parsePrompt(ctx, row.PaneID, screen)
	if !ok {
		// Blocked at something with no options to send: the user has to
		// look. Nothing is pending, so nothing can be answered for them.
		s.log.Log(logSource, "supervisor.blocked_no_question", row.PaneID, map[string]any{"alias": alias})
		sentence, question := alias+" is waiting at a prompt.", ""
		if herdr.Screens(row.Kind).BoxAsks(screen) {
			sentence, question = sentence+" Answer it in its terminal.", terminalQuestion
		}
		s.recordUnread(ctx, row.PaneID, question)
		s.announce(ctx, announcement{row: row, kind: pushQuestion, event: brain.PromiseEventBlocked, sentence: sentence, screen: screen})
		return
	}
	s.recordBlock(row.PaneID, s.cfg.Redactor.String(prompt.Phrase()), false)
	muted := s.paneMuted(ctx, row.PaneID)
	s.mu.Lock()
	p := s.newAnswerPrompt(row.PaneID, prompt, alias, row.StateSince)
	sentence := s.setPendingMuted(p, muted)
	s.mu.Unlock()
	if said := p.SpokenSummary; p.Edit != nil {
		// The line names the change, so it waits until that was read.
		if p = s.editRead(ctx, p); strings.EqualFold(sentence, said) {
			sentence = p.SpokenSummary
		} else {
			sentence = strings.TrimSuffix(sentence, lowerFirst(said)) + lowerFirst(p.SpokenSummary) // setPendingMuted names the one it drops first
		}
	}
	s.announce(ctx, announcement{row: row, kind: pushQuestion, event: brain.PromiseEventBlocked, sentence: sentence, screen: screen, pending: p.ID})
}

// recentlyInterrupted reports (and consumes) a cancel-sent Ctrl-C for the
// pane within interruptGrace.
func (s *Supervisor) recentlyInterrupted(paneID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.interrupted[paneID]
	if !ok {
		return false
	}
	delete(s.interrupted, paneID)
	return s.cfg.Now().Sub(at) <= interruptGrace
}

// recordBlock stores the question on the row's last_block.
func (s *Supervisor) recordBlock(paneID, question string, answered bool) {
	s.setBlock(paneID, state.Block{Question: question, Answered: answered})
}

// recordUnread is recordBlock for a screen that gave no question to answer.
// Without even a line about it the block counts as answered, so the roster
// does not claim the agent is asking. It can move the agent to another group.
func (s *Supervisor) recordUnread(ctx context.Context, paneID, question string) {
	s.setBlock(paneID, state.Block{Question: question, Answered: question == "", Unread: true})
	if row, ok := s.store.Get(paneID); ok {
		s.attentionAfterTransition(ctx, row)
	}
}

func (s *Supervisor) setBlock(paneID string, b state.Block) {
	_, err := s.store.Update(paneID, func(a *state.Agent) {
		if a.LastBlock == nil {
			a.LastBlock = &state.Block{SeenAt: s.cfg.Now()}
		}
		a.LastBlock.Question, a.LastBlock.Answered, a.LastBlock.Unread = b.Question, b.Answered, b.Unread
	})
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
	s.invalidateBriefing()
}

// forgetPrompt drops when paneID's prompt first appeared. Caller holds
// s.mu.
func (s *Supervisor) forgetPrompt(paneID string) {
	// The pane left its prompt (answered in the terminal, say): a prompt
	// that reads the same later appeared then, not now (inputs.go).
	delete(s.promptSeenAt, paneID)
	delete(s.told.asked, paneID)
	s.closedLocked() // displaced.go
}

// aliasOf returns the alias of a pane, or "another agent" when unknown
// (never a pane id: decision D9).
func (s *Supervisor) aliasOf(paneID string) string {
	if a, ok := s.store.Get(paneID); ok {
		if a.Alias != "" {
			return a.Alias
		}
	}
	if proj, ok := strings.CutPrefix(paneID, factoryPanePrefix); ok && proj != "" {
		return s.factoryProjectName(proj)
	}
	return "another agent"
}

func aliasOr(alias string) string {
	if alias == "" {
		return "an agent"
	}
	return alias
}
