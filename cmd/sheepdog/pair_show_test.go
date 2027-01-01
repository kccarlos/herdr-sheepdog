package main

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// A phone must be able to pair from the styled view: the steps past the
// browser's warning are there, the code keeps its colours without the
// others, at most two lines push it up, and a window it does not fit in gets
// the link instead of a broken code.
func TestShowPair(t *testing.T) {
	until := time.Now().Add(10 * time.Minute)
	link := pair.Link(pair.LinkInfo{DaemonID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Studio Mac", Pin: strings.Repeat("p", 43), Code: "one-time-code-example0", Addresses: twoAddrs})
	p := pairResponse{Link: link, Expires: &until, Addresses: twoAddrs, Opens: "192.168.1.20:7777"}
	code, err := pair.ANSI(link)
	if err != nil {
		t.Fatal(err)
	}
	cells := strings.Count(strings.SplitN(code, "\n", 2)[0], "▀")
	draw := func(p pairResponse, width int) string {
		var b bytes.Buffer
		showPair(style.On(&b, width, false, true), &b, code, p, true)
		return b.String()
	}
	plain := func(s string) string { return strings.Join(strings.Fields(s), " ") }

	out := draw(p, 80)
	before, after := out[:strings.Index(out, "▀")], out[strings.LastIndex(out, "▀"):]
	before = before[:strings.LastIndex(before, "\n")] // the code starts with a colour
	after = strings.TrimSpace(strings.TrimPrefix(after, "▀\x1b[0m"))
	for _, want := range []string{"Safari Show Details, then visit this website, then Visit Website", "Firefox Advanced, then Accept the Risk and Continue", link,
		"The browser opens 192.168.1.20:7777, only while the phone is on this Wi-Fi.", "tailscale 100.101.102.103:7777", "Every device already paired is told when a new one pairs."} {
		if !strings.Contains(plain(before), want) {
			t.Errorf("no %q before the code:\n%s", want, before)
		}
	}
	if strings.Count(after, "\n") > 1 || !strings.Contains(after, "works once, until "+until.Format("15:04")) || !strings.Contains(after, "Ctrl+C") {
		t.Errorf("after the code:\n%s", after)
	}
	for _, line := range strings.Split(strings.TrimSuffix(code, "\n"), "\n") {
		if !strings.Contains(out, "\n  "+line+"\n") {
			t.Fatalf("a line of the code is not as pair.ANSI draws it")
		}
	}
	if strings.Contains(before+after, "\x1b") {
		t.Errorf("escape codes outside the code, without colour")
	}

	if out := draw(p, cells); strings.Count(out, "▀") != strings.Count(code, "▀") || strings.Contains(out, " \x1b[") {
		t.Errorf("%d columns hold the code exactly:\n%s", cells, out)
	}
	if out := draw(p, cells-1); strings.Contains(out, "▀") || !strings.Contains(out, link) || !strings.Contains(plain(out), "at least "+strconv.Itoa(cells)+" columns wide") {
		t.Errorf("a window too narrow for the code:\n%s", out)
	}
	one := p
	one.Addresses = twoAddrs[1:]
	if out := plain(draw(one, 80)); strings.Contains(out, "first of these") || !strings.Contains(out, "The browser opens 192.168.1.20:7777") {
		t.Errorf("one address:\n%s", out)
	}
	p.Trusted = true
	if out := draw(p, 80); strings.Contains(out, "warns you") || strings.Contains(out, "Safari") {
		t.Errorf("a warning for a trusted certificate:\n%s", out)
	}
}

// The end of setup does not say that a browser opened when it did not.
func TestShowSetupEnd(t *testing.T) {
	orig := openBrowser
	t.Cleanup(func() { openBrowser = orig })
	const url = "http://127.0.0.1:1/setup"
	for _, tc := range []struct {
		name, shown string
		noOpen      bool
		opens       error
		code        int
		want, not   string
	}{
		{name: "a browser", want: "Your browser should show this page now"},
		{name: "--no-open", noOpen: true, opens: errors.New("asked"), want: "Open this page: " + url, not: "should"},
		{name: "no browser", opens: errors.New("no xdg-open"), code: 1, want: "Open this page: " + url, not: "should"},
		{name: "the panel", shown: "panel", opens: errors.New("asked"), want: "The rest is in the panel. Phone access and start at login are on the setup page:", not: "should"},
	} {
		openBrowser = func(string) error { return tc.opens }
		var errb bytes.Buffer
		code := 0
		out := shown(func(o style.Out) { code = showSetupEnd(o, tc.shown, url, tc.noOpen, &errb) })
		if code != tc.code || !strings.Contains(out, tc.want) || !strings.Contains(out, url) || tc.not != "" && strings.Contains(out, tc.not) || (errb.Len() > 0) != (tc.code == 1) {
			t.Errorf("%s: exit %d, stderr %q:\n%s", tc.name, code, errb.String(), out)
		}
	}
}
