package web

import (
	"bufio"
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

const browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

// errorVisit is one address someone opens and how the daemon refuses it.
type errorVisit struct {
	name, method, path, remote, host string
	hdr                              map[string]string
	status                           int
	title, next                      string // on the page
	body                             string // what a program gets
}

func (v errorVisit) do(h http.Handler, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(v.method, "/", nil)
	r.URL.Path = v.path
	r.RemoteAddr, r.Host = v.remote, v.host
	if !strings.HasPrefix(v.remote, "127.") {
		r.TLS = &tls.ConnectionState{} // another machine comes over TLS
	}
	for _, m := range []map[string]string{v.hdr, hdr} {
		for k, val := range m {
			r.Header.Set(k, val)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const openLink = `href="/voice">Open Sheepdog</a>`

func errorVisits() []errorVisit {
	const phone, lan, here, local = "192.168.1.50:5000", "192.168.1.20:7777", "127.0.0.1:5000", "127.0.0.1:7777"
	return []errorVisit{
		{"setup from a phone", "GET", "/setup", phone, lan, nil, 403, "Setup opens on your computer", "<code>http://127.0.0.1:7777/setup</code>",
			"The setup page only opens on the computer sheepdog runs on. Open http://127.0.0.1:7777/setup there, or run `sheepdog setup` in its terminal.\n"},
		{"debug from a phone", "GET", "/debug", phone, lan, nil, 403, "This page opens on your computer", openLink, "{\n  \"error\": \"loopback_only\"\n}\n"},
		{"device route without a session", "GET", "/api/state", phone, lan, nil, 401, "This device is not signed in", openLink, "{\n  \"error\": \"unauthorized\",\n  \"reason\": \"no_session\"\n}\n"},
		{"no such page", "GET", "/nope", phone, lan, nil, 404, "There is no such page", openLink, "404 page not found\n"},
		{"wrong method", "GET", "/mcp", here, local, nil, 405, "This address is not a page", openLink, "Method Not Allowed\n"},
		{"wrong host", "GET", "/voice", here, "evil.example:7777", nil, 403, "Sheepdog does not answer at this address", "<code>sheepdog open</code>", "{\n  \"error\": \"host_not_allowed\"\n}\n"},
		{"a form on another website", "POST", "/api/utterance", here, local, map[string]string{"Origin": "https://evil.example"}, 403, "Another website sent this", openLink, "{\n  \"error\": \"origin_not_allowed\"\n}\n"},
	}
}

// A person who opens an address the daemon refuses gets the page for it, with
// everything inside: the refused address may refuse /static as well.
func TestErrorPageForAPageLoad(t *testing.T) {
	h := newSetupFixture(t, config.Default()).h.srv.handler()
	loads := []string{`src="/`, `src="http`, `href="/`, `href="http`, "url(/", `url("/`, "url(http", "@import", "<script"}
	for _, v := range errorVisits() {
		for _, hdr := range []map[string]string{{"Accept": browserAccept}, {"Accept": browserAccept, "Sec-Fetch-Mode": "navigate"}} {
			w := v.do(h, hdr)
			body := w.Body.String()
			if w.Code != v.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Errorf("%s: %d %s, want %d and a page", v.name, w.Code, w.Header().Get("Content-Type"), v.status)
				continue
			}
			if !strings.Contains(body, "<h1>"+v.title+"</h1>") || !strings.Contains(body, v.next) || !strings.HasSuffix(body, "</html>\n") {
				t.Errorf("%s: the page lacks %q or %q, or more follows it", v.name, v.title, v.next)
			}
			if _, word, _ := strings.Cut(body, `aria-label="sheepdog"`); !strings.Contains(word, "<path ") {
				t.Errorf("%s: the page lacks the drawn name beside the logo", v.name)
			}
			if len(body) > 40<<10 {
				t.Errorf("%s: the page is %d bytes; a phone may load it over a slow link", v.name, len(body))
			}
			inside := strings.Replace(body, openLink, "", 1) // where the person goes next
			for _, l := range loads {
				if strings.Contains(inside, l) {
					t.Errorf("%s: the page loads something: %s", v.name, l)
				}
			}
			if csp := w.Header().Get("Content-Security-Policy"); !strings.HasPrefix(csp, "default-src 'none'; img-src data:; style-src ") {
				t.Errorf("%s: Content-Security-Policy %q", v.name, csp)
			}
		}
	}
}

// The page passes on why the daemon could not do something, when the handler
// said it in words; it is text, never markup.
func TestErrorPageGivesTheHandlersReason(t *testing.T) {
	h, _ := newTermHarness(t, "0.9.1") // too old for the live terminal
	const again = "<p>Sheepdog could not finish this. Load the page again in a moment.</p>"
	fails := func(status int, body string) http.Handler {
		return pageErrors(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}
	for _, c := range []struct {
		name string
		h    http.Handler
		want string
	}{
		{"old herdr", h.srv.handler(), "<p>The live terminal needs herdr " + herdr.TerminalMinVersion + " or newer.</p>"},
		{"plain text", fails(500, "cannot read a<b>.json: gone!\nstack\n"), "<p>Cannot read a&lt;b&gt;.json: gone!</p>"},
		{"long", fails(500, strings.Repeat("é ", 9000)), "<p>É " + strings.Repeat("é ", 99) + "…</p>"},
		{"empty", fails(503, ""), again},
		{"a code", fails(500, `{"error":"not_ready"}`), again},
		{"JSON without a reason", fails(500, `{"state": "not ready"}`), again},
		{"markup", fails(502, "<p>bad gateway</p>"), again},
		{"not a 5xx", fails(404, "no such thing here"), "<p>The address may be mistyped, or what was here is gone.</p>"},
	} {
		w := errorVisit{method: "GET", path: "/term", remote: "127.0.0.1:5000", host: "127.0.0.1:7777"}.do(c.h, map[string]string{"Accept": browserAccept})
		if !strings.Contains(w.Body.String(), c.want) {
			_, got, _ := strings.Cut(w.Body.String(), "</h1>")
			t.Errorf("%s: %d, want %q in %q", c.name, w.Code, c.want, got)
		}
	}
}

// Setup behind an open Tailscale Funnel stays closed on the computer itself
// too, and the page says how to open it.
func TestErrorPageFunnel(t *testing.T) {
	f := newSetupFixture(t, config.Default())
	f.h.srv.deps.TailscaleFunnel = func(context.Context, int) (bool, error) { return true, nil }
	for _, path := range []string{"/setup", "/debug"} {
		v := errorVisit{method: "GET", path: path, remote: "127.0.0.1:5000", host: "127.0.0.1:7777"}
		w := v.do(f.h.srv.handler(), map[string]string{"Accept": browserAccept})
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "<code>tailscale funnel reset</code>") {
			t.Errorf("%s behind Funnel = %d without the command that closes it", path, w.Code)
		}
	}
}

// Programs keep the errors they had, to the byte: curl, the app, a page's own
// fetch and a WebSocket.
func TestErrorsForProgramsStayAsTheyWere(t *testing.T) {
	h := newSetupFixture(t, config.Default()).h.srv.handler()
	programs := map[string]map[string]string{
		"no Accept":   {},
		"curl":        {"Accept": "*/*"},
		"a JSON call": {"Accept": "application/json", "Sec-Fetch-Mode": "cors"},
		"a fetch":     {"Accept": browserAccept, "Sec-Fetch-Mode": "cors"},
		"a WebSocket": {"Accept": browserAccept, "Upgrade": "websocket"},
	}
	for _, v := range errorVisits() {
		for name, hdr := range programs {
			if w := v.do(h, hdr); w.Code != v.status || w.Body.String() != v.body || w.Header().Get("Content-Security-Policy") != "" {
				t.Errorf("%s, %s: %d %q, want %d %q", v.name, name, w.Code, w.Body, v.status, v.body)
			}
		}
	}
}

// Nothing from the request may reach the page as markup.
func TestErrorPageShowsNothingFromTheRequest(t *testing.T) {
	h := newSetupFixture(t, config.Default()).h.srv.handler()
	const evil = "<b>zzevil</b>"
	for _, v := range errorVisits() {
		v.host += evil
		if v.name == "no such page" {
			v.path += evil
		}
		w := v.do(h, map[string]string{"Accept": browserAccept, "Referer": evil, "User-Agent": evil})
		if strings.Contains(w.Body.String(), "zzevil") {
			t.Errorf("%s: the page repeats the request", v.name)
		}
	}
}

// What is no error passes through: a person may open the event stream.
func TestErrorPageLeavesAStreamAlone(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	srv := httptest.NewServer(h.srv.handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events?n=1", nil)
	r.Header.Set("Accept", browserAccept)
	h.log.Log("cli", "cli.note", "", nil)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if resp.StatusCode != http.StatusOK || err != nil || strings.Contains(line, "<") {
		t.Fatalf("/events in a browser: %d %q %v", resp.StatusCode, line, err)
	}
}
