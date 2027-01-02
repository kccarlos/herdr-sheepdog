package supervisor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
)

// The supervisor's side of a voice call to an agent
// (dev/design/0027-voice-transfer.md): whether the agent can be called, the one
// key that calls it, and what the front desk hears of it afterwards. While the
// front desk is on hold nothing is spoken and no model is asked.
//
// callSide.mu is innermost: under it nothing is called.
type callSide struct {
	calls voicecall.Calls // nil without the feature

	mu     sync.Mutex
	to     state.Agent // the row that Check saw: only this agent gets the key
	onHold bool
	line   string // agy's last line before the key was pressed
	offers map[string]callOffer

	// unsaid are the questions that came while the front desk was on hold, or
	// were not said yet when it went there. Words answer none of them until it is
	// told (displacedLocked). It is under Supervisor.mu.
	unsaid map[promptKey]bool
}

// callOffer is whether the agent in a pane has a line to Sheepdog. That is fixed
// when its program starts; FirstSeen and a while later it is read again.
type callOffer struct {
	firstSeen, at time.Time
	addr          string
	line          bool
}

const (
	offerKeep  = time.Minute
	offerRetry = 5 * time.Second // after a no, which may have been a slow look
	offerWait  = time.Second     // for one look at a process, in GET /api/state
	callKey    = "f6"
	lineRead   = 40 // rows of the screen for agy's last line
	linePauses = 4  // looks, for agy writes after its sockets close
)

// linePause is between two looks. A var so tests can shorten it.
var linePause = 300 * time.Millisecond

// SetCalls attaches the calls. It is called before the first transition.
func (s *Supervisor) SetCalls(calls voicecall.Calls) {
	s.call.calls = calls
	calls.SetHost(callHost{s})
}

// onHold: a call is on, or its key is about to be pressed, and to whom.
func (s *Supervisor) onHold() (pane string, on bool) {
	s.call.mu.Lock()
	defer s.call.mu.Unlock()
	return s.call.to.PaneID, s.call.onHold
}

// inCall: the call is with the agent in this pane.
func (s *Supervisor) inCall(pane string) bool {
	called, on := s.onHold()
	return on && called == pane
}

// callEnv is ctx for opening the pane of a new agent: agy, and no other program,
// is told where its microphone and speaker are. It is ctx itself when there is
// nothing to tell.
func (s *Supervisor) callEnv(ctx context.Context, kind string) context.Context {
	if kind != kindAgy || s.call.calls == nil {
		return ctx
	}
	addr := s.call.calls.Addr()
	if addr == "" {
		return ctx
	}
	return herdr.WithEnv(ctx, map[string]string{voicecall.EnvMic: addr})
}

// paneWithEnv puts a pane with the variables of ctx in the place of first, the
// only pane of a new worktree. When herdr cannot, the agent starts in first and
// has no line.
func (s *Supervisor) paneWithEnv(ctx context.Context, sp Spawner, first herdr.PaneInfo) herdr.PaneInfo {
	pane, err := sp.SplitPane(ctx, first.PaneID, first.Cwd)
	if err != nil || pane.PaneID == "" {
		s.log.Log(logSource, "supervisor.call_env_error", first.PaneID, map[string]any{"error": fmt.Sprint(err)})
		return first
	}
	if pane.Cwd == "" {
		pane.Cwd = first.Cwd
	}
	if c, ok := s.herdr.(Closer); ok {
		if err := c.ClosePane(ctx, first.PaneID); err != nil {
			s.log.Log(logSource, "supervisor.close_error", first.PaneID, map[string]any{"via": "call", "error": err.Error()})
		}
	}
	return pane
}

// CallOffer is the "call" of an agent in /api/state, nil when nothing is shown.
func (s *Supervisor) CallOffer(ctx context.Context, row state.Agent) *voicecall.Offer {
	if s.call.calls == nil || row.Kind != kindAgy {
		return nil
	}
	if _, coordinator, ok := s.windowAgent(row.PaneID, false); !ok || coordinator {
		return nil
	}
	cannot := func(reason string) *voicecall.Offer { o := voicecall.Cannot(reason); return &o }
	switch {
	case hc.IsRemote(row.PaneID):
		return cannot(voicecall.RefuseOtherComputer)
	case s.call.calls.Agreement().On && !s.lineSeen(ctx, row):
		return cannot(voicecall.RefuseNoLine)
	case s.asks(row.PaneID) || waitsUnread(row) || row.State == herdr.StateBlocked:
		return cannot(voicecall.RefuseQuestionOpen)
	}
	// Before the agreement no agent has a line: the button is the way to it.
	return &voicecall.Offer{Can: true, Voice: voicecall.VoiceOwn}
}

// lineSeen is hasLine, remembered for a while: /api/state is asked all the time.
func (s *Supervisor) lineSeen(ctx context.Context, row state.Agent) bool {
	c, addr, now := &s.call, s.call.calls.Addr(), s.cfg.Now()
	c.mu.Lock()
	o, ok := c.offers[row.PaneID]
	c.mu.Unlock()
	keep := offerRetry
	if o.line {
		keep = offerKeep
	}
	if ok && o.addr == addr && o.firstSeen.Equal(row.FirstSeen) && now.Sub(o.at) < keep {
		return o.line
	}
	ctx, cancel := context.WithTimeout(ctx, offerWait)
	defer cancel()
	line := s.hasLine(ctx, row)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.offers == nil {
		c.offers = map[string]callOffer{}
	}
	for pane, o := range c.offers { // panes that are gone
		if now.Sub(o.at) >= offerKeep {
			delete(c.offers, pane)
		}
	}
	c.offers[row.PaneID] = callOffer{firstSeen: row.FirstSeen, at: now, addr: addr, line: line}
	return line
}

// hasLine: the agent's own program was started with the address of now. An agy
// without it would open the microphone of this computer.
func (s *Supervisor) hasLine(ctx context.Context, row state.Agent) bool {
	addr := s.call.calls.Addr()
	pid := s.paneRoots(ctx, row).PID // never the shell
	if addr == "" || pid <= 0 {
		return false
	}
	got, err := voicecall.MicAddr(pid)
	return err == nil && got == addr
}

// callHost is the supervisor as the calls see it.
type callHost struct{ s *Supervisor }

var _ voicecall.Host = callHost{}

// Check implements voicecall.Host.
func (h callHost) Check(ctx context.Context, pane string) (voicecall.Agent, error) {
	s := h.s
	row, tracked := s.store.Get(pane)
	if !tracked {
		return voicecall.Agent{}, ErrNoSuchAgent
	}
	to := voicecall.Agent{Spoken: aliasOr(state.Say(row)), CanInterrupt: s.cfg.WorkerLog.AgyFullDuplex()}
	if _, coordinator, ok := s.windowAgent(pane, false); !ok || coordinator || row.Kind != kindAgy {
		return to, voicecall.Refuse(voicecall.RefuseNotSupported)
	}
	if hc.IsRemote(pane) {
		return to, voicecall.Refuse(voicecall.RefuseOtherComputer)
	}
	screen, err := s.mayCall(ctx, row)
	if err != nil {
		return to, err
	}
	if m := reAgyVersion.FindStringSubmatch(screen); m != nil {
		to.Version = m[1]
	}
	s.call.mu.Lock()
	s.call.to = row
	s.call.mu.Unlock()
	return to, nil
}

// reAgyVersion is in the banner agy starts with, while that is on the screen.
var reAgyVersion = regexp.MustCompile(`\bAntigravity CLI (\d+(?:\.\d+)+)\b`)

// mayCall checks that the key may go to this agent, and no other, now, and
// returns its screen. An agent at work can be called; one that asks something, or
// whose screen shows a menu, unsent words or nothing we know, cannot.
func (s *Supervisor) mayCall(ctx context.Context, row state.Agent) (screen string, err error) {
	refuse := func(reason string) (string, error) { return "", voicecall.Refuse(reason) }
	now, ok := s.store.Get(row.PaneID)
	if _, coordinator, own := s.windowAgent(row.PaneID, false); !own || coordinator {
		return refuse(voicecall.RefuseNotSupported) // the factory's
	}
	if !ok || now.Kind != row.Kind || !now.FirstSeen.Equal(row.FirstSeen) {
		return "", ErrNoSuchAgent
	}
	// The table is behind herdr by the watcher's pause, and a shell that the
	// agent left must get no key.
	agents, err := s.herdr.ListAgents(ctx)
	if err != nil {
		return refuse(voicecall.RefuseNotReady)
	}
	i := slices.IndexFunc(agents, func(a herdr.AgentInfo) bool { return a.PaneID == row.PaneID })
	if i < 0 || agents[i].Agent != row.Kind {
		return "", ErrNoSuchAgent
	}
	if !s.hasLine(ctx, now) {
		return refuse(voicecall.RefuseNoLine)
	}
	if s.asks(row.PaneID) || waitsUnread(now) || now.State == herdr.StateBlocked || agents[i].Status == herdr.StateBlocked {
		return refuse(voicecall.RefuseQuestionOpen)
	}
	switch _, _, err := s.openMenu(ctx, now); {
	case errors.Is(err, ErrNoInputLine):
		return refuse(voicecall.RefuseNotReady)
	case err != nil:
		return refuse(voicecall.RefuseQuestionOpen)
	}
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		return refuse(voicecall.RefuseNotReady)
	}
	if stopsAtQuestion(row.Kind, read.Text) {
		return refuse(voicecall.RefuseQuestionOpen)
	}
	// With its colours the words agy suggests are told from words of the user's;
	// without them any words in the box are taken for the user's.
	box := read.Text
	if r, ok := s.herdr.(ANSIReader); ok {
		switch ansi, err := r.ReadANSI(ctx, row.PaneID, herdr.SourceVisible, 0); {
		case err == nil:
			box = ansi.Text
		case !errors.Is(err, ErrANSIUnavailable):
			return refuse(voicecall.RefuseNotReady)
		}
	}
	switch typed, line := herdr.Screens(row.Kind).UnsentInput(box); {
	case !line:
		return refuse(voicecall.RefuseNotReady) // no input box: something no parser knows
	case typed:
		return refuse(voicecall.RefuseTyping)
	}
	return read.Text, nil
}

// PIDs implements voicecall.Host.
func (h callHost) PIDs(pane string) []int {
	s := h.s
	s.call.mu.Lock()
	to := s.call.to
	s.call.mu.Unlock()
	row, ok := s.store.Get(pane)
	if !ok || to.PaneID != pane || !row.FirstSeen.Equal(to.FirstSeen) {
		return nil
	}
	roots := s.paneRoots(s.life, row)
	if !roots.HasPID() {
		return nil
	}
	return s.cfg.WorkerLog.TreePIDs(roots)
}

// Ring implements voicecall.Host. It holds the pane's send lock from the first
// check to the key, so that no other text or key of ours comes between.
func (h callHost) Ring(ctx context.Context, pane string) error {
	s := h.s
	s.call.mu.Lock()
	to := s.call.to
	s.call.mu.Unlock()
	if to.PaneID != pane {
		return ErrNoSuchAgent
	}
	ps := s.paneSend(pane)
	if err := ps.LockCtx(ctx); err != nil {
		return err
	}
	defer ps.Unlock()
	screen, err := s.mayCall(ctx, to)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err // Cancel came during the checks
	}
	s.call.mu.Lock()
	s.call.line = agyLastLine(screen)
	s.call.mu.Unlock()
	if s.stillThere(to) != nil {
		return ErrNoSuchAgent // it left during the checks
	}
	return s.herdr.SendKeys(ctx, pane, callKey)
}

// LastLine implements voicecall.Host. Only a line that came with the call, and
// that is about its voice or the plan, is agy's reason: what its commands print
// stands behind the same mark.
func (h callHost) LastLine(ctx context.Context, pane string) string {
	s := h.s
	s.call.mu.Lock()
	to, before := s.call.to, s.call.line
	s.call.mu.Unlock()
	for try := 0; try < linePauses; try++ {
		if try > 0 {
			select {
			case <-ctx.Done():
				return ""
			case <-time.After(linePause):
			}
		}
		row, ok := s.store.Get(pane)
		if !ok || !row.FirstSeen.Equal(to.FirstSeen) {
			return "" // whose screen is this?
		}
		read, err := s.herdr.Read(ctx, pane, herdr.SourceRecentUnwrapped, lineRead)
		if err != nil {
			return ""
		}
		line := agyLastLine(read.Text)
		if line == "" || line == before {
			continue
		}
		if !reCallReason.MatchString(line) || reCallOver.MatchString(line) {
			return ""
		}
		return s.cfg.Redactor.String(line)
	}
	return ""
}

var (
	reCallReason = regexp.MustCompile(`(?i)\b(voice|audio|microphone|mic|speaker|quota|limit|credits|plan|sign(ed)? in|network|connection)\b`)
	reCallOver   = regexp.MustCompile(`(?i)^(stopped|ended) voice (chat|mode)\.?$`)
)

// agyLastLine is the last row of agy's own ("⎿ …") above its input box, with the
// rows it wraps to.
func agyLastLine(screen string) string {
	lines := strings.Split(reANSI.ReplaceAllString(screen, ""), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		text, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "⎿")
		if !ok {
			continue
		}
		for _, more := range lines[i+1:] {
			more = strings.TrimSpace(more)
			if more == "" || strings.HasPrefix(more, "──") || strings.HasPrefix(more, "●") || strings.HasPrefix(more, ">") {
				break
			}
			text += " " + more
		}
		return strings.Join(strings.Fields(text), " ")
	}
	return ""
}

// Held implements voicecall.Host.
func (h callHost) Held(c voicecall.Call) {
	s := h.s
	s.call.mu.Lock()
	s.call.onHold = true
	s.call.mu.Unlock()
	// What was said before the call answers nothing that comes in it or after it.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeVoiceLocked()
	for _, in := range s.inputs {
		in.used = true
	}
	s.relayedSeq, s.pushSeq = s.inputSeq, s.inputSeq
	s.resetConfirm = nil
	s.syncToldLocked()
	open := s.openKeysLocked()
	maps.DeleteFunc(s.call.unsaid, func(k promptKey, _ bool) bool { _, still := open[k]; return !still })
	for _, q := range open {
		if !s.toldOpenLocked(q) {
			s.noteUnsaidLocked(q)
		}
	}
	s.disarmRelayLocked()
}

// noteUnsaidLocked remembers a question that the user was not told. Caller holds
// s.mu.
func (s *Supervisor) noteUnsaidLocked(q state.PendingAction) {
	if s.call.unsaid == nil {
		s.call.unsaid = map[promptKey]bool{}
	}
	s.call.unsaid[keyOf(q)] = true
}

// unsaidLocked: p is a question of a call's time, and the words of in began
// before it was told. A tap is on its card, which says it. Caller holds s.mu.
func (s *Supervisor) unsaidLocked(p state.PendingAction, in *shepherdInput) bool {
	k := keyOf(p)
	if !s.call.unsaid[k] || p.Kind != state.PendingAnswerPrompt || in == nil || in.kind == InputTap {
		return false
	}
	if e := s.told.told[k]; e != nil && e.closedAt.IsZero() && !e.mention && in.began > e.readSeq {
		return false
	}
	st, ok := s.told.stated[k]
	return !ok || st.mention || in.began <= st.seq
}

// unsaidLine tells a question of a call's time after words that could not be
// about it.
func unsaidLine(summary string, zh bool) string {
	summary = prose.Terminate(summary)
	return pickLang(zh, "I did not send that: this question came while you were on a call. "+summary+" What is your answer?",
		"刚才的回答我没有发出去：这个问题是你在通话时来的。"+summary+" 你要怎么回答？")
}

// pushDrainer is a Pusher whose queue can be taken back (voice.Switcher).
type pushDrainer interface{ DrainPushes() []voice.QueuedPush }

// Ended implements voicecall.Host.
func (h callHost) Ended(e voicecall.Ended) {
	s := h.s
	pane := e.Call.PaneID
	var queued []voice.QueuedPush
	if d, ok := s.pusher.(pushDrainer); ok {
		queued = d.DrainPushes()
	}
	s.call.mu.Lock()
	s.call.onHold = false
	s.call.mu.Unlock()
	s.mu.Lock()
	for _, q := range queued {
		s.clearFactoryQueuedLocked(q.Text) // said below, by announceFactoryAsks
	}
	s.mu.Unlock()
	for _, q := range queued {
		if q.Urgency == voice.UrgencySilent {
			_ = s.pushTo(q.Text, q.Urgency, q.Tags)
		} else {
			s.push("", notSaid+q.Text, voice.UrgencySilent)
		}
	}
	if !e.On.IsZero() {
		fact := fmt.Sprintf("The user talked with the %s by its own voice from %s to %s. You did not hear it. %s",
			voicecall.AgentName(e.Call.Spoken), e.On.Local().Format("15:04"), e.Off.Local().Format("15:04"), s.agentNowWords(pane))
		s.push("", fact, voice.UrgencySilent)
		s.tellBrain(fact)
	}
	say := ""
	if !voicecall.Chosen(e.Call.Reason) {
		say = voicecall.EndText(e.Call.Reason, e.Call.Spoken, "") // the screen has agy's own words
	}
	about, waiting, tags := s.waitingWords()
	if say = strings.TrimSpace(say + " " + waiting); say != "" {
		s.pushTagged(about, say, voice.UrgencyIdle, fromDaemon(tags))
	}
	if e.Call.Reason != voicecall.ReasonRestarted {
		s.announceFactoryAsks()
	}
}

func (s *Supervisor) agentNowWords(pane string) string {
	row, ok := s.store.Get(pane)
	switch {
	case !ok || row.Kind == "" || row.State == herdr.StateUnknown:
		return "It is no longer running."
	case s.asks(pane) || row.State == herdr.StateBlocked || waitsUnread(row):
		return "It is waiting for an answer now."
	case row.State == herdr.StateWorking:
		return "It is working now."
	}
	return "It is not working now."
}

// waitingWords is the one sentence about the questions that are open after a
// call, "" when there is none. A single one is said itself, with the tags that
// make it told; of several only the number is, and no words answer one of them
// before it is told.
func (s *Supervisor) waitingWords() (pane, line string, tags map[string]any) {
	var open []state.PendingAction
	for _, q := range s.store.Questions() {
		if !q.Held && !s.heldQuestion(q.ID) && !s.paneMutedCached(q.PaneID) {
			open = append(open, q)
		}
	}
	words := []string{"Two", "Three", "Four", "Five"}
	switch n := len(open); {
	case n == 0:
		return "", "", nil
	case n == 1:
		return open[0].PaneID, prose.Terminate(open[0].SpokenSummary), map[string]any{tagPendingID: open[0].ID, "needs_user": true}
	case n-2 < len(words):
		return "", words[n-2] + " agents are waiting for you.", nil
	}
	return "", "Several agents are waiting for you.", nil
}

// notSaid stands before a line that the front desk knows and did not say.
const notSaid = "While the user was on a call this was not said to them: "

// pushOnHold is a line that would be spoken while a call is on. The front desk
// gets it as silent context, but nothing about the agent of the call.
func (s *Supervisor) pushOnHold(called, pane, text string) bool {
	if strings.HasPrefix(pane, factoryPanePrefix) {
		return false // the factory's question is read out after the call
	}
	if pane != "" && pane == called {
		s.log.Log(logSource, "supervisor.push_quiet", pane, map[string]any{"reason": "call"})
		return true
	}
	s.log.Log(logSource, "supervisor.push_quiet", pane, map[string]any{"text": text, "reason": "call"})
	return s.pushTagged(pane, notSaid+text, voice.UrgencySilent, fromDaemon(nil))
}

// logAnswered notes that a question of the agent in the call is closed: by a tap,
// or in the call, where nobody here knows what was said.
func (s *Supervisor) logAnswered(pane, id, how string) {
	if s.inCall(pane) {
		s.log.Log(logSource, voicecall.LogType, pane, map[string]any{"question": id, "answered": how})
	}
}
