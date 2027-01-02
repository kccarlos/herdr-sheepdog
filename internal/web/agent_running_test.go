package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// Guards against a field that is renamed, added or left out in the types or in
// the samples alone: the clients are tested with these samples only.
func TestAgentRunningSamplesAreTheTypes(t *testing.T) {
	samples := map[string]any{
		"running.json": &AgentRunning{}, "running-one.json": &AgentRunning{}, "running-none.json": &AgentRunning{},
		"state.json": &struct {
			Agents []AgentView                `json:"agents"`
			Counts supervisor.AttentionCounts `json:"attention_counts"`
		}{},
	}
	files, err := filepath.Glob("testdata/agentrunning/*")
	if err != nil || len(files) != len(samples) {
		t.Fatalf("testdata has %v, want one file for each of the %d samples (%v)", files, len(samples), err)
	}
	for name, to := range samples {
		b, err := os.ReadFile(filepath.Join("testdata", "agentrunning", name))
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(to); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		back, err := json.Marshal(to)
		if err != nil {
			t.Fatal(err)
		}
		var want, got any
		if err := json.Unmarshal(b, &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(back, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%s comes back as\n%s", name, back)
		}
	}
}

// The list of an agent over HTTP. The record is old and no Claude Code has it
// open, so nothing runs; what the fields of a running one look like is in the
// samples. None of it is logged.
func TestAgentRunningRoute(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	for _, f := range []string{wsproto.FeatureAgentRunning, wsproto.FeatureUsageLimit} {
		if !slices.Contains(h.srv.features(), f) {
			t.Errorf("the app is not told of %s", f)
		}
	}
	trackWorking(t, h, "fake:1", "auth", "working")
	trackWorking(t, h, "fake:2", "docs", "working")
	recorded, err := os.ReadFile("../workerlog/testdata/clauderunning/2.1.358-main.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(record, bytes.Join(bytes.SplitAfter(recorded, []byte("\n"))[:22], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("fake:1", func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "claude", "herdr:claude", herdr.SessionKindPath, record
		a.State = herdr.StateDone
	}); err != nil {
		t.Fatal(err)
	}
	dev := h.pairDevice()
	h.asRemote()
	if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "running"), "", nil, nil), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	look := func(pane string) AgentRunning {
		t.Helper()
		var got AgentRunning
		if code, _ := h.do(h.authedRequest("GET", windowPath(pane, "running"), dev.ticket, nil, nil), &got); code != http.StatusOK {
			t.Fatalf("%s = %d", pane, code)
		}
		return got
	}
	at := func(s string) *time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	if got, want := look("fake:1"), (AgentRunning{Items: []supervisor.AgentJob{
		{ID: "bhc8zsxwi", Kind: "command", Title: "./slow.sh 300", State: "stopped", Began: at("2027-01-01T23:49:13Z"), Ended: at("2027-01-01T23:50:07Z")},
		{ID: "b1qfxv8dm", Kind: "command", Title: "Water the beds", State: "done", Began: at("2027-01-01T23:49:13Z"), Ended: at("2027-01-01T23:49:31Z")},
		{ID: "bfaei6yfh", Kind: "command", Title: "Weed the path", State: "failed", Began: at("2027-01-01T23:49:13Z"), Ended: at("2027-01-01T23:49:19Z")},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %+v", got)
	}
	var one AgentRunning
	if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "running")+"?id=b1qfxv8dm", dev.ticket, nil, nil), &one); code != http.StatusOK || len(one.Items) != 1 || one.Items[0].Title != "Water the beds" || one.Items[0].Command != "./slow.sh 6" {
		t.Errorf("one alone = %d %+v", code, one)
	}
	if got := look("fake:2"); got.Items == nil || len(got.Items) != 0 {
		t.Errorf("another program's agent: %+v", got)
	}
	var st struct{ Agents []map[string]any }
	if code, _ := h.do(h.authedRequest("GET", "/api/state", dev.ticket, nil, nil), &st); code != http.StatusOK || len(st.Agents) != 2 {
		t.Fatalf("state = %d %+v", code, st)
	}
	for _, a := range st.Agents {
		if a["running"] != nil {
			t.Errorf("nothing runs: %v", a["running"])
		}
	}
	for _, ev := range h.log.Tail(0) {
		if strings.Contains(string(ev.Payload), "Water the beds") {
			t.Errorf("%s has a title: %s", ev.Type, ev.Payload)
		}
	}
}

// An old client reads state, attention.group and the counts of before: they must
// not move because something runs.
func TestRunningDoesNotMoveWhatOldClientsRead(t *testing.T) {
	h, stub := stubHarness(t)
	trackWorking(t, h, "w1:p2", "auth", "working")
	if _, err := h.store.Update("w1:p2", func(a *state.Agent) { a.State = herdr.StateDone }); err != nil {
		t.Fatal(err)
	}
	stub.state = supervisor.AttentionState{Available: true, Counts: supervisor.AttentionCounts{DoneUnread: 1, StillRunning: 1}, Agents: map[string]supervisor.AgentAttention{
		"w1:p2": {Group: "done", Unread: true, StillRunning: true, Running: supervisor.Running{Commands: 1}, Failed: supervisor.Running{Agents: 1}},
	}}
	var st struct {
		Agents []struct {
			State     string         `json:"state"`
			Running   map[string]int `json:"running"`
			Failed    map[string]int `json:"failed"`
			Attention map[string]any `json:"attention"`
		} `json:"agents"`
		Counts map[string]int `json:"attention_counts"`
	}
	h.getJSON("/api/state", &st)
	if len(st.Agents) != 1 {
		t.Fatalf("state = %+v", st)
	}
	a := st.Agents[0]
	if a.State != "done" || a.Attention["group"] != "done" || a.Attention["unread"] != true || a.Attention["still_running"] != true || a.Running["commands"] != 1 || a.Failed["agents"] != 1 {
		t.Errorf("agent = %+v", a)
	}
	if want := map[string]int{"needs_you": 0, "working": 0, "done_unread": 1, "still_running": 1}; !reflect.DeepEqual(st.Counts, want) {
		t.Errorf("counts = %v", st.Counts)
	}
}
