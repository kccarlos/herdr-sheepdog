package projects

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

type refusals struct {
	Owner []struct {
		Status int     `json:"status"`
		Body   Refused `json:"body"`
	} `json:"owner"`
	Command []Reply `json:"command"`
}

type chatCase struct {
	Name  string `json:"name"`
	Query struct {
		Rev    string `json:"rev,omitempty"`
		From   *int64 `json:"from,omitempty"`
		Before *int64 `json:"before,omitempty"`
	} `json:"query"`
	Answer workerlog.ChatPage `json:"answer"`
}

type rowsCase struct {
	Name   string               `json:"name"`
	Chat   []workerlog.ChatItem `json:"chat"`
	More   bool                 `json:"more"`
	Events []Event              `json:"events"`
	Rows   []struct {
		Chat  string `json:"chat,omitempty"`
		Event int64  `json:"event,omitempty"`
	} `json:"rows"`
}

// eventCase is a case of events.json: the last row that the events make in the
// conversation of view.json, in the app and on the web page. Under is its second
// line: the lead's answer, or the question that was decided.
type eventCase struct {
	Name   string  `json:"name"`
	Events []Event `json:"events"`
	Words  string  `json:"words"`
	Under  string  `json:"under,omitempty"`
}

// sentenceCase is a case of sentences.json: what stands under the line of a
// project, in the command and on the web page.
type sentenceCase struct {
	Name         string        `json:"name"`
	LineKind     string        `json:"line_kind"`
	Asks         *Asks         `json:"asks,omitempty"`
	OpenDecision *OpenDecision `json:"open_decision,omitempty"`
	Say          string        `json:"say,omitempty"`
	Sentence     string        `json:"sentence"`
}

// Guards against a field that is renamed, added or left out in the types or in
// the samples alone: the Swift and JavaScript clients are tested with these
// samples only, so they would go on reading what the daemon no longer sends.
func TestSamplesAreTheTypes(t *testing.T) {
	var codes refusals
	samples := map[string]any{
		"head.json": &Head{}, "head-quota.json": &Head{}, "head-ready.json": &Head{}, "head-opened.json": &Head{}, "view.json": &View{}, "view-stopped.json": &View{}, "view-not-started.json": &View{},
		"refusals.json": &codes, "chat.json": &[]chatCase{}, "rows.json": &[]rowsCase{}, "sentences.json": &[]sentenceCase{},
		"events.json": &[]eventCase{}, "push.json": &map[string]any{}, // internal/push has its test
	}
	files, err := filepath.Glob("testdata/*")
	if err != nil || len(files) != len(samples) {
		t.Fatalf("testdata has %v, want one file for each of the %d samples (%v)", files, len(samples), err)
	}
	for name, to := range samples {
		b, err := os.ReadFile(filepath.Join("testdata", name))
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

	status := map[string]int{}
	for _, r := range codes.Owner {
		status[r.Body.Code] = r.Status
	}
	if !reflect.DeepEqual(status, Status) {
		t.Errorf("refusals.json has the statuses\n%v, the code\n%v", status, Status)
	}
}
