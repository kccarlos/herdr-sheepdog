package push

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/presence"
)

// Alerts that wait while the user sits at the computer
// (dev/reference/push.md "Waiting at the computer"). A phone chooses it; every
// other phone gets its alert at once. They wait in memory; only the ids of the
// questions a phone still has to hear of are kept with it, for a restart.

// The values of Registration.When.
const (
	WhenAlways = "always" // also what an older app means, which says nothing
	WhenAway   = "away"
)

const (
	// questionWait and FinishWait are the longest that an alert waits. A finish
	// waits from the end of the turn, also when it was held back before it came
	// here (Notification.Since).
	questionWait = 2 * time.Minute
	FinishWait   = 15 * time.Minute
	// holdTick is how often the waiting alerts are looked at, and presenceEvery
	// how often the computer is asked whether somebody is there.
	holdTick      = time.Second
	presenceEvery = 5 * time.Second
	// marksLate is how long a finish may be older than its unread mark: before
	// that nobody can say that it was seen.
	marksLate = 5 * time.Second
	// maxOwed bounds the ids kept with one phone.
	maxOwed = 64
)

// Host is what the sender asks the daemon about what it sent or will send. Its
// functions are called from the sender's own goroutines, never under the
// caller's locks.
type Host struct {
	// NeedsYou is how many agents need the user now.
	NeedsYou func(ctx context.Context) int
	// Asks reports whether the question n is about is still open.
	Asks func(n Notification) bool
	// Question is the alert for an open question, by its pending id or by
	// "pane:<id>" for whatever that agent asks now, and since when it asks.
	Question func(key string) (n Notification, since time.Time, ok bool)
	// FinishStands reports whether the pane's agent is still at rest and
	// nobody has seen what it finished.
	FinishStands func(ctx context.Context, pane string) bool
	// StillRuns is a sentence on what the pane's agent left running, "" for
	// nothing. Nil: nobody knows.
	StillRuns func(pane string) string
	// Here asks the computer whether the user is there, CanTell whether it
	// could know. Each takes 2 seconds at most.
	Here    func(ctx context.Context) presence.State
	CanTell func(ctx context.Context) bool
}

// heldAlert is one alert that waits, for the phones named in phones.
type heldAlert struct {
	n      Notification
	since  time.Time
	phones map[string]bool // Device.key
}

// holds is what waits. s.hold.mu is never held while the host is asked.
type holds struct {
	mu     sync.Mutex
	list   []*heldAlert
	wake   chan struct{}
	state  presence.State // the last answer
	asked  time.Time      // and when; zero asks again at once
	canNot bool           // the last answer was Unknown
}

// key names the phone for as long as it is paired; its token can change.
func (d Device) key() string { return cmp.Or(d.DeviceID, d.id()) }

// waits is how long n may wait at most: 0 for one that never does.
func (n Notification) waits() time.Duration {
	switch {
	case n.Kind == KindDevicePaired || n.Kind == KindAssistantConnected:
		return 0
	case n.isFinish():
		return FinishWait
	}
	return questionWait
}

// isFinish: a piece of news that is old once it was seen.
func (n Notification) isFinish() bool { return n.Kind == KindDone || n.Kind == KindIdle }

// question is the key of the question n is about, "" when it is about none.
func (n Notification) question() string {
	switch {
	case n.PendingID != "":
		return n.PendingID
	case n.Kind == KindBlocked && n.PaneID != "":
		return paneKey(n.PaneID)
	}
	return ""
}

func paneKey(pane string) string { return "pane:" + pane }

// SetHost gives the sender what it may ask. Before Run.
func (s *Sender) SetHost(h Host) {
	if s != nil {
		s.host = &h
	}
}

// Run looks after the alerts that wait and the questions that were settled,
// until ctx ends.
func (s *Sender) Run(ctx context.Context) {
	if s == nil || s.host == nil || !s.on {
		return
	}
	s.restoreOwed()
	t := time.NewTicker(holdTick)
	defer t.Stop()
	for {
		s.step(ctx)
		select {
		case <-ctx.Done():
			s.leave()
			return
		case <-t.C:
		case <-s.hold.wake:
		}
	}
}

func (s *Sender) step(ctx context.Context) {
	s.stepHeld(ctx)
	s.stepSettled()
}

// keepBack takes the phones of devs that want n to wait, and returns the others.
func (s *Sender) keepBack(n Notification, devs []Device) []Device {
	if s.host == nil || n.waits() == 0 {
		return devs
	}
	now := s.cfg.Now()
	if n.isFinish() && !n.Since.IsZero() && n.Since.Before(now) {
		now = n.Since
	}
	phones := map[string]bool{}
	rest := slices.DeleteFunc(slices.Clone(devs), func(d Device) bool {
		if d.When != WhenAway {
			return false
		}
		phones[d.key()] = true
		s.owe(d, n.question())
		return true
	})
	if len(phones) > 0 {
		s.wait(&heldAlert{n: n, since: now, phones: phones})
	}
	return rest
}

// wait puts a in the list. It takes the place of an older alert about the same
// question, finish or agent that could not be read.
func (s *Sender) wait(a *heldAlert) {
	h := &s.hold
	h.mu.Lock()
	h.list = slices.DeleteFunc(h.list, func(old *heldAlert) bool {
		switch {
		case a.n.PendingID != "" && old.n.PendingID == a.n.PendingID,
			a.n.Kind == KindBlocked && old.n.question() == a.n.question():
			a.since = old.since // it waits no longer for being told twice
		case a.n.PendingID != "" && old.n.question() == paneKey(a.n.PaneID),
			a.n.isFinish() && old.n.isFinish() && old.n.PaneID == a.n.PaneID:
		default:
			return false
		}
		for p := range old.phones {
			a.phones[p] = true
		}
		return true
	})
	h.list = append(h.list, a)
	h.mu.Unlock()
	s.look()
}

// look makes Run take a step now.
func (s *Sender) look() {
	select {
	case s.hold.wake <- struct{}{}:
	default:
	}
}

// stepHeld drops what was answered or seen, and sends what waited long enough,
// or everything once nobody is at the computer.
func (s *Sender) stepHeld(ctx context.Context) {
	h := &s.hold
	h.mu.Lock()
	list := slices.Clone(h.list)
	h.mu.Unlock()
	if len(list) == 0 {
		h.mu.Lock()
		h.asked = time.Time{} // the next alert asks anew
		h.mu.Unlock()
		return
	}
	devs := s.devs.list()
	var open []*heldAlert
	for _, a := range list {
		switch {
		case a.n.question() != "" && !s.host.Asks(a.n):
			if s.unhold(a) {
				s.settleOwed(devs, a.n.question())
				s.follow(a)
			}
		case a.n.isFinish() && s.cfg.Now().Sub(a.since) >= marksLate && !s.stands(ctx, a.n):
			s.unhold(a)
		case s.cfg.Now().Sub(a.since) >= a.n.waits()-holdTick:
			s.release(a, devs)
		default:
			if s.releaseUnwilling(a, devs) {
				open = append(open, a)
			} else {
				s.unhold(a)
			}
		}
	}
	if len(open) == 0 || s.here(ctx) {
		return
	}
	for _, a := range open {
		s.release(a, devs)
	}
}

// stands: for a finish that stands for several, one that nobody saw is enough.
func (s *Sender) stands(ctx context.Context, n Notification) bool {
	if n.PaneID == "" {
		return true
	}
	for _, pane := range append([]string{n.PaneID}, n.AlsoPanes...) {
		if s.host.FinishStands(ctx, pane) {
			return true
		}
	}
	return false
}

// follow waits with what the agent asks now in place of a, which it asks no
// more: such a change is not announced again (supervisor, checkQuestion).
func (s *Sender) follow(a *heldAlert) {
	n, since, ok := s.host.Question(paneKey(a.n.PaneID))
	if !ok || n.PendingID == "" || n.PendingID == a.n.PendingID {
		return
	}
	n.Computer = a.n.Computer
	for _, d := range s.devs.list() {
		if a.phones[d.key()] {
			s.owe(d, n.question())
		}
	}
	s.wait(&heldAlert{n: n, since: since, phones: a.phones})
}

// unhold takes a off the list; false when it was not there any more.
func (s *Sender) unhold(a *heldAlert) bool {
	h := &s.hold
	h.mu.Lock()
	defer h.mu.Unlock()
	i := slices.Index(h.list, a)
	if i < 0 {
		return false
	}
	h.list = slices.Delete(h.list, i, i+1)
	return true
}

// release sends a now to its phones that are still registered.
func (s *Sender) release(a *heldAlert, devs []Device) {
	if s.unhold(a) {
		s.deliver(a.n, slices.DeleteFunc(slices.Clone(devs), func(d Device) bool { return !a.phones[d.key()] }))
	}
}

// releaseUnwilling sends a to the phones that chose to hear at once since, and
// reports whether any other still waits for it.
func (s *Sender) releaseUnwilling(a *heldAlert, devs []Device) bool {
	var now []Device
	waits := false
	s.hold.mu.Lock()
	for _, d := range devs {
		switch k := d.key(); {
		case !a.phones[k]:
		case d.When == WhenAway:
			waits = true
		default:
			delete(a.phones, k)
			now = append(now, d)
		}
	}
	s.hold.mu.Unlock()
	s.deliver(a.n, now)
	return waits
}

// here reports whether the user is at the computer, asking it at most every
// presenceEvery. Everything but a clear yes is no.
func (s *Sender) here(ctx context.Context) bool {
	h := &s.hold
	now := s.cfg.Now()
	h.mu.Lock()
	state, fresh := h.state, !h.asked.IsZero() && now.Sub(h.asked) < presenceEvery
	h.mu.Unlock()
	if !fresh {
		state = s.host.Here(ctx)
		h.mu.Lock()
		h.state, h.asked, h.canNot = state, now, state == presence.Unknown
		h.mu.Unlock()
	}
	return state == presence.Here
}

// HoldsStart reports whether the device's Lock Screen banner for an agent that
// waits since then must not start yet: its alert waits too.
func (s *Sender) HoldsStart(ctx context.Context, deviceID string, since time.Time) bool {
	if s == nil || s.host == nil || deviceID == "" || s.cfg.Now().Sub(since) >= questionWait-holdTick {
		return false
	}
	return slices.ContainsFunc(s.devs.list(), func(d Device) bool { return d.DeviceID == deviceID && d.When == WhenAway }) && s.here(ctx)
}

// presenceWord is "presence" of the status: whether this computer can tell.
func (s *Sender) presenceWord() string {
	if s.host == nil {
		return "unknown"
	}
	s.hold.mu.Lock()
	canNot := s.hold.canNot
	s.hold.mu.Unlock()
	if canNot || !s.host.CanTell(context.Background()) {
		return "unknown"
	}
	return "known"
}

// owe remembers with the phone that it has to hear of the question key.
func (s *Sender) owe(d Device, key string) {
	if key != "" {
		s.devs.note(d.id(), func(x *Device) { x.Owed = addID(x.Owed, key) })
	}
}

// settleOwed forgets it: the question was answered, or the phone has it.
func (s *Sender) settleOwed(devs []Device, key string) {
	for _, d := range devs {
		if key != "" && slices.Contains(d.Owed, key) {
			s.devs.note(d.id(), func(x *Device) { x.Owed = withoutIDs(x.Owed, key) })
		}
	}
}

// restoreOwed waits again with the questions that waited when the daemon
// ended and are still open.
func (s *Sender) restoreOwed() {
	for _, d := range s.devs.list() {
		for _, key := range d.Owed {
			n, since, ok := s.host.Question(key)
			if !ok {
				s.settleOwed([]Device{d}, key)
				continue
			}
			n.Computer = s.cfg.ComputerID
			s.owe(d, n.question()) // what a pane asks can have a name by now
			s.wait(&heldAlert{n: n, since: since, phones: map[string]bool{d.key(): true}})
		}
	}
}

// leave: the daemon ends. A failure would be lost, so it goes now; a question
// comes back with the next start, and a finish is not worth a sound then.
func (s *Sender) leave() {
	s.hold.mu.Lock()
	list := s.hold.list
	s.hold.list = nil
	s.hold.mu.Unlock()
	devs := s.devs.list()
	for _, a := range list {
		if a.n.question() == "" && !a.n.isFinish() {
			s.deliver(a.n, slices.DeleteFunc(slices.Clone(devs), func(d Device) bool { return !a.phones[d.key()] }))
		}
	}
}

// addID adds id to a bounded list that the devices file holds; it makes a new one.
func addID(ids []string, id string) []string {
	out := append(withoutIDs(ids, id), id)
	return out[max(0, len(out)-maxOwed):]
}

func withoutIDs(ids []string, gone ...string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(gone, id) })
}
