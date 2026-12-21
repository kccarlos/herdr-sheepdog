package flow

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Tests for the worker watch (design.md 4.4, W1-W6; plan O38). Written
// before the watch exists: each case states the asks the row must return
// once workerWatch runs in N16, N22, N23, N32 and N33.

const watchRunA, watchRunB = "run-a1", "run-b2"

// watchRun is the worker fact as the engine projects it from its run record.
func watchRun(id string, turnEnd time.Time) Run {
	return (&RunRecord{ID: id, State: PhaseIdle, LastTurnEnd: turnEnd}).TaskRun()
}

// TestWorkerWatchRunIDFallsBackToAddress: an adopted run with no id keys
// by its terminal address, so two such runs never share keys; an id wins.
func TestWorkerWatchRunIDFallsBackToAddress(t *testing.T) {
	if got := (&RunRecord{Address: "w1", State: PhaseIdle}).TaskRun().ID; got != "w1" {
		t.Errorf("TaskRun().ID with no id = %q, want the address w1", got)
	}
	if got := (&RunRecord{ID: "run-a1", Address: "w1", State: PhaseIdle}).TaskRun().ID; got != "run-a1" {
		t.Errorf("TaskRun().ID = %q, want the id run-a1", got)
	}
}

func watchQuiet() time.Duration { return time.Duration(DefaultSettings().QuietMinutes) * time.Minute }

func doneAt(k string, at time.Time) Act { return Act{Key: k, Result: "done", At: at} }

// said is the act a delivered coordinator say or plan amend writes (4.4).
func said(at time.Time) Act { return doneAt(fmt.Sprintf("said@%d", at.Unix()), at) }

func watchNudge(tip, run string, n int) string {
	return fmt.Sprintf("nudge_worker@%s@%s@%d", tip, run, n)
}

func watchWake(tip, run string, n int) string {
	return fmt.Sprintf("wake_coordinator@worker_ignored@%s@%s@%d", tip, run, n)
}

// watchFixture is one watched row with its tell done two hours ago and its
// worker idle since an hour ago: the row itself asks nothing more.
type watchFixture struct {
	row, tip string
	msgs     int // done tell_worker_* acts in the fixture
	in       func() In
}

func watchFixtures() []watchFixture {
	idle := func(in *In) { in.Facts.Worker = watchRun(watchRunA, now.Add(-time.Hour)) }
	return []watchFixture{
		{"N22", "c1", 1, func() In {
			return with(changes, idle, func(in *In) {
				a0(in).Acts = []Act{doneAt("tell_worker_findings@1", now.Add(-2*time.Hour))}
			})
		}},
		{"N23", "b0", 0, func() In {
			return with(idle, func(in *In) {
				a0(in).Ready, a0(in).Rounds = nil, nil
				in.Facts.Tip, in.Facts.TipRel, in.Facts.PR = "b0", RelSame, PR{Answered: true}
				a0(in).Acts = []Act{doneAt(AskStartWorker, now.Add(-3*time.Hour))}
			})
		}},
		{"N32", "c1", 1, func() In {
			return with(conflict, idle, func(in *In) {
				a0(in).Acts = []Act{doneAt("tell_worker_conflict@c1", now.Add(-2*time.Hour))}
			})
		}},
		{"N16", "c1", 1, func() In {
			return with(noRounds, conflict, withOverride("c1", ChecksGreen, false), idle, func(in *In) {
				a0(in).Acts = []Act{doneAt("tell_worker_conflict@c1", now.Add(-2*time.Hour))}
			})
		}},
		{"N33", "c1", 1, func() In {
			return with(idle, func(in *In) {
				in.Facts.PR.Checks, in.Facts.PR.Failed = ChecksRed, []Failure{{Run: "42", Job: "200"}}
				a0(in).Acts = []Act{
					doneAt("rerun_ci@42@100@c1", now.Add(-3*time.Hour)),
					doneAt("tell_worker_ci@42@c1", now.Add(-2*time.Hour)),
				}
			})
		}},
	}
}

// matchRow runs the table and fails at once when the fixture lands on
// another row: a broken setup, not a watch result.
func matchRow(t *testing.T, want string, in In) Decision {
	t.Helper()
	r, d := FirstMatch(TaskRows, in)
	if r.ID != want {
		t.Fatalf("setup: matched %s (%v, %q), want %s", r.ID, d.Asked, d.Why, want)
	}
	return d
}

func hasWatchAsk(asked []string) bool {
	return slices.ContainsFunc(asked, func(k string) bool {
		return strings.HasPrefix(k, "nudge_worker@") || strings.HasPrefix(k, "wake_coordinator@worker_ignored@")
	})
}

// TestWorkerWatchFixturesAskNothingWhileWorking: with the worker working, each
// watched fixture asks nothing (so any ask in the tests below is the watch's).
func TestWorkerWatchFixturesAskNothingWhileWorking(t *testing.T) {
	for _, f := range watchFixtures() {
		in := f.in()
		in.Facts.Worker = Run{State: RunWorking}
		if d := matchRow(t, f.row, in); len(d.Asked) != 0 {
			t.Errorf("%s with the worker working asked %v, want nothing (W1)", f.row, d.Asked)
		}
	}
}

// TestWorkerWatchW1toW6 walks the watch table on every watched row.
func TestWorkerWatchW1toW6(t *testing.T) {
	q := watchQuiet()
	for _, f := range watchFixtures() {
		nudge, wake := watchNudge(f.tip, watchRunA, f.msgs), watchWake(f.tip, watchRunA, f.msgs)
		cases := []struct {
			name string
			mod  func(*In)
			want []string
		}{
			{"W1 working", func(in *In) { in.Facts.Worker = Run{State: RunWorking} }, nil},
			{"W2 open worker ask", func(in *In) {
				in.Asks = []Ask{{ID: "ask-w1", Kind: KindDecision, Task: "t", AskedBy: RoleWorker, RunID: watchRunA, Status: AskStatusOpen, At: now.Add(-50 * time.Minute)}}
			}, nil},
			{"W3 turn ended under quiet_minutes ago", func(in *In) { in.Facts.Worker = watchRun(watchRunA, now.Add(-q+time.Minute)) }, nil},
			{"W3 boundary: exactly quiet_minutes ago nudges", func(in *In) { in.Facts.Worker = watchRun(watchRunA, now.Add(-q)) }, []string{nudge}},
			{"W4 first ignored turn", nil, []string{nudge}},
			{"W5 second ignored turn", func(in *In) {
				a0(in).Acts = append(a0(in).Acts, doneAt(nudge, now.Add(-q-30*time.Minute)))
				in.Facts.Worker = watchRun(watchRunA, now.Add(-q-5*time.Minute))
			}, []string{wake}},
			{"W5 held by W3 after the reply", func(in *In) {
				a0(in).Acts = append(a0(in).Acts, doneAt(nudge, now.Add(-q-30*time.Minute)))
				in.Facts.Worker = watchRun(watchRunA, now.Add(-q+time.Minute))
			}, nil},
			{"W6 no turn ended after the nudge", func(in *In) {
				a0(in).Acts = append(a0(in).Acts, doneAt(nudge, now.Add(-30*time.Minute)))
			}, nil},
			{"W6 nudge and wake spent", func(in *In) {
				a0(in).Acts = append(a0(in).Acts, doneAt(nudge, now.Add(-q-30*time.Minute)), doneAt(wake, now.Add(-time.Minute)))
				in.Facts.Worker = watchRun(watchRunA, now.Add(-q-5*time.Minute))
			}, nil},
		}
		for _, c := range cases {
			in := f.in()
			if c.mod != nil {
				c.mod(&in)
			}
			r, d := FirstMatch(TaskRows, in)
			if r.ID != f.row {
				t.Errorf("%s %s: matched %s, want %s (the watch never changes the row)", f.row, c.name, r.ID, f.row)
				continue
			}
			if !slices.Equal(d.Asked, c.want) {
				t.Errorf("%s %s: asked %v, want %v", f.row, c.name, d.Asked, c.want)
			}
			if slices.Equal(c.want, []string{wake}) && slices.Equal(d.Asked, c.want) {
				for _, w := range []string{"idle", "say", "send-back", "plan amend", "park", "drop"} { // the row: holdWake adds it (engine checkWake)
					if !strings.Contains(d.Why, w) {
						t.Errorf("%s %s: wake why %q does not name %q", f.row, c.name, d.Why, w)
					}
				}
			}
		}
	}
}

// TestWorkerWatchEpisodes: a new tip, a new run, a new tell at the same H, a
// say and a plan amend each start an episode; a nudge, a retry and the answer
// to the worker's own ask do not (4.4, O38).
func TestWorkerWatchEpisodes(t *testing.T) {
	q := watchQuiet()
	spentAt := func(tip, run string, n int) func(*In) {
		return func(in *In) {
			a0(in).Acts = append(a0(in).Acts,
				doneAt(watchNudge(tip, run, n), now.Add(-3*q)),
				doneAt(watchWake(tip, run, n), now.Add(-2*q)))
			in.Facts.Worker = watchRun(watchRunA, now.Add(-q-5*time.Minute))
		}
	}
	n22 := watchFixtures()[0].in
	n23 := watchFixtures()[1].in
	type tc struct {
		name, row string
		in        In
		want      []string
	}
	var cases []tc
	add := func(name, row string, base func() In, want []string, mods ...func(*In)) {
		in := base()
		for _, m := range mods {
			m(&in)
		}
		cases = append(cases, tc{name, row, in, want})
	}
	add("spent episode stays quiet", "N22", n22, nil, spentAt("c1", watchRunA, 1))
	add("new tip", "N22", n22, []string{watchNudge("c2", watchRunA, 1)}, spentAt("c1", watchRunA, 1), func(in *In) {
		in.Facts.Tip, in.Facts.TipRel = "c2", RelAhead
	})
	add("new run", "N22", n22, []string{watchNudge("c1", watchRunB, 1)}, spentAt("c1", watchRunA, 1), func(in *In) {
		in.Facts.Worker = watchRun(watchRunB, now.Add(-q-5*time.Minute))
	})
	add("round 3 findings at the same H", "N22", n22, []string{watchNudge("c1", watchRunA, 2)}, spentAt("c1", watchRunA, 1), func(in *In) {
		a0(in).Rounds = []Round{
			{N: 1, Kind: RoundFull, Head: "c1", Verdict: VerdictChanges, Majors: 1},
			{N: 2, Kind: RoundFull, Head: "c1", Verdict: VerdictPass},
			{N: 3, Kind: RoundFull, Head: "c1", Verdict: VerdictChanges, Majors: 1},
		}
		a0(in).Rejects = []Reject{{Head: "c1", Round: 1, Why: "not a bug"}}
		a0(in).Acts = append(a0(in).Acts, doneAt("tell_worker_findings@3", now.Add(-q-10*time.Minute)))
	})
	add("coordinator say", "N22", n22, []string{watchNudge("c1", watchRunA, 2)}, spentAt("c1", watchRunA, 1), func(in *In) {
		a0(in).Acts = append(a0(in).Acts, said(now.Add(-q-10*time.Minute)))
	})
	add("delivered plan amend", "N23", n23, []string{watchNudge("b0", watchRunA, 1)}, spentAt("b0", watchRunA, 0), func(in *In) {
		a0(in).Acts = append(a0(in).Acts, said(now.Add(-q-10*time.Minute)))
	})
	add("a nudge does not count: the wake keeps its count", "N22", n22, []string{watchWake("c1", watchRunA, 1)}, func(in *In) {
		a0(in).Acts = append(a0(in).Acts, doneAt(watchNudge("c1", watchRunA, 1), now.Add(-3*q)))
		in.Facts.Worker = watchRun(watchRunA, now.Add(-q-5*time.Minute))
	})
	add("retry starts no episode and resets no count", "N22", n22, nil, spentAt("c1", watchRunA, 1), func(in *In) {
		a0(in).Acts = append(a0(in).Acts, doneAt(AskRetry, now.Add(-q-10*time.Minute)))
	})
	answered := func(in *In) {
		in.Asks = []Ask{{ID: "ask-w1", Kind: KindDecision, Task: "t", AskedBy: RoleWorker, RunID: watchRunA, Status: AskStatusAnswered,
			Answer: "yes", AnsweredBy: RoleCoordinator, At: now.Add(-3 * q), AnsweredAt: now.Add(-q - 10*time.Minute)}}
	}
	add("answer to its own ask, unspent episode: nudge, same count", "N22", n22, []string{watchNudge("c1", watchRunA, 1)}, answered)
	add("answer to its own ask, nudge spent: straight to W5", "N22", n22, []string{watchWake("c1", watchRunA, 1)}, answered, func(in *In) {
		a0(in).Acts = append(a0(in).Acts, doneAt(watchNudge("c1", watchRunA, 1), now.Add(-4*q)))
		in.Facts.Worker = watchRun(watchRunA, now.Add(-q-5*time.Minute))
	})
	add("N23 before any tell: count 0", "N23", n23, []string{watchNudge("b0", watchRunA, 0)})

	for _, c := range cases {
		r, d := FirstMatch(TaskRows, c.in)
		if r.ID != c.row {
			t.Errorf("%s: matched %s (%v), want %s", c.name, r.ID, d.Asked, c.row)
			continue
		}
		if !slices.Equal(d.Asked, c.want) {
			t.Errorf("%s: asked %v, want %v", c.name, d.Asked, c.want)
		}
	}
}

// TestWorkerWatchOnlyOnWatchedRows: rows the watch does not run in never
// nudge the worker or wake for it (4.4), whatever the worker's idle time;
// YieldSlots never picks a task on a pass it sits at a watched row (4.10).
// The first case is the control: N22 does nudge.
func TestWorkerWatchOnlyOnWatchedRows(t *testing.T) {
	long := func(in *In) { in.Facts.Worker = watchRun(watchRunA, now.Add(-time.Hour)) }
	if d := matchRow(t, "N22", watchFixtures()[0].in()); !slices.Equal(d.Asked, []string{watchNudge("c1", watchRunA, 1)}) {
		t.Errorf("control N22: asked %v, want the nudge", d.Asked)
	}
	for _, c := range []struct {
		row string
		in  In
	}{
		{"N7", with(diverged, long, func(in *In) {
			a0(in).Acts = []Act{doneAt("tell_worker_diverged@tip@c1", now.Add(-2*time.Hour))}
		})},
		{"N36", with(pending, long)},
		{"N38", with(baseRedF, behind, long)},
		{"N39", with(workingF)},
		{"N29", with(onePass, long, func(in *In) { in.Facts.Reviewer = Run{State: RunIdle} })},
		{"N33", with(long, func(in *In) { in.Facts.PR.Checks, in.Facts.PR.Failed = ChecksRed, []Failure{{Run: "42", Job: "100"}} })},
	} {
		d := matchRow(t, c.row, c.in)
		if hasWatchAsk(d.Asked) {
			t.Errorf("%s asked %v: the watch must not run there", c.row, d.Asked)
		}
	}
	for _, f := range watchFixtures() {
		in := f.in()
		task := in.Task
		task.Attempts = slices.Clone(task.Attempts)
		task.Attempts[0].RunID = "t1"
		task.Attempts[0].Run = &RunRecord{ID: watchRunA, Role: RoleWorker, State: PhaseIdle, LastTurnEnd: now.Add(-time.Hour)}
		got := YieldSlots(1, 1, 0, 1, []Task{task}, map[string]Facts{task.ID: in.Facts}, map[string]RunState{task.ID: RunIdle}, nil, in.Settings, now)
		if len(got) != 0 {
			t.Errorf("YieldSlots picked %v at %s, a watched row", got, f.row)
		}
	}
}
