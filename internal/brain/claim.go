package brain

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/kccarlos/herdr-sheepdog/internal/prose"
)

type unconfirmedKey struct{}

// WithUnconfirmed returns the context of one tool call and its mark.
func WithUnconfirmed(ctx context.Context) (context.Context, *atomic.Bool) {
	mark := new(atomic.Bool)
	return context.WithValue(ctx, unconfirmedKey{}, mark), mark
}

// Unconfirmed marks a call without an error whose send or stop is not certain.
func Unconfirmed(ctx context.Context) {
	if mark, ok := ctx.Value(unconfirmedKey{}).(*atomic.Bool); ok {
		mark.Store(true)
	}
}

// noteSend records whom a prompt, send_keys or interrupt call was for.
func (b *Brain) noteSend(t *turn, tool string, out toolOutcome, confirmed bool) {
	if tool != ToolPrompt && tool != ToolSendKeys && tool != ToolInterrupt || out.pane == "" {
		t.spawned = t.spawned || tool == ToolPrompt && out.acted != ""
		return
	}
	t.touched = true
	b.tried.Store(out.agent, true)
	if out.acted != "" && confirmed && !slices.Contains(t.sentTo, out.agent) {
		said := out.agent
		if row, _ := b.host.Resolve(said); row.Alias == said { // else closed, and this is docs-2 for docs
			said = cmp.Or(row.Spoken, said)
		}
		t.sentTo, t.sentAs = append(t.sentTo, out.agent), append(t.sentAs, said)
	}
}

// checkClaim compares the agents a user turn's reply says it acted on with
// those its tools confirmed. An unbacked reply may be about earlier work, so it
// gets one true sentence after it; it is replaced only when the turn did
// nothing and no tool tried any of those agents in this conversation.
func (b *Brain) checkClaim(t *turn, reply *Reply) bool {
	if t.req.Kind.IsEvent() || t.spawned {
		return false // an event reports earlier work; a started agent has no name yet
	}
	var missed []string
	stands := len(t.acted) > 0
	for _, name := range reply.SaysActedOn {
		said := name
		_, before := b.tried.Load(name)
		if row, ok := b.host.Resolve(name); ok && (!before || row.Alias == name) {
			name, said = row.Alias, cmp.Or(row.Spoken, row.Alias)
			_, before = b.tried.Load(name)
		}
		if !slices.Contains(t.sentTo, name) {
			missed, stands = append(missed, said), stands || before
		}
	}
	if len(missed) == 0 {
		return false
	}
	b.log.Log(logSource, "brain.claim_unbacked", "", map[string]any{"turn": t.n, "provider": t.provider, "model": t.model, "missed": missed, "sent": t.sentTo, "replaced": !stands, "spoken": reply.Spoken})
	fact, zh := "Nothing was sent just now.", "刚才没有发出任何内容。"
	switch {
	case !stands:
		fact = "Nothing went to " + strings.Join(missed, ", ") + " just now. Please say it again if it should."
		zh = "刚才没有发给" + strings.Join(missed, "、") + "。需要的话请再说一遍。"
		reply.Spoken, reply.Detail, reply.NeedsUser, reply.AnswersEarlier = "", "", true, nil
	case len(t.sentAs) > 0:
		last := len(t.sentAs) - 1
		fact, zh = "Only "+t.sentAs[last]+" is confirmed just now.", "刚才只有 "+strings.Join(t.sentAs, "、")+" 得到确认。"
		if last > 0 {
			fact = "Only " + strings.Join(t.sentAs[:last], ", ") + " and " + t.sentAs[last] + " are confirmed just now."
		}
	case t.touched:
		fact, zh = "Nothing new is confirmed as sent just now.", "刚才没有确认发出新的内容。"
	}
	if t.req.facts.Language == LanguageChinese {
		fact = zh
	}
	reply.Spoken = strings.TrimSpace(prose.Terminate(reply.Spoken) + " " + fact)
	return true
}
