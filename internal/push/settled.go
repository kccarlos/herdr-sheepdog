package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"
)

// silentPushes turns on the silent push that takes an answered question off
// the phones (dev/reference/push.md "A question that was answered"). It is off
// until a real iPhone has shown that such a push wakes the app in the
// background, and how late; the app has the same switch (SilentPush.isOn in
// SheepdogPush). Off, nothing is counted and nothing is sent.
const silentPushes = false

const (
	// settleFor collects the questions settled together; settleApart is how
	// far apart two silent pushes to one phone are, as iOS allows few.
	settleFor   = 2 * time.Second
	settleApart = 20 * time.Second
	// settleTries is how often one that failed is sent.
	settleTries = 3
	// silentPause is how long none is tried after a relay that has no route
	// for them (before 1.3.0).
	silentPause = 24 * time.Hour
)

// settledPush is the sealed part of a silent push.
type settledPush struct {
	Kind       string   `json:"kind"` // "settled"
	PendingIDs []string `json:"pending_ids"`
	NeedsYou   int      `json:"needs_you"`
	At         int64    `json:"at"` // milliseconds
	Computer   string   `json:"computer,omitempty"`
}

// settles is what each phone (Device.key) still has to hear is settled.
type settles struct {
	mu     sync.Mutex
	phones map[string]*settling
	pause  time.Time // none before
}

type settling struct {
	since map[string]time.Time // when each id was first seen settled
	last  time.Time            // the last push
	tries int
	busy  bool
}

// got notes that the phone has the question on its screen now.
func (s *Sender) got(d Device, n Notification) {
	key := n.question()
	s.settleOwed([]Device{d}, key)
	if s.silent && d.Silent && n.PendingID != "" && !s.silentPaused() {
		s.devs.note(d.id(), func(x *Device) { x.Got = addID(x.Got, n.PendingID) })
	}
}

func (s *Sender) silentPaused() bool {
	s.settle.mu.Lock()
	defer s.settle.mu.Unlock()
	return s.cfg.Now().Before(s.settle.pause)
}

// stepSettled sends one silent push to each phone that got questions which
// nobody has to answer any more.
func (s *Sender) stepSettled() {
	if !s.silent {
		return
	}
	now := s.cfg.Now()
	for _, d := range s.devs.list() {
		if !d.Silent || len(d.Got) == 0 {
			continue
		}
		var done []string
		for _, id := range d.Got {
			if !s.host.Asks(Notification{PendingID: id}) {
				done = append(done, id)
			}
		}
		if s.settleDue(d.key(), done, now) {
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.sendSettled(d, done)
			}()
		}
	}
}

// settleDue reports whether a push about ids goes to the phone now, and then
// marks it as under way.
func (s *Sender) settleDue(phone string, ids []string, now time.Time) bool {
	t := &s.settle
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(ids) == 0 || now.Before(t.pause) {
		return false
	}
	if t.phones == nil {
		t.phones = map[string]*settling{}
	}
	p := t.phones[phone]
	if p == nil {
		p = &settling{since: map[string]time.Time{}}
		t.phones[phone] = p
	}
	first := now
	for _, id := range ids {
		if _, ok := p.since[id]; !ok {
			p.since[id] = now
		}
		if at := p.since[id]; at.Before(first) {
			first = at
		}
	}
	if p.busy || now.Sub(first) < settleFor || !p.last.IsZero() && now.Sub(p.last) < settleApart {
		return false
	}
	p.busy, p.last = true, now
	return true
}

func (s *Sender) sendSettled(d Device, ids []string) {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
	defer cancel()
	at := s.cfg.Now().UnixMilli()
	body := settledPush{Kind: "settled", PendingIDs: ids, NeedsYou: s.host.NeedsYou(ctx), At: at, Computer: s.cfg.ComputerID}
	status, err := s.postSettled(ctx, &d, body)
	p := map[string]any{"mode": s.cfg.Mode, "token_tail": d.tail(), "settled": len(ids)}

	t := &s.settle
	t.mu.Lock()
	phone := t.phones[d.key()]
	phone.busy = false
	phone.tries++
	over := err == nil || phone.tries >= settleTries
	noRoute := status == http.StatusNotFound && s.cfg.Mode == ModeRelay
	told := noRoute && s.cfg.Now().Before(t.pause) // another phone's push found it out
	if noRoute {
		t.pause, over = s.cfg.Now().Add(silentPause), true
	}
	if over {
		phone.tries = 0
		maps.DeleteFunc(phone.since, func(id string, _ time.Time) bool { return slices.Contains(ids, id) })
	}
	t.mu.Unlock()

	if over {
		s.devs.note(d.id(), func(x *Device) { x.Got = withoutIDs(x.Got, ids...) })
	}
	switch {
	case err == nil:
		s.log.Log(logSource, "push.settled.sent", "", p)
	case noRoute && told:
	default:
		p["reason"] = err.Error()
		if status != 0 {
			p["status"] = status
		}
		s.log.Log(logSource, "push.settled.failed", "", p)
		if status == http.StatusGone {
			s.drop(d, "Unregistered", status)
		}
	}
}

// postSettled sends one silent push the way alerts go, and returns the status
// of a refusal.
func (s *Sender) postSettled(ctx context.Context, d *Device, body settledPush) (int, error) {
	if s.cfg.Mode == ModeRelay {
		plain, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		err = s.relayTo(ctx, d, plain, s.relay.background)
		var re *relayError
		if errors.As(err, &re) {
			return re.status, err
		}
		return 0, err
	}
	payload, err := json.Marshal(map[string]any{"aps": map[string]any{"content-available": 1}, "sheepdog": body})
	if err != nil {
		return 0, err
	}
	status, reason, err := s.postFresh(ctx, *d, silentHeaders, payload)
	switch {
	case err != nil:
		return 0, err
	case status == http.StatusOK:
		return 0, nil
	case status == http.StatusBadRequest && reason == "BadDeviceToken":
		status = http.StatusGone
	}
	return status, &relayError{status: status, reason: reason}
}

// relayBackground is POST /v1/background's body (relay 1.3.0).
type relayBackground struct {
	RelayToken string           `json:"relay_token"`
	Payload    relaySendPayload `json:"payload"`
}

// background posts one silent push.
func (c relayClient) background(ctx context.Context, relayToken string, ciphertext, nonce []byte) error {
	_, err := c.do(ctx, "/v1/background", relayBackground{RelayToken: relayToken, Payload: relaySendPayload{
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext), Nonce: base64.StdEncoding.EncodeToString(nonce),
	}})
	return err
}

// Tried is how one silent push of TrySettled went; an empty Problem is fine.
type Tried struct{ Phone, Problem string }

// TrySettled sends every registered phone one silent push with the number
// needsYou and no question, whatever silentPushes says: `sheepdog dev
// push-settled`, which tests whether a real iPhone is woken by one. It may run
// beside the daemon: it reads the phones and writes nothing.
func TrySettled(ctx context.Context, cfg Config, needsYou int) ([]Tried, error) {
	s, err := New(cfg, nil)
	if err != nil {
		return nil, err
	}
	if !s.on {
		return nil, errors.New(s.reason)
	}
	s.devs.path = ""
	out := []Tried{}
	for _, d := range s.devs.list() {
		t := Tried{Phone: d.tail()}
		if _, err := s.postSettled(ctx, &d, settledPush{Kind: "settled", PendingIDs: []string{}, NeedsYou: needsYou, At: s.cfg.Now().UnixMilli(), Computer: cfg.ComputerID}); err != nil {
			t.Problem = err.Error()
		}
		out = append(out, t)
	}
	return out, nil
}
