package workerlog

import (
	"bytes"
	"slices"
	"strings"
)

// The agent's own plan: the steps it writes down for itself and ticks off
// (dev/reference/ws-contract.md "The agent's plan"). Only shapes that were
// recorded are read (testdata/claudeplan), and no plan is better than a wrong
// one. Not to be confused with internal/plans, the documents.

// The states of a step.
const (
	StepDone = "done"
	StepNow  = "now"
	StepOpen = "open"
)

// PlanStep is one step in the agent's own words.
type PlanStep struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

// planReader follows the plan in the lines of one session's record.
type planReader interface {
	line(b []byte)
	// gap: lines were skipped, so a step may be unknown.
	gap()
	// steps are those of a plan that is known whole and was written or changed
	// after the user's last message, else nil.
	steps() []PlanStep
}

// newPlanReader is nil for a format whose steps were never recorded. Codex's
// (update_plan in its rollout) belongs here once a fixture is.
func newPlanReader(f Format) planReader {
	if f == FormatClaude {
		return &claudePlan{calls: map[string]object{}}
	}
	return nil
}

// Plan returns the steps of the agent in pane as its record has them now, nil
// when none are certain. It reads on from the pane's cursor: what it reads, the
// next Read returns without reading it again.
func (r *Reader) Plan(pane string, sess Session) ([]PlanStep, error) {
	if sess.Pane == "" {
		sess.Pane = pane
	}
	if newPlanReader(sess.format()) == nil {
		return nil, nil
	}
	defer r.lockPane(pane)()
	res, err := r.resolveKnown(sess)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	cur := r.cursors[pane]
	r.mu.Unlock()
	if cur != nil && !res.FromPID && cur.session != res.key() {
		return nil, nil // Read knew better which session this is
	}
	cur, err = r.follow(pane, res)
	if err != nil || cur.plan == nil {
		return nil, err
	}
	return cur.plan.steps(), nil
}

// resolveKnown is Resolve without a look at the processes: the pane's session
// by the process that was found last, which names it in a file of its own.
func (r *Reader) resolveKnown(sess Session) (Resolved, error) {
	r.mu.Lock()
	e, ok := r.pids[sess.Pane]
	r.mu.Unlock()
	if !ok || e.format != FormatClaude || e.agentPID == 0 {
		return r.resolveByValue(sess, sess.format())
	}
	live, found := r.claudeFile(e.agentPID, func(int) string { return "" })
	if !found || live.Unread {
		return Resolved{}, missing(ReasonNotFound, nil)
	}
	path := e.path
	if live.ID != e.sessionID || !fileExists(path) {
		path = r.locateClaudeID(live.ID, sess.Cwd, live.Cwd)
	}
	if path == "" {
		return Resolved{}, missing(ReasonNotFound, nil)
	}
	return Resolved{Format: FormatClaude, ID: live.ID, Source: "pid:claude", Path: path, FromPID: true}, nil
}

// claudePlan plays Claude Code's TaskCreate and TaskUpdate in order. A call
// counts once its result says that it was done. A sub-agent's calls are in a
// record of its own, but take their numbers from the same count.
type claudePlan struct {
	calls map[string]object // each call without a result, by its id
	list  []claudeStep
	// partial: a step may be missing from list.
	partial bool
	// touched: the list changed after the user's last message.
	touched bool
	// over: every step was done when the user wrote. A new step then begins a
	// new list, though Claude Code keeps the old ones in its own.
	over bool
}

type claudeStep struct{ id, text, status string }

func (p *claudePlan) gap() { *p = claudePlan{calls: map[string]object{}, partial: true} }

var (
	taskTool   = []byte(`"Task`)
	toolResult = []byte(`"tool_use_id"`)
	userLine   = []byte(`"user"`)
	queuedLine = []byte(`"queued_command"`)
)

func (p *claudePlan) line(b []byte) {
	// Most lines are neither, and some are megabytes.
	result := bytes.Contains(b, toolResult)
	if result && len(p.calls) == 0 || !result && !bytes.Contains(b, taskTool) && !bytes.Contains(b, userLine) && !bytes.Contains(b, queuedLine) {
		return
	}
	o := decode(b)
	if yes(o, "isSidechain") {
		return
	}
	if claudeUserWrote(o) {
		if str(o, "type") == "user" {
			clear(p.calls) // that turn is over; a message sent meanwhile ends none
		}
		p.userWrote()
		return
	}
	for _, bl := range objects(sub(o, "message")["content"]) {
		switch str(bl, "type") {
		case "tool_use":
			switch str(bl, "name") {
			case "TaskCreate", "TaskUpdate", "TaskList":
				p.calls[str(bl, "id")] = bl
			}
		case "tool_result":
			id := str(bl, "tool_use_id")
			if call, ok := p.calls[id]; ok {
				delete(p.calls, id)
				if !yes(bl, "is_error") {
					p.took(str(call, "name"), sub(call, "input"), sub(o, "toolUseResult"))
				}
			}
		}
	}
}

// claudeUserWrote reports whether a line is a message of the user's, also one
// sent while the agent worked, and not one of a program or another agent.
func claudeUserWrote(o object) bool {
	var content any
	origin := sub(o, "origin")
	switch a := sub(o, "attachment"); {
	case str(o, "type") == "user":
		content = sub(o, "message")["content"]
	case str(a, "type") == "queued_command" && (a["commandMode"] == nil || str(a, "commandMode") == "prompt"):
		content, origin = a["prompt"], sub(a, "origin")
	default:
		return false
	}
	if origin != nil && str(origin, "kind") != "human" || yes(o, "isMeta") || yes(o, "isCompactSummary") || yes(o, "isVisibleInTranscriptOnly") {
		return false
	}
	text, _ := content.(string)
	picture := false
	for _, bl := range objects(content) {
		switch str(bl, "type") {
		case "tool_result":
			return false
		case "text":
			text += str(bl, "text") + "\n"
		case "image":
			picture = true
		}
	}
	text = withoutPaste(reminder.ReplaceAllString(text, ""))
	switch {
	case text == "":
		return picture
	case strings.HasPrefix(text, "[Request interrupted"):
		return false
	}
	return claudeCommand.MatchString(text) || !harnessTag.MatchString(text)
}

func (p *claudePlan) userWrote() {
	p.touched = false
	p.over = !slices.ContainsFunc(p.list, func(s claudeStep) bool { return s.status != "completed" })
}

// took plays one call that was done; out is what the tool says of it.
func (p *claudePlan) took(name string, in, out object) {
	switch name {
	case "TaskCreate":
		id := str(sub(out, "task"), "id")
		if id == "" {
			p.partial = true
			return
		}
		if id == "1" { // the first of the session
			p.partial = false
		}
		if id == "1" || p.over {
			p.list, p.over = nil, false
		}
		p.touched = true
		p.list = append(p.list, claudeStep{id: id, text: str(in, "subject")})
	case "TaskUpdate":
		if out["success"] == nil {
			p.partial = true
		}
		if !yes(out, "success") {
			return
		}
		i := p.find(str(in, "taskId"))
		if i < 0 {
			p.touched = p.touched || p.partial // else a sub-agent's step
			return
		}
		p.touched = true
		if text := str(in, "subject"); text != "" {
			p.list[i].text = text
		}
		switch status := str(in, "status"); status {
		case "":
		case "deleted":
			p.list = slices.Delete(p.list, i, i+1)
		default:
			p.list[i].status = status
			p.over = p.over && status == "completed"
		}
	case "TaskList":
		if tasks, ok := out["tasks"].([]any); ok {
			p.listed(objects(tasks))
		}
	}
}

func (p *claudePlan) find(id string) int {
	return slices.IndexFunc(p.list, func(s claudeStep) bool { return s.id == id })
}

// listed takes the list as the agent itself was just shown it. It tells what
// became of a step that a sub-agent ticked off. A step that is not known is a
// sub-agent's, unless lines were skipped: then this is the whole list.
func (p *claudePlan) listed(tasks []object) {
	var list []claudeStep
	for _, t := range tasks {
		s := claudeStep{id: str(t, "id"), text: str(t, "subject"), status: str(t, "status")}
		if p.partial || p.find(s.id) >= 0 {
			list = append(list, s)
		}
	}
	p.list, p.partial = list, false
}

func (p *claudePlan) steps() []PlanStep {
	if p.partial || !p.touched || len(p.list) == 0 {
		return nil
	}
	out := make([]PlanStep, len(p.list))
	for i, s := range p.list {
		out[i] = PlanStep{Text: s.text, State: StepOpen}
		switch s.status {
		case "completed":
			out[i].State = StepDone
		case "in_progress":
			out[i].State = StepNow
		}
	}
	return out
}
