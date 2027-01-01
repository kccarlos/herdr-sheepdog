package web

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// recPush wraps a real (disabled, in-memory) sender and records what the
// server asks of it.
type recPush struct {
	*push.Sender
	mu       sync.Mutex
	notified []push.Notification
	forgot   [][]string
}

func (p *recPush) Notify(n push.Notification) {
	p.mu.Lock()
	p.notified = append(p.notified, n)
	p.mu.Unlock()
}

func (p *recPush) ForgetDevices(ids []string) error {
	p.mu.Lock()
	p.forgot = append(p.forgot, ids)
	p.mu.Unlock()
	return p.Sender.ForgetDevices(ids)
}

// The app's choice reaches the sender, an old app's silence is a no, and the
// status says that there is a choice: the app shows it only then.
func TestPushRegistrationCarriesTheFinishChoice(t *testing.T) {
	sender, err := push.New(push.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, harnessOpts{push: sender})
	d := h.pairDevice()
	h.asRemote()
	for _, want := range []bool{true, false} {
		body := map[string]any{"token": strings.Repeat("0a", 32), "environment": "sandbox"}
		if want {
			body["finishes"] = true
		}
		if code, b := h.do(h.authedRequest(http.MethodPost, "/api/push/register", d.ticket, nil, body), nil); code != http.StatusOK {
			t.Fatalf("register = %d %s", code, b)
		}
		if got := sender.Devices(); len(got) != 1 || got[0].Finishes != want {
			t.Errorf("registered = %+v, want finishes %v", got, want)
		}
	}
	var st map[string]any
	if code, _ := h.do(h.authedRequest(http.MethodGet, "/api/push/status", d.ticket, nil, nil), &st); code != http.StatusOK || st["finish_choice"] != true {
		t.Errorf("status = %d %v, want finish_choice", code, st)
	}
}

// A registration carries the device it came from; a new device's pairing
// pushes every other device; revoking a device drops its registration.
func TestPushIsTiedToPairedDevices(t *testing.T) {
	sender, err := push.New(push.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recPush{Sender: sender}
	h := newHarness(t, harnessOpts{push: rec})
	first := h.pairDevice()
	h.asRemote()
	tok := strings.Repeat("0a", 32)
	if code, body := h.do(h.authedRequest(http.MethodPost, "/api/push/register", first.ticket, nil, map[string]string{"token": tok, "environment": "sandbox", "device": "iPhone"}), nil); code != http.StatusOK {
		t.Fatalf("register = %d %s", code, body)
	}
	if d := sender.Devices(); len(d) != 1 || d[0].DeviceID != first.id {
		t.Fatalf("registered = %+v, want device %s", d, first.id)
	}

	second := h.pairDevice()
	rec.mu.Lock()
	var paired []push.Notification
	for _, n := range rec.notified {
		if n.Kind == push.KindDevicePaired {
			paired = append(paired, n)
		}
	}
	rec.mu.Unlock()
	if len(paired) != 2 {
		t.Fatalf("device_paired pushes = %+v, want one per pairing", paired)
	}
	last := paired[1]
	if last.ExceptDevice != second.id || !last.NeedsYou || !strings.HasPrefix(last.Text, "New device paired to ") || !strings.HasSuffix(last.Text, "Not you? Open the computer's setup page to revoke.") {
		t.Errorf("push = %+v", last)
	}

	if _, err := h.srv.revokeDevices([]string{first.id}, "test"); err != nil {
		t.Fatal(err)
	}
	if d := sender.Devices(); len(d) != 0 {
		t.Errorf("after revoke: registrations = %+v", d)
	}
}

func TestDevicePairedText(t *testing.T) {
	if got := devicePairedText("Studio"); got != "New device paired to Studio. Not you? Open the computer's setup page to revoke." {
		t.Errorf("text = %q", got)
	}
	if got := devicePairedText(""); !strings.Contains(got, "your computer") {
		t.Errorf("no name: %q", got)
	}
}
