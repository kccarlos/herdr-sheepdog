package web

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

// Without a reachable address /api/pair says why and the QR route
// refuses; both answer this computer only.
func TestPairLoopbackServer(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	if err := h.srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	var resp PairResponse
	if code := h.getJSON("/api/pair", &resp); code != 200 || resp.Error == "" || resp.Link != "" {
		t.Errorf("/api/pair = %d %+v", code, resp)
	}
	if code, _ := h.do(h.authedRequest("GET", "/api/pair/qr.svg", "", nil, nil), nil); code != http.StatusConflict {
		t.Errorf("qr without an address: %d", code)
	}
	if code, _ := h.do(h.authedRequest("GET", "/api/pair/qr.json", "", nil, nil), nil); code != http.StatusConflict {
		t.Errorf("qr JSON without an address: %d", code)
	}
	if _, err := h.srv.pairAddresses("127.0.0.1:7777"); !errors.Is(err, pair.ErrLoopback) {
		t.Errorf("loopback: %v", err)
	}
	h.asRemote()
	if code := h.getJSON("/api/pair", nil); code != http.StatusForbidden {
		t.Errorf("/api/pair from the network = %d", code)
	}
}

// On every interface the link holds each Tailscale and LAN address, the
// daemon id, name and pin and a one-time code; reading it again keeps the
// code, ?new=1 replaces it; no event carries the code.
func TestPairAllInterfaces(t *testing.T) {
	old := pairSysAddrs
	pairSysAddrs = func() ([]pair.IfaceAddr, error) {
		return []pair.IfaceAddr{{Iface: "en0", IP: net.ParseIP("192.168.1.20")}, {Iface: "utun4", IP: net.ParseIP("100.101.102.103")}}, nil
	}
	t.Cleanup(func() { pairSysAddrs = old })
	h := newHarness(t, harnessOpts{})
	if err := h.srv.Listen("0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(h.srv.Addr())
	var resp PairResponse
	if code := h.getJSON("/api/pair", &resp); code != 200 || resp.Link == "" || resp.Expires == nil {
		t.Fatalf("/api/pair = %d %+v", code, resp)
	}
	in, err := pair.ParseLink(resp.Link)
	if err != nil {
		t.Fatal(err)
	}
	if in.DaemonID != h.srv.deps.Computer.ID || in.Name != "Test Mac" || in.Pin != h.srv.deps.TLS.Pin() || in.Code == "" {
		t.Errorf("link = %+v", in)
	}
	if len(in.Addresses) != 2 || pair.HostPort(in.Addresses[0].URL) != "100.101.102.103:"+port || pair.HostPort(in.Addresses[1].URL) != "192.168.1.20:"+port {
		t.Errorf("addresses = %+v", in.Addresses)
	}
	if !strings.HasPrefix(resp.Link, "https://192.168.1.20:"+port+"/voice#pair=1&") { // a browser opens the Wi-Fi; the app has both
		t.Errorf("link = %s", resp.Link)
	}
	var matrix pair.Matrix
	if code := h.getJSON("/api/pair/qr.json", &matrix); code != http.StatusOK {
		t.Fatalf("/api/pair/qr.json = %d", code)
	}
	want, err := pair.RenderMatrix(resp.Link)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(matrix, want) {
		t.Error("/api/pair/qr.json does not hold the current pairing link's matrix")
	}
	var again PairResponse
	h.getJSON("/api/pair", &again)
	if again.Link != resp.Link {
		t.Error("reading the code again made a new one")
	}
	var fresh PairResponse
	h.getJSON("/api/pair?new=1", &fresh)
	next, _ := pair.ParseLink(fresh.Link)
	if next.Code == in.Code {
		t.Error("?new=1 kept the code")
	}
	for _, ev := range h.log.Tail(10000) {
		for _, code := range []string{in.Code, next.Code} {
			if strings.Contains(string(ev.Payload), code) {
				t.Errorf("event %s carries the code", ev.Type)
			}
		}
	}
}

// ?via= picks the address the camera opens, for the link and both QR codes,
// and never makes a second valid code; a way this computer does not have is
// refused in plain words, without a link.
func TestPairVia(t *testing.T) {
	old := pairSysAddrs
	t.Cleanup(func() { pairSysAddrs = old })
	lan, ts := pair.IfaceAddr{Iface: "en0", IP: net.ParseIP("192.168.1.20")}, pair.IfaceAddr{Iface: "utun4", IP: net.ParseIP("100.101.102.103")}
	sys := []pair.IfaceAddr{lan, ts}
	pairSysAddrs = func() ([]pair.IfaceAddr, error) { return sys, nil }
	f := newSetupFixture(t, config.Default())
	h := f.h
	if err := h.srv.Listen("0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(h.srv.Addr())
	first := ""
	check := func(query, host string, trusted bool) {
		t.Helper()
		var resp PairResponse
		if code := h.getJSON("/api/pair"+query, &resp); code != http.StatusOK || resp.Opens != host+":"+port || resp.Trusted != trusted || !strings.HasPrefix(resp.Link, "https://"+resp.Opens+"/voice#pair=1&") {
			t.Fatalf("%q = %d, opens %q, trusted %v, %s", query, code, resp.Opens, resp.Trusted, resp.Error)
		}
		_, rest, _ := strings.Cut(resp.Link, "#")
		if first == "" {
			first = rest
		}
		if rest != first {
			t.Errorf("%q changed the code or the app's addresses", query)
		}
		var got pair.Matrix
		want, _ := pair.RenderMatrix(resp.Link)
		if h.getJSON("/api/pair/qr.json"+query, &got); !reflect.DeepEqual(got, want) {
			t.Errorf("qr.json%s is not the link's code", query)
		}
		svg, _ := pair.SVG(resp.Link)
		if got := f.get(t, "/api/pair/qr.svg"+query); got != svg {
			t.Errorf("qr.svg%s is not the link's code", query)
		}
	}
	firstWay := func(want string) { // the clients preselect the first way
		t.Helper()
		var resp PairResponse
		if h.getJSON("/api/pair?via=lan", &resp); len(resp.Via) != 2 || resp.Via[0] != want {
			t.Errorf("ways %v, want %s first", resp.Via, want)
		}
	}
	check("", "192.168.1.20", false)
	firstWay(pair.KindLAN)
	check("?via=lan", "192.168.1.20", false)
	check("?via=tailscale", "100.101.102.103", false)
	h.srv.deps.TailscaleCert = fakeTailscaleCert(t, testTSName)
	if code, body := f.post(t, "/api/setup/tailscale_https", `{"enable":true}`); code != http.StatusOK {
		t.Fatalf("certificate: %d %s", code, body)
	}
	check("?via=tailscale", testTSName, true)
	check("?via=lan", "192.168.1.20", false)
	check("", testTSName, true) // a real certificate: no warning, no blank page
	firstWay(pair.KindTailscale)

	sys = []pair.IfaceAddr{lan}
	var resp PairResponse
	if h.getJSON("/api/pair?via=tailscale", &resp); resp.Link != "" || !strings.Contains(resp.Error, "Tailscale") || !reflect.DeepEqual(resp.Via, []string{pair.KindLAN}) {
		t.Errorf("no Tailscale: %q, ways %v", resp.Error, resp.Via)
	}
	if code := h.getJSON("/api/pair/qr.json?via=tailscale", nil); code != http.StatusConflict {
		t.Errorf("no Tailscale: qr.json = %d", code)
	}
	if code := h.getJSON("/api/pair?via=wifi", nil); code != http.StatusBadRequest {
		t.Errorf("an unknown way = %d", code)
	}
}

// The list of devices says which device used which code: also one that scans
// again and keeps its id, and never one that came in with another code.
func TestDevicesSayWhoUsedTheCode(t *testing.T) {
	old := pairSysAddrs
	t.Cleanup(func() { pairSysAddrs = old })
	pairSysAddrs = func() ([]pair.IfaceAddr, error) {
		return []pair.IfaceAddr{{Iface: "en0", IP: net.ParseIP("192.168.1.20")}}, nil
	}
	h := newHarness(t, harnessOpts{})
	if err := h.srv.Listen("0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	codeID := func() string {
		var p struct {
			ID string `json:"code_id"`
		}
		h.getJSON("/api/pair?new=1", &p)
		return p.ID
	}
	usedBy := func() (string, string) {
		var r struct {
			Paired struct {
				Code   string `json:"code_id"`
				Device string `json:"device_id"`
			} `json:"paired"`
		}
		h.getJSON("/api/devices", &r)
		return r.Paired.Code, r.Paired.Device
	}
	enroll := func(pub string) string {
		var p PairResponse
		h.getJSON("/api/pair", &p)
		_, frag, _ := strings.Cut(p.Link, "#")
		q, _ := url.ParseQuery(frag)
		st, out := h.enrollDevice(q.Get("e"), pub, DeviceBrowser)
		if st != http.StatusOK {
			t.Fatalf("enroll = %d %v", st, out)
		}
		return out["device_id"]
	}
	_, phone := newDeviceKey(t)
	_, laptop := newDeviceKey(t)
	last := ""
	for _, pub := range []string{phone, phone, laptop} {
		id := codeID()
		if id == "" || id == last {
			t.Fatalf("code id %q after %q", id, last)
		}
		if used, _ := usedBy(); used == id {
			t.Fatal("a code nobody used is said to be used")
		}
		dev := enroll(pub)
		if used, by := usedBy(); used != id || by != dev {
			t.Errorf("code %q used by %q, want %q by %q", used, by, id, dev)
		}
		last = id
	}
}
