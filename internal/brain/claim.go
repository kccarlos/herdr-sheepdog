package brain

import (
	"slices"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/prose"
)

// claimTaskRunes is how much of a recorded task a corrected claim quotes.
const claimTaskRunes = 100

// correctClaim compares the agents a user turn's reply says it acted on
// (Reply.SaysActedOn) with the panes its tools really acted on, and when it
// names one nothing went to, replaces the reply by a code sentence saying
// what was done and what was not. A reply that acted on some of the agents
// without naming them gets their names added. 2026-12-23: the backup model
// answered "I've told all eight workers" and had called no tool. It asks the
// model nothing more: that turn had used 24 of its 28 seconds.
func (b *Brain) correctClaim(t *turn, reply *Reply) bool {
	if t.req.Kind.IsEvent() {
		return false // no action tools, and it reports earlier work
	}
	var missed, record []string
	for _, name := range reply.SaysActedOn {
		row, known := b.host.Resolve(name)
		task := row.Task
		if task == "" {
			task = row.LastTask
		}
		switch {
		case strings.TrimSpace(name) == "", known && slices.Contains(t.actedOn, row.PaneID):
			continue
		case known:
			name = spokenName(row)
		case len(t.acted) > 0:
			continue // an agent this turn started has no pane yet
		}
		if slices.Contains(missed, name) {
			continue
		}
		missed = append(missed, name)
		if task != "" {
			record = append(record, lastTaskLine(t.req.facts.Language, name, clipRunes(b.cfg.Redactor.String(task), claimTaskRunes)))
		}
	}
	var reached []string
	unnamed := false
	said, agents := strings.ToLower(reply.Spoken), b.host.Agents()
	for _, a := range agents {
		if slices.Contains(t.actedOn, a.PaneID) {
			name := spokenName(a)
			reached = append(reached, name)
			unnamed = unnamed || !strings.Contains(said, strings.ToLower(name)) && !strings.Contains(said, strings.ToLower(a.Alias))
		}
	}
	if len(missed) == 0 && (!unnamed || len(reached) < 2 || len(reached) == len(agents)) {
		return false
	}
	b.log.Log(logSource, "brain.claim_corrected", "", map[string]any{
		"turn": t.n, "provider": t.provider, "model": t.model, "missed": missed, "reached": reached, "spoken": reply.Spoken,
	})
	if len(missed) == 0 {
		// "I told everyone" when two of eight were told: say which.
		reply.Spoken = prose.Terminate(reply.Spoken) + " " + reachedLine(t.req.facts.Language, reached)
		return true
	}
	line := missedLine(t.req.facts.Language, missed)
	if len(reached) > 0 {
		line = reachedLine(t.req.facts.Language, reached) + " " + line
	}
	if len(missed) <= 2 {
		// The reply may have been about earlier work: the record answers
		// that, the model's words are not trusted to.
		line = strings.Join(append([]string{line}, record...), " ")
	}
	*reply = Reply{Spoken: line, Detail: strings.Join(t.acted, " "), NeedsUser: true, AnswersEarlier: reply.AnswersEarlier}
	return true
}

// missedLine names the agents the turn sent nothing to.
func missedLine(language string, missed []string) string {
	if language == LanguageChinese {
		return "刚才没有发给" + strings.Join(missed, "、") + "。需要的话请再说一遍。"
	}
	return "Nothing went to " + strings.Join(missed, ", ") + " just now. Please say it again if it should."
}

// lastTaskLine is what the daemon has on record for an agent.
func lastTaskLine(language, name, task string) string {
	if language == LanguageChinese {
		return prose.Terminate(name + "上一个任务是：" + task)
	}
	return prose.Terminate("The last task on record for " + name + " is: " + task)
}

// reachedLine names the agents the turn acted on.
func reachedLine(language string, reached []string) string {
	if language == LanguageChinese {
		return "发给了" + strings.Join(reached, "、") + "。"
	}
	return "That went to " + strings.Join(reached, ", ") + "."
}

// spokenName is the name the user hears for an agent.
func spokenName(a AgentInfo) string {
	if a.Spoken != "" {
		return a.Spoken
	}
	return aliasOr(a.Alias)
}
