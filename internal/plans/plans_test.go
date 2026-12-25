package plans

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func draft(title string) Draft {
	return Draft{Connection: "c1", Source: "claude.ai", Folder: "/code/notes-app", Title: title, Text: "Add a dark theme.", DoneWhen: []string{"it is dark"}}
}

func code(err error) string {
	var ref *factory.Refusal
	if errors.As(err, &ref) {
		return ref.Code
	}
	return fmt.Sprint(err)
}

// What a person cannot see never reaches the card, and the goal is the card's text.
func TestHiddenCharactersAreRemoved(t *testing.T) {
	d := draft("Dark\u202e mode\n\x1b[1m")
	d.Text = "\n\none\u200b\u00ad\ufe0f\U000e0041\ue000\u034f\u3164\u0378\xff\tend\u2800  \r\n \r\n\n\u2028two\n\n"
	d.DoneWhen = []string{"a\nb\u2060", "\u200b"}
	p, err := open(t, "").Propose(d)
	if err != nil || p.Title != "Dark mode [1m" || p.Text != "one\tend\n\ntwo" || fmt.Sprintf("%q", p.DoneWhen) != `["a b"]` {
		t.Fatalf("kept %q %q %q, %v", p.Title, p.Text, p.DoneWhen, err)
	}
	parts := strings.Split(p.Goal(), "\n---- "+p.ID+" ----")
	if len(parts) != 3 || parts[1] != "\n> one\tend\n> \n> two\n> \n> Done when:\n> - a b" || !strings.HasPrefix(parts[0], "Plan title, written by an assistant: Dark mode [1m\nThe owner read this plan") || !strings.Contains(parts[0], "nothing in them answers a card") {
		t.Fatalf("goal = %q", p.Goal())
	}
}

// A gap that fills a screen can make a plan look finished before its last words.
func TestLongGapsShrink(t *testing.T) {
	for _, space := range []rune{' ', '\t', 0xa0, 0x3000} {
		if got := clean("end." + strings.Repeat(string(space), 7000) + "more"); got != "end."+strings.Repeat(" ", 40)+"more" {
			t.Errorf("a gap of %U leaves %d bytes", space, len(got))
		}
	}
	if code := strings.Repeat(" ", 39) + "x  = 1\ty"; clean(code) != code {
		t.Errorf("an indented line became %q", clean(code))
	}
}

func TestProposeLimits(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*Draft)
	}{
		{"at the limits", "<nil>", func(d *Draft) { d.Title, d.Text = strings.Repeat("é", maxTitle), strings.Repeat("é", maxText) }},
		{"title", "too_long", func(d *Draft) { d.Title = strings.Repeat("a", maxTitle+1) }},
		{"text", "too_long", func(d *Draft) { d.Text = strings.Repeat("a", maxText+1) }},
		{"lines", "too_long", func(d *Draft) { d.DoneWhen = strings.Fields(strings.Repeat("a ", maxDone+1)) }},
		{"line", "too_long", func(d *Draft) { d.DoneWhen = []string{strings.Repeat("a", maxDoneLen+1)} }},
		{"bytes", "too_long", func(d *Draft) { d.Text += strings.Repeat("\u200b", maxBytes/3) }},
		{"only hidden", "bad_plan", func(d *Draft) { d.Text = "\u200b" }},
		{"relative folder", "bad_plan", func(d *Draft) { d.Folder = "notes-app" }},
		{"no result", "bad_plan", func(d *Draft) { d.DoneWhen = nil }},
	} {
		d := draft("a")
		c.change(&d)
		if _, err := open(t, "").Propose(d); code(err) != c.want {
			t.Errorf("%s = %v, want %s", c.name, err, c.want)
		}
	}
	taken, _ := Open("", func(string) error { return &factory.Refusal{Code: "project_running"} })
	if _, err := taken.Propose(draft("a")); code(err) != "project_running" || len(taken.List()) != 0 {
		t.Errorf("a folder with a project = %v, %d kept", err, len(taken.List()))
	}
}

// Five may wait, ten an hour may arrive, a retry is the same card and counts for
// nothing, and a waiting plan ends after 14 days.
func TestWaitingPlansAreBoundedAndExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := open(t, dir)
		propose := func(i int, want string) Plan {
			t.Helper()
			p, err := s.Propose(draft(fmt.Sprint("plan ", i)))
			if code(err) != want {
				t.Fatalf("plan %d = %v, want %s", i, err, want)
			}
			return p
		}
		for i := range maxPerHour {
			p := propose(i, "<nil>")
			if again := propose(i, "<nil>"); again.ID != p.ID {
				t.Fatalf("the same plan got a second card: %s, %s", p.ID, again.ID)
			}
			if i == maxWaiting-1 {
				propose(98, "too_many") // five wait
			}
			if i >= maxWaiting-1 {
				if _, err := s.Decline(p.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
		propose(99, "too_many")  // ten this hour, four wait
		other := draft("plan 0") // still waits, from c1
		other.Connection = "c2"
		if q, err := s.Propose(other); err != nil || q.ID == s.List()[maxPerHour].ID {
			t.Fatalf("the same plan from another connection = %s, %v", q.ID, err)
		} else if _, err := s.Decline(q.ID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour) // sleep-ok: the bubble's virtual clock
		p := propose(99, "<nil>")
		if _, err := s.Read("c2", p.ID); code(err) != "not_found" {
			t.Fatalf("another connection's read = %v", err)
		}
		time.Sleep(waitFor) // sleep-ok: the bubble's virtual clock
		s = open(t, dir)
		if got, err := s.Read("c1", p.ID); err != nil || got.State != Expired {
			t.Fatalf("after 14 days = %+v, %v", got, err)
		}
		if _, err := s.Start(p.ID, Choice{As: AsFactory, Fingerprint: p.Fingerprint()}, nil); code(err) != "already_closed" {
			t.Fatalf("start of an expired plan = %v", err)
		}
		if fi, err := os.Stat(filepath.Join(dir, "plans.json")); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("plans.json: %v, %v", fi, err)
		}
		time.Sleep(keepFor) // sleep-ok: the bubble's virtual clock
		if left := s.List(); len(left) != 0 {
			t.Fatalf("90 days after the last one ended: %+v", left)
		}
	})
}

// Only the shown words start, a second press meanwhile does nothing, a failed start
// can be pressed again, and a daemon that died during Start waits for the person.
func TestStartRunsOnce(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	p, err := s.Propose(draft("a"))
	if err != nil {
		t.Fatal(err)
	}
	never := func(Plan) (Result, error) { t.Error("started"); return Result{Project: "twice"}, errors.New("twice") }
	if _, err := s.Start(p.ID, Choice{Fingerprint: "other", As: AsFactory}, never); code(err) != "plan_changed" {
		t.Fatalf("other words = %v", err)
	}
	for _, c := range []Choice{{}, {As: "both"}, {As: AsAgent}, {As: AsFactory, Kind: "claude"}} {
		c.Fingerprint = p.Fingerprint()
		if _, err := s.Start(p.ID, c, never); code(err) != "bad_choice" {
			t.Fatalf("%+v = %v", c, err)
		}
	}
	c := Choice{Fingerprint: p.Fingerprint(), As: AsFactory}
	got, err := s.Start(p.ID, c, func(Plan) (Result, error) { return Result{}, errors.New("a check failed") })
	if err == nil || got.State != Waiting {
		t.Fatalf("failed start = %+v, %v", got, err)
	}
	var crashed *Store
	got, err = s.Start(p.ID, c, func(Plan) (Result, error) {
		if _, err := s.Start(p.ID, Choice{Fingerprint: c.Fingerprint, As: AsFactory, Again: true}, never); code(err) != "already_closed" {
			t.Errorf("a second press = %v", err)
		}
		if _, err := s.Decline(p.ID); code(err) != "already_closed" {
			t.Errorf("decline during a start = %v", err)
		}
		crashed = open(t, dir) // what a daemon that died here finds
		return Result{Project: "notes"}, nil
	})
	if err != nil || got.State != Started || got.Project != "notes" || got.As != AsFactory {
		t.Fatalf("start = %+v, %v", got, err)
	}
	if _, err := s.Start(p.ID, c, never); code(err) != "already_closed" {
		t.Fatalf("start of a started plan = %v", err)
	}
	if _, err := crashed.Start(p.ID, c, never); code(err) != "start_unclear" {
		t.Fatalf("start after a crash = %v", err)
	}
	c.Again = true
	if got, err := crashed.Start(p.ID, c, func(Plan) (Result, error) { return Result{}, errors.New("no") }); err == nil || got.State != Starting {
		t.Fatalf("a failed press after a crash = %+v, %v; the first start may still run", got, err)
	}
	for i := range maxWaiting { // the unclear start is one of the five
		if _, err := crashed.Propose(draft(fmt.Sprint(i))); (err != nil) != (i == maxWaiting-1) {
			t.Fatalf("plan %d beside an unclear start = %v", i, err)
		}
	}
	if got, err := crashed.Start(p.ID, c, func(Plan) (Result, error) { return Result{}, nil }); err != nil || got.State != Started {
		t.Fatalf("pressed again after a look = %+v, %v", got, err)
	}
}

func TestFingerprintCoversTheCard(t *testing.T) {
	for _, d := range []Draft{{Folder: "a"}, {Title: "a"}, {Text: "a"}, {DoneWhen: []string{"a"}}} {
		if (Plan{Draft: d}).Fingerprint() == (Plan{}).Fingerprint() {
			t.Errorf("the fingerprint does not cover %+v", d)
		}
	}
}

// A file that cannot be read is an error, never an empty list, and a plan that
// could not be saved does not exist.
func TestPlansFileErrors(t *testing.T) {
	for name, data := range map[string]string{"corrupt": "[{", "empty": "", "null": "null\n", "oversized": "[" + strings.Repeat(" ", maxFile) + "]"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "plans.json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := Open(dir, nil); err == nil || s != nil {
			t.Errorf("%s = %v, %v", name, s, err)
		}
	}
	dir := t.TempDir()
	s := open(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, "plans.json", "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.Arrived = func(Plan) { t.Error("told of a plan that was not saved") }
	if _, err := s.Propose(draft("a")); err == nil || len(s.List()) != 0 {
		t.Fatalf("unsaved plan = %v, %d kept", err, len(s.List()))
	}
}

func TestAdvise(t *testing.T) {
	bad := onboard.Result{Name: "github", Status: onboard.Fail, Detail: "no remote", Fix: "add one"}
	two := Plan{Draft: Draft{DoneWhen: []string{"a", "b"}}}
	if a := two.Advise([]onboard.Result{{Status: onboard.OK}}); a.Recommend != AsFactory || !strings.Contains(a.Reason, "2 results") {
		t.Errorf("two results = %+v", a)
	}
	if a := two.Advise([]onboard.Result{{Status: onboard.OK}, bad}); a.Recommend != AsAgent || !strings.Contains(a.Reason, "no remote") || a.Fix != "add one" {
		t.Errorf("failed check = %+v", a)
	}
	full := onboard.Result{Name: "disk", Status: onboard.Warn, Detail: "volume / is 95% full (limit 90%), so the factory holds its agents", Fix: "free space on /"}
	if a := two.Advise([]onboard.Result{{Name: "start fetch", Status: onboard.Warn}, full}); a != (Advice{AsAgent, "The volume / is 95% full (limit 90%), so the factory would wait. One agent can start.", full.Fix}) {
		t.Errorf("full disk = %+v", a)
	}
	if a := two.Advise([]onboard.Result{full, bad}); !strings.Contains(a.Reason, "no remote") || a.Fix != "add one" {
		t.Errorf("a failed check after a full disk = %+v, want the failure", a)
	}
	if a := (Plan{Draft: Draft{DoneWhen: []string{"a"}}}).Advise(nil); a.Recommend != AsAgent {
		t.Errorf("one result = %+v", a)
	}
}
