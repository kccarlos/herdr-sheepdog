package projects

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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

// stateCase is a case of states.json: a project as a list shows it. Sign is the
// mark beside its line that every client draws for it, before the owner opened
// a project at rest.
type stateCase struct {
	Name string `json:"name"`
	Sign string `json:"sign"`
	Head Head   `json:"head"`
}

// footCase is a case of thread-foot.json: the foot of a thread's page. Line is
// what stands above the field, State the line under the title where it is not
// that of the status, Back the words that are in the field again, and Under what
// stands below the owner's words.
type footCase struct {
	Name  string  `json:"name"`
	Hold  string  `json:"hold,omitempty"` // of the project
	Run   RunView `json:"run"`
	State string  `json:"state,omitempty"`
	Line  string  `json:"line"`
	Red   bool    `json:"red,omitempty"`
	Field bool    `json:"field"`
	Send  bool    `json:"send"`
	Back  string  `json:"back,omitempty"`
	Under string  `json:"under,omitempty"`
}

// storyCase is a case of cards.json: where the cards and the threads stand in
// the conversation. Cards has only what places them.
type storyCase struct {
	Name   string               `json:"name"`
	Chat   []workerlog.ChatItem `json:"chat"`
	Events []Event              `json:"events"`
	Cards  []storyCard          `json:"cards"`
	Rows   []struct {
		Chat   string `json:"chat,omitempty"`
		Event  int64  `json:"event,omitempty"`
		Thread string `json:"thread,omitempty"`
		Card   int64  `json:"card,omitempty"`
	} `json:"rows"`
}

type storyCard struct {
	N      int64     `json:"n"`
	At     time.Time `json:"at"`
	Closed time.Time `json:"closed"`
}

// linkCases are the cases of links.json, which every client shares.
type linkCases struct {
	Names []nameCase `json:"names"`
	Pulls []pullCase `json:"pulls"`
}

// nameCase is a message of the lead, as Markdown, and the titles in it that
// become links to their threads, in the order of the words. Before and After are
// all the words around a link in its own block (paragraph, heading, item of a
// list, cell), as they stand on the screen once the links are made. Any run of
// white space in them is the same as one space. Some rules in exact words:
//   - Chinese, Japanese or Korean is a character of these ranges: 1100–11FF,
//     2E80–2FDF, 3005–3007, 3021–3029, 3031–3035, 3040–30FF, 3105–312F, 3131–318E,
//     31A0–31BF, 31F0–31FF, 3400–4DBF, 4E00–9FFF, A960–A97F, AC00–D7FF, F900–FAFF,
//     FF66–FFDC, 20000–3FFFF. Lengths are counted in code points.
//   - A word of a title has a letter or a digit in it.
//   - The place of a title is taken wherever it stands within its borders, also
//     where it gets no link: a second time, with the number of another thread, or
//     as the title of two threads. No shorter title is looked for there.
//   - Titles of the same length are looked for in the order of the threads.
type nameCase struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Runs []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"runs"`
	Links []struct {
		Run    string `json:"run"`
		Before string `json:"before"`
		Text   string `json:"text"`
		After  string `json:"after"`
	} `json:"links"`
}

// pullCase is the links of a result: those that are pull requests, each once,
// and the rest, which stay whole addresses. Words is what stands on the pill.
// A name in the path has only letters and digits of ASCII, ".", "_" and "-".
type pullCase struct {
	Name  string   `json:"name"`
	Links []string `json:"links"`
	Pulls []struct {
		Number  string `json:"number"`
		Repo    string `json:"repo"`
		Host    string `json:"host"`
		Words   string `json:"words"`
		Address string `json:"address"`
	} `json:"pulls"`
	Rest []string `json:"rest"`
}

// Guards against a field that is renamed, added or left out in the types or in
// the samples alone: the Swift and JavaScript clients are tested with these
// samples only, so they would go on reading what the daemon no longer sends.
func TestSamplesAreTheTypes(t *testing.T) {
	var codes refusals
	samples := map[string]any{
		"head.json": &Head{}, "head-quota.json": &Head{}, "head-ready.json": &Head{}, "head-opened.json": &Head{}, "view.json": &View{}, "view-stopped.json": &View{}, "view-not-started.json": &View{},
		"view-suggested.json": &View{}, "view-suggested-started.json": &View{}, "view-reopened.json": &View{}, "thread-foot.json": &[]footCase{}, "states.json": &[]stateCase{}, "cards.json": &[]storyCase{},
		"refusals.json": &codes, "chat.json": &[]chatCase{}, "rows.json": &[]rowsCase{}, "sentences.json": &[]sentenceCase{},
		"events.json": &[]eventCase{}, "links.json": &linkCases{}, "push.json": &map[string]any{}, // internal/push has its test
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

// Guards against a case of links.json that no client can pass: a link to a thread
// that is not in the case, or words that are not its title or not in the message.
func TestLinkCasesAreSound(t *testing.T) {
	b, err := os.ReadFile("testdata/links.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases linkCases
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Names) == 0 || len(cases.Pulls) == 0 {
		t.Fatal("links.json has no cases")
	}
	one := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	seen := map[string]bool{}
	for _, c := range cases.Names {
		if seen[c.Name] {
			t.Errorf("two cases are called %q", c.Name)
		}
		seen[c.Name] = true
		titles := map[string]string{}
		for _, r := range c.Runs {
			titles[r.ID] = one(r.Title)
		}
		for _, l := range c.Links {
			if title, ok := titles[l.Run]; !ok || title != one(l.Text) || !strings.Contains(one(c.Text), title) {
				t.Errorf("%s: %q is not the title of %s in the message", c.Name, l.Text, l.Run)
			}
			delete(titles, l.Run) // a thread has one link in a message
		}
	}
	for _, c := range cases.Pulls {
		if seen["pull "+c.Name] {
			t.Errorf("two cases are called %q", c.Name)
		}
		seen["pull "+c.Name] = true
		for _, p := range c.Pulls {
			if !slices.Contains(c.Links, p.Address) || slices.Contains(c.Rest, p.Address) {
				t.Errorf("%s: %s is not one of the links, or also in the rest", c.Name, p.Address)
			}
		}
	}
}
