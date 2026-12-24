package push

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

const tokStart = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddd888888"

func start(t *testing.T, s *Sender) error {
	t.Helper()
	a := s.ActivityStarts()
	if len(a) != 1 {
		t.Fatalf("starts = %+v", a)
	}
	return s.StartActivity(context.Background(), a[0], activityState(), time.Unix(1_800_000_900, 0))
}

// A start carries what iOS needs, and nothing in the clear that names an
// agent or a question; it is remembered across a restart, so the daemon does
// not start a second banner.
func TestStartActivityThroughRelay(t *testing.T) {
	f := newFakeRelay(t)
	dir := t.TempDir()
	s, _ := newRelaySender(t, f, dir)
	if _, err := s.RegisterDevice(Registration{Token: tokA, Environment: EnvProduction, DeviceID: "dev-1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterActivityStart("dev-1", tokStart, EnvProduction); err != nil {
		t.Fatal(err)
	}
	if err := start(t, s); err != nil {
		t.Fatal(err)
	}
	b := f.activities[0]
	if f.registers[0]["device_token"] != tokStart || b.Event != "start" || b.Priority != 10 || b.StaleDate != 1_800_000_900 || b.AttributesType != "VoiceSessionAttributes" ||
		!maps.Equal(b.Attributes, map[string]string{"voiceName": "Sheepdog"}) || b.Alert["title"] == "" || b.Alert["body"] == "" || b.Alert["sound"] != "" {
		t.Errorf("body = %+v", b)
	}
	if b.ContentState.Sealed == nil || b.ContentState.Waiting != 4 || !b.ContentState.WaitingOnly {
		t.Errorf("content state = %+v", b.ContentState)
	}
	b.ContentState.Sealed = nil // random letters could spell a name
	wire, _ := json.Marshal(b)
	for _, r := range activityState().Rows {
		if strings.Contains(string(wire), r.Agent) || strings.Contains(string(wire), r.Question) {
			t.Errorf("the relay sees %+v: %s", r, wire)
		}
	}
	s2, _ := newRelaySender(t, f, dir)
	if a := s2.ActivityStarts(); len(a) != 1 || a[0].StartedAt.IsZero() || a[0].RelayToken == "" {
		t.Errorf("reloaded = %+v", a)
	}
	// A new start token leaves the banner up; the app speaking up settles it.
	_ = s2.RegisterActivityStart("dev-1", tokB, EnvProduction)
	if a := s2.ActivityStarts()[0]; a.StartedAt.IsZero() || a.RelayToken != "" {
		t.Errorf("after a new token = %+v", a)
	}
	s2.ActivityStartSettled(s2.ActivityStarts()[0])
	if a := s2.ActivityStarts()[0]; !a.StartedAt.IsZero() {
		t.Errorf("settled = %+v", a)
	}
}

// An old relay (400) starts nothing and keeps the token; a new relay secret
// (401) gets a new relay token next time; a gone token (410) and a revoked
// device are forgotten.
func TestStartActivityRefused(t *testing.T) {
	f := newFakeRelay(t)
	s, _ := newRelaySender(t, f, "")
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	f.actStatus = []int{400, 401, 410}
	for _, status := range []int{400, 401} {
		if err := start(t, s); err == nil || !s.ActivityStarts()[0].StartedAt.IsZero() {
			t.Fatalf("%d: err %v, starts %+v", status, err, s.ActivityStarts())
		}
	}
	if err := start(t, s); err == nil || len(s.ActivityStarts()) != 0 {
		t.Errorf("gone: err %v, starts %+v", err, s.ActivityStarts())
	}
	if len(f.registers) != 2 || f.activities[2].RelayToken == f.activities[1].RelayToken {
		t.Errorf("no new relay token after a 401: %v", f.registers)
	}
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	if err := s.ForgetDevices([]string{"dev-1"}); err != nil || len(s.ActivityStarts()) != 0 {
		t.Errorf("after revoke: %v %+v", err, s.ActivityStarts())
	}
}

// A token the app registers while a request is out is not lost with the old
// one, whether that request ends the banner or finds the old token gone.
func TestATokenRegisteredMeanwhileIsKept(t *testing.T) {
	f := newFakeRelay(t)
	s, _ := newRelaySender(t, f, "")
	during := func(fn func()) { f.onActivity = fn }
	_ = s.RegisterActivity("dev-1", tokAct, EnvProduction, true)
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	for name, u := range map[string]ActivityUpdate{"an end": {End: true}, "a gone token": {}} {
		_ = s.RegisterActivity("dev-1", tokAct, EnvProduction, true)
		if name == "a gone token" {
			f.actStatus = []int{410}
		}
		during(func() { _ = s.RegisterActivity("dev-1", tokB, EnvProduction, true) })
		_ = s.UpdateActivity(context.Background(), "dev-1", u)
		if a := s.Activities(); len(a) != 1 || a[0].Token != tokB {
			t.Errorf("%s: activities = %+v", name, a)
		}
	}
	during(func() { _ = s.RegisterActivityStart("dev-1", tokB, EnvProduction) })
	if err := start(t, s); err != nil {
		t.Fatal(err)
	}
	if a := s.ActivityStarts(); a[0].Token != tokB || a[0].StartedAt.IsZero() {
		t.Errorf("the start under way was lost: %+v", a)
	}
	f.actStatus = []int{410}
	during(func() { _ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction) })
	_ = start(t, s)
	if a := s.ActivityStarts(); len(a) != 1 || a[0].Token != tokStart {
		t.Errorf("a start's 410 dropped the new token: %+v", a)
	}
}

// APNs' BadDeviceToken is as final as a 410, for a banner and for a start.
func TestABadTokenIsForgotten(t *testing.T) {
	f := newFakeAPNs(t)
	s, _, _ := newTestSender(t, f, t.TempDir())
	f.respond = func(*http.Request) (int, string) { return 400, "BadDeviceToken" }
	_ = s.RegisterActivity("dev-1", tokAct, EnvProduction, true)
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	_ = s.UpdateActivity(context.Background(), "dev-1", ActivityUpdate{End: true})
	_ = start(t, s)
	if len(s.Activities()) != 0 || len(s.ActivityStarts()) != 0 {
		t.Errorf("kept %+v %+v", s.Activities(), s.ActivityStarts())
	}
}

// iOS counts its limit from the start, however late the banner's token comes
// and whenever iOS replaces it. A voice banner after it is a new one.
func TestABannerKeepsWhenItStarted(t *testing.T) {
	s, _ := newRelaySender(t, newFakeRelay(t), "")
	now := time.Unix(1_800_000_000, 0)
	s.cfg.Now = func() time.Time { return now }
	began := now
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	_ = start(t, s)
	now = now.Add(time.Hour)
	_ = s.RegisterActivity("dev-1", tokAct, EnvProduction, true)
	s.ActivityStartSettled(s.ActivityStarts()[0])
	_ = s.RegisterActivity("dev-1", tokB, EnvProduction, true)
	if a := s.Activities()[0]; a.Token != tokB || !a.StartedAt.Equal(began) {
		t.Errorf("waiting banner = %+v", a)
	}
	_ = s.RegisterActivity("dev-1", tokAct, EnvProduction, false)
	if a := s.Activities()[0]; !a.StartedAt.IsZero() {
		t.Errorf("voice banner = %+v", a)
	}
}

// A phone paired again has a new device id and the same token: one banner.
func TestATokenBelongsToOneDevice(t *testing.T) {
	s, _ := newRelaySender(t, newFakeRelay(t), "")
	for _, dev := range []string{"dev-1", "dev-2"} {
		_ = s.RegisterActivityStart(dev, tokStart, EnvProduction)
	}
	if a := s.ActivityStarts(); len(a) != 1 || a[0].DeviceID != "dev-2" {
		t.Errorf("starts = %+v", a)
	}
}

func TestStartActivityDirectAPNs(t *testing.T) {
	f := newFakeAPNs(t)
	s, _, _ := newTestSender(t, f, "")
	_ = s.RegisterActivityStart("dev-1", tokStart, EnvProduction)
	if err := start(t, s); err != nil {
		t.Fatal(err)
	}
	r := f.requests()[0]
	aps, _ := r.body["aps"].(map[string]any)
	attributes, _ := aps["attributes"].(map[string]any)
	if r.path != "/3/device/"+tokStart || r.header.Get("apns-priority") != "10" || aps["event"] != "start" || aps["input-push-token"] != float64(1) ||
		aps["attributes-type"] != "VoiceSessionAttributes" || attributes["voiceName"] != "Sheepdog" || aps["alert"] == nil || aps["content-state"] == nil {
		t.Errorf("%s %v", r.path, aps)
	}
}
