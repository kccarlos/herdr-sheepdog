package web

import (
	"net/http"
	"testing"
	"time"
)

// A blocked address is told how long is left of the block, not one minute.
func TestBlockedAddressRetryAfterIsTheRestOfTheBlock(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	_, pub := newDeviceKey(t)
	guess := func() (int, string) {
		w := f.doRemote(http.MethodPost, "/api/devices/enroll", map[string]any{
			"code": "wrong", "public_key": pub, "name": "x", "kind": DeviceIOS,
		}, "")
		return w.Code, w.Header().Get("Retry-After")
	}
	for i := 0; i <= badCodesPerMinute; i++ {
		guess()
	}
	if code, after := guess(); code != http.StatusTooManyRequests || after != "300" {
		t.Errorf("just blocked = %d, Retry-After %q, want 429 and 300", code, after)
	}
	f.now = f.now.Add(time.Minute + time.Millisecond)
	if code, after := guess(); code != http.StatusTooManyRequests || after != "240" {
		t.Errorf("a minute later = %d, Retry-After %q, want 429 and 240", code, after)
	}
}
