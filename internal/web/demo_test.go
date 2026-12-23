package web

import (
	"net/http"
	"sync/atomic"
	"testing"
)

// TestDemoOpenedByThePage: both addresses of the page start the demo's
// agents; its files and the state do not.
func TestDemoOpenedByThePage(t *testing.T) {
	var opened atomic.Int32
	h := newHarness(t, harnessOpts{demoOpened: func() { opened.Add(1) }})
	for path, want := range map[string]int32{"/voice": 1, "/voice/": 1, "/voice/app.js": 0, "/voice/app.css": 0, "/api/state": 0} {
		opened.Store(0)
		resp, err := http.Get(h.http.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if got := opened.Load(); resp.StatusCode != http.StatusOK || got != want {
			t.Errorf("GET %s: %d, opened %d times, want %d", path, resp.StatusCode, got, want)
		}
	}
}
