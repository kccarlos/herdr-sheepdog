package web

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

func (h *harness) search(ticket, q string) (int, searchResponse) {
	h.t.Helper()
	var got searchResponse
	code, _ := h.do(h.authedRequest("POST", "/api/agents/search", ticket, nil, map[string]string{"q": q}), &got)
	return code, got
}

// The words and what they find go to a paired device and into no log.
func TestChatSearch(t *testing.T) {
	h, _, _ := chatWith(t, harnessOpts{}, "", "Fixed.")
	if !slices.Contains(h.srv.features(), wsproto.FeatureSearch) {
		t.Error("the app is not told that there is a search")
	}
	ticket := h.pairDevice().ticket
	before := len(h.log.Tail(0))
	want := searchResponse{Hits: []supervisor.ChatHit{{PaneID: "fake:1", Text: "marmalade"}}}
	if code, got := h.search(ticket, " MARMA "); code != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Errorf("search = %d %+v", code, got)
	}
	if code, got := h.search(ticket, "honey"); code != http.StatusOK || got.Hits == nil || len(got.Hits) != 0 || got.Partial {
		t.Errorf("words nobody said = %d %+v", code, got)
	}
	for _, q := range []string{"", " m ", strings.Repeat("m", searchMax+1)} {
		if code, _ := h.search(ticket, q); code != http.StatusBadRequest {
			t.Errorf("%.5q = %d", q, code)
		}
	}
	if code, _ := h.search("", "marmalade"); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if p := strings.ToLower(string(ev.Payload)); strings.Contains(p, "marma") || strings.Contains(p, "honey") {
			t.Errorf("%s has the words: %s", ev.Type, ev.Payload)
		}
	}
	h.srv.searchTime = 0
	if code, got := h.search(ticket, "marmalade"); code != http.StatusOK || len(got.Hits) != 0 || !got.Partial {
		t.Errorf("out of time = %d %+v", code, got)
	}
}

// A chat that the switch of the phone shell closes is not searched: neither an
// agent's nor that of a session in its terminal.
func TestChatSearchIsBehindTheShellSwitch(t *testing.T) {
	h, id, ticket, _ := carrying(t, func(o *harnessOpts) {
		o.term = &TermDeps{Shells: carrierShells{}, Check: func(context.Context) error { return nil }}
	})
	if _, _, err := h.srv.term.shells.Open(context.Background(), carrierShells{}, "/work"); err != nil {
		t.Fatal(err)
	}
	h.sup.LookForSessions(context.Background())
	for on, want := range map[bool][]string{true: {"t1", id}, false: nil} {
		h.srv.shellOn.Store(on)
		if got := h.srv.openChats(); !slices.Equal(got, want) {
			t.Errorf("shell %v: searched %v, want %v", on, got, want)
		}
		code, got := h.search(ticket, "the login works")
		if found := len(got.Hits) == 1 && got.Hits[0].PaneID == id; code != http.StatusOK || found != on {
			t.Errorf("shell %v: %d %+v", on, code, got)
		}
	}
}

// A newer search of a device ends its older one and starts once that has
// stopped; another device's goes on.
func TestANewerSearchEndsTheOlder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c chatSearches
		first, endFirst := c.begin(t.Context(), "phone")
		other, endOther := c.begin(t.Context(), "pad")
		defer endOther()
		var second context.Context
		go func() { second, _ = c.begin(t.Context(), "phone") }()
		synctest.Wait()
		if first.Err() == nil || second != nil {
			t.Errorf("the older was ended: %v; the newer waits for it: %v", first.Err() != nil, second == nil)
		}
		endFirst()
		synctest.Wait()
		if second == nil || second.Err() != nil || other.Err() != nil {
			t.Error("the newer or the other device's does not run")
		}
	})
}
