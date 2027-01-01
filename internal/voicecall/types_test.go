package voicecall

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

type messageCase struct {
	Name    string          `json:"name"`
	Message wsproto.Message `json:"message"`
}

type routeCase struct {
	Route  string      `json:"route"`
	Body   *EndRequest `json:"body,omitempty"`
	Status int         `json:"status"`
	Answer struct {
		*Call
		OK bool `json:"ok,omitempty"`
	} `json:"answer"`
}

type refusalCase struct {
	Status int     `json:"status"`
	Body   Refusal `json:"body"`
}

type offerCase struct {
	Name string `json:"name"`
	Call *Offer `json:"call,omitempty"`
}

type settingsCase struct {
	VoiceCalls Agreement `json:"voice_calls"`
}

// Guards against a field, state, reason or sentence that is changed in the
// types or in the samples alone: the Swift and JavaScript clients are tested
// with these samples only.
func TestSamplesAreTheTypes(t *testing.T) {
	var messages []messageCase
	var refusals []refusalCase
	var offers []offerCase
	samples := map[string]any{
		"messages.json": &messages, "routes.json": &[]routeCase{}, "refusals.json": &refusals,
		"offers.json": &offers, "settings.json": &[]settingsCase{},
	}
	files, err := filepath.Glob("testdata/voicecall/*")
	if err != nil || len(files) != len(samples) {
		t.Fatalf("testdata has %v, want one file for each of the %d samples (%v)", files, len(samples), err)
	}
	for name, to := range samples {
		b, err := os.ReadFile(filepath.Join("testdata", "voicecall", name))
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

	states, reasons := map[string]bool{}, map[string]bool{}
	for _, c := range messages {
		if err := c.Message.Validate(); err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		call := c.Message.Call
		if call == nil {
			continue // the client-ready
		}
		states[call.State] = true
		if call.Reason == "" {
			continue
		}
		reasons[call.Reason] = true
		_, line, _ := strings.Cut(call.Text, " Antigravity says: ")
		if want := EndText(call.Reason, call.Spoken, line); call.Text != want {
			t.Errorf("%s: text %q, the code says %q", c.Name, call.Text, want)
		}
	}
	for _, s := range []string{StateDesk, StateRinging, StateOn, StateWaiting, StateAgree} {
		if !states[s] {
			t.Errorf("messages.json has no state %q", s)
		}
	}
	for _, r := range Reasons {
		if !reasons[r] {
			t.Errorf("messages.json has no reason %q", r)
		}
	}
	if len(reasons) != len(Reasons) {
		t.Errorf("messages.json has the reasons %v, the code %v", reasons, Reasons)
	}

	for _, o := range offers {
		if c := o.Call; c != nil && !c.Can && (c.Reason == "" || *c != Cannot(c.Reason)) {
			t.Errorf("%s: %+v, the code says %+v", o.Name, *c, Cannot(c.Reason))
		}
	}

	texts := map[string]string{}
	for _, r := range refusals {
		texts[r.Body.Reason] = r.Body.Text
		if r.Status != RefusalStatus {
			t.Errorf("%s has status %d", r.Body.Reason, r.Status)
		}
	}
	if !reflect.DeepEqual(texts, RefusalText) {
		t.Errorf("refusals.json has\n%v, the code\n%v", texts, RefusalText)
	}
}
