package workerlog

import (
	"fmt"
	"testing"
	"time"
)

// recordLine is one line of a record in the shape of Claude Code 2.1.358, n
// minutes after 10:00.
func recordLine(n int, rest string) string {
	return fmt.Sprintf(`{"timestamp":"2027-01-02T10:%02d:00.000Z",%s}`+"\n", n, rest)
}

func userRow(origin, more, text string) string {
	if origin != "" {
		more = `"origin":{"kind":"` + origin + `"},` + more
	}
	return `"type":"user",` + more + `"message":{"role":"user","content":"` + text + `"}`
}

const (
	saidDone = `"type":"assistant","message":{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"Watching."}]}`
	calls    = `"type":"assistant","message":{"role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Monitor","input":{"command":"tail -f log","description":"Watch the log"}}]}`
	started  = `"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]},"toolUseResult":{"taskId":"m1","timeoutMs":0}`
	event    = "<task-notification> <task-id>m1</task-id> <summary>A line</summary> </task-notification>"
	timed    = `"type":"system","subtype":"turn_duration","durationMs":1`
)

// Two kinds of record that the recorded ones do not have. Catches a wait of 15
// minutes that begins anew with each event of a Monitor, where no turn_duration is
// written, and a turn for another agent that passes for one that a notice woke,
// whose finish nobody would hear of.
func TestTurnsOfARecord(t *testing.T) {
	woken := userRow("task-notification", "", event)
	for _, c := range []struct {
		name  string
		lines []string
		ended int // the minute, -1 while it works
		woken bool
	}{
		{"no turn_duration", []string{userRow("human", "", "Watch the log"), calls, started, saidDone}, 3, false},
		{"no turn_duration, an event", []string{userRow("human", "", "Watch the log"), calls, started, saidDone, woken}, -1, true},
		{"no turn_duration, two events", []string{userRow("human", "", "Watch the log"), calls, started, saidDone, woken, saidDone, woken, saidDone}, 3, true},
		{"a message of another agent", []string{userRow("human", "", "Go"), timed, woken, timed, userRow("peer", "", "Hello")}, -1, false},
		{"and its end", []string{userRow("human", "", "Go"), timed, woken, timed, userRow("peer", `"isMeta":true,`, "Hello"), timed}, 5, false},
		{"a schedule", []string{userRow("human", "", "Go"), timed, woken, timed, userRow("", `"isMeta":true,`, "Look at the build"), timed}, 5, false},
		{"another agent, while it works", []string{userRow("human", "", "Go"), timed, woken,
			`"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Hello","origin":{"kind":"peer"}}`, timed}, 4, false},
		{"a hook that goes on", []string{userRow("human", "", "Go"), timed, woken, saidDone, userRow("", `"isMeta":true,`, "Stop hook feedback: run the tests"), timed}, 1, true},
	} {
		j := newJobRecord(t, "main")
		j.lines = nil
		for i, l := range c.lines {
			j.lines = append(j.lines, recordLine(i, l))
		}
		j.at(len(j.lines))
		w, err := j.r.Work("w1:p1", j.sess)
		if err != nil {
			t.Fatal(err)
		}
		want := time.Time{}
		if c.ended >= 0 {
			want = time.Date(2027, 1, 2, 10, c.ended, 0, 0, time.UTC)
		}
		if !w.Ended.Equal(want) || w.Woken != c.woken {
			t.Errorf("%s: ended %v, woken %v", c.name, w.Ended, w.Woken)
		}
	}
}

// After /compact Claude Code lists a command as completed whose notice never came.
// Catches one that runs for twelve hours then.
func TestAJobThatIsListedAsCompleted(t *testing.T) {
	j := newJobRecord(t, "main")
	j.claude("idle", "2027-01-02T09:00:00Z", "2027-01-02T09:00:00Z")
	status := func(state string) string {
		return `"type":"attachment","attachment":{"type":"task_status","taskId":"m1","taskType":"local_bash","status":"` + state + `","description":"Watch the log"}`
	}
	j.lines = []string{recordLine(0, calls), recordLine(1, started), recordLine(2, status("running")), recordLine(3, status("completed"))}
	j.at(3)
	j.want("before", "running command Watch the log")
	j.at(4)
	j.want("after", "done command Watch the log")
	if jobs, _ := j.jobs(); !jobs[0].Ended.IsZero() || jobs[0].Began.IsZero() {
		t.Errorf("when: %+v", jobs[0])
	}
}
