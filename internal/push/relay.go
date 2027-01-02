package push

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// DefaultBundleID is the App Store build's bundle id: the bundle_id the
// relay path registers device tokens under when [push.apns] names no
// topic.
const DefaultBundleID = "com.github.kccarlos.herdr-sheepdog-ios"

// relayPlaceholder marks the DefaultRelayURL constant before the shared
// relay's first deploy fills it in.
const relayPlaceholder = ".REPLACE."

// errAddress names no part of the address: the reason Go gives can quote a password.
var errAddress = errors.New("push.relay.url is not a valid address")

// relayClient speaks the relay's API (relay/README.md).
type relayClient struct {
	base   string // no trailing slash
	client *http.Client
	second *secondAddress // nil for a person's own relay
}

// secondAddress remembers that the shared relay is reached at its fallback address for now.
type secondAddress struct {
	now   func() time.Time
	mu    sync.Mutex
	until time.Time
}

// secondAddressFor is how long the fallback stays the first choice, so that not
// every notification waits for the default address to fail.
const secondAddressFor = time.Hour

func newRelayClient(base string, client *http.Client, now func() time.Time) relayClient {
	c := relayClient{base: strings.TrimRight(base, "/"), client: client}
	if c.base == config.DefaultRelayURL {
		c.second = &secondAddress{now: now}
	}
	return c
}

// order is the shared relay's addresses, the one to try first in front.
func (s *secondAddress) order() [2]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Before(s.until) {
		return [2]string{config.SharedRelayFallbackURL, config.DefaultRelayURL}
	}
	return [2]string{config.DefaultRelayURL, config.SharedRelayFallbackURL}
}

// prefer puts address in front from now on.
func (s *secondAddress) prefer(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.until = time.Time{}
	if address == config.SharedRelayFallbackURL {
		s.until = s.now().Add(secondAddressFor)
	}
}

// relayAnswer is a relay's JSON answer: a relay token, its health, or an
// error and APNs' reason.
type relayAnswer struct {
	RelayToken string `json:"relay_token"`
	OK         bool   `json:"ok"`
	Version    string `json:"version"`
	Error      string `json:"error"`
	Reason     string `json:"reason"`
	Status     int    `json:"status"`
}

// fromRelay reports whether a relay wrote the answer, not a filter or a proxy.
func (a relayAnswer) fromRelay() bool {
	return a.OK || a.Version != "" || a.Error != "" || a.RelayToken != ""
}

// relayError is a relay answer other than 200.
type relayError struct {
	status int
	reason string // APNs' reason, else the relay's error
}

func (e *relayError) Error() string {
	return fmt.Sprintf("relay: HTTP %d: %s", e.status, e.reason)
}

// call makes one request and returns the answer, its HTTP status and the address
// that gave it. The shared relay has two addresses: when no relay answers at
// one, the request goes to the other. A request that may have reached the relay
// is not made again (two notifications for one event), unless repeatable; only
// the next one goes to the other address.
func (c relayClient) call(ctx context.Context, method, path string, body []byte, repeatable bool) (relayAnswer, int, string, error) {
	if c.second == nil {
		a, status, _, err := c.try(ctx, method, c.base+path, body)
		return a, status, c.base, err
	}
	var first error
	order := c.second.order()
	for i, base := range order {
		a, status, maybeTaken, err := c.try(ctx, method, base+path, body)
		if err == nil && a.fromRelay() {
			if i > 0 {
				c.second.prefer(base)
			}
			return a, status, base, nil
		}
		if err == nil {
			err = fmt.Errorf("%s: HTTP %d, not a sheepdog relay", base, status)
		}
		if first == nil {
			first = err
		}
		if maybeTaken && !repeatable {
			if i == 0 && ctx.Err() == nil {
				c.second.prefer(order[1])
			}
			return a, status, base, err
		}
	}
	return relayAnswer{}, 0, c.base, first
}

// try makes one request to one address. maybeTaken: the request went out and
// what came back does not say that the relay never had it (no whole answer, or
// a 5xx, which a proxy also gives for an answer it lost).
func (c relayClient) try(ctx context.Context, method, address string, body []byte) (a relayAnswer, status int, maybeTaken bool, err error) {
	var sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { sent.Store(true) }})
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return a, 0, false, errAddress
	}
	req.Header.Set("content-type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return a, 0, sent.Load(), errors.New(config.HideLogin(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	rb, rerr := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(rb, &a)
	return a, resp.StatusCode, rerr != nil || resp.StatusCode >= 500, nil
}

// do posts body to path and decodes the answer; a relay's non-200 answer is a
// *relayError.
func (c relayClient) do(ctx context.Context, path string, body any) (relayAnswer, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return relayAnswer{}, err
	}
	a, status, _, err := c.call(ctx, http.MethodPost, path, b, path == "/v1/register")
	if err != nil {
		return a, fmt.Errorf("relay: %w", err)
	}
	if status != http.StatusOK {
		reason := a.Reason
		if reason == "" {
			reason = a.Error
		}
		if a.Status != 0 {
			reason = fmt.Sprintf("%s (APNs %d)", reason, a.Status)
		}
		return a, &relayError{status: status, reason: reason}
	}
	return a, nil
}

// register trades a device token for a relay token.
func (c relayClient) register(ctx context.Context, token, environment, bundleID string) (string, error) {
	a, err := c.do(ctx, "/v1/register", map[string]string{"device_token": token, "environment": environment, "bundle_id": bundleID})
	if err != nil {
		return "", err
	}
	if _, err := checkRelayToken(a.RelayToken); err != nil {
		return "", errors.New("relay: register answered no relay_token")
	}
	return a.RelayToken, nil
}

// relaySend is POST /v1/send's body.
type relaySend struct {
	RelayToken string           `json:"relay_token"`
	Payload    relaySendPayload `json:"payload"`
	Priority   int              `json:"priority"`
}

type relaySendPayload struct {
	Ciphertext string `json:"ciphertext"`
	Nonce      string `json:"nonce"`
	Kind       string `json:"kind,omitempty"`
	CollapseID string `json:"collapse_id,omitempty"`
}

// send posts one sealed notification.
func (c relayClient) send(ctx context.Context, relayToken string, ciphertext, nonce []byte, n Notification) error {
	kind := n.Kind
	if kind == KindApproval && len(n.Options) == 0 {
		kind = KindBlocked
	}
	_, err := c.do(ctx, "/v1/send", relaySend{
		RelayToken: relayToken,
		Payload: relaySendPayload{
			Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
			Nonce:      base64.StdEncoding.EncodeToString(nonce),
			Kind:       relayKind(kind),
			CollapseID: n.CollapseID(),
		},
		Priority: 10,
	})
	return err
}

// relayKind is the kind the relay sees (it picks the category and
// interruption level from it): a short lowercase word, else none.
func relayKind(k string) string {
	if k == "" || len(k) > 32 {
		return ""
	}
	for _, c := range k {
		if (c < 'a' || c > 'z') && c != '_' {
			return ""
		}
	}
	return k
}

// Health asks a relay's GET /v1/health (sheepdog doctor): its version and the
// address that answered, or why it is not well.
func Health(ctx context.Context, client *http.Client, base string) (version, address string, err error) {
	if strings.Contains(base, relayPlaceholder) {
		return "", base, errors.New("the shared relay is not deployed yet (push.relay.url is a placeholder)")
	}
	a, status, address, err := newRelayClient(base, client, time.Now).call(ctx, http.MethodGet, "/v1/health", nil, true)
	switch {
	case err != nil:
		return "", address, err
	case status != http.StatusOK || !a.fromRelay():
		return "", address, fmt.Errorf("HTTP %d, not a sheepdog relay", status)
	case !a.OK:
		return a.Version, address, errors.New("the relay answers but is missing its Apple key or secret")
	}
	return a.Version, address, nil
}

// sendRelay seals n with each device's content key and posts it through
// the relay. A device the app registered with only its device token gets
// a relay token from the relay first; a relay token the relay no longer
// accepts (401: another relay, or a rotated secret) is renewed once from
// the device token. A gone device (410) is removed, as on the direct path.
func (s *Sender) sendRelay(ctx context.Context, n Notification, devs []Device) {
	plain, err := n.SealedPayload()
	if err != nil {
		s.log.Log(logSource, "push.failed", n.PaneID, map[string]any{"mode": ModeRelay, "reason": err.Error(), "kind": n.Kind})
		return
	}
	for _, d := range devs {
		p := map[string]any{"mode": ModeRelay, "kind": n.Kind, "token_tail": d.tail(), "environment": d.Environment, "collapse_id": n.CollapseID()}
		if n.EventID != "" {
			p["event_id"] = n.EventID
		}
		if n.PendingID != "" {
			p["pending_id"] = n.PendingID
		}
		err := s.relayTo(ctx, &d, plain, func(ctx context.Context, relayToken string, ciphertext, nonce []byte) error {
			return s.relay.send(ctx, relayToken, ciphertext, nonce, n)
		})
		var re *relayError
		switch {
		case err == nil:
			s.log.Log(logSource, "push.sent", n.PaneID, p)
			s.got(d, n)
		case errors.As(err, &re):
			p["status"], p["reason"] = re.status, re.reason
			s.log.Log(logSource, "push.failed", n.PaneID, p)
			if re.status == http.StatusGone || (re.status == http.StatusUnauthorized && d.Token == "") {
				s.drop(d, re.reason, re.status)
			}
		default:
			p["reason"] = err.Error()
			s.log.Log(logSource, "push.failed", n.PaneID, p)
		}
	}
}

// relayTo seals plain for one device and hands it to send, getting or renewing
// the device's relay token as needed. d is updated with what was stored.
func (s *Sender) relayTo(ctx context.Context, d *Device, plain []byte, send func(ctx context.Context, relayToken string, ciphertext, nonce []byte) error) error {
	if d.ContentKey == "" {
		// A device registered before end-to-end keys: give it one now;
		// the app learns it at its next registration (every launch).
		k, err := NewContentKey()
		if err != nil {
			return err
		}
		if err := s.devs.update(d.id(), func(x *Device) {
			if x.ContentKey == "" {
				x.ContentKey = k
			}
			k = x.ContentKey
		}); err != nil {
			return err
		}
		d.ContentKey = k
	}
	renewed := false
	if d.RelayToken == "" {
		if err := s.renewRelayToken(ctx, d); err != nil {
			return err
		}
		renewed = true
	}
	ct, nonce, err := Seal(d.ContentKey, plain)
	if err != nil {
		return err
	}
	err = send(ctx, d.RelayToken, ct, nonce)
	var re *relayError
	if errors.As(err, &re) && re.status == http.StatusUnauthorized && d.Token != "" && !renewed {
		if rerr := s.renewRelayToken(ctx, d); rerr != nil {
			return rerr
		}
		err = send(ctx, d.RelayToken, ct, nonce)
	}
	return err
}

// renewRelayToken asks the relay for a relay token for d's device token
// and stores it.
func (s *Sender) renewRelayToken(ctx context.Context, d *Device) error {
	if d.Token == "" {
		return errors.New("no device token to register with the relay")
	}
	rt, err := s.relay.register(ctx, d.Token, d.Environment, s.cfg.BundleID)
	if err != nil {
		return err
	}
	if err := s.devs.update(d.id(), func(x *Device) { x.RelayToken = rt }); err != nil {
		return err
	}
	d.RelayToken = rt
	return nil
}
