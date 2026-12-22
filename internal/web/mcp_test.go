package web

import (
	"cmp"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// /mcp proves nobody's identity, so it must answer a program on this computer and nobody
// else: not the network, a rebound host name, a web page in the browser, or a proxy.
func TestMCPAnswersOnlyThisComputer(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	reached := false
	h.srv.deps.MCP = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
	for _, c := range []struct {
		name, method, remote, host, header, value string
		want                                      int
	}{
		{name: "a program here", want: 200},
		{name: "a program here, by name", host: "localhost:7777", want: 200},
		{name: "the network", remote: "192.168.1.50:5000", want: 403},
		{name: "a rebound host name", host: "evil.example:7777", want: 403},
		{name: "a web page", header: "Origin", value: "https://evil.example", want: 403},
		{name: "a page on another local port", header: "Origin", value: "http://127.0.0.1:3000", want: 403},
		{name: "a proxy", header: "X-Forwarded-For", value: "203.0.113.9", want: 403},
		{name: "a form post", header: "Content-Type", value: "text/plain", want: 403},
		{name: "a GET", method: "GET", want: 405},
	} {
		reached = false
		r := httptest.NewRequest(cmp.Or(c.method, "POST"), "/mcp", strings.NewReader("{}"))
		r.RemoteAddr, r.Host = cmp.Or(c.remote, "127.0.0.1:5000"), cmp.Or(c.host, "127.0.0.1:7777")
		r.TLS = &tls.ConnectionState{} // the network gets in only over TLS
		r.Header.Set("Content-Type", "application/json")
		if c.header != "" {
			r.Header.Set(c.header, c.value)
		}
		w := httptest.NewRecorder()
		h.srv.Handler().ServeHTTP(w, r)
		if w.Code != c.want || reached != (c.want == 200) {
			t.Errorf("%s: status %d, reached %v, want %d: %s", c.name, w.Code, reached, c.want, w.Body)
		}
	}
}
