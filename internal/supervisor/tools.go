package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// The voice's two tools (dev/reference/roles.md "One decision-maker"):
// to_supervisor carries the user's words verbatim, stop runs the stop
// procedure. Nothing else is declared to the voice model.
const (
	ToolToSupervisor = voice.ToolToSupervisor
	ToolStop         = voice.ToolStop
)

// Handler adapts the two voice tools to voice.ToolHandler. Unknown tools
// are an error; missing arguments are treated as empty strings.
func (s *Supervisor) Handler() voice.ToolHandler {
	return func(ctx context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		switch call.Name {
		case ToolToSupervisor:
			text, _ := call.Args["text"].(string)
			reading, _ := call.Args["reading"].(string)
			return s.ToSupervisorRead(withCallID(ctx, call.ID), text, reading)
		case ToolStop:
			return s.Stop(ctx, StopTriggerTool)
		default:
			return voice.ToolResult{}, fmt.Errorf("supervisor: unknown tool %q", call.Name)
		}
	}
}

// workspaceDir returns the pane's working directory from herdr, or "".
func (s *Supervisor) workspaceDir(ctx context.Context, row state.Agent) string {
	if hc.IsRemote(row.PaneID) {
		return ""
	}
	agents, err := s.herdr.ListAgents(ctx)
	if err != nil {
		return ""
	}
	for _, a := range agents {
		if a.PaneID == row.PaneID {
			return a.Cwd
		}
	}
	return ""
}

// noBrain is everything the daemon can say without one: why that is all,
// then the roster sentence composeBriefing already keeps. Nothing is sent
// to a worker — instructions are the orchestrator's judgment
// (dev/reference/roles.md "One decision-maker"). Within
// supervisor.repeat_window_s of an identical roster, the roster is
// prefixed "No change since I last checked: …" — there is no orchestrator
// here to add a note to instead, and the roster is the whole answer, so
// it is delivered by saying it.
//
// The reason comes first and the facts behind it go in the detail
// (2026-12-17 00:43–00:46: with the reason as a trailing sentence after
// the roster, "start a new agent to look into it" and "delegate it to the
// orchestrator" got "I can't start a new agent" and "the back end is
// offline" from the voice, nine times, never that the orchestrator was
// off; and a leading "No change since I last checked" read as the answer
// to a request to act).
func (s *Supervisor) noBrain() voice.ToolResult {
	text, panes := s.briefingText()
	s.markMentioned(panes)
	s.noteNamesSaid(text)
	roster := text
	if off := s.putOffTrailer(); off != "" {
		text += " " + off
	}
	if _, repeat := s.briefingRepeat(text); repeat {
		text = "No change since I last checked: " + text
	}
	s.markBriefingDelivered(roster)
	return voice.ToolResult{Spoken: noBrainLine + " " + text, Detail: noBrainDetail(s.cfg.BrainOffReason), Scheduling: voice.UrgencyInterrupt}
}

// noBrainLine says, before the roster, why the roster is the whole answer
// and what cannot be done.
const noBrainLine = "The orchestrator is off, so I can only report status: I can't start agents, send them instructions or look into their work."

// noBrainDetail is the facts behind noBrainLine for the voice: why the
// orchestrator is off (Config.BrainOffReason), that the user's words were
// not acted on, how the user turns it on, and that it is to be said as
// it is.
func noBrainDetail(reason string) string {
	why, fix := "it is not running", "The user can turn it on on the setup page."
	switch {
	case reason == "--brain=off":
		why, fix = "the daemon was started with --brain=off", "It comes back when the daemon is started without that flag."
	case reason == "brain.enabled=false":
		why = "it is turned off in the settings"
	case strings.HasPrefix(reason, "no "):
		why, fix = "it has no "+strings.TrimPrefix(reason, "no "), "The user can add that key on the setup page."
	}
	return "The orchestrator is off: " + why + ". These words were not acted on: nothing was sent to any agent and no agent was started or looked into; only the agents' live status was given. " + fix +
		" If the user asked for more than status, tell them plainly that the orchestrator is off and why; do not call it offline, busy or unable. Still hand every request to to_supervisor: the status in each answer is live."
}

// fallback is what an utterance gets when its orchestrator turn produced no
// answer: noBrain when there is no orchestrator at all, else
// brainFailedLine, with the facts behind it in the detail (never read
// aloud): why it failed (err, in plain words), that the user has heard
// nothing yet, and what a re-relay does (rerelay.go).
func (s *Supervisor) fallback(out utteranceOutcome) voice.ToolResult {
	if s.brain == nil {
		return s.noBrain()
	}
	if a, ok := s.brain.AccountAlertFor(out.err); ok {
		// An invalid key, a used-up quota or balance: "say it again"
		// would only fail the same way, so the answer is the problem and
		// its fix, naming the service (the plain-errors rail).
		return voice.ToolResult{Spoken: s.noticeText(a.Spoken), Detail: accountFailedDetail(out), Scheduling: voice.UrgencyInterrupt}
	}
	line := brainFailedLine
	if brain.ProviderBusy(out.err) {
		line = s.noticeText(providerBusyLine)
	}
	return voice.ToolResult{Spoken: line, Detail: brainFailedDetail(out), Scheduling: voice.UrgencyInterrupt}
}

// providerBusyLine is brainFailedLine when the cause is the model's
// provider, not sheepdog: the same offer, after the cause.
var providerBusyLine = brain.Notice{
	English: "Sorry, the model's provider is busy right now. If you say it again in a moment, I'll try.",
	Chinese: "抱歉，模型服务现在很忙。过一会儿您再说一次，我再试。",
}

// accountFailedDetail is the fallback's facts when the orchestrator's
// provider has an account problem: the spoken line already names it
// and the fix, and calling again does not help.
func accountFailedDetail(out utteranceOutcome) string {
	d := fmt.Sprintf("The orchestrator could not answer the user's words: %s. The line names the service and what the user can do about it. ", failureReason(out.err))
	if out.acted {
		return d + "It had already acted before it failed."
	}
	return d + "Nothing was done; calling to_supervisor again will fail the same way until the account is fixed."
}

// brainFailedDetail is the fallback's facts for the voice: why the turn
// failed, that the user has heard nothing yet, and what calling again
// does (2026-10-08 03:05:00: given only brainFailedLine, the voice said
// nothing and called again, and the call was ignored).
func brainFailedDetail(out utteranceOutcome) string {
	d := fmt.Sprintf("The orchestrator's turn on the user's words failed: %s. The user has heard nothing about it yet. ", failureReason(out.err))
	if out.acted {
		return d + "It had already acted, so it is not run again; it runs on the user's next words."
	}
	return d + "Nothing was done. Calling to_supervisor again, with no new words from the user, retries their words once."
}

// brainFailedLine is the whole answer when the orchestrator errored or timed
// out on an utterance. The code cannot tell what the words asked for —
// that is the orchestrator's work — so it does not answer a question it may not
// have been asked: no roster, no "no change" (2026-09-24 18:16:43, "I
// want to know the detail of the glitches" got "No change since I last
// checked: Four agents: …"), no "the orchestrator is off" (the user then
// asked "do you mean the orchestrator is off?"). One short sentence for the ear
// (prose.EarLine's caps) that says so and offers the retry. The offer is
// no yes/no question on purpose: a bare "yes" answers an open worker
// prompt on the fast path, so "Shall I try again?" could approve one.
//
// The retry offer is addressed to the user ("if you say it again"), not
// phrased as an imperative the voice could take for itself: on
// 2026-10-08 03:05:00 "…but ask me again and I'll try once more." in the
// result's facts was followed by the voice calling to_supervisor again
// instead of speaking (rerelay.go).
const brainFailedLine = "Sorry, I couldn't get an answer just now. If you say it again, I'll try once more."

// markMentioned records that the panes were just spoken about: the
// normal level announces their finish for RecentWindow afterwards.
func (s *Supervisor) markMentioned(panes []string) {
	now := s.cfg.Now()
	s.mu.Lock()
	for _, id := range panes {
		s.mentioned[id] = now
	}
	s.mu.Unlock()
}

// mentionedIn marks every agent the sentence names by alias, so a reply
// that talked about an agent counts as dealing with it exactly as a
// spoken briefing does.
func (s *Supervisor) mentionedIn(spoken string) {
	if spoken == "" {
		return
	}
	s.noteNamesSaid(spoken)
	lower := strings.ToLower(spoken)
	var panes []string
	for _, row := range s.store.List() {
		if row.Alias != "" && strings.Contains(lower, strings.ToLower(row.Alias)) {
			panes = append(panes, row.PaneID)
		}
	}
	s.markMentioned(panes)
}

// sendInstruction creates the in-flight send_instruction action and
// sends text to the pane as typed input (D4: echo, send, cancellable);
// the action is created before the send so a cancel racing it still
// interrupts the pane. It returns what to say and, on failure, the send
// error (an agent at a prompt is reported through reportBlocked).
//
// Before anything is typed it reads the pane's screen (menuOnScreen):
// typed text ends with Enter, and on a menu that Enter picks the option
// under the cursor.
func (s *Supervisor) sendInstruction(ctx context.Context, row state.Agent, text, echo string) (voice.ToolResult, error) {
	alias := aliasOr(state.Say(row))
	// Looked at with the pane lock held: another send can hold it for 30 s.
	ps := s.paneSend(row.PaneID)
	ps.Lock()
	if res, err, blocked := s.menuOnScreen(ctx, row); blocked {
		ps.Unlock()
		return res, err
	}
	if err := s.checkTypedInput(ctx, row.PaneID); err != nil {
		ps.Unlock()
		return voice.ToolResult{Spoken: "The terminal may have text being typed. Finish or clear it before sending; nothing was sent.", Scheduling: voice.UrgencyInterrupt}, err
	}

	// The row records the instruction before the RPC, as sendInterrupt
	// marks before its own: a transition the send causes can be handled
	// before Prompt returns, and must find the task it finishes.
	s.mu.Lock()
	if u := utteranceOf(ctx); (u != nil && u.dropped) || ctx.Err() != nil {
		s.mu.Unlock()
		ps.Unlock()
		if err := ctx.Err(); err != nil {
			return voice.ToolResult{}, err
		}
		return voice.ToolResult{}, context.Canceled
	}
	s.lastSubject = row.PaneID
	p := s.newSendInstruction(row.PaneID, text, echo)
	s.setPending(p)
	task, now := s.cfg.Redactor.String(factory.GoalLine(withoutSignOff(text))), s.cfg.Now()
	prev, hadRow := s.store.Get(row.PaneID)
	if _, uerr := s.store.Update(row.PaneID, func(a *state.Agent) { a.CurrentTask, a.LastInteraction = task, &now }); uerr != nil {
		s.log.Log(logSource, "supervisor.state_error", row.PaneID, map[string]any{"error": uerr.Error()})
	}
	s.invalidateBriefingLocked()
	sctx, flight := s.beginSendLocked(ctx, row.PaneID)
	s.mu.Unlock()

	slash := isSlashCommand(text)
	if slash {
		s.cfg.WorkerLog.Invalidate(row.PaneID)
	}
	err := s.prompt(sctx, row, text)
	if slash {
		s.cfg.WorkerLog.Invalidate(row.PaneID)
	}

	s.mu.Lock()
	// A dropped utterance's Prompt that failed before writing on the wire
	// sent nothing and clears its pending action; if the request had already
	// been written (ErrNoReply), or if Stop aborted a send whose utterance
	// was not dropped, keep the pending action for resolveStop to settle.
	byStop := s.endSendLocked(row.PaneID, flight) && (flight.utt == nil || !flight.utt.dropped || errors.Is(err, herdr.ErrNoReply))
	if err != nil {
		if hadRow {
			// Undo the mark unless a transition has moved the row on.
			_, _ = s.store.Update(row.PaneID, func(a *state.Agent) {
				if a.CurrentTask == task && a.LastInteraction != nil && a.LastInteraction.Equal(now) {
					a.CurrentTask, a.LastInteraction = prev.CurrentTask, prev.LastInteraction
				}
			})
			s.invalidateBriefingLocked()
		}
		// A send the stop procedure aborted leaves its pending action
		// for the stop to settle (it may need to interrupt the pane).
		if cur, has := s.store.Pending(); has && cur.ID == p.ID && !byStop {
			// For no reply the text may be typed already; the action's cancel has nothing to interrupt.
			reason := "send_failed"
			if errors.Is(err, herdr.ErrNoReply) {
				reason = "send_no_reply"
			}
			s.clearPending(p, reason)
		}
	}
	s.mu.Unlock()
	// Nothing below holds the pane's send lock: the reads that follow
	// would keep a Stop waiting behind them.
	ps.Unlock()

	if errors.Is(err, herdr.ErrNoReply) {
		// Written, but herdr's reply never came: the text may well have
		// arrived (live log 2026-10-27: it had, three times). Look at the
		// screen ourselves; duplicates are acceptable, a lost instruction
		// is not, so the model is told to send again if it is not there.
		s.log.Log(logSource, "supervisor.propose_error", row.PaneID, map[string]any{"stage": "send_no_reply", "error": err.Error()})
		return s.unconfirmedSend(ctx, row, text, alias), nil
	}
	if err != nil {
		if errors.Is(err, herdr.ErrAgentBlocked) {
			return s.reportBlocked(ctx, row), err
		}
		s.log.Log(logSource, "supervisor.propose_error", row.PaneID, map[string]any{"stage": "send", "error": err.Error()})
		if errors.Is(err, ErrNoSuchAgent) || errors.Is(err, ErrOtherAgent) {
			return voice.ToolResult{Spoken: alias + " is not in its terminal any more, so nothing was typed.", Scheduling: voice.UrgencyInterrupt}, err
		}
		return voice.ToolResult{Spoken: notSentLine(err, "I could not send that to "+alias+"."), Scheduling: voice.UrgencyInterrupt}, err
	}
	return voice.ToolResult{Spoken: echo + " Sent.", Scheduling: voice.UrgencyInterrupt}, nil
}

// unconfirmedSend words the outcome of a prompt that was written to herdr
// but never answered. It reads the pane and looks for the start of the
// instruction: on the screen means it arrived; otherwise it may still have.
func (s *Supervisor) unconfirmedSend(ctx context.Context, row state.Agent, text, alias string) voice.ToolResult {
	probe := strings.Join(strings.Fields(withoutSignOff(text)), " ")
	if len(probe) > 60 {
		probe = probe[:60]
	}
	if read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines); err == nil && probe != "" &&
		strings.Contains(strings.Join(strings.Fields(read.Text), " "), probe) {
		return voice.ToolResult{Spoken: "Herdr did not confirm it, but the instruction is on " + alias + "'s screen, so it arrived. Do not send it again.", Scheduling: voice.UrgencyInterrupt}
	}
	brain.Unconfirmed(ctx)
	return voice.ToolResult{Spoken: "Herdr did not confirm the send to " + alias + ", so the instruction may have arrived. Check its screen with read_screen; if the instruction is not there, send it again.", Scheduling: voice.UrgencyInterrupt}
}

// ErrMenuOnScreen is an instruction that was not typed because the
// pane's screen shows a menu or prompt (menuOnScreen).
var ErrMenuOnScreen = errors.New("menu on screen")

// ErrNoInputLine is words not typed to an agent in an unknown state, with no input line on its screen.
var ErrNoInputLine = errors.New("no input line on screen")

func noInputLine(name string) string {
	return "I can't tell whether " + name + " is ready for words, so nothing was typed. Answer it in its terminal."
}

// openMenu reads the pane before words are typed into it: by the voice
// (menuOnScreen) or in the agent window (WindowPrompt). Tier-3
// bench 2026-10-03, finding 4: herdr reported Codex's "update available"
// menu as idle, the instruction was typed into it, and the Enter that
// ends every typed instruction chose "Update now": Codex ran its
// installer. Whatever a menu looks like — an approval prompt, a CLI's
// own update, "what's new" or model picker screen — ParsePrompt sees a
// cursor on one of two or more options at the end of the screen. Then
// nothing is typed. By voice, on a pane herdr reports blocked the menu becomes the
// pending question (as reportBlocked does after agent_blocked); on any
// other pane the fact goes back to the orchestrator, which decides what to tell
// the user (supervisor.instruction_blocked_by_menu). A screen that cannot
// be read does not stop the instruction: herdr's own agent_blocked
// refusal still stands behind it. That refusal needs a known state: with an
// unknown one the screen must show an input line (herdr.TakesText).
//
// Campaign D N6: right after the user declined a prompt, the old menu
// may still be drawn (the tier-1 sim kept it; a real CLI may not have
// redrawn yet), and the guard refused the follow-up instruction 20 times
// in 7 of 130 runs. So within declineRecheckWindow of a decline on the
// pane the screen is read once more after declineRecheckDelay; if the
// menu is gone the instruction goes, and if the declined menu is still
// there the orchestrator is told exactly that — it may be a stale picture —
// instead of a bare "showing a menu" (declined).
func (s *Supervisor) openMenu(ctx context.Context, row state.Agent) (prompt herdr.Prompt, declined *declineMark, err error) {
	if prompt, err = s.menuOf(ctx, row); !errors.Is(err, ErrMenuOnScreen) {
		return prompt, nil, err
	}
	if s.blockedNow(ctx, row.PaneID) {
		return prompt, nil, herdr.ErrAgentBlocked
	}
	s.mu.Lock()
	mark, has := s.declined[row.PaneID]
	s.mu.Unlock()
	if has && s.cfg.Now().Sub(mark.at) <= declineRecheckWindow {
		declined = &mark
		select {
		case <-ctx.Done():
		case <-time.After(declineRecheckDelay):
		}
		if prompt, err = s.menuOf(ctx, row); err == nil {
			s.log.Log(logSource, "supervisor.menu_gone_after_decline", row.PaneID, map[string]any{"agent": aliasOr(row.Alias)})
		}
	}
	return prompt, declined, err
}

// menuOnScreen refuses an instruction while a menu is open (openMenu).
func (s *Supervisor) menuOnScreen(ctx context.Context, row state.Agent) (voice.ToolResult, error, bool) {
	prompt, declined, err := s.openMenu(ctx, row)
	alias := aliasOr(state.Say(row))
	switch {
	case err == nil:
		return voice.ToolResult{}, nil, false
	case errors.Is(err, herdr.ErrAgentBlocked):
		if len(prompt.Options) == 0 {
			return s.reportBlocked(ctx, row), err, true
		}
		return s.pendingFromPrompt(ctx, row, prompt), err, true
	case errors.Is(err, ErrNoInputLine):
		return voice.ToolResult{Spoken: noInputLine(alias), Scheduling: voice.UrgencyInterrupt}, err, true
	}
	var labels []string
	for _, o := range prompt.Answers() {
		labels = append(labels, fmt.Sprintf("%q", o.Label))
	}
	fact := alias + " is showing a menu"
	if q := strings.TrimSpace(prompt.Question); q != "" {
		fact += ", " + fmt.Sprintf("%q", q)
	}
	fact += ", with the options " + strings.Join(labels, ", ") + "; nothing was typed."
	stale := declined != nil && sameQuestion(s.cfg.Redactor.String(prompt.Phrase()), declined.question)
	if stale {
		fact += fmt.Sprintf(" It is the menu the user declined %d s ago, still on screen after the decline was sent: it may be a stale picture that has not redrawn, and herdr reports %s %s, not blocked.", int(s.cfg.Now().Sub(declined.at).Seconds()), alias, row.State)
	}
	s.log.Log(logSource, "supervisor.instruction_blocked_by_menu", row.PaneID, map[string]any{
		"agent": aliasOr(row.Alias), "state": string(row.State), "question": prompt.Question, "options": labels, "after_decline": stale,
	})
	return voice.ToolResult{Spoken: fact, Scheduling: voice.UrgencyInterrupt}, ErrMenuOnScreen, true
}

// declineMark is a prompt the user declined: when, and its question
// (the pending action's, herdr.Prompt.Phrase).
type declineMark struct {
	at       time.Time
	question string
}

// declineRecheckWindow is how long after a decline the menu guard reads
// the screen twice; declineRecheckDelay is the wait between the reads
// (the sims redraw 300 ms after keys).
const (
	declineRecheckWindow = 30 * time.Second
	declineRecheckDelay  = 500 * time.Millisecond
)

// menuOf reads the pane and parses a menu at its end (ErrMenuOnScreen).
func (s *Supervisor) menuOf(ctx context.Context, row state.Agent) (herdr.Prompt, error) {
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if prompt, open := herdr.Screens(row.Kind).OpenMenu(read.Text); err == nil && open {
		return prompt, ErrMenuOnScreen
	}
	if err == nil && herdr.Screens(row.Kind).BoxAsks(read.Text) {
		return herdr.Prompt{}, herdr.ErrAgentBlocked // whatever state is known: herdr's own refusal needs a reported one
	}
	if known := row.State != "" && row.State != herdr.StateUnknown; known || err == nil && herdr.Screens(row.Kind).TakesText(read.Text) {
		return herdr.Prompt{}, nil
	}
	return herdr.Prompt{}, ErrNoInputLine
}

// sameQuestion reports whether two prompt questions read the same
// (case and spacing aside); two empty questions count as the same.
func sameQuestion(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	return norm(a) == norm(b)
}

// blockedNow reports whether the pane is blocked: in the state table, or
// in herdr's own list when the table has not seen the block yet.
func (s *Supervisor) blockedNow(ctx context.Context, paneID string) bool {
	if cur, ok := s.store.Get(paneID); ok && cur.State == herdr.StateBlocked {
		return true
	}
	agents, err := s.herdr.ListAgents(ctx)
	if err != nil {
		return false
	}
	for _, a := range agents {
		if a.PaneID == paneID {
			return a.Status == herdr.StateBlocked
		}
	}
	return false
}

// reportBlocked handles agent.prompt being refused with agent_blocked: the
// agent is at a prompt we have not announced yet. It reads the screen and
// turns it into the pending question.
func (s *Supervisor) reportBlocked(ctx context.Context, row state.Agent) voice.ToolResult {
	alias := aliasOr(state.Say(row))
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		return voice.ToolResult{Spoken: alias + " is waiting at a prompt first, but I could not read it.", Scheduling: voice.UrgencyInterrupt}
	}
	prompt, ok := s.parsePrompt(ctx, row.PaneID, read.Text)
	if !ok {
		how := "; answer that before a new instruction."
		if herdr.Screens(row.Kind).BoxAsks(read.Text) {
			how = "; answer it in its terminal."
		}
		return voice.ToolResult{Spoken: alias + " is waiting at a prompt first" + how, Scheduling: voice.UrgencyInterrupt}
	}
	return s.pendingFromPrompt(ctx, row, prompt)
}

// pendingFromPrompt records the prompt on a blocked pane as the pending
// question and says it, asking for its answer first. The result goes to
// the orchestrator, not to the user: the question counts as told only once
// a reply that states it is delivered (displaced.go). In a muted space it
// stays held until then (a reply that states it promotes it), so nothing
// the user says before that can answer it.
func (s *Supervisor) pendingFromPrompt(ctx context.Context, row state.Agent, prompt herdr.Prompt) voice.ToolResult {
	alias := aliasOr(state.Say(row))
	s.recordBlock(row.PaneID, s.cfg.Redactor.String(prompt.Phrase()), false)
	muted := s.paneMuted(ctx, row.PaneID) // outside s.mu: it may read herdr
	s.mu.Lock()
	// Only from now: the words that led to this call came before it and
	// cannot answer it (inputs.go's promptSinceLocked).
	now := s.cfg.Now()
	p := s.newAnswerPrompt(row.PaneID, prompt, alias, now)
	s.promptSeenAt[row.PaneID] = now
	spoken := s.setPendingMuted(p, muted)
	s.mu.Unlock()
	if muted {
		spoken += " It is in a muted space; the user can answer it on the phone, or by voice once you have told them."
	}
	return voice.ToolResult{Spoken: spoken + " Answer that first.", Clarify: true, Scheduling: voice.UrgencyInterrupt}
}

// answerKeys sends keys to the pending prompt's pane, clears the slot
// (pending.confirmed {via}, with extra fields such as a tap's option) and
// starts the post-answer poll (reprompt.go): herdr may already be showing
// the next prompt within its own poll window with no state change in
// between. ok reports whether the keys were sent. Caller holds
// s.paneSend(p.PaneID) and s.mu (released across SendKeys and re-taken).
func (s *Supervisor) answerKeys(ctx context.Context, p state.PendingAction, keys []string, label string, say func(label string) string, via string, extra map[string]any) (voice.ToolResult, bool) {
	alias := s.sayOf(p.PaneID)

	// The answer is recorded before the keys go out, as sendInterrupt
	// marks before its own RPC: the transition they cause (blocked ->
	// done, or a new prompt) can be handled before SendKeys returns, and
	// must see this block answered, not have its own overwritten.
	now := s.cfg.Now()
	answerVia := "voice"
	if via == "tap" {
		answerVia = "tap"
	}
	var seenAt time.Time
	var prevBlock state.Block
	hadBlock := false
	prevInteraction := (*time.Time)(nil)
	if _, err := s.store.Update(p.PaneID, func(a *state.Agent) {
		prevInteraction = a.LastInteraction
		if a.LastBlock != nil {
			prevBlock, hadBlock, seenAt = *a.LastBlock, true, a.LastBlock.SeenAt
			a.LastBlock.Answered = true
			a.LastBlock.Answer = label
			a.LastBlock.Via = answerVia
		}
		a.LastInteraction = &now
	}); err != nil {
		s.log.Log(logSource, "supervisor.state_error", p.PaneID, map[string]any{"error": err.Error()})
	}
	prevSeen, hadSeen := s.promptSeenAt[p.PaneID]
	// Answered: the next prompt on this pane appeared after now, even if
	// it reads the same (inputs.go's promptSinceLocked).
	delete(s.promptSeenAt, p.PaneID)
	prevDecl, hadDecl := s.declined[p.PaneID]
	declined := declines(p, keys)
	if declined {
		if s.declined == nil {
			s.declined = map[string]declineMark{}
		}
		s.declined[p.PaneID] = declineMark{at: now, question: p.Question}
	}
	s.invalidateBriefingLocked()
	s.mu.Unlock()
	err := s.sendAnswer(ctx, p, keys)
	s.mu.Lock()
	if err != nil {
		// Undo what is still ours: a transition that moved the pane on
		// while the keys were in flight keeps its own record.
		_, _ = s.store.Update(p.PaneID, func(a *state.Agent) {
			if hadBlock && a.LastBlock != nil && a.LastBlock.SeenAt.Equal(seenAt) && a.LastBlock.Answer == label && a.LastBlock.Via == answerVia {
				*a.LastBlock = prevBlock
			}
			if a.LastInteraction != nil && a.LastInteraction.Equal(now) {
				a.LastInteraction = prevInteraction
			}
		})
		if hadSeen {
			if _, ok := s.promptSeenAt[p.PaneID]; !ok {
				s.promptSeenAt[p.PaneID] = prevSeen
			}
		}
		if declined {
			if cur, ok := s.declined[p.PaneID]; ok && cur.at.Equal(now) {
				if hadDecl {
					s.declined[p.PaneID] = prevDecl
				} else {
					delete(s.declined, p.PaneID)
				}
			}
		}
		s.invalidateBriefingLocked()
		s.log.Log(logSource, "supervisor.confirm_error", p.PaneID, map[string]any{"id": p.ID, "keys": keys, "error": err.Error()})
		otherwise := "I could not send that to " + alias + "."
		if p.Button != "" {
			otherwise = pickLang(s.ceoChineseLocked(), "I could not finish the answer to "+alias+", so I stopped. Look at the boxes and answer it in the terminal.", "我没能答完"+alias+"的问题，所以停下了。请在终端里查看选项并回答。")
		}
		if p.PayloadText != "" {
			otherwise = pickLang(s.ceoChineseLocked(), "I could not finish the answer to "+alias+", so I stopped. Look at the question and answer it in the terminal.", "我没能答完"+alias+"的问题，所以停下了。请在终端里查看问题并回答。")
		}
		return voice.ToolResult{Spoken: notSentLine(err, otherwise), Scheduling: voice.UrgencyInterrupt}, false
	}
	// The voice's slot is cleared only when it held this question: a
	// tap on a question the voice moved past leaves the voice on its own.
	if cur, has := s.store.Pending(); has && cur.ID == p.ID {
		if err := s.store.ClearPending(); err != nil {
			s.log.Log(logSource, "supervisor.state_error", p.PaneID, map[string]any{"error": err.Error()})
		}
	}
	s.dropQuestionLocked(p)
	if e := s.told.told[keyOf(p)]; e != nil {
		e.closedAfter = 0
	}
	if s.answeredPrompt == nil {
		s.answeredPrompt = map[string]string{}
	}
	s.answeredPrompt[p.PaneID] = p.ID
	s.invalidateBriefingLocked()
	s.lastSubject = p.PaneID
	confirmed := map[string]any{"id": p.ID, "answer": label, "keys": keys, "via": via}
	for k, v := range extra {
		confirmed[k] = v
	}
	s.log.Log(logSource, "pending.confirmed", p.PaneID, confirmed)
	s.startRepromptLocked(p.PaneID)
	return voice.ToolResult{Spoken: say(label), Scheduling: voice.UrgencyInterrupt}, true
}

// onOneComputer keeps the rows of the computer whose agents the name fits
// best: the exact spoken name, then an alias as the roster spells it, then
// all its words. ok is false when it fits agents of two computers alike:
// which one is meant has to be asked.
func onOneComputer(rows []state.Agent, name string, coordinators map[string]state.Agent) (kept []state.Agent, ok bool) {
	name = strings.TrimSpace(name)
	for _, fits := range []func(state.Agent) bool{
		func(r state.Agent) bool {
			return strings.EqualFold(state.Say(r), name) || state.Slug(name) != "" && state.Slug(state.Say(r)) == state.Slug(name)
		},
		func(r state.Agent) bool { return r.Alias == name },
		func(r state.Agent) bool { return hasWords(r, coordinators[r.PaneID].Alias, name) },
	} {
		on := map[string]bool{}
		for _, r := range rows {
			if fits(r) {
				on[r.Computer] = true
			}
		}
		if len(on) > 0 {
			return slices.DeleteFunc(slices.Clone(rows), func(r state.Agent) bool { return !on[r.Computer] }), len(on) == 1
		}
	}
	return rows, true
}

// hasWords reports whether all words of name are in the agent's names.
func hasWords(r state.Agent, coordinator, name string) bool {
	names := strings.ToLower(strings.Join([]string{r.Alias, state.Say(r), r.Title, coordinator}, " "))
	words := nameTokens(name)
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(names, w) })
}

// findAlias matches an alias exactly, then by slug, then by prefix or
// containment when that is unambiguous.
func findAlias(rows []state.Agent, name string) (state.Agent, bool) {
	hit, ok, _ := matchAlias(rows, name, nil)
	return hit, ok
}

func matchAlias(rows []state.Agent, name string, coordinators map[string]state.Agent) (state.Agent, bool, bool) {
	lname := strings.ToLower(name)
	slug := state.Slug(name)
	rows, one := onOneComputer(rows, name, coordinators)
	if !one {
		return state.Agent{}, false, true
	}
	for _, r := range rows {
		if strings.ToLower(r.Alias) == lname || (slug != "" && r.Alias == slug) {
			return r, true, false
		}
	}
	// The spoken name ("README Claude"), then the session title alone
	// ("the README one"), when exactly one agent has it.
	ambiguous := false
	for i, key := range []func(state.Agent) string{state.Say, func(a state.Agent) string { return a.Title }} {
		var hit state.Agent
		hits := 0
		project := false
		for _, r := range rows {
			k := key(r)
			if k != "" && (strings.EqualFold(k, strings.TrimSpace(name)) || slug != "" && state.Slug(k) == slug) ||
				i == 1 && slug != "" && coordinators[r.PaneID].Alias == slug {
				hit, hits = r, hits+1
				project = project || strings.HasPrefix(r.PaneID, factoryPanePrefix)
			}
		}
		if hits == 1 {
			return hit, true, false
		}
		if hits > 1 && project {
			return state.Agent{}, false, true
		}
		ambiguous = ambiguous || hits > 1
	}
	var hit state.Agent
	hits := 0
	for _, r := range rows {
		if slug != "" && strings.Contains(r.Alias, slug) || r.Computer != "" && hasWords(r, "", name) {
			hit, hits = r, hits+1
		}
	}
	if hits == 1 {
		return hit, true, false
	}
	return state.Agent{}, false, ambiguous || hits > 1
}
