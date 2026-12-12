package web

import (
	"net/http"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// Sheepdog.app answers a factory question as the paired Mac it enrols
// without a code (docs/dev/design/herdr-app.md section 5): it reads the
// question from /api/state without a ticket and sends only the owner's pick,
// with its ticket, as ios/Sources/SheepdogMac/FactoryAnswer.swift does. A
// question already closed sends 409.
func TestMacAnswersFactoryQuestion(t *testing.T) {
	eng := newWebFakeFactory()
	h := newHarness(t, harnessOpts{voice: true, factory: eng})
	startSupervisorRun(t, h)
	eng.openAsk(flow.Ask{
		ID: "ask-mac-1", Project: "demo", Kind: flow.KindRelease, Gated: true,
		Question: "Publish v2.0?", Options: []string{"Publish", "Hold"}, Recommend: "Publish",
		Task: "T1", At: time.Now().UTC(),
	})
	const cardID = "fask-ask-mac-1"
	waitFor(t, 2*time.Second, func() bool {
		var st StateResponse
		if h.getJSON("/api/state", &st) != http.StatusOK {
			return false
		}
		q, ok := findQuestion(st, cardID)
		return ok && q.Factory != nil
	}, "factory question in a ticketless /api/state")

	key, pub := newDeviceKey(t)
	code, out := h.enrollDevice("", pub, DeviceMacOS)
	if code != http.StatusOK || out["device_id"] == "" {
		t.Fatalf("codeless Mac enrol = %d %v", code, out)
	}
	mac := out["device_id"]
	st, sess, bad := h.signIn(key, mac, h.srv.deps.TLS.Pin(), time.Now())
	if st != http.StatusOK {
		t.Fatalf("Mac sign-in = %d %v", st, bad)
	}

	answer := func() int {
		code, _ := h.do(h.authedRequest(http.MethodPost, "/api/pending/answer", sess.Ticket, nil, map[string]any{"id": cardID, "option": 2}), nil)
		return code
	}
	if code := answer(); code != http.StatusOK {
		t.Fatalf("Mac answer = %d, want 200", code)
	}
	if a := eng.firstAsk(); a.Status != flow.AskStatusAnswered || a.Answer != "Hold" || a.DeviceID != mac {
		t.Fatalf("ask after the Mac's answer = %+v, want Hold by %s", a, mac)
	}
	if code := answer(); code != http.StatusConflict {
		t.Fatalf("answer to a closed question = %d, want 409", code)
	}
}

// A Mac removed on this computer cannot come back with the same key and no
// code: only with a new key, which the app makes after "Pair it again?".
func TestRemovedMacKeyCannotEnrolAgain(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	_, pub := newDeviceKey(t)
	code, out := h.enrollDevice("", pub, DeviceMacOS)
	if code != http.StatusOK {
		t.Fatalf("codeless Mac enrol = %d %v", code, out)
	}
	if _, err := h.srv.revokeDevices([]string{out["device_id"]}, "test"); err != nil {
		t.Fatal(err)
	}
	if code, out := h.enrollDevice("", pub, DeviceMacOS); code != http.StatusForbidden || out["reason"] != "device_revoked" {
		t.Fatalf("removed Mac's key enrols again = %d %v, want 403 device_revoked", code, out)
	}
	_, fresh := newDeviceKey(t)
	if code, out := h.enrollDevice("", fresh, DeviceMacOS); code != http.StatusOK {
		t.Fatalf("Pair it again with a new key = %d %v, want 200", code, out)
	}
}
