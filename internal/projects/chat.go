package projects

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The one chat over all leads (design 5.2). A line, a rev and a ref say which
// lead's record they are of.
const lineBits = 40

var (
	reReports = regexp.MustCompile(`^(\d+) reports?\. `)
	reUnsure  = regexp.MustCompile(`^(?:Message #\d+ may not have reached you\. )+Run status\. ?`)
)

// chatLeads are the leads whose records make the chat, the present one last. A
// fresh lead comes in once it has taken over.
func (p *Project) chatLeads() []Run {
	var out []Run
	for _, r := range p.Runs {
		if r.Role == RoleLead && (r.Phase != PhaseStarting || len(out) == 0) {
			out = append(out, r)
		}
	}
	return out
}

func splitRev(s string) (lead int, rest string) {
	n, rest, ok := strings.Cut(s, "~")
	lead, err := strconv.Atoi(n)
	if !ok || err != nil {
		return 0, ""
	}
	return lead, rest
}

// Chat implements API.
func (e *Engine) Chat(ctx context.Context, id string, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	p, err := e.get(id)
	if err != nil {
		return workerlog.ChatPage{}, err
	}
	leads := p.chatLeads()
	now := leads[len(leads)-1]
	no := leadNumber(now.ID)
	revLead, rev := splitRev(q.Rev)
	newest := func(reset bool) (workerlog.ChatPage, error) {
		page, err := e.host.Chat(ctx, now, workerlog.ChatQuery{Mask: q.Mask})
		if err != nil {
			return page, err
		}
		page.Reset = reset
		page.More = page.More || len(leads) > 1
		return p.joined(page, no), nil
	}
	if q.Rev == "" || revLead != no {
		return newest(q.Rev != "")
	}

	ask := workerlog.ChatQuery{Rev: rev, Mask: q.Mask}
	split := func(line int64) (int, *int64) {
		at := line & (1<<lineBits - 1)
		return int(line >> lineBits), &at
	}
	if q.Before != nil {
		lead, at := split(*q.Before)
		if *q.Before < 0 || lead > no {
			return newest(true)
		}
		if lead == no {
			ask.Before = at
			page, err := e.host.Chat(ctx, now, ask)
			if err != nil {
				return page, err
			}
			if page.Reset || len(page.Items) > 0 {
				page.More = page.More || len(leads) > 1
				return p.joined(page, no), nil
			}
			at = nil
		}
		return e.earlier(ctx, p, leads, lead, at, q), nil
	}
	if q.From != nil {
		lead, at := split(*q.From)
		if *q.From < 0 || lead != no {
			return newest(true)
		}
		ask.From = at
	}
	page, err := e.host.Chat(ctx, now, ask)
	if err != nil {
		return page, err
	}
	if page.Reset {
		page.More = page.More || len(leads) > 1
	}
	return p.joined(page, no), nil
}

// earlier is the page before line at of an earlier lead, or the newest page of
// the nearest lead before it that still has a record. at is nil when that lead
// has nothing left.
func (e *Engine) earlier(ctx context.Context, p *Project, leads []Run, lead int, at *int64, q workerlog.ChatQuery) workerlog.ChatPage {
	for i := len(leads) - 1; i >= 0; i-- {
		n := leadNumber(leads[i].ID)
		if n > lead || n == lead && at == nil {
			continue
		}
		page, err := e.host.Chat(ctx, leads[i], workerlog.ChatQuery{Mask: q.Mask})
		if err == nil && n == lead { // the newest page only told its rev
			page, err = e.host.Chat(ctx, leads[i], workerlog.ChatQuery{Rev: page.Rev, Before: at, Mask: q.Mask})
			if page.Reset { // it is another record now: what came before is not in it
				continue
			}
		}
		if err != nil || len(page.Items) == 0 {
			continue
		}
		page.More = page.More || i > 0
		page = p.joined(page, n)
		page.Rev, page.ContextUsed = q.Rev, nil
		return page
	}
	return workerlog.ChatPage{Rev: q.Rev, Items: []workerlog.ChatItem{}}
}

// joined turns a page of one lead into one of the project.
func (p *Project) joined(page workerlog.ChatPage, lead int) workerlog.ChatPage {
	mark, base := strconv.Itoa(lead)+"~", int64(lead)<<lineBits
	page.Rev = mark + page.Rev
	if page.From != nil {
		from := base | *page.From
		page.From = &from
	}
	items := make([]workerlog.ChatItem, len(page.Items))
	for i, it := range page.Items {
		it.ID, it.Line = mark+it.ID, base|it.Line
		if len(it.Images) > 0 {
			images := make([]workerlog.ChatPicture, len(it.Images))
			for j, im := range it.Images {
				im.Ref = mark + im.Ref
				images[j] = im
			}
			it.Images = images
		}
		if it.Kind == workerlog.ChatUser {
			p.ownWords(&it)
		}
		items[i] = it
	}
	page.Items = items
	return page
}

// ownWords takes a delivery apart: what Sheepdog wrote is a notice, and what
// stands before it is the owner's. A line with a number that was never given
// is somebody's typing.
func (p *Project) ownWords(it *workerlog.ChatItem) {
	mark := "[sheepdog " + p.ID + " #"
	for at := 0; at < len(it.Text); {
		line, _, more := strings.Cut(it.Text[at:], "\n")
		if rest, ok := strings.CutPrefix(line, mark); ok {
			num, rest, _ := strings.Cut(rest, "]")
			if n, err := strconv.ParseInt(num, 10, 64); err == nil && n > 0 && n <= p.Last.Delivery {
				if before := strings.TrimSpace(it.Text[:at]); before != "" {
					it.Text = before
					return
				}
				it.Kind, it.Text, it.Cut = workerlog.ChatNotice, notice(strings.TrimPrefix(rest, " ")), false
				return
			}
		}
		if !more {
			return
		}
		at += len(line) + 1
	}
}

func notice(rest string) string {
	rest = reUnsure.ReplaceAllString(rest, "")
	if m := reReports.FindStringSubmatch(rest); m != nil {
		n, _ := strconv.Atoi(m[1])
		return "Sheepdog gave the lead " + count(n, "report", "reports") + "."
	}
	if strings.HasPrefix(rest, "You lead the project ") {
		return "Sheepdog told the lead about the project."
	}
	return "Sheepdog sent the lead a message."
}

// Picture implements API.
func (e *Engine) Picture(ctx context.Context, id, ref string) (workerlog.Picture, error) {
	p, err := e.get(id)
	if err != nil {
		return workerlog.Picture{}, err
	}
	n, rest := splitRev(ref)
	for _, r := range p.chatLeads() {
		if leadNumber(r.ID) == n {
			return e.host.Picture(ctx, r, rest)
		}
	}
	return workerlog.Picture{}, workerlog.ErrPictureGone
}
