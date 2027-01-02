package push

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/presence"
)

// desk is a computer and its agents as the sender asks about them, with a
// clock that only the test moves.
type desk struct {
	t     *testing.T
	s     *Sender
	apns  *fakeAPNs
	relay *fakeRelay
	log   *recLog

	mu    sync.Mutex
	now   time.Time
	here  presence.State
	asked int             // how often presence was asked
	open  map[string]bool // the open questions, by pending id or "pane:<id>"
	seen  map[string]bool // panes whose finish was seen
	needs int
	next  *Notification // what the pane asks after its question
	since time.Time
	runs  string // what the agent left running
}

func (d *desk) host() Host {
	locked := func(f func()) { d.mu.Lock(); defer d.mu.Unlock(); f() }
	return Host{
		NeedsYou: func(context.Context) (n int) { locked(func() { n = d.needs }); return },
		Asks:     func(n Notification) (ok bool) { locked(func() { ok = d.open[n.question()] }); return },
		Question: func(key string) (n Notification, since time.Time, ok bool) {
			locked(func() {
				since = d.since
				switch {
				case d.next != nil:
					n, ok = *d.next, true
				case d.open[key]:
					n, ok = question(key), true
				}
			})
			return
		},
		FinishStands: func(_ context.Context, pane string) (ok bool) { locked(func() { ok = !d.seen[pane] }); return },
		StillRuns:    func(string) (words string) { locked(func() { words = d.runs }); return },
		Here:         func(context.Context) (st presence.State) { locked(func() { st = d.here; d.asked++ }); return },
		CanTell:      func(context.Context) bool { return true },
	}
}

func question(id string) Notification {
	return Notification{EventID: "evt-" + id, PendingID: id, PaneID: "w1:" + id, Agent: "auth", Kind: KindApproval, Text: "auth asks " + id, NeedsYou: true}
}

func newDesk(t *testing.T, dir string) *desk {
	t.Helper()
	d := &desk{t: t, apns: newFakeAPNs(t), now: time.Unix(1_800_000_000, 0), here: presence.Here, open: map[string]bool{}, seen: map[string]bool{}}
	d.s, d.log, _ = newTestSender(t, d.apns, dir)
	d.plug()
	return d
}

func (d *desk) plug() {
	d.s.cfg.Now = func() time.Time { d.mu.Lock(); defer d.mu.Unlock(); return d.now }
	d.s.SetHost(d.host())
}

func (d *desk) phone(tok, when string) {
	d.t.Helper()
	if _, err := d.s.RegisterDevice(Registration{Token: tok, Environment: EnvProduction, DeviceID: "dev-" + tok[:1], When: when, Silent: true}); err != nil {
		d.t.Fatal(err)
	}
}

// ask raises a question and notifies the phones of it.
func (d *desk) ask(id string) {
	d.set(func() { d.open[id] = true })
	d.s.Notify(question(id))
}

func (d *desk) set(f func()) { d.mu.Lock(); defer d.mu.Unlock(); f() }

// pass lets the time go by in steps of a second.
func (d *desk) pass(by time.Duration) {
	for ; by > 0; by -= time.Second {
		d.set(func() { d.now = d.now.Add(time.Second) })
		d.s.step(context.Background())
		d.s.Wait()
	}
}

// sent are the texts of the alerts one phone got.
func (d *desk) sent(tok string) []string {
	d.s.Wait()
	out := []string{}
	for _, r := range d.apns.requests() {
		if r.path == "/3/device/"+tok && r.header.Get("apns-push-type") == "alert" {
			out = append(out, r.body["aps"].(map[string]any)["alert"].(map[string]any)["body"].(string))
		}
	}
	return out
}

func (d *desk) want(tok string, texts ...string) {
	d.t.Helper()
	if got := d.sent(tok); !slices.Equal(got, texts) {
		d.t.Errorf("phone %s got %q, want %q", tok[:1], got, texts)
	}
}

// Two phones chose differently: one hears at once, the other after two
// minutes at most, never later.
func TestQuestionWaitsTwoMinutesAtMost(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokA, WhenAlways)
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.want(tokA, "auth asks q1")
	d.pass(118 * time.Second)
	d.want(tokB)
	d.pass(2 * time.Second)
	d.want(tokB, "auth asks q1")
	d.pass(time.Minute)
	d.want(tokA, "auth asks q1")
	d.want(tokB, "auth asks q1")
}

// Everything but a clear "here" sends the alert at once.
func TestNobodyHereSendsAtOnce(t *testing.T) {
	for _, state := range []presence.State{presence.Away, presence.Unknown} {
		d := newDesk(t, "")
		d.here = state
		d.phone(tokB, WhenAway)
		d.ask("q1")
		d.pass(time.Second)
		d.want(tokB, "auth asks q1")
	}
}

func TestLeavingSendsEverythingAtOnce(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindFailed, Text: "docs failed"})
	d.s.Notify(Notification{EventID: "e3", PaneID: "w1:p3", Kind: KindDone, Text: "web finished"})
	d.pass(20 * time.Second)
	d.want(tokB)
	d.set(func() { d.here = presence.Away })
	d.pass(presenceEvery)
	got := d.sent(tokB)
	slices.Sort(got)
	if want := []string{"auth asks q1", "docs failed", "web finished"}; !slices.Equal(got, want) {
		t.Errorf("after leaving: %q, want %q", got, want)
	}
}

// A failure waits like a question, a finish 15 minutes.
func TestFailureAndFinishWait(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.s.Notify(Notification{EventID: "e1", PaneID: "w1:p1", Kind: KindFailed, Text: "failed"})
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindDone, Text: "finished"})
	d.pass(2 * time.Minute)
	d.want(tokB, "failed")
	d.pass(12*time.Minute + 58*time.Second)
	d.want(tokB, "failed")
	d.pass(2 * time.Second)
	d.want(tokB, "failed", "finished")
}

// A finish that waited 10 minutes for what the agent left running waits 5 more at
// the computer, not 15, and what it says of that is decided as it goes out.
func TestFinishWaitsFifteenMinutesInAll(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokA, WhenAlways)
	d.phone(tokB, WhenAway)
	d.runs = "2 commands still run."
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindDone, Text: "auth finished.", Since: d.now.Add(-10 * time.Minute)})
	d.want(tokA, "auth finished. 2 commands still run.")
	d.pass(4*time.Minute + 58*time.Second)
	d.want(tokB)
	d.set(func() { d.runs = "1 command still runs." })
	d.pass(time.Second)
	d.want(tokB, "auth finished. 1 command still runs.")
	d.pass(FinishWait)
	d.want(tokA, "auth finished. 2 commands still run.")
	d.want(tokB, "auth finished. 1 command still runs.")

	d.s.Notify(Notification{EventID: "e3", PaneID: "w1:p2", Kind: KindDone, Text: "auth finished.", Since: d.now.Add(-FinishWait)})
	d.pass(time.Second)
	d.want(tokB, "auth finished. 1 command still runs.", "auth finished. 1 command still runs.")
}

func TestWhatNoLongerMattersIsDropped(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindDone, Text: "seen"})
	d.s.Notify(Notification{EventID: "e3", PaneID: "w1:p3", AlsoPanes: []string{"w1:p4"}, Kind: KindDone, Text: "2 agents finished."})
	d.s.Notify(Notification{EventID: "e5", PaneID: "w1:p5", Kind: KindFailed, Text: "failed"})
	d.set(func() { d.open["q1"] = false; d.seen = map[string]bool{"w1:p2": true, "w1:p3": true, "w1:p5": true} })
	d.pass(16 * time.Minute)
	d.want(tokB, "failed", "2 agents finished.") // one of the two was not seen
}

// The mark that a finish is unread can come after the finish itself.
func TestFinishIsNotTakenForSeenTooEarly(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.seen["w1:p2"] = true
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindDone, Text: "finished"})
	d.pass(marksLate - time.Second)
	d.set(func() { d.seen = map[string]bool{} })
	d.pass(FinishWait)
	d.want(tokB, "finished")
}

func TestSecurityAlertsNeverWait(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.s.Notify(Notification{EventID: "a", Kind: KindDevicePaired, Text: "paired", NeedsYou: true})
	d.s.Wait()
	d.s.Notify(Notification{EventID: "b", Kind: KindAssistantConnected, Text: "connected", NeedsYou: true})
	d.want(tokB, "paired", "connected")
	if d.asked != 0 {
		t.Errorf("presence was asked %d times", d.asked)
	}
}

// Presence is nobody's business unless an alert waits and a phone chose it.
func TestPresenceIsAskedOnlyWhileAnAlertWaits(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.pass(10 * time.Second)
	d.phone(tokB, WhenAway)
	d.pass(10 * time.Second)
	if d.asked != 0 {
		t.Fatalf("asked %d times with nothing waiting", d.asked)
	}
	d.ask("q2")
	d.pass(20 * time.Second)
	if d.asked < 2 || d.asked > 5 {
		t.Errorf("asked %d times in 20 s", d.asked)
	}
	d.set(func() { d.open["q2"], d.asked = false, 0 })
	d.pass(20 * time.Second)
	if d.asked != 0 {
		t.Errorf("asked %d times after the answer", d.asked)
	}
}

// The user changes the phone back while an alert waits.
func TestChoosingAlwaysSendsWhatWaits(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.pass(5 * time.Second)
	d.phone(tokB, "")
	d.pass(time.Second)
	d.want(tokB, "auth asks q1")
	d.pass(3 * time.Minute)
	d.want(tokB, "auth asks q1")
}

// The agent's question changed without a new announcement: the phone hears of
// the one that is open.
func TestQuestionThatChangedIsNotLost(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.pass(10 * time.Second)
	next := question("q2")
	d.set(func() { d.open, d.next, d.since = map[string]bool{"q2": true}, &next, d.now })
	d.pass(2 * time.Minute)
	d.want(tokB, "auth asks q2")
}

// A restart loses what waits in memory, and an open question is sent again.
func TestRestartSendsAnOpenQuestionThatThePhoneDoesNotHave(t *testing.T) {
	dir := t.TempDir()
	d := newDesk(t, dir)
	d.phone(tokA, WhenAlways)
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.ask("q2")
	d.pass(10 * time.Second)
	d.set(func() { d.open["q2"] = false; d.since = d.now })

	s, _, _ := newTestSender(t, d.apns, dir)
	d.s = s
	d.plug()
	d.s.restoreOwed()
	d.pass(time.Second)
	d.want(tokB)
	d.pass(2 * time.Minute)
	d.want(tokB, "auth asks q1")
	if got := d.sent(tokA); len(got) != 2 {
		t.Errorf("the phone that has them got %q", got)
	}
	for _, dev := range d.s.Devices() {
		if len(dev.Owed) != 0 {
			t.Errorf("still owed: %q", dev.Owed)
		}
	}
}

// The daemon ends while alerts wait: only a failure would never come back.
func TestShutdownSendsAFailureThatWaits(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.s.Notify(Notification{EventID: "e2", PaneID: "w1:p2", Kind: KindFailed, Text: "failed"})
	d.s.Notify(Notification{EventID: "e3", PaneID: "w1:p3", Kind: KindDone, Text: "finished"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.s.Run(ctx)
	d.want(tokB, "failed")
}

// Without the two new fields everything is as before them, also after another
// registration of an older app.
func TestOldRegistration(t *testing.T) {
	d := newDesk(t, "")
	for _, r := range []Registration{{When: "later than this daemon"}, {}} {
		r.Token, r.Environment = tokA, EnvProduction
		dev, err := d.s.RegisterDevice(r)
		if err != nil || dev.When != "" || dev.Silent {
			t.Fatalf("registered %+v, %v", dev, err)
		}
	}
	d.ask("q1")
	d.want(tokA, "auth asks q1")
	d.phone(tokA, WhenAway) // put must see that only this changed
	if dev := d.s.Devices()[0]; dev.When != WhenAway || !dev.Silent {
		t.Errorf("the new choice was not kept: %+v", dev)
	}
}

func TestStatusNamesTheChoice(t *testing.T) {
	d := newDesk(t, "")
	if st := d.s.Status(); !st.AwayChoice || st.Presence != "known" {
		t.Errorf("status = %+v", st)
	}
	d.phone(tokB, WhenAway)
	d.here = presence.Unknown
	d.ask("q1")
	d.pass(time.Second)
	if st := d.s.Status(); st.Presence != "unknown" {
		t.Errorf("after an unknown answer: %+v", st)
	}
}

// The start of a banner waits with its alert, and no longer.
func TestHoldsStart(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokA, WhenAlways)
	d.phone(tokB, WhenAway)
	ctx, now := context.Background(), d.now
	if d.s.HoldsStart(ctx, "dev-a", now) || !d.s.HoldsStart(ctx, "dev-b", now) || d.s.HoldsStart(ctx, "dev-b", now.Add(-2*time.Minute)) {
		t.Error("a start waits only for the phone that chose it, and two minutes at most")
	}
	d.here = presence.Away
	d.pass(time.Second)
	if d.s.HoldsStart(ctx, "dev-b", now) {
		t.Error("it waits with nobody there")
	}
}

// Every alert says how many agents need the user, also the sealed one.
func TestAlertCarriesTheNumber(t *testing.T) {
	d := newDesk(t, "")
	d.needs = 3
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.s.Wait()
	body := d.apns.requests()[0].body
	sd := body["sheepdog"].(map[string]any)
	if sd["needs_you"] != 3.0 || sd["at"] != float64(d.now.UnixMilli()) || body["aps"].(map[string]any)["mutable-content"] != 1.0 {
		t.Errorf("body = %v", body)
	}
	if n, err := question("q").SealedPayload(); err != nil || json.Valid(n) && slices.Contains(keysOf(t, n), "needs_you") {
		t.Errorf("an alert without a host carries a number: %s, %v", n, err)
	}
}

func keysOf(t *testing.T, payload []byte) (keys []string) {
	t.Helper()
	var m struct {
		Sheepdog map[string]any `json:"sheepdog"`
	}
	if err := json.Unmarshal(payload, &m); err != nil {
		t.Fatal(err)
	}
	for k := range m.Sheepdog {
		keys = append(keys, k)
	}
	return keys
}
