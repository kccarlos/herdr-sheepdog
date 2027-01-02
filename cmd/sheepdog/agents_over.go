package main

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// What `sheepdog agents` says of an agent whose turn is over, though that is not
// all: something it started still runs or failed, or it stopped at a usage limit.

// agentRuns counts commands and sub-agents.
type agentRuns struct {
	Commands int `json:"commands"`
	Agents   int `json:"agents"`
}

type agentLimit struct {
	Which    string     `json:"which,omitempty"`
	Resets   string     `json:"resets,omitempty"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
}

// agentJob is one thing an agent started.
type agentJob struct {
	Kind  string     `json:"kind"`
	Title string     `json:"title"`
	State string     `json:"state"`
	Began *time.Time `json:"began"`
	Ended *time.Time `json:"ended"`
}

func (r *agentRuns) none() bool { return r == nil || r.Commands+r.Agents <= 0 }

// things is "2 commands and 1 sub-agent".
func (r *agentRuns) things() string {
	var what []string
	for _, k := range []struct {
		n   int
		one string
	}{{r.Commands, "command"}, {r.Agents, "sub-agent"}} {
		switch {
		case k.n == 1:
			what = append(what, "1 "+k.one)
		case k.n > 1:
			what = append(what, fmt.Sprintf("%d %ss", k.n, k.one))
		}
	}
	return strings.Join(what, " and ")
}

// run is "2 sub-agents run", and with still "1 command still runs".
func (r *agentRuns) run(still bool) string {
	words := r.things()
	if still {
		words += " still"
	}
	if r.Commands+r.Agents == 1 {
		return words + " runs"
	}
	return words + " run"
}

func (a agentLine) atRest() bool { return a.State == agentDone || a.State == agentIdle }

// limited: it stopped at a usage limit, and then that is what it stands at.
func (a agentLine) limited() bool { return a.atRest() && a.Limit != nil }

// stillRuns: it stands with those that work.
func (a agentLine) stillRuns() bool { return a.atRest() && a.Limit == nil && !a.Running.none() }

func (l *agentLimit) over(now time.Time) bool { return l.ResetsAt != nil && !l.ResetsAt.After(now) }

// words is "usage limit until 16:10".
func (l *agentLimit) words(now time.Time) string {
	switch {
	case l.Which == "credit":
		return "out of credit"
	case l.over(now):
		return "limit is over"
	case l.ResetsAt != nil:
		return "usage limit until " + oclock(l.ResetsAt.In(now.Location()), now)
	}
	return "usage limit"
}

// more is the line below an agent: its step, else what runs or failed.
func (a agentLine) more() string {
	switch {
	case a.State == agentWorking && a.Step != "":
		return a.Step
	case a.State == agentWorking && !a.Running.none():
		return a.Running.run(false)
	case a.limited() && !a.Running.none():
		return a.Running.run(true)
	case a.atRest() && a.Running.none() && !a.Failed.none():
		return a.Failed.things() + " failed"
	}
	return ""
}

// columns are the last two of a script's line: how many things run, and until
// when the usage limit holds.
func (a agentLine) columns() (runs, until string) {
	if !a.Running.none() {
		runs = strconv.Itoa(a.Running.Commands + a.Running.Agents)
	}
	if l := a.Limit; l != nil {
		if until = "unknown"; l.ResetsAt != nil {
			until = l.ResetsAt.Format(time.RFC3339)
		}
	}
	return runs, until
}

// endedShown is how many things that ended `sheepdog agents <name>` shows.
const endedShown = 5

// readJobs is what the agent started, nil when nothing of it runs or failed, or
// when the daemon does not know.
func readJobs(ctx context.Context, base string, a agentLine) []agentJob {
	if a.Running.none() && a.Failed.none() {
		return nil
	}
	var got struct {
		Items []agentJob `json:"items"`
	}
	if getJSON(ctx, base, "/api/agents/"+url.PathEscape(a.ID)+"/running", &got) != nil {
		return nil
	}
	ended := 0
	return slices.DeleteFunc(got.Items, func(j agentJob) bool {
		if j.State != "running" {
			ended++
		}
		return ended > endedShown
	})
}

func (j agentJob) row(now time.Time) style.Row {
	kind := "Command"
	if j.Kind == "agent" {
		kind = "Sub-agent"
	}
	state := strings.TrimSpace(style.Clean(j.State))
	r := style.Row{Name: cmp.Or(style.Clean(j.Title), kind), Strong: true}
	switch j.State {
	case "running":
		r.Sign, state = style.Busy, "runs"
		if j.Began != nil {
			state = howLong(now.Sub(*j.Began))
		}
	case "done":
		r.Sign = style.OK
	case "failed":
		r.Sign = style.Bad
	case "unknown":
		r.Sign, state = style.Skip, "state not known"
	default:
		r.Sign = style.Skip
	}
	if j.Ended != nil {
		state += " " + oclock(j.Ended.In(now.Location()), now)
	}
	r.More = kind + " · " + state
	return r
}

// background shows an agent of which something still runs or failed.
func (v readView) background(a agentLine, now time.Time) {
	if a.stillRuns() {
		v.o.Title(a.Name + " is done, " + a.Running.run(true))
	} else {
		v.o.Title(a.Name + " is " + a.State)
	}
	if a.Words != "" {
		v.o.Say(a.Words)
		v.o.Gap()
	}
	var rows []style.Row
	for _, j := range a.jobs {
		rows = append(rows, j.row(now))
	}
	v.o.Rows(rows)
	v.o.Gap()
}

// limit shows an agent that stopped at a usage limit. Nothing goes on by itself.
func (v readView) limit(a agentLine, all []agentLine, about [][2]string, now time.Time) {
	l := a.Limit
	if l.Which != "credit" && l.over(now) {
		v.o.Title("The limit of " + a.Name + " is over")
		v.o.Say("Write to it to go on:")
		v.o.Next(openAgent(a, all) + v.flags)
		return
	}
	title, text := " is at its "+l.words(now), "A limit is used up."
	switch l.Which {
	case "session":
		text = "The 5-hour limit is used up."
	case "week":
		text = "The weekly limit is used up."
	case "month":
		text = "The monthly limit is used up."
	case "credit":
		title = " is out of credit"
	}
	text += " " + a.Name + " will not go on by itself."
	if l.Which == "credit" {
		account := "its account"
		if a.Kind == "claude" {
			account = "your Claude account"
		}
		text = "Add credit to " + account + ", then write to " + a.Name + "."
	}
	v.o.Title(a.Name + title)
	v.o.Say(text)
	if more := a.more(); more != "" {
		v.o.Say(more + ".")
	}
	v.o.Gap()
	v.o.Pairs(filled(about))
	if slices.Contains([]string{"claude", "codex", "agy"}, a.Kind) {
		v.o.Gap()
		v.o.Say("See what is left:")
		v.o.Next("sheepdog usage " + a.Kind + v.flags)
	}
}
