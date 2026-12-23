package pair

import (
	"errors"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

var sys = []IfaceAddr{
	{Iface: "lo0", IP: net.ParseIP("127.0.0.1")},
	{Iface: "lo0", IP: net.ParseIP("::1")},
	{Iface: "en0", IP: net.ParseIP("fe80::1")},
	{Iface: "en0", IP: net.ParseIP("192.168.1.20")},
	{Iface: "en5", IP: net.ParseIP("169.254.3.4")},
	{Iface: "utun4", IP: net.ParseIP("100.101.102.103")},
	{Iface: "en1", IP: net.ParseIP("10.0.0.7")},
	{Iface: "tailscale0", IP: net.ParseIP("10.200.0.1")},
}

func TestAddresses(t *testing.T) {
	got, err := Addresses("0.0.0.0", 7777, sys)
	if err != nil {
		t.Fatal(err)
	}
	want := []Address{
		{"https://10.200.0.1:7777", KindTailscale},
		{"https://100.101.102.103:7777", KindTailscale},
		{"https://10.0.0.7:7777", KindLAN},
		{"https://192.168.1.20:7777", KindLAN},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got, _ := Addresses("", 7777, sys); len(got) != 4 {
		t.Errorf("empty bind: %+v", got)
	}
	if got, err := Addresses("100.101.102.103", 7000, sys); err != nil || len(got) != 1 || got[0] != (Address{"https://100.101.102.103:7000", KindTailscale}) {
		t.Errorf("specific bind: %+v, %v", got, err)
	}
	if got, err := Addresses("mac.tailnet.ts.net", 7777, sys); err != nil || got[0].URL != "https://mac.tailnet.ts.net:7777" {
		t.Errorf("host bind: %+v, %v", got, err)
	}
	for _, b := range []string{"127.0.0.1", "localhost", "::1"} {
		if _, err := Addresses(b, 7777, sys); !errors.Is(err, ErrLoopback) {
			t.Errorf("%s: %v", b, err)
		}
	}
	if _, err := Addresses("0.0.0.0", 7777, sys[:3]); err == nil {
		t.Error("no address and no error")
	}
}

func TestLinkRoundTrip(t *testing.T) {
	addrs := []Address{{"https://100.101.102.103:7777", KindTailscale}, {"https://192.168.1.20:7777", KindLAN}}
	addrs = Merge(addrs, Advertised([]string{"100.101.1.1:7777", "router.example", "https://192.168.1.20:7777"}))
	if len(addrs) != 4 || addrs[3].URL != "https://router.example:7777" {
		t.Fatalf("merged = %+v", addrs)
	}
	link := Link(LinkInfo{DaemonID: "abc", Name: "Studio Mac & co", Pin: "pin_-x", Code: "c0de", Addresses: addrs})
	if !strings.HasPrefix(link, "https://100.101.102.103:7777/voice#pair=1&") {
		t.Fatalf("link = %s", link)
	}
	in, err := ParseLink(link)
	if err != nil || in.DaemonID != "abc" || in.Name != "Studio Mac & co" || in.Pin != "pin_-x" || in.Code != "c0de" || len(in.Addresses) != 4 || HostPort(in.Addresses[2].URL) != "100.101.1.1:7777" {
		t.Errorf("parse = %+v %v", in, err)
	}
	for _, bad := range []string{"https://x/voice", "https://x/voice#pair=1&d=a", "sheepdog://pair?u=x"} {
		if _, err := ParseLink(bad); err == nil {
			t.Errorf("%s parsed", bad)
		}
	}
}

// The address a browser opens follows the choice; the link's list, which the
// app reads, stays the same. The computer's own address wins over
// web.advertise, which counts by what it is. The links are the ones
// ios/Tests/SheepdogKitTests/DeviceKeyTests.swift reads.
func TestFrontFollowsTheChoice(t *testing.T) {
	addrs := []Address{{"https://100.101.102.103:7777", KindTailscale}, {"https://192.168.1.20:7777", KindLAN}}
	own := Merge(addrs, Advertised([]string{"100.101.1.1", "router.example"}))
	for _, c := range []struct {
		name     string
		addrs    []Address
		lan, any string
	}{
		{"own first", own, "192.168.1.20:7777", "100.101.102.103:7777"},
		{"only Wi-Fi", addrs[1:], "192.168.1.20:7777", ""},
		{"only Tailscale", addrs[:1], "", "100.101.102.103:7777"},
		{"a router on Tailscale", Merge(addrs[1:], Advertised([]string{"100.101.1.1"})), "192.168.1.20:7777", "100.101.1.1:7777"},
		{"a Tailscale name", Advertised([]string{"studio.tail1234.ts.net"}), "", "studio.tail1234.ts.net:7777"},
		{"another address", Advertised([]string{"router.example"}), "router.example:7777", ""},
	} {
		if lan, anywhere := Front(c.addrs, KindLAN), Front(c.addrs, KindTailscale); lan != c.lan || anywhere != c.any {
			t.Errorf("%s: %q and %q, want %q and %q", c.name, lan, anywhere, c.lan, c.any)
		}
	}
	const rest = "/voice#pair=1&d=AAAAAAAAAAAAAAAAAAAAAA&e=c0de&k=pin_-x&n=Studio+Mac&u=100.101.102.103%3A7777&u=192.168.1.20%3A7777"
	for _, front := range []string{"192.168.1.20:7777", "100.101.102.103:7777", "studio.tail1234.ts.net:7777"} {
		if got := Link(LinkInfo{DaemonID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Studio Mac", Pin: "pin_-x", Code: "c0de", Addresses: addrs, Host: front}); got != "https://"+front+rest {
			t.Errorf("link = %s", got)
		}
	}
}

// The one link of all three scanners: the app's (ProtocolGoldenTests.swift) and the
// web page's (web/voice/pairing.test.mjs) parsers read this same file.
func TestLinkIsTheOneTheScannersRead(t *testing.T) {
	want, err := os.ReadFile("../../testdata/pair/link.txt")
	if err != nil {
		t.Fatal(err)
	}
	addrs := []Address{{"https://100.101.102.103:7777", KindTailscale}, {"https://192.168.1.20:7777", KindLAN}}
	got := Link(LinkInfo{DaemonID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Studio Mac & co", Pin: "pin_-x", Code: "c0de", Expires: time.Unix(1798070400, 0), Addresses: addrs, Host: Front(addrs, KindLAN)})
	if got != strings.TrimSpace(string(want)) {
		t.Errorf("link = %s\nwant   %s", got, want)
	}
}

func TestRenderings(t *testing.T) {
	link := Link(LinkInfo{DaemonID: "d", Pin: "p", Code: "c", Addresses: []Address{{"https://192.168.1.20:7777", KindLAN}}})
	term, err := Terminal(link, false)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(term, "\n"), "\n")
	if len(lines) < 10 || strings.Trim(lines[0], "█") != "" {
		t.Errorf("terminal code: first line %q (want the light quiet zone)", lines[0])
	}
	inv, _ := Terminal(link, true)
	if inv == term || strings.Trim(strings.Split(inv, "\n")[0], " ") != "" {
		t.Error("inverted code is not inverted")
	}
	svg, err := SVG(link)
	if err != nil || !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "M") {
		t.Errorf("svg = %.80s, %v", svg, err)
	}
}

// The matrix returned for drawing has exactly the dark modules the SVG
// path draws, quiet zone included.
func TestMatrixMatchesSVG(t *testing.T) {
	link := "https://192.0.2.1:7777/voice#pair=1&d=fixed&n=Test&k=pin&e=code&u=192.0.2.1%3A7777"
	matrix, err := RenderMatrix(link)
	if err != nil {
		t.Fatal(err)
	}
	if matrix.Size != len(matrix.Modules) || matrix.Size == 0 {
		t.Fatalf("size %d with %d rows", matrix.Size, len(matrix.Modules))
	}
	dark := 0
	for y, row := range matrix.Modules {
		if len(row) != matrix.Size {
			t.Fatalf("row %d has length %d, want %d", y, len(row), matrix.Size)
		}
		for _, module := range row {
			if module != '0' && module != '1' {
				t.Fatalf("row %d has module %q", y, module)
			}
			if module == '1' {
				dark++
			}
		}
	}

	svg, err := SVG(link)
	if err != nil {
		t.Fatal(err)
	}
	const pathStart = `<path fill="#000" d="`
	start := strings.Index(svg, pathStart)
	if start < 0 {
		t.Fatalf("SVG has no dark-module path: %s", svg)
	}
	path := strings.TrimSuffix(svg[start+len(pathStart):], `"/></svg>`)
	matches := regexp.MustCompile(`M(\d+) (\d+)h1v1h-1z`).FindAllStringSubmatch(path, -1)
	if len(matches) != dark {
		t.Fatalf("SVG draws %d dark modules, matrix has %d", len(matches), dark)
	}
	drawn := make(map[[2]int]bool, dark)
	for _, match := range matches {
		x, _ := strconv.Atoi(match[1])
		y, _ := strconv.Atoi(match[2])
		if y >= matrix.Size || x >= matrix.Size || matrix.Modules[y][x] != '1' {
			t.Fatalf("SVG draws light or out-of-range module (%d,%d)", x, y)
		}
		drawn[[2]int{x, y}] = true
	}
	for y, row := range matrix.Modules {
		for x, module := range row {
			if module == '1' && !drawn[[2]int{x, y}] {
				t.Errorf("matrix draws dark module (%d,%d), SVG does not", x, y)
			}
		}
	}
}

// The coloured code draws the same modules as the plain one.
func TestANSIMatchesPlain(t *testing.T) {
	link := Link(LinkInfo{DaemonID: "d", Pin: "p", Code: "c", Addresses: []Address{{"https://192.168.1.20:7777", KindLAN}}})
	ansi, err := ANSI(link)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := Terminal(link, false)
	var fromANSI, fromPlain []string
	for _, line := range strings.Split(strings.TrimSuffix(ansi, "\n"), "\n") {
		var row strings.Builder
		for _, cell := range strings.Split(line, "\x1b[")[1:] {
			if strings.HasPrefix(cell, "0m") {
				continue
			}
			top, bottom := strings.HasPrefix(cell, "30;"), strings.Contains(cell, ";40m")
			row.WriteString(map[[2]bool]string{{false, false}: "█", {true, true}: " ", {true, false}: "▄", {false, true}: "▀"}[[2]bool{top, bottom}])
		}
		fromANSI = append(fromANSI, row.String())
	}
	fromPlain = strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
	if strings.Join(fromANSI, "\n") != strings.Join(fromPlain, "\n") {
		t.Errorf("ANSI and plain codes differ")
	}
}

func ia(iface, ip string) IfaceAddr { return IfaceAddr{Iface: iface, IP: net.ParseIP(ip)} }

func urls(t *testing.T, sys []IfaceAddr, route string) []string {
	t.Helper()
	old := DefaultRouteIP
	DefaultRouteIP = func() net.IP { return net.ParseIP(route) }
	defer func() { DefaultRouteIP = old }()
	got, err := Addresses("0.0.0.0", 7777, sys)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range got {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(a.URL, "https://"), ":7777")+" "+a.Kind)
	}
	return out
}

func TestAddressRules(t *testing.T) {
	lo := ia("lo0", "127.0.0.1")
	cases := []struct {
		name  string
		sys   []IfaceAddr
		route string
		want  []string
	}{
		{"wifi only", []IfaceAddr{lo, ia("en0", "192.168.1.20")}, "192.168.1.20", []string{"192.168.1.20 lan"}},
		{"wifi and tailscale", []IfaceAddr{lo, ia("en0", "192.168.1.20"), ia("utun5", "100.101.102.103")}, "192.168.1.20",
			[]string{"100.101.102.103 tailscale", "192.168.1.20 lan"}},
		{"proxy tun and docker", []IfaceAddr{lo, ia("en0", "192.168.1.20"), ia("utun3", "198.18.0.1"), ia("bridge100", "192.168.64.1"),
			ia("docker0", "172.17.0.1"), ia("br-ab12", "172.18.0.1"), ia("vmnet8", "172.16.5.1"), ia("utun4", "10.9.0.2"), ia("en7", "203.0.113.5"), ia("en8", "198.19.0.4")},
			"192.168.1.20", []string{"192.168.1.20 lan"}},
		{"ethernet and wifi, route on ethernet", []IfaceAddr{ia("en0", "192.168.1.20"), ia("en5", "10.0.0.7")}, "10.0.0.7",
			[]string{"10.0.0.7 lan", "192.168.1.20 lan"}},
		{"ethernet and wifi, no route", []IfaceAddr{ia("en0", "192.168.1.20"), ia("en5", "10.0.0.7")}, "",
			[]string{"10.0.0.7 lan", "192.168.1.20 lan"}},
		{"172.16/12 edges", []IfaceAddr{ia("en0", "172.31.1.1"), ia("en1", "172.32.1.1")}, "", []string{"172.31.1.1 lan"}},
		{"tailscale interface", []IfaceAddr{ia("tailscale0", "100.64.0.9"), ia("eth0", "192.168.0.5")}, "192.168.0.5",
			[]string{"100.64.0.9 tailscale", "192.168.0.5 lan"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := urls(t, c.sys, c.route); strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
	for _, sys := range [][]IfaceAddr{
		{lo}, {lo, ia("utun3", "198.18.0.1")}, {ia("docker0", "172.17.0.1"), ia("en0", "169.254.1.1")},
	} {
		old := DefaultRouteIP
		DefaultRouteIP = func() net.IP { return nil }
		_, err := Addresses("0.0.0.0", 7777, sys)
		DefaultRouteIP = old
		if err == nil || !strings.Contains(err.Error(), "no LAN or Tailscale address") {
			t.Errorf("%v: err = %v", sys, err)
		}
	}
}

// A browser stays at the address it opened, so nothing may promise that it
// falls back to Wi-Fi.
func TestExplain(t *testing.T) {
	ts := Address{"https://100.101.102.103:7777", KindTailscale}
	lan := Address{"https://192.168.1.20:7777", KindLAN}
	if got := Explain([]Address{ts, lan}); !strings.Contains(got, "Tailscale address 100.101.102.103: works anywhere your phone is on Tailscale") || strings.Contains(got, "Wi-Fi") {
		t.Errorf("both: %q", got)
	}
	got := Explain([]Address{lan})
	for _, w := range []string{"Wi-Fi address 192.168.1.20", "same Wi-Fi", "install Tailscale"} {
		if !strings.Contains(got, w) {
			t.Errorf("lan: %q lacks %q", got, w)
		}
	}
	if Explain(nil) != "" {
		t.Error("empty")
	}
}

func TestKindTailscaleRanges(t *testing.T) {
	for in, want := range map[string]string{
		"100.64.0.1": KindTailscale, "100.127.255.254": KindTailscale, "100.128.0.1": KindLAN,
		"fd7a:115c:a1e0::1": KindTailscale, "fd7a:115c:a1e0:ab12::9": KindTailscale,
		"fd7a:115c:a1e1::1": KindLAN, "2001:db8::1": KindLAN, "192.168.1.9": KindLAN,
	} {
		if got := Kind(net.ParseIP(in), ""); got != want {
			t.Errorf("Kind(%s) = %s, want %s", in, got, want)
		}
	}
}
