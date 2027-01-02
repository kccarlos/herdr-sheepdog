package push

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// silent are the silent pushes the fake APNs got.
func (d *desk) silent() (out []apnsReq) {
	d.s.Wait()
	for _, r := range d.apns.requests() {
		if r.header.Get("apns-push-type") == "background" {
			out = append(out, r)
		}
	}
	return out
}

func settledIDs(r apnsReq) []any {
	return r.body["sheepdog"].(map[string]any)["pending_ids"].([]any)
}

func (d *desk) answer(ids ...string) {
	d.set(func() {
		for _, id := range ids {
			d.open[id] = false
		}
	})
}

// The gate: until a real iPhone has answered it, nothing of this goes out.
func TestSilentPushesAreOff(t *testing.T) {
	d := newDesk(t, "")
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.s.Wait()
	d.answer("q1")
	d.pass(time.Minute)
	if got := d.silent(); len(got) != 0 {
		t.Errorf("%d silent pushes with the switch off", len(got))
	}
	if got := d.s.Devices()[0].Got; len(got) != 0 {
		t.Errorf("kept %q for them", got)
	}
}

// Questions answered within two seconds go in one push, without a word that
// the user could see.
func TestSettledQuestionsGoTogether(t *testing.T) {
	d := newDesk(t, "")
	d.s.silent, d.needs = true, 1
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.ask("q2")
	d.ask("q3")
	d.s.Wait()
	d.answer("q1")
	d.pass(time.Second)
	d.answer("q2")
	d.pass(5 * time.Second)
	got := d.silent()
	if len(got) != 1 {
		t.Fatalf("%d silent pushes, want 1", len(got))
	}
	h := got[0].header
	if h.Get("apns-priority") != "5" || h.Get("apns-topic") != "com.example.app" || h.Get("apns-collapse-id") != "" {
		t.Errorf("headers = %v", h)
	}
	if aps := got[0].body["aps"]; !reflect.DeepEqual(aps, map[string]any{"content-available": 1.0}) {
		t.Errorf("aps = %v", aps)
	}
	sd := got[0].body["sheepdog"].(map[string]any)
	if sd["kind"] != "settled" || sd["needs_you"] != 1.0 || sd["at"] == nil || len(settledIDs(got[0])) != 2 {
		t.Errorf("sheepdog = %v", sd)
	}
	d.pass(time.Minute)
	if n := len(d.silent()); n != 1 {
		t.Errorf("%d silent pushes after a quiet minute, want 1", n)
	}
}

// iOS gives an app few of them: one in 20 seconds, and the last always goes.
func TestSettledPushesAreApart(t *testing.T) {
	d := newDesk(t, "")
	d.s.silent = true
	d.phone(tokA, WhenAlways)
	for _, id := range []string{"q1", "q2", "q3"} {
		d.ask(id)
	}
	d.s.Wait()
	for _, id := range []string{"q1", "q2", "q3"} {
		d.answer(id)
		d.pass(5 * time.Second)
	}
	if got := d.silent(); len(got) != 1 {
		t.Fatalf("%d silent pushes in 15 s, want 1", len(got))
	}
	d.pass(10 * time.Second)
	got := d.silent()
	if len(got) != 2 || len(settledIDs(got[1])) != 2 {
		t.Fatalf("%d silent pushes, want a second with the other two", len(got))
	}
}

// The number alone is no reason, nor is a question this phone never got.
func TestOnlyASettledQuestionOfThePhoneIsPushed(t *testing.T) {
	d := newDesk(t, "")
	d.s.silent = true
	d.phone(tokA, WhenAlways)
	d.phone(tokB, WhenAway)
	d.ask("q1")
	d.s.Wait()
	d.set(func() { d.needs = 7 })
	d.pass(time.Minute)
	if n := len(d.silent()); n != 0 {
		t.Fatalf("%d silent pushes for a changed number", n)
	}
	d.answer("q1") // answered before phone B got it
	d.pass(time.Minute)
	for _, r := range d.silent() {
		if r.path != "/3/device/"+tokA {
			t.Errorf("a silent push went to %s, which never got the question", r.path)
		}
	}
	d.want(tokB)
	if n := len(d.silent()); n != 1 {
		t.Errorf("%d silent pushes, want 1", n)
	}
}

// An app that does not know the silent push gets none.
func TestOldAppGetsNoSilentPush(t *testing.T) {
	d := newDesk(t, "")
	d.s.silent = true
	if err := d.s.Register(tokA, EnvProduction, "old"); err != nil {
		t.Fatal(err)
	}
	d.ask("q1")
	d.s.Wait()
	d.answer("q1")
	d.pass(time.Minute)
	if n := len(d.silent()); n != 0 {
		t.Errorf("%d silent pushes", n)
	}
}

// What was answered while the daemon was down is taken off after the start.
func TestSettledWhileTheDaemonWasDown(t *testing.T) {
	dir := t.TempDir()
	d := newDesk(t, dir)
	d.s.silent = true
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.s.Wait()
	d.answer("q1")
	d.s, _, _ = newTestSender(t, d.apns, dir)
	d.s.silent = true
	d.plug()
	d.pass(5 * time.Second)
	if n := len(d.silent()); n != 1 {
		t.Errorf("%d silent pushes, want 1", n)
	}
}

// One that fails is tried again, but not for ever.
func TestSettledPushThatFails(t *testing.T) {
	d := newDesk(t, "")
	d.s.silent = true
	d.phone(tokA, WhenAlways)
	d.ask("q1")
	d.s.Wait()
	d.apns.mu.Lock()
	d.apns.respond = nil
	d.apns.mu.Unlock()
	d.apns.srv.CloseClientConnections()
	d.apns.srv.Close()
	d.answer("q1")
	d.pass(3 * time.Minute)
	if n := len(d.log.of("push.settled.failed")); n != settleTries {
		t.Errorf("tried %d times, want %d", n, settleTries)
	}
}

// relayDesk sends through a fake relay instead.
func relayDesk(t *testing.T) *desk {
	d := newDesk(t, "")
	d.relay = newFakeRelay(t)
	d.s, d.log = newRelaySender(t, d.relay, "")
	d.s.silent = true
	d.plug()
	d.phone(tokA, WhenAlways)
	return d
}

func TestSettledThroughTheRelayIsSealed(t *testing.T) {
	d := relayDesk(t)
	d.relay.backgroundStatus = 200
	d.ask("q1")
	d.s.Wait()
	d.answer("q1")
	d.pass(5 * time.Second)
	if len(d.relay.backgrounds) != 1 {
		t.Fatalf("%d silent pushes, want 1", len(d.relay.backgrounds))
	}
	p := d.relay.backgrounds[0].Payload
	if p.Kind != "" || p.CollapseID != "" {
		t.Errorf("the relay can read %+v", p)
	}
	ct, _ := base64.StdEncoding.DecodeString(p.Ciphertext)
	nonce, _ := base64.StdEncoding.DecodeString(p.Nonce)
	plain, err := Open(d.s.Devices()[0].ContentKey, ct, nonce)
	if err != nil {
		t.Fatal(err)
	}
	var got settledPush
	if err := json.Unmarshal(plain, &got); err != nil || got.Kind != "settled" || !reflect.DeepEqual(got.PendingIDs, []string{"q1"}) || got.At == 0 {
		t.Errorf("sealed %s, %v", plain, err)
	}
}

// A relay before 1.3.0 has no such route: one line in the log, no silent push
// for a day, and the alerts go on.
func TestOldRelayGetsNoMoreSilentPushes(t *testing.T) {
	d := relayDesk(t) // it answers 404
	d.ask("q1")
	d.s.Wait()
	d.answer("q1")
	d.pass(5 * time.Second)
	d.ask("q2")
	d.s.Wait()
	d.answer("q2")
	d.pass(5 * time.Minute)
	if n := len(d.log.of("push.settled.failed")); n != 1 || len(d.relay.backgrounds) != 1 {
		t.Errorf("logged %d times, tried %d times, want once", n, len(d.relay.backgrounds))
	}
	if n := len(d.relay.sends); n != 2 {
		t.Errorf("%d alerts, want 2", n)
	}
	d.relay.backgroundStatus = 200
	d.set(func() { d.now = d.now.Add(silentPause) })
	d.ask("q3")
	d.s.Wait()
	d.answer("q3")
	d.pass(5 * time.Second)
	if n := len(d.relay.backgrounds); n != 2 {
		t.Errorf("%d tries a day later, want 2", n)
	}
}

// The test sender works with the switch off and leaves the daemon's file alone.
func TestTrySettledWritesNothing(t *testing.T) {
	dir := t.TempDir()
	f := newFakeRelay(t)
	f.backgroundStatus = 200
	s, _ := newRelaySender(t, f, dir)
	if err := s.Register(tokA, EnvProduction, "phone"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, DevicesFile))
	if err != nil {
		t.Fatal(err)
	}
	tried, err := TrySettled(t.Context(), Config{Mode: ModeRelay, RelayURL: f.srv.URL, DataDir: dir, Client: f.srv.Client()}, 7)
	if err != nil || len(tried) != 1 || tried[0].Problem != "" || len(f.backgrounds) != 1 {
		t.Errorf("tried %+v, %v; the relay got %d", tried, err, len(f.backgrounds))
	}
	if after, _ := os.ReadFile(filepath.Join(dir, DevicesFile)); string(after) != string(before) {
		t.Error("the devices file changed beside the running daemon")
	}
}
