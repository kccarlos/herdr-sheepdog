package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

var errNoCoordinatorDialog = fmt.Errorf("%w: the factory coordinator has no pending dialog to answer", brain.ErrNotPermitted)

func (h brainHost) sayToProject(ctx context.Context, id, text string) (string, error) {
	f, ok := h.s.cfg.Factory.(interface {
		SayByID(context.Context, string, string, string) (factory.ProjectHead, error)
	})
	if !ok {
		return "", errors.New("factory is not available")
	}
	var heard string
	h.s.mu.Lock()
	if u := utteranceOf(ctx); u != nil {
		if u.dropped {
			h.s.mu.Unlock()
			return "", context.Canceled
		}
		heard = u.text
	}
	h.s.mu.Unlock()
	p, err := f.SayByID(ctx, id, text, heard)
	if err != nil {
		return "", err
	}
	h.s.setSubject(factoryPanePrefix + id)
	switch {
	case p.State == "stopped":
		return p.Name + " is stopped. It gets this when you resume it.", nil
	case p.CoordinatorPane == "":
		return "The " + p.Name + " coordinator is not running. It gets this when it is back.", nil
	default:
		return "Told the " + p.Name + " factory.", nil
	}
}

type brainRoster struct {
	listed, finished []state.Agent
	heads            map[string]factory.ProjectHead
	coordinators     map[string]state.Agent
}

func (h brainHost) roster() brainRoster {
	rows := h.s.store.List()
	heads := h.projectHeads()
	r := brainRoster{heads: map[string]factory.ProjectHead{}, coordinators: map[string]state.Agent{}}
	r.listed = slices.DeleteFunc(rows, func(row state.Agent) bool {
		return row.Labels["sheepdog.project"] != "" || slices.ContainsFunc(heads, func(p factory.ProjectHead) bool {
			return p.CoordinatorPane == row.PaneID
		})
	})
	for _, p := range heads {
		row := projectRow(p)
		pane := row.PaneID
		r.heads[pane] = p
		if p.State == "finished" {
			r.finished = append(r.finished, row)
			continue
		}
		if coord, _ := h.s.store.Get(p.CoordinatorPane); blockedCoordinator(p, coord) {
			r.coordinators[pane] = coord
		}
		r.listed = append(r.listed, row)
	}
	return r
}

func projectRow(p factory.ProjectHead) state.Agent {
	name := cmp.Or(p.Name, factory.ProjectName(p.ID, p.Folder))
	// The full suffix keeps aliases distinct for projects with the same name.
	alias := state.Slug(name+"-factory") + "-" + state.Slug(strings.TrimPrefix(p.ID, "proj-"))
	return state.Agent{PaneID: factoryPanePrefix + p.ID, Alias: alias, Title: name, Spoken: "the " + name + " factory", Kind: "factory"}
}

func blockedCoordinator(p factory.ProjectHead, row state.Agent) bool {
	return p.State == "running" && row.PaneID != "" && p.CoordinatorPane == row.PaneID &&
		row.State == herdr.StateBlocked && cmp.Or(row.Labels["sheepdog.project"], p.ID) == p.ID &&
		cmp.Or(row.Labels["sheepdog.role"], flow.RoleCoordinator) == flow.RoleCoordinator
}

func (h brainHost) projectHeads() []factory.ProjectHead {
	if f, ok := h.s.cfg.Factory.(factoryBoard); ok {
		return f.ProjectHeads()
	}
	return nil
}

func (h brainHost) projectHead(id string) factory.ProjectHead {
	for _, head := range h.projectHeads() {
		if head.ID == id {
			return head
		}
	}
	return factory.ProjectHead{}
}

func (h brainHost) openAsks(projects bool) []flow.Ask {
	if projects {
		return h.s.cfg.Factory.Asks(true)
	}
	return nil
}

func (h brainHost) rosterInfo(r brainRoster, row state.Agent, asks []flow.Ask, pending state.PendingAction, has bool) brain.AgentInfo {
	p, project := r.heads[row.PaneID]
	if !project {
		return h.info(row, pending, has)
	}
	asks = projectAsks(asks, p.ID)
	redact := h.s.cfg.Redactor.String
	text := fmt.Sprintf("Goal: %q. %s.", workerlog.Clip(redact(factory.GoalLine(p.Goal)), 80), projectCounts(p, len(asks)))
	text += blockedWords(p, redact)
	if len(asks) > 0 {
		text += fmt.Sprintf(" Open ask: %q", workerlog.Clip(redact(asks[0].Question), 75))
	}
	info := brain.AgentInfo{PaneID: row.PaneID, Alias: row.Alias, Spoken: row.Spoken, Kind: row.Kind, State: p.State, Project: true, Task: text}
	if coord, ok := r.coordinators[row.PaneID]; ok {
		info.Pending = h.info(coord, pending, has).Pending
		return info
	}
	h.s.mu.Lock()
	q, why := h.s.spokenAskLocked(h.s.utterance)
	h.s.mu.Unlock()
	info.Pending = h.info(row, q, why == "").Pending
	return info
}

// spokenAskLocked is the factory question that u's words may answer. Which
// option they mean is the orchestrator's to read (send_keys with its number);
// the limits are here, and why says which one refuses. Caller holds s.mu.
func (s *Supervisor) spokenAskLocked(u *inflightUtterance) (p state.PendingAction, why string) {
	asks := s.FactoryQuestions()
	if len(asks) == 0 {
		return p, "the factory has no open question"
	}
	if u == nil || len(u.ins) == 0 || u.ins[len(u.ins)-1] != s.lastInputLocked() || !s.store.Snapshot().Session.VoiceConnected ||
		slices.ContainsFunc(u.ins, func(in *shepherdInput) bool { return in.kind != InputVoice }) {
		return p, "only the user's newest words, said by live voice in this turn, can answer a factory question"
	}
	said := ""
	for _, in := range u.ins {
		if strings.TrimSpace(in.saidBefore) != "" {
			return p, "the words came so soon after the voice spoke that they may be its echo; ask the user to say it again"
		}
		said = strings.TrimSpace(said + " " + strings.TrimSpace(in.text))
	}
	if said != u.text { // a fragment came in after the turn took the words
		return p, fmt.Sprintf("the user went on speaking and said %q in all; reply to that and ask again", said)
	}
	s.syncToldLocked()
	words, best, tie := wordSet(nameTokens(u.text)), -1, false
	for _, q := range asks {
		n := 0
		if s.namedInLocked(u.text, q.PaneID) {
			n++
		}
		if task := nameTokens(q.Factory.Task); len(task) > 0 && containsWords(words, task) {
			n++
		}
		if tie = n == best || tie && n < best; n > best {
			p, best = q, n
		}
	}
	// Another told question may be the one they meant: one still open, or one
	// that closed, not by their answer, since p was read out.
	k, other, closed := keyOf(p), len(asks) > 1, ""
	e := s.told.told[k]
	for k2, e2 := range s.told.told {
		switch {
		case e2.closedAt.IsZero():
			other = other || k2 != k
		case e != nil && e2.closedAfter > 0 && e2.closedAfter >= e.lastBefore(u.ins[0].began):
			closed, _, _ = strings.Cut(k2.sig, "\x00")
		}
	}
	task := nameTokens(p.Factory.Task)
	switch {
	case other && (tie || best == 0):
		return p, "more than one question is open, so the user must name the project or task they answer"
	case closed != "" && (len(task) == 0 || !containsWords(words, task)): // the project's name fits both
		return p, fmt.Sprintf("%q has closed and %q is still open; tell the user both, and that they must name the open one's task or say the words of its option", closed, p.Question)
	case p.Factory.Kind != flow.KindGate || p.Factory.AskedBy == flow.AskedByN24 || !s.brain.OwnWords(): // N24, drop or go on: "go ahead" can mean either
		var says []string
		for i, o := range p.Options {
			say := BareWord(o.Label)
			if _, ok := matchFactoryOption(p, say); !ok {
				say = fmt.Sprintf("option %d", i+1)
			}
			says = append(says, strconv.Quote(say))
		}
		return p, "this question is answered only with the words of one of its options; ask the user to say " + strings.Join(says, " or ")
	case e == nil || !e.closedAt.IsZero() || e.mention || u.ins[0].began <= e.readSeq:
		return p, "the question had not been read out to the user when they began to speak"
	}
	p.Options = slices.Clone(p.Options)
	for i := range p.Options {
		p.Options[i].Keys = []string{strconv.Itoa(i + 1)}
	}
	return p, ""
}

// answerSpokenAsk answers a factory question with the option the orchestrator
// read in the user's words, on the same rail as an agent's prompt.
func (h brainHost) answerSpokenAsk(ctx context.Context, pane string, keys []string) (string, error) {
	s, u := h.s, utteranceOf(ctx)
	s.mu.Lock()
	p, why := s.spokenAskLocked(u)
	n := slices.IndexFunc(p.Options, func(o state.Option) bool { return slices.Equal(o.Keys, keys) && len(keys) > 0 })
	switch {
	case why != "":
	case n < 0:
		why = "the keys are not one of the question's options"
	case p.PaneID != pane:
		why = "the user's words are not about this project's question"
	default:
		_, why = s.railInputLocked(p, nil) // nil: no reading of the words as a no
	}
	if why != "" {
		s.mu.Unlock()
		return "", fmt.Errorf("%w: %s; nothing was answered", brain.ErrNotPermitted, why)
	}
	for _, in := range u.ins {
		in.used = true
	}
	heard, ins, zh := u.text, u.ins, s.ceoChineseLocked()
	name := strings.TrimSpace(s.sayOf(pane) + " " + p.Factory.Task)
	s.mu.Unlock()
	label, gone, err := s.execFactoryAnswer(p, n+1, factory.ProofInputVoice, factoryVoiceDeviceID, heard, ins)
	if gone {
		return "", errors.New("that question is already closed; nothing was answered")
	}
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u.answered = pickLang(zh, fmt.Sprintf("Answered %s: %s.", name, label), fmt.Sprintf("已回复 %s：%s。", name, label))
	return u.answered, nil
}

// blockedWords says why no agent of p can start, and what to do.
func blockedWords(p factory.ProjectHead, redact func(string) string) string {
	if !p.Blocked || p.Alert == nil {
		return ""
	}
	text := " No agent can start: " + workerlog.Clip(redact(p.Alert.Cause), 160) + "."
	if p.Alert.Fix != "" {
		text += " To fix it: " + workerlog.Clip(redact(p.Alert.Fix), 160) + "."
	}
	return text
}

func projectAsks(asks []flow.Ask, id string) []flow.Ask {
	var out []flow.Ask
	for _, a := range asks {
		if a.Project == id && a.Gated {
			out = append(out, a)
		}
	}
	return out
}

func projectCounts(p factory.ProjectHead, openAsks int) string {
	total := 0
	for _, n := range p.Counts {
		total += n
	}
	waiting := max(openAsks, p.Counts["owner_answer"]+p.Counts["owner_gate"])
	return fmt.Sprintf("%d working, %d waiting on you, %d of %d done", p.Counts["working"], waiting, p.Counts["done"], total)
}

func (h brainHost) readBoard(id string) (string, error) {
	p := h.projectHead(id)
	text, err := h.projectBoard(p)
	if err == nil {
		h.s.setSubject(factoryPanePrefix + id)
	}
	return text, err
}

func (h brainHost) projectBoard(p factory.ProjectHead) (string, error) {
	f, ok := h.s.cfg.Factory.(factoryBoard)
	if p.ID == "" || !ok {
		return "", factory.ErrProjectNotFound
	}
	id := p.ID
	graph, err := f.Graph(id)
	if err != nil {
		return "", err
	}
	logs, err := f.LogLines(id, 3, factory.CoordinatorProjectLog, false)
	if err != nil {
		return "", err
	}
	asks := projectAsks(h.s.cfg.Factory.Asks(true), id)
	var b strings.Builder
	name := cmp.Or(p.Name, factory.ProjectName(p.ID, p.Folder))
	fmt.Fprintf(&b, "%s: %s. %s. Goal: %q.\n", boardField(name), boardField(p.State), projectCounts(p, len(asks)), boardField(factory.GoalLine(p.Goal)))
	if w := blockedWords(p, h.s.cfg.Redactor.String); w != "" {
		fmt.Fprintln(&b, strings.TrimSpace(w))
	}
	for _, l := range logs {
		fmt.Fprintf(&b, "Coordinator, %s: %q\n", boardField(l.Decision), boardField(l.Why))
	}
	const boardLimit = 8 << 10
	for i, a := range asks {
		label := strings.TrimSpace("Open ask " + a.Task)
		line := fmt.Sprintf("%s: %q. Options: %s\n", boardField(label), boardField(a.Question), boardField(strings.Join(a.Options, " / ")))
		if b.Len()+len(line) > 6<<10 {
			fmt.Fprintf(&b, "… (%d more asks omitted)\n", len(asks)-i)
			break
		}
		b.WriteString(line)
	}
	shown := 0
	for _, done := range []bool{false, true} {
		for _, t := range graph.Tasks {
			if (t.Stage == "done") != done {
				continue
			}
			line := boardTask(t, h.s.cfg.Now())
			if b.Len()+len(line) > boardLimit-64 {
				break
			}
			b.WriteString(line)
			shown++
		}
	}
	if omitted := len(graph.Tasks) - shown; omitted > 0 {
		fmt.Fprintf(&b, "… (%d more tasks omitted)\n", omitted)
	}
	return strings.TrimSpace(b.String()), nil
}

func boardField(s string) string {
	return prose.TruncateRunes(strings.Join(strings.Fields(s), " "), 90)
}

func boardTask(t factory.TaskView, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %q — %s", boardField(t.Ref), boardField(t.Title), boardField(t.Stage))
	for _, step := range t.Steps {
		if step.State == "now" || step.State == "ended" {
			fmt.Fprintf(&b, ", %s", boardField(step.Name))
			if step.Text != "" && step.Text != t.WhyWaiting {
				fmt.Fprintf(&b, " (%s)", boardField(step.Text))
			}
		}
	}
	if t.RunCLI != "" {
		fmt.Fprintf(&b, ", %s", boardField(t.RunCLI))
	}
	if !t.RunStartedAt.IsZero() {
		fmt.Fprintf(&b, ", %d min", max(0, int(now.Sub(t.RunStartedAt)/time.Minute)))
	}
	if t.WhyWaiting != "" {
		fmt.Fprintf(&b, ". %s", boardField(t.WhyWaiting))
	}
	if l := t.LastActorDecision; l != nil {
		fmt.Fprintf(&b, ". Last (%s): %s; why: %q", boardField(l.By), boardField(l.Decision), boardField(l.Why))
	}
	return b.String() + "\n"
}
