package onboard_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

// TestRemoteDevices reads devices.json as the daemon writes it (web.Device)
// and counts the devices that are not revoked and last came in over
// Tailscale or the LAN: a browser on this machine does not count.
func TestRemoteDevices(t *testing.T) {
	revoked := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		devs []web.Device
		file string // written as is when set (a broken file)
		want int
	}{
		{name: "no file", want: 0},
		{name: "phones over tailscale and the lan", devs: []web.Device{
			{ID: "a", Kind: web.DeviceIOS, LastNetwork: pair.KindTailscale},
			{ID: "b", Kind: web.DeviceIPadOS, LastNetwork: pair.KindLAN},
		}, want: 2},
		{name: "loopback browser, never seen, revoked", devs: []web.Device{
			{ID: "c", Kind: web.DeviceBrowser, LastNetwork: "loopback"},
			{ID: "d", Kind: web.DeviceIOS},
			{ID: "e", Kind: web.DeviceIOS, LastNetwork: pair.KindTailscale, Revoked: &revoked},
		}, want: 0},
		{name: "unreadable file", file: "[{", want: 0},
	} {
		dir := t.TempDir()
		switch {
		case tc.file != "":
			if err := os.WriteFile(filepath.Join(dir, "devices.json"), []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
		case tc.devs != nil:
			b, err := json.Marshal(tc.devs)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "devices.json"), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if n := onboard.RemoteDevices(dir); n != tc.want {
			t.Errorf("%s: RemoteDevices = %d, want %d", tc.name, n, tc.want)
		}
	}
}
