package projects

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

const firstWords = "Move the old map too."

// unstarted makes a project with only a folder and turns the rig to it.
func (r *rig) unstarted() string {
	r.Helper()
	folder := filepath.Join(r.dir, "..", "orchard")
	h, err := r.e.Create(r.Context(), "phone", Create{Folder: folder})
	if err != nil {
		r.Fatal(err)
	}
	r.id, r.starts, r.typed = h.ID, nil, nil
	return folder
}

func (r *rig) say(text string) (Said, error) {
	return r.e.Say(r.Context(), "phone", r.id, Words{Text: text})
}

// waitsToBegin: a client sees a project at rest that has not started, and nothing ran for it.
func (r *rig) waitsToBegin(draft string) {
	r.Helper()
	v := r.view()
	if !v.NotStarted || v.Line != "Not started" || v.LineKind != LineReady || v.Lead.State != LeadIdle || v.Lead.PaneID != "" || v.ReadyAt != nil ||
		v.Hold != "" || v.Goal != "" || v.Draft != draft || v.NeedsYou != 0 || len(v.Leads) != 0 {
		r.Fatalf("a project that has not started is shown as %+v", v)
	}
}

// Guards against a project without a goal that starts an agent, is lost or held
// by a restart, or gives its folder away, and against an act that breaks it
// before its first message.
func TestProjectWithoutAGoalWaits(t *testing.T) {
	r := newRig(t)
	folder := r.unstarted()
	r.tick(time.Hour)
	r.waitsToBegin("")
	if p := r.project(); p.Name != "orchard" {
		t.Errorf("it is called %q", p.Name)
	}
	if _, err := r.e.Create(t.Context(), "phone", Create{Folder: folder, Goal: "x"}); codeOf(err) != CodeFolderTaken {
		t.Errorf("a second project in its folder = %v", err)
	}
	r.act(Act{Verb: ActStop})
	r.act(Act{Verb: ActContinue})
	r.act(Act{Verb: ActNote, Text: "The old site stays."})
	for _, how := range []string{HowFresh, HowReopen} {
		if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActLead, Target: how}); codeOf(err) != CodeNotStarted {
			t.Errorf("%s lead = %v", how, err)
		}
	}
	for rev, reset := range map[string]bool{"": false, revNone: false, "1~x": true} {
		page, err := r.e.Chat(t.Context(), r.id, workerlog.ChatQuery{Rev: rev})
		if err != nil || page.Items == nil || len(page.Items) != 0 || page.Rev != revNone || page.Reset != reset {
			t.Errorf("its chat after %q = %+v, %v", rev, page, err)
		}
	}
	r.restart()
	r.tick(time.Hour)
	r.waitsToBegin("")

	if v := r.act(Act{Verb: ActArchive, On: true}); v.Line != "Archived" {
		t.Errorf("archived it says %q", v.Line)
	}
	if _, err := r.say(firstWords); codeOf(err) != CodeArchived {
		t.Errorf("a message to the archive = %v", err)
	}
	other, err := r.e.Create(t.Context(), "phone", Create{Folder: folder})
	if err != nil {
		t.Fatalf("its folder is not free: %v", err)
	}
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActArchive}); codeOf(err) != CodeFolderTaken {
		t.Errorf("out of the archive beside another = %v", err)
	}
	if _, err := r.e.Act(t.Context(), "phone", other.ID, Act{Verb: ActArchive, On: true}); err != nil {
		t.Fatal(err)
	}
	r.act(Act{Verb: ActArchive})
	r.waitsToBegin("")
	if len(r.starts) != 0 || len(r.typed) != 0 {
		t.Errorf("it started %v and typed %v", r.starts, r.typed)
	}
}

// Guards against a first message that starts the lead in another way than a
// goal does, after a restart too, and against a repeat of it that the lead gets twice.
func TestFirstMessageIsTheGoal(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	r.restart() // all of it in one second
	if _, err := r.say(strings.Repeat("ö", MaxWordsText+1)); codeOf(err) != CodeBadInput {
		t.Errorf("a goal above the limit = %v", err)
	}
	r.waitsToBegin("")
	const words = "! the old map goes\r\nand the blog stays"
	want := "! the old map goes\nand the blog stays"
	said, err := r.say(" " + words + " ")
	if err != nil || said != (Said{Kind: SaidHeld, Started: true}) {
		t.Fatalf("say = %+v, %v", said, err)
	}
	r.restart() // the answer was lost, and the new daemon knows no key
	if again, err := r.say(words); err != nil || again != said {
		t.Fatalf("the same words again = %+v, %v", again, err)
	}
	p := r.onDisk()
	if p.Goal != want || p.Draft != "" || len(p.Words) != 1 || p.Words[0].N != 1 || p.Words[0].Text != want || len(r.starts) != 1 {
		t.Fatalf("goal %q, draft %q, words %+v, %d starts", p.Goal, p.Draft, p.Words, len(r.starts))
	}
	if v := r.view(); v.NotStarted || v.Goal != want || len(v.Leads) != 1 || v.Lead.PaneID == "" {
		t.Errorf("started it is shown as %+v", v)
	}
	r.tick(0)
	got := r.sent("l1")
	if len(got) != 1 {
		t.Fatalf("the lead got %q", got)
	}
	has(t, got[0], "> ! the old map goes\n> and the blog stays\n", leadBegin)
	r.rest("l1")
	if said, err := r.say(words[2:]); err != nil || said.Kind != SaidSent || said.Started {
		t.Errorf("a later message = %+v, %v", said, err)
	}
}

// Guards against two leads, or a lost message, when two first messages come at once.
func TestTwoFirstMessages(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	var second sync.WaitGroup
	var said Said
	var err2 error
	r.onStart = func(StartSpec) error {
		v := r.view()
		if v.NotStarted || v.Goal != firstWords || v.Lead.State != LeadStarting || v.LineKind != LineWorking {
			t.Errorf("while the lead starts: %+v", v)
		}
		if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActArchive, On: true}); codeOf(err) != CodeLeadBusy {
			t.Errorf("archived while its lead starts: %v", err)
		}
		second.Go(func() { said, err2 = r.say("And check the links.") })
		return nil
	}
	if first, err := r.say(firstWords); err != nil || !first.Started {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second.Wait()
	p := r.project()
	if err2 != nil || said.Started || len(r.starts) != 1 || p.Goal != firstWords || len(p.Words) != 2 || p.Words[1].Text != "And check the links." {
		t.Fatalf("second = %+v, %v; %d starts, goal %q, words %+v", said, err2, len(r.starts), p.Goal, p.Words)
	}
	if got := strings.Join(r.sent("l1"), ""); !strings.Contains(got, firstWords) || !strings.Contains(got, "And check the links.") {
		t.Errorf("the lead got %q", got)
	}
}

// Guards against a first message that is lost with its failed start, and a
// project that then looks failed, stays stopped or cannot be started again.
func TestFirstMessageIsKeptWhenTheLeadDoesNotStart(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	var disk Project
	r.onStart = func(StartSpec) error {
		disk = r.onDisk() // what a daemon that ends now leaves behind
		r.act(Act{Verb: ActStop})
		return errors.New("the terminal did not open")
	}
	if _, err := r.say(firstWords); codeOf(err) != CodeStartFailed {
		t.Fatalf("say = %v", err)
	}
	if disk.Draft != firstWords || !disk.notStarted() {
		t.Errorf("while it started the record had draft %q, words %+v", disk.Draft, disk.Words)
	}
	r.waitsToBegin(firstWords)
	r.restart()
	r.tick(time.Hour)
	r.waitsToBegin(firstWords)

	r.onStart = nil
	r.e.blocked = func(string) error { return errors.New("a factory project runs here") }
	if _, err := r.say("Something else."); codeOf(err) != CodeFactoryRunning {
		t.Errorf("beside a factory project = %v", err)
	}
	r.waitsToBegin("Something else.")
	r.e.blocked = func(string) error { return nil }

	// Stop all while it starts: the words are the goal, and wait for Continue.
	r.onStart = func(StartSpec) error { r.act(Act{Verb: ActStop}); return nil }
	if said, err := r.say(firstWords); err != nil || !said.Started {
		t.Fatalf("say = %+v, %v", said, err)
	}
	r.tick(time.Minute)
	if got := r.sent("l1"); len(got) != 0 || r.project().Draft != "" {
		t.Fatalf("after Stop all the lead got %q", got)
	}
	r.act(Act{Verb: ActContinue})
	r.tick(0)
	if got := r.sent("l1"); len(got) != 1 || !strings.Contains(got[0], firstWords) {
		t.Errorf("after Continue the lead got %q", got)
	}
}

// Guards against a Stop all that outlives the start it stopped, when the daemon
// ends in between: the next first message would start a lead that is held.
func TestStopDuringAStartThatTheDaemonDidNotFinish(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	file := filepath.Join(r.dir, r.id, recordFile)
	var disk []byte
	r.onStart = func(StartSpec) error {
		r.act(Act{Verb: ActStop})
		var err error
		disk, err = os.ReadFile(file)
		return errors.Join(err, errors.New("the daemon ends here"))
	}
	_, _ = r.say(firstWords)
	if err := os.WriteFile(file, disk, 0o600); err != nil {
		t.Fatal(err)
	}
	if p := r.onDisk(); p.Hold != HoldStopped || !p.notStarted() {
		t.Fatalf("the daemon left hold %q, words %+v", p.Hold, p.Words)
	}
	r.onStart = nil
	r.restart()
	r.waitsToBegin(firstWords)
	if _, err := r.say(firstWords); err != nil {
		t.Fatal(err)
	}
	if v := r.view(); v.Hold != "" || v.Stop != nil {
		t.Errorf("the lead starts with hold %q, stop %+v", v.Hold, v.Stop)
	}
}

// Guards against "it started" for a repeat of the goal when the lead ended before it got it.
func TestFirstMessageAgainWhenTheLeadIsGone(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	r.tick(time.Second)
	if _, err := r.say(firstWords); err != nil {
		t.Fatal(err)
	}
	pane := r.pane("l1")
	r.mu.Lock()
	delete(r.agents, pane)
	r.mu.Unlock()
	r.tick(2 * launchWait)
	if _, err := r.say(firstWords); codeOf(err) != CodeLeadGone {
		t.Fatalf("the same words to a lead that is gone = %v", err)
	}
	r.act(Act{Verb: ActLead, Target: HowReopen})
	r.tick(0)
	if got := strings.Join(r.sent("l1"), ""); !strings.Contains(got, firstWords) || len(r.project().Words) != 1 {
		t.Errorf("opened again the lead got %q", got)
	}
}

// Guards against a sample that the daemon would not send.
func TestNotStartedSample(t *testing.T) {
	r := newRig(t)
	r.unstarted()
	r.onStart = func(StartSpec) error { return errors.New("no") }
	_, _ = r.say("Move the site to the new theme.")
	var want View
	sample(t, "view-not-started.json", &want)
	got := r.view()
	want.ID, want.Name, want.Folder, want.LastAt = got.ID, got.Name, got.Folder, got.LastAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the daemon sends\n%+v\nthe sample has\n%+v", got, want)
	}
}
