package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// `sheepdog usage` says what is left of the person's own plans, as the page
// Usage of the apps does (dev/reference/ws-contract.md "Subscription left").

func printUsageUsage(w io.Writer) {
	fprintln(w, `usage: sheepdog usage [claude|codex|agy] [--json] [--plain] [--config PATH]

Says what is left of your Claude Code, Codex and Antigravity plans, and when each
limit is full again. Claude Code and CodexBar (for Antigravity) are asked once in
5 minutes at most, which takes some seconds; Codex is not started.

--plain prints one line for each limit, as in a pipe, with tabs between: the
program, the limit, the per cent left, when it is full again, and as of when the
number is, if that is over an hour ago. A limit that is full again since then has
no per cent. A program without numbers has one line that ends in unknown or
failed. --json prints the same as a record.
Exit status: 0 shown, 1 error, 2 wrong flag, 3 sheepdog is not running.`)
}

// usageWait is how long a program may take: the daemon gives it 15 seconds.
const usageWait = 20 * time.Second

// planLeft is one program's answer, and its JSON (docs/commands.md).
type planLeft struct {
	Kind   string      `json:"kind"`
	Name   string      `json:"name"`
	State  string      `json:"state"` // read, unknown or failed
	Limits []limitLeft `json:"limits"`
}

type limitLeft struct {
	Limit     string     `json:"limit"`
	Left      *int       `json:"left"` // null once it is full again
	FullAgain *time.Time `json:"full_again"`
	AsOf      *time.Time `json:"as_of,omitempty"`
}

func runUsage(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c := newReadCommand("usage", "what is left", printUsageUsage, stdout, stderr)
	words, err := c.parse(args)
	if err != nil {
		return flagExit(err)
	}
	if len(words) > 1 || len(words) == 1 && programNames[words[0]] == "" {
		printUsageUsage(stderr)
		return 2
	}
	v, code, ok := c.connect(ctx)
	if !ok {
		return code
	}
	var got struct {
		Kinds []struct{ Kind, Name string } `json:"kinds"`
	}
	if len(words) == 1 {
		got.Kinds = append(got.Kinds, struct{ Kind, Name string }{words[0], programNames[words[0]]})
	} else if err := getJSON(ctx, v.base, "/api/usage/kinds", &got); err != nil {
		c.unread(v, err)
		return 1
	}
	plans := make([]planLeft, len(got.Kinds))
	var wg sync.WaitGroup
	for i, k := range got.Kinds {
		wg.Go(func() { plans[i] = askPlan(ctx, v.base, k.Kind, style.Clean(k.Name)) })
	}
	wg.Wait()
	if *c.json {
		return printAny(stdout, map[string]any{"programs": plans})
	}
	v.plans(plans, time.Now())
	return 0
}

// askPlan asks the daemon about one program.
func askPlan(ctx context.Context, base, kind, name string) planLeft {
	ctx, cancel := context.WithTimeout(ctx, usageWait)
	defer cancel()
	p := planLeft{Kind: kind, Name: name, State: "failed", Limits: []limitLeft{}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/usage/"+kind, bytes.NewReader([]byte("{}")))
	if err != nil {
		return p
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return p
	}
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		Windows []planWindow `json:"windows"`
		Failed  bool         `json:"failed"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&got) != nil || got.Failed {
		return p
	}
	if p.Limits = limitsOf(got.Windows, time.Now()); len(p.Limits) > 0 {
		p.State = "read"
	} else {
		p.State = "unknown"
	}
	return p
}

// planWindow is a window of POST /api/usage/{kind}.
type planWindow struct {
	Minutes  int       `json:"minutes"`
	Model    string    `json:"model"`
	Group    string    `json:"group"`
	Left     int       `json:"left"`
	ResetsAt time.Time `json:"resets_at"`
	AsOf     time.Time `json:"as_of"`
}

// limitsOf gives the windows their names, and takes the number from one that
// has begun again since it was read. A length without a name is left out.
func limitsOf(windows []planWindow, now time.Time) []limitLeft {
	out := []limitLeft{}
	for _, w := range windows {
		name := map[int]string{300: "5 hours", 10080: "Week"}[w.Minutes]
		if name == "" {
			continue
		}
		for _, of := range []string{w.Model, w.Group} {
			if of = style.Clean(of); of != "" {
				name += ", " + of
			}
		}
		l := limitLeft{Limit: name}
		if !w.ResetsAt.IsZero() {
			at := w.ResetsAt.Local()
			l.FullAgain = &at
		}
		if w.ResetsAt.IsZero() || w.ResetsAt.After(now) {
			l.Left = &w.Left
		}
		if !w.AsOf.IsZero() && now.Sub(w.AsOf) >= time.Hour {
			at := w.AsOf.Local()
			l.AsOf = &at
		}
		out = append(out, l)
	}
	return out
}

// oclock is t as a person says it beside now: "16:10" within a day, else the
// weekday with it, and from a week on the date.
func oclock(t, now time.Time) string {
	away := t.Sub(now).Abs()
	clock := fmt.Sprintf("%d:%02d", t.Hour(), t.Minute())
	switch {
	case away < 24*time.Hour:
		return clock
	case away < 7*24*time.Hour:
		return t.Format("Mon ") + clock
	}
	return t.Format("2 Jan")
}

func (p planLeft) group(now time.Time) style.LimitGroup {
	g := style.LimitGroup{Name: p.Name}
	switch {
	case p.State == "failed":
		g.Say = "Could not read this."
	case p.State == "unknown" && p.Kind == "agy":
		g.Say = "Not known. To see it here, install CodexBar."
	case p.State == "unknown":
		g.Say = p.Name + " does not say what is left."
	}
	for _, l := range p.Limits {
		if l.AsOf != nil && g.Aside == "" {
			g.Aside = "as of " + oclock(*l.AsOf, now)
		}
		row := style.Limit{Name: l.Limit}
		at := "" // "at 16:10", "Mon 9:00"
		if l.FullAgain != nil {
			if at = oclock(*l.FullAgain, now); l.FullAgain.Sub(now) < 24*time.Hour {
				at = "at " + at
			}
		}
		switch {
		case l.Left == nil:
			row.Text = "full again since " + oclock(*l.FullAgain, now) + ", not read yet"
		case *l.Left <= 0:
			row.Number, row.Low = "nothing left", true
			if l.FullAgain != nil {
				row.Text, row.Until = "until "+oclock(*l.FullAgain, now), true
			}
		default:
			row.Number, row.Low = fmt.Sprintf("%d%% left", *l.Left), *l.Left < 10
			if at != "" && *l.Left < 100 { // nothing is used yet
				row.Text = "full again " + at
			}
		}
		g.Limits = append(g.Limits, row)
	}
	return g
}

// noPlans is for a computer with none of the programs.
const noPlans = "Claude Code, Codex and Antigravity were not found here."

func (v readView) plans(plans []planLeft, now time.Time) {
	if !v.o.Styled {
		if len(plans) == 0 {
			fprintln(v.errw, noPlans)
		}
		when := func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.Format(time.RFC3339)
		}
		for _, p := range plans {
			if len(p.Limits) == 0 {
				v.tabs(p.Name, "", "", "", p.State)
			}
			for _, l := range p.Limits {
				left := ""
				if l.Left != nil {
					left = fmt.Sprint(*l.Left)
				}
				v.tabs(p.Name, l.Limit, left, when(l.FullAgain), when(l.AsOf))
			}
		}
		return
	}
	v.o.Title("What is left")
	if len(plans) == 0 {
		v.o.Say(noPlans)
		return
	}
	groups := make([]style.LimitGroup, len(plans))
	for i, p := range plans {
		groups[i] = p.group(now)
	}
	v.o.Limits(groups)
}
