package push

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// relayNet leads each relay host to a local server and counts the requests to it.
type relayNet struct {
	*http.Transport
	mu     sync.Mutex
	dial   map[string]func() (net.Conn, error)
	asked  map[string]int
	cancel context.CancelFunc // gives up the newest request
}

const (
	domainHost   = "push.sheepdog.top"
	fallbackHost = "sheepdog-relay.kccarlos-an.workers.dev"
)

func newRelayNet(t *testing.T) *relayNet {
	t.Helper()
	n := &relayNet{dial: map[string]func() (net.Conn, error){}, asked: map[string]int{}}
	n.Transport = &http.Transport{
		// httptest's certificate is for example.com.
		TLSClientConfig:   &tls.Config{RootCAs: x509.NewCertPool(), ServerName: "example.com"},
		ForceAttemptHTTP2: true,
		DialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			n.mu.Lock()
			d := n.dial[host]
			n.mu.Unlock()
			if d == nil {
				return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
			}
			return d()
		},
	}
	t.Cleanup(n.CloseIdleConnections)
	return n
}

func (n *relayNet) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(r.Context())
	context.AfterFunc(r.Context(), cancel)
	n.mu.Lock()
	n.asked[r.URL.Hostname()]++
	n.cancel = cancel
	n.mu.Unlock()
	return n.Transport.RoundTrip(r.WithContext(ctx))
}

func (n *relayNet) giveUp() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.cancel()
}

// lead makes host a TLS server with handler h; a nil h: the name does not resolve.
func (n *relayNet) lead(t *testing.T, host string, http2 bool, h http.Handler) {
	t.Helper()
	n.CloseIdleConnections()
	n.mu.Lock()
	defer n.mu.Unlock()
	if h == nil {
		delete(n.dial, host)
		return
	}
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = http2
	srv.StartTLS()
	t.Cleanup(srv.Close)
	n.TLSClientConfig.RootCAs.AddCert(srv.Certificate())
	n.dial[host] = func() (net.Conn, error) { return net.Dial("tcp", srv.Listener.Addr().String()) }
}

// want checks how many requests each address got since the last call.
func (n *relayNet) want(t *testing.T, what string, domain, fallback int) {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.asked[domainHost] != domain || n.asked[fallbackHost] != fallback {
		t.Errorf("%s: the domain got %d requests and workers.dev %d, want %d and %d", what, n.asked[domainHost], n.asked[fallbackHost], domain, fallback)
	}
	n.asked = map[string]int{}
}

func says(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

const blockPage = "<html>This site is blocked: newly registered domain</html>"

// Where the default address is blocked, notifications go through workers.dev, at
// once from the second on, and the domain gets another chance later.
func TestSharedRelayFallsBack(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	plain := httptest.NewServer(says(200, blockPage)) // no TLS at all
	defer plain.Close()
	toAddr := func(addr string) func(*relayNet) {
		return func(n *relayNet) { n.dial[domainHost] = func() (net.Conn, error) { return net.Dial("tcp", addr) } }
	}
	page := func(h http.Handler) func(*relayNet) { return func(n *relayNet) { n.lead(t, domainHost, false, h) } }
	for name, block := range map[string]func(*relayNet){
		"DNS":            func(*relayNet) {},
		"refused":        toAddr(closed.Addr().String()),
		"TLS":            toAddr(plain.Listener.Addr().String()),
		"block page 200": page(says(200, blockPage)),
		"block page 403": page(says(403, blockPage)),
		"redirect":       page(http.RedirectHandler("https://filter.example/blocked", http.StatusFound)),
	} {
		t.Run(name, func(t *testing.T) {
			n := newRelayNet(t)
			block(n)
			old := newFakeRelay(t)
			n.lead(t, fallbackHost, true, old.srv.Config.Handler)
			clock := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
			log := &recLog{}
			s, err := New(Config{Mode: ModeRelay, RelayURL: config.DefaultRelayURL, Client: &http.Client{Transport: n}, Now: func() time.Time { return clock }}, log)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Register(tokA, EnvProduction, ""); err != nil {
				t.Fatal(err)
			}
			notify := func(id string) {
				a := approval()
				a.EventID, a.PendingID = id, id
				s.Notify(a)
				s.Wait()
			}
			notify("one")
			n.want(t, "the first notification", 1, 2) // register on both, send on the one that works
			notify("two")
			n.want(t, "the second", 0, 1)
			clock = clock.Add(secondAddressFor)
			notify("three")
			n.want(t, "an hour later", 1, 1)
			if len(old.sends) != 3 || len(log.of("push.sent")) != 3 || len(log.of("push.failed")) != 0 {
				t.Errorf("%d sends for 3 notifications; failed: %v", len(old.sends), log.of("push.failed"))
			}
		})
	}
}

// What the relay itself answers stands: the other address is the same relay.
func TestRelayAnswerIsNoReasonToFallBack(t *testing.T) {
	for _, status := range []int{400, 401, 404, 410, 429, 500, 502, 503} {
		n := newRelayNet(t)
		n.lead(t, domainHost, true, says(status, `{"error":"no"}`))
		n.lead(t, fallbackHost, true, says(200, `{"ok":true}`))
		c := newRelayClient(config.DefaultRelayURL, &http.Client{Transport: n}, time.Now)
		for _, path := range []string{"/v1/register", "/v1/send", "/v1/activity"} {
			if _, err := c.do(t.Context(), path, nil); err == nil || err.Error() != fmt.Sprintf("relay: HTTP %d: no", status) {
				t.Errorf("%d on %s: %v", status, path, err)
			}
		}
		n.want(t, http.StatusText(status), 3, 0)
	}
}

// A request that may have arrived is not made again, or the phone could show one
// event twice. Only the next one takes the other address.
func TestSharedRelayNeverSendsTwice(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		for name, lose := range map[string]func(*relayNet, http.ResponseWriter, *http.Request){
			"timeout": func(n *relayNet, _ http.ResponseWriter, r *http.Request) {
				n.giveUp()
				<-r.Context().Done()
				// A plain return is an empty 200, which can still reach the client while it hangs up.
				panic(http.ErrAbortHandler)
			},
			"connection lost": func(*relayNet, http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
			"half an answer": func(_ *relayNet, w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "11")
				_, _ = io.WriteString(w, `{"ok"`)
				_ = http.NewResponseController(w).Flush()
				panic(http.ErrAbortHandler)
			},
			"a proxy's 504": func(_ *relayNet, w http.ResponseWriter, r *http.Request) { says(504, "<html>timeout</html>")(w, r) },
		} {
			for _, path := range []string{"/v1/send", "/v1/activity"} {
				n := newRelayNet(t)
				n.lead(t, domainHost, http2, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					lose(n, w, r)
				}))
				n.lead(t, fallbackHost, http2, says(200, `{"ok":true,"relay_token":"`+relayTokPrefix+`"}`))
				c := newRelayClient(config.DefaultRelayURL, &http.Client{Transport: n}, time.Now)
				what := name + " on " + path
				if _, err := c.do(t.Context(), path, nil); err == nil {
					t.Errorf("%s: passed as sent", what)
				}
				n.want(t, what, 1, 0)
				if _, err := c.do(t.Context(), path, nil); err != nil {
					t.Errorf("%s, the next one: %v", what, err)
				}
				n.want(t, what+", the next one", 0, 1)
				// Registering shows nothing on a phone, so it is tried at both.
				c = newRelayClient(config.DefaultRelayURL, &http.Client{Transport: n}, time.Now)
				if _, err := c.register(t.Context(), tokA, EnvProduction, DefaultBundleID); err != nil {
					t.Errorf("%s, register: %v", name, err)
				}
				n.want(t, name+", register", 1, 1)
			}
		}
	}
}

// A network that blocks workers.dev is not left on it after the domain failed once.
func TestSharedRelayGoesBackToTheDomain(t *testing.T) {
	n := newRelayNet(t)
	good := says(200, `{"ok":true}`)
	n.lead(t, fallbackHost, false, good)
	c := newRelayClient(config.DefaultRelayURL, &http.Client{Transport: n}, time.Now)
	send := func(what string, domain, fallback int) {
		t.Helper()
		if _, err := c.do(t.Context(), "/v1/send", nil); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		n.want(t, what, domain, fallback)
	}
	send("the domain is blocked", 1, 1)
	n.lead(t, domainHost, false, good)
	n.lead(t, fallbackHost, false, nil)
	send("workers.dev is blocked", 1, 1)
	send("the next one", 1, 0)
	n.lead(t, domainHost, false, nil)
	if _, err := c.do(t.Context(), "/v1/send", nil); err == nil || !strings.Contains(err.Error(), domainHost) {
		t.Errorf("no network: %v", err)
	}
	n.want(t, "no network", 1, 1)
}

// A person's own relay gets every request or none: the shared one is never asked.
func TestOwnRelayNeverFallsBack(t *testing.T) {
	n := newRelayNet(t)
	n.lead(t, fallbackHost, true, says(200, `{"ok":true}`))
	n.lead(t, domainHost, true, says(200, `{"ok":true}`))
	n.lead(t, "blocked.example", true, says(403, blockPage))
	for _, own := range []string{"https://relay.example", "https://blocked.example", "https://relay.push.sheepdog.top", config.DefaultRelayURL + "/mine"} {
		c := newRelayClient(own, &http.Client{Transport: n}, time.Now)
		if _, err := c.do(t.Context(), "/v1/send", nil); err == nil && !strings.HasSuffix(own, "/mine") {
			t.Errorf("%s: sent", own)
		}
		if n.asked[fallbackHost] != 0 || n.asked[domainHost] != 0 && !strings.HasSuffix(own, "/mine") {
			t.Errorf("%s: went to the shared relay", own)
		}
	}
}

// Doctor's check takes the same way, and names the address that answered.
func TestHealthOfTheSharedRelay(t *testing.T) {
	n := newRelayNet(t)
	client := &http.Client{Transport: n}
	n.lead(t, fallbackHost, true, says(200, `{"ok":true,"version":"1.2.0"}`))
	if v, at, err := Health(t.Context(), client, config.DefaultRelayURL+"/"); v != "1.2.0" || at != config.SharedRelayFallbackURL || err != nil {
		t.Errorf("the domain is blocked: %q at %s, %v", v, at, err)
	}
	n.want(t, "the domain is blocked", 1, 1)
	n.lead(t, domainHost, true, says(200, `{"ok":false,"version":"1.2.0"}`))
	if _, at, err := Health(t.Context(), client, config.DefaultRelayURL); at != config.DefaultRelayURL || err == nil {
		t.Errorf("a relay without its key: at %s, %v", at, err)
	}
	n.want(t, "a relay without its key", 1, 0)
}
