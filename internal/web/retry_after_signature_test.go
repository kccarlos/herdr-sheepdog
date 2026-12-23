package web

import (
	"net/http"
	"testing"
	"time"
)

// Both sign-in routes tell an address blocked for bad signatures how long is
// left of the block.
func TestBadSignatureBlockRetryAfter(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	for i := 0; i <= badSignaturesPerMinute; i++ {
		f.srv.limits.fail("signature", "192.0.2.50", badSignaturesPerMinute, f.now) // doRemote's address
	}
	f.now = f.now.Add(time.Minute)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/auth/challenge", nil},
		{http.MethodPost, "/api/auth/session", map[string]any{}},
	} {
		w := f.doRemote(c.method, c.path, c.body, "")
		if after := w.Header().Get("Retry-After"); w.Code != http.StatusTooManyRequests || after != "240" {
			t.Errorf("%s = %d, Retry-After %q, want 429 and 240", c.path, w.Code, after)
		}
	}
}
