package projects

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The one chat over all records and their sessions (design 5.2). A line, a rev and
// a ref say which record they are of: its number counts from 1, the oldest first.
const lineBits = 40

// revNone is the rev of a chat without any record: the next one begins anew.
const revNone = "0~"

var (
	reReports = regexp.MustCompile(`^(\d+) reports?\. `)
	reUnsure  = regexp.MustCompile(`^(?:Message #\d+ may not have reached you\. )+Run status\. ?`)
)

// chatRecords are the runs whose records make the chat, the present one last: a
// lead once for each session it was in. A fresh lead comes in once it has taken
// over. The number of a record is its place here: a new one changes no other. When
// the owner goes back into an earlier session that moves to the end, and a client
// begins anew.
func (p *Project) chatRecords() []Run {
	var out []Run
	for _, r := range p.Runs {
		if r.Role != RoleLead || r.Phase == PhaseStarting && len(out) > 0 {
			continue
		}
		for _, session := range r.Earlier {
			was := r
			was.Session = session
			out = append(out, was)
		}
		out = append(out, r)
	}
	return out
}

func splitRev(s string) (record int, rest string) {
	n, rest, ok := strings.Cut(s, "~")
	record, err := strconv.Atoi(n)
	if !ok || err != nil {
		return 0, ""
	}
	return record, rest
}

// Chat implements API.
func (e *Engine) Chat(ctx context.Context, id string, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	p, err := e.get(id)
	if err != nil {
		return workerlog.ChatPage{}, err
	}
	if p.notStarted() {
		return workerlog.ChatPage{Rev: revNone, Items: []workerlog.ChatItem{}, Reset: q.Rev != "" && q.Rev != revNone}, nil
	}
	records := p.chatRecords()
	no := len(records)
	now := records[no-1]
	revOf, rev := splitRev(q.Rev)
	newest := func(reset bool) (workerlog.ChatPage, error) {
		page, err := e.host.Chat(ctx, now, workerlog.ChatQuery{Mask: q.Mask})
		if err != nil {
			return page, err
		}
		page.Reset = reset
		page.More = page.More || len(records) > 1
		return p.joined(page, no), nil
	}
	if q.Rev == "" || revOf != no {
		return newest(q.Rev != "")
	}

	ask := workerlog.ChatQuery{Rev: rev, Mask: q.Mask}
	split := func(line int64) (int, *int64) {
		at := line & (1<<lineBits - 1)
		return int(line >> lineBits), &at
	}
	if q.Before != nil {
		record, at := split(*q.Before)
		if *q.Before < 0 || record > no {
			return newest(true)
		}
		if record == no {
			ask.Before = at
			page, err := e.host.Chat(ctx, now, ask)
			if err != nil {
				return page, err
			}
			if page.Reset || len(page.Items) > 0 {
				page.More = page.More || len(records) > 1
				return p.joined(page, no), nil
			}
			at = nil
		}
		return e.earlier(ctx, p, records, record, at, q), nil
	}
	if q.From != nil {
		record, at := split(*q.From)
		if *q.From < 0 || record != no {
			return newest(true)
		}
		ask.From = at
	}
	page, err := e.host.Chat(ctx, now, ask)
	if err != nil {
		return page, err
	}
	if page.Reset {
		page.More = page.More || len(records) > 1
	}
	return p.joined(page, no), nil
}

// earlier is the page before line at of an earlier record, or the newest page of
// the nearest one before it that is still there. at is nil when that one has
// nothing left.
func (e *Engine) earlier(ctx context.Context, p *Project, records []Run, record int, at *int64, q workerlog.ChatQuery) workerlog.ChatPage {
	for i := len(records) - 1; i >= 0; i-- {
		n := i + 1
		if n > record || n == record && at == nil {
			continue
		}
		page, err := e.host.Chat(ctx, records[i], workerlog.ChatQuery{Mask: q.Mask})
		if err == nil && n == record { // the newest page only told its rev
			page, err = e.host.Chat(ctx, records[i], workerlog.ChatQuery{Rev: page.Rev, Before: at, Mask: q.Mask})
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

// joined turns a page of one record into one of the project.
func (p *Project) joined(page workerlog.ChatPage, record int) workerlog.ChatPage {
	mark, base := strconv.Itoa(record)+"~", int64(record)<<lineBits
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
		return "Sheepdog gave the lead " + count(n, "result", "results") + "."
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
	if all := p.chatRecords(); n >= 1 && n <= len(all) {
		return e.host.Picture(ctx, all[n-1], rest)
	}
	return workerlog.Picture{}, workerlog.ErrPictureGone
}
