package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

// EnrollCodeLifetime is how long a pairing code works (once).
// BrowserCodeLifetime is the shorter lifetime of a browser-only short code.
const (
	EnrollCodeLifetime  = 10 * time.Minute
	BrowserCodeLifetime = 5 * time.Minute
	browserCodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
)

// enrollCodes is the one current pairing code and the recent ones that
// no longer work, so a refusal can say why. Showing a new code
// invalidates the previous one.
type enrollCodes struct {
	mu      sync.Mutex
	cur     string
	expires time.Time
	old     map[string]string // code -> code_used | code_expired
	order   []string
	paired  atomic.Pointer[PairedBy]
}

// PairedBy is the code used last (code_id of GET /api/pair) and the device
// that used it: new, or one that scanned again.
type PairedBy struct {
	Code   string `json:"code_id"`
	Device string `json:"device_id"`
	Name   string `json:"name"`
}

// codeID names a code without being one.
func codeID(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:8])
}

// current returns the valid code, making a new one when there is none or
// fresh is set.
func (e *enrollCodes) current(now time.Time, fresh bool) (string, time.Time, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != "" && !fresh && now.Before(e.expires) {
		return e.cur, e.expires, false, nil
	}
	if e.cur != "" {
		e.retireLocked(e.cur, "code_expired")
	}
	code, err := randomID(16)
	if err != nil {
		return "", time.Time{}, false, err
	}
	e.cur, e.expires = code, now.Add(EnrollCodeLifetime)
	return e.cur, e.expires, true, nil
}

func (e *enrollCodes) retireLocked(code, reason string) {
	if e.old == nil {
		e.old = map[string]string{}
	}
	e.old[code] = reason
	e.order = append(e.order, code)
	if len(e.order) > 32 {
		delete(e.old, e.order[0])
		e.order = e.order[1:]
	}
	if e.cur == code {
		e.cur = ""
	}
}

// expire retires the active code as code_expired, if any.
func (e *enrollCodes) expire() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != "" {
		e.retireLocked(e.cur, "code_expired")
	}
}

// issueShort mints a single-use 5-minute XXXX-XXXX code, retiring any active code.
func (e *enrollCodes) issueShort(now time.Time) (string, time.Time, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != "" {
		e.retireLocked(e.cur, "code_expired")
	}
	var buf [8]byte
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(browserCodeAlphabet))))
		if err != nil {
			return "", time.Time{}, err
		}
		buf[i] = browserCodeAlphabet[n.Int64()]
	}
	e.cur, e.expires = string(buf[:]), now.Add(BrowserCodeLifetime)
	return e.cur[:4] + "-" + e.cur[4:], e.expires, nil
}

// localCodeFile is in the data directory, which only this user can write. The
// daemon hands out no code over HTTP without a device session, so that neither
// a web page, another local user nor an agent's single request gets one.
const localCodeFile = "browser-code"

// NewLocalBrowserCode makes the code `sheepdog pair` shows for a browser on
// this computer, with phone access on or off: like issueShort's, once and for
// BrowserCodeLifetime.
func NewLocalBrowserCode(dataDir string, now time.Time) (string, error) {
	code, exp, err := new(enrollCodes).issueShort(now)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dataDir, localCodeFile)
	_ = os.Remove(path) // an older one, whatever its mode
	return code, os.WriteFile(path, []byte(normalizeShortCode(code)+" "+strconv.FormatInt(exp.Unix(), 10)), 0o600)
}

// burnLocalCode uses the code of NewLocalBrowserCode; removing its file is
// what makes it work once.
func (s *Server) burnLocalCode(code string, now time.Time) bool {
	path := filepath.Join(s.deps.DataDir, localCodeFile)
	b, err := os.ReadFile(path)
	want, until, _ := strings.Cut(string(b), " ")
	if s.deps.DataDir == "" || err != nil || want == "" || subtle.ConstantTimeCompare([]byte(code), []byte(want)) != 1 {
		return false
	}
	exp, _ := strconv.ParseInt(until, 10, 64)
	return os.Remove(path) == nil && now.Unix() <= exp
}

func normalizeShortCode(s string) string {
	return strings.NewReplacer(" ", "", "\t", "", "-", "").Replace(strings.ToUpper(s))
}

func isBrowserShortCode(code string) bool {
	norm := normalizeShortCode(code)
	return len(norm) == 8 && strings.IndexFunc(norm, func(r rune) bool { return (r < '0' || r > '9') && (r < 'A' || r > 'Z') }) < 0
}

// burn uses code once: "" when it worked, else code_used or code_expired.
func (e *enrollCodes) burn(code string, now time.Time) string {
	reason, _ := e.tryBurn(code, now)
	return reason
}

func (e *enrollCodes) tryBurn(code string, now time.Time) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if code == "" {
		return "code_used", false
	}
	if e.cur != "" && subtle.ConstantTimeCompare([]byte(code), []byte(e.cur)) == 1 {
		if now.After(e.expires) {
			e.retireLocked(code, "code_expired")
			return "code_expired", true
		}
		e.retireLocked(code, "code_used")
		return "", true
	}
	if r, ok := e.old[code]; ok {
		return r, true
	}
	return "code_used", false
}

// PairResponse is GET /api/pair (loopback only): the one-time pairing
// link, when it stops working, the addresses it lists, or why there is
// none.
type PairResponse struct {
	Link      string         `json:"link,omitempty"`
	CodeID    string         `json:"code_id,omitempty"` // see PairedBy
	Expires   *time.Time     `json:"expires,omitempty"`
	Addresses []pair.Address `json:"addresses"`
	// Opens is the host:port a camera opens in the browser, Trusted that it
	// does so without a certificate warning, and Via what ?via= can be
	// here, the one to use without a choice first.
	Opens   string   `json:"opens,omitempty"`
	Trusted bool     `json:"trusted,omitempty"`
	Via     []string `json:"via,omitempty"`
	Error   string   `json:"error,omitempty"`
	// PhoneAccessOff: the daemon listens on loopback only; POST
	// /api/setup/phone turns phone access on (the herdr-app panel offers it).
	PhoneAccessOff bool `json:"phone_access_off,omitempty"`
}

// pairSysAddrs lists the machine's addresses (tests replace it).
var pairSysAddrs = pair.SystemAddrs

// pairAddresses are the addresses a pairing code lists for a server
// listening on addr: the machine's own, then web.advertise.
func (s *Server) pairAddresses(addr string) ([]pair.Address, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	p, _ := strconv.Atoi(port)
	sys, err := pairSysAddrs()
	if err != nil {
		return nil, err
	}
	addrs, err := pair.Addresses(host, p, sys)
	extra := pair.Advertised(s.deps.Advertise)
	if err != nil && len(extra) == 0 {
		return nil, err
	}
	return pair.Merge(addrs, extra), nil
}

// pairing is the pairing response; fresh makes a new code. via (lan or
// tailscale) picks the address a browser opens; it changes neither the code
// nor the addresses the app reads.
func (s *Server) pairing(fresh bool, via string) PairResponse {
	resp := PairResponse{Addresses: []pair.Address{}}
	addrs, err := s.pairAddresses(s.Addr())
	if err != nil {
		resp.Error, resp.PhoneAccessOff = err.Error(), errors.Is(err, pair.ErrLoopback)
		return resp
	}
	resp.Addresses = addrs
	// The first way is the one used without a choice: the Wi-Fi, since with iOS's
	// Connectivity Assist on Safari shows a blank page, not the certificate warning, for our
	// own certificate at a Tailscale address; or Tailscale, once it has a real certificate.
	name, ways := s.tailscaleHost(port(s.Addr())), []string{pair.KindLAN, pair.KindTailscale}
	if name != "" {
		slices.Reverse(ways)
	}
	for _, v := range ways {
		if pair.Front(addrs, v) != "" {
			resp.Via = append(resp.Via, v)
		}
	}
	if via == "" && len(resp.Via) > 0 {
		via = resp.Via[0]
	}
	front := pair.Front(addrs, via)
	if via != "" && front == "" {
		resp.Error = "this computer has no such address: join the Wi-Fi, or start Tailscale, then try again"
		return resp
	}
	if name != "" && via != pair.KindLAN {
		front, resp.Trusted = name, true
	}
	if front == "" {
		front = pair.HostPort(addrs[0].URL)
	}
	if s.deps.Computer.ID == "" {
		resp.Error = errNoComputerID.Error()
		return resp
	}
	code, exp, made, err := s.enroll.current(s.deps.Now(), fresh)
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	if made {
		s.log.Log(logSource, "web.pair.code", "", map[string]any{"expires": exp.UTC()})
	}
	resp.Link = pair.Link(pair.LinkInfo{
		DaemonID: s.deps.Computer.ID, Name: s.deps.Computer.Name, Pin: s.deps.TLS.Pin(),
		Code: code, Addresses: addrs, Host: front,
	})
	resp.Opens, resp.CodeID = front, codeID(code)
	e := exp.UTC()
	resp.Expires = &e
	return resp
}

// freshCodeAsked reports whether r asks for a new pairing code (?new=1).
// Retiring the code the user is about to scan is a change made by a GET,
// which the cross-origin guard lets through, so a request the browser says
// another site or port made (Sec-Fetch-Site neither same-origin nor none)
// gets the current code instead. A client that sends no such header (the
// CLI, the panel, curl) is not a browser page and may ask.
func freshCodeAsked(r *http.Request) bool {
	if r.URL.Query().Get("new") != "1" {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	return false
}

// pairingFor is the pairing response r asks for (?new=1, ?via=), or a 400.
func (s *Server) pairingFor(w http.ResponseWriter, r *http.Request) (PairResponse, bool) {
	via := r.URL.Query().Get("via")
	if via != "" && via != pair.KindLAN && via != pair.KindTailscale {
		writeError(w, http.StatusBadRequest, "via must be lan or tailscale")
		return PairResponse{}, false
	}
	return s.pairing(freshCodeAsked(r), via), true
}

// handlePair answers the current pairing code (?new=1 makes a new one).
func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.pairingFor(w, r); ok {
		writeJSON(w, http.StatusOK, p)
	}
}

// pairQRLink returns the current pairing link for a QR renderer, or
// writes the same conflict /api/pair would answer when there is none.
func (s *Server) pairQRLink(w http.ResponseWriter, r *http.Request) (string, bool) {
	p, ok := s.pairingFor(w, r)
	if !ok {
		return "", false
	}
	if p.Link == "" {
		writeError(w, http.StatusConflict, p.Error)
		return "", false
	}
	return p.Link, true
}

// handlePairQR serves the current pairing code as SVG. It holds a
// one-time enroll code: the route is loopback only, and nothing logs the
// body.
func (s *Server) handlePairQR(w http.ResponseWriter, r *http.Request) {
	link, ok := s.pairQRLink(w, r)
	if !ok {
		return
	}
	svg, err := pair.SVG(link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(svg))
}

// handlePairQRJSON serves the current pairing code as a module matrix.
// Like the SVG, it holds a one-time enroll code, is loopback only, and
// logs neither the link nor the body.
func (s *Server) handlePairQRJSON(w http.ResponseWriter, r *http.Request) {
	link, ok := s.pairQRLink(w, r)
	if !ok {
		return
	}
	matrix, err := pair.RenderMatrix(link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, matrix)
}

// EnrollRequest is POST /api/devices/enroll.
type EnrollRequest struct {
	Code      string `json:"code"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Hardware  bool   `json:"hardware"`
}

// EnrollResponse is its answer.
type EnrollResponse struct {
	DeviceID string `json:"device_id"`
	DaemonID string `json:"daemon_id"`
	Name     string `json:"name"`
}

// handleBrowserCode is POST /api/pair/browser-code: issues a short, single-use,
// 5-minute browser-only enrolment code to a paired device session.
func (s *Server) handleBrowserCode(w http.ResponseWriter, r *http.Request) {
	dev := deviceOf(r)
	if dev == "" || dev == localDevice {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "device_session_required", "reason": "device_session_required"})
		return
	}
	code, exp, err := s.browserEnroll.issueShort(s.deps.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Log(logSource, "web.pair.browser_code", "", map[string]any{"device_id": dev, "expires": exp.UTC()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expires": exp.UTC(), "expires_in": int(BrowserCodeLifetime / time.Second)})
}

func (s *Server) burnEnrollCode(kind, code string, allowShort bool, now time.Time) string {
	if allowShort && kind == DeviceBrowser {
		if s.burnLocalCode(normalizeShortCode(code), now) {
			return ""
		}
		if reason, known := s.browserEnroll.tryBurn(normalizeShortCode(code), now); known {
			return reason
		}
	}
	return s.enroll.burn(code, now)
}

// handleEnroll records a device's public key in exchange for the one-time
// pairing code (public: the code is the credential).
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	remote := s.isRateLimitedCaller(r)
	src := "loopback"
	if remote {
		src = s.rateLimitSource(r)
	}
	now := s.deps.Now()
	if wait := s.limits.blockedFor("enroll", src, now); wait > 0 {
		writeRateLimited(w, wait)
		return
	}
	var req EnrollRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	switch req.Kind {
	case DeviceIOS, DeviceIPadOS, DeviceMacOS, DeviceBrowser:
	default:
		writeError(w, http.StatusBadRequest, "kind must be ios, ipados, macos or browser")
		return
	}
	_, pub, err := parseDeviceKey(req.PublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "public_key: "+err.Error())
		return
	}
	if req.Kind == DeviceMacOS {
		if remote || !isLoopbackHost(r.Host) {
			s.log.Log(logSource, "web.pair.code_refused", "", map[string]any{"reason": "loopback_only", "remote": r.RemoteAddr})
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Mac enrolment is only allowed on this computer.", "reason": "loopback_only"})
			return
		}
		if strings.TrimSpace(req.Code) != "" {
			writeError(w, http.StatusBadRequest, "macos enrolment does not take a code")
			return
		}
		// A removed Mac stays removed: Sheepdog.app asks "Pair it again?"
		// and makes a new key (dev/design/0018-herdr-app.md section 5).
		if s.devices.removedKey(pub) {
			s.log.Log(logSource, "web.pair.code_refused", "", map[string]any{"reason": "device_revoked", "remote": r.RemoteAddr})
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "This Mac was removed from sheepdog. Update Sheepdog.app and choose Pair it again.", "reason": "device_revoked"})
			return
		}
	} else {
		if remote && req.Kind == DeviceBrowser && isBrowserShortCode(req.Code) {
			s.log.Log(logSource, "web.pair.code_refused", "", map[string]any{"reason": "loopback_only", "remote": r.RemoteAddr})
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Browser short codes can only be used on this computer.", "reason": "loopback_only"})
			return
		}
		if reason := s.burnEnrollCode(req.Kind, req.Code, !remote, now); reason != "" {
			blocked := s.limits.fail("enroll", src, badCodesPerMinute, now)
			s.log.Log(logSource, "web.pair.code_refused", "", map[string]any{"reason": reason, "remote": r.RemoteAddr})
			if !remote && blocked {
				writeRateLimited(w, limitBlock)
				return
			}
			writeJSON(w, http.StatusGone, map[string]string{"error": "This code was already used or has expired. Show a new code on your computer and scan it.", "reason": reason})
			return
		}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = deviceKindName(req.Kind)
	}
	if len(name) > 64 {
		name = name[:64]
	}
	d, err := s.devices.enroll(pub, name, req.Kind, req.Hardware, s.deps.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Log(logSource, "web.device.enroll", "", map[string]any{"device_id": d.ID, "kind": d.Kind, "name": d.Name, "hardware": d.Hardware, "remote_kind": s.requestKind(r)})
	s.devicePaired(d)
	if req.Code != "" { // a Mac needs none
		s.enroll.paired.Store(&PairedBy{Code: codeID(req.Code), Device: d.ID, Name: d.Name})
	}
	writeJSON(w, http.StatusOK, EnrollResponse{DeviceID: d.ID, DaemonID: s.deps.Computer.ID, Name: d.Name})
}

// handleDeviceSelf answers the calling device's own record.
func (s *Server) handleDeviceSelf(w http.ResponseWriter, r *http.Request) {
	id := deviceOf(r)
	d, ok := s.devices.get(id)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "name": "This computer", "kind": "local"})
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// handleDeviceUnpair is DELETE /api/devices/self: the app removing this
// computer revokes its own key here.
func (s *Server) handleDeviceUnpair(w http.ResponseWriter, r *http.Request) {
	id := deviceOf(r)
	if id == localDevice {
		writeError(w, http.StatusBadRequest, "this computer is not a paired device")
		return
	}
	if _, err := s.revokeDevices([]string{id}, "self"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleDevices lists the paired devices (loopback only: the setup page).
func (s *Server) handleDevices(w http.ResponseWriter, _ *http.Request) {
	list := s.devices.active()
	if list == nil {
		list = []Device{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": list, "paired": s.enroll.paired.Load()})
}

// handleDeviceRename is PATCH /api/devices/{id} {"name"}.
func (s *Server) handleDeviceRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "want {\"name\": \"…\"}")
		return
	}
	name := strings.TrimSpace(req.Name)
	if len(name) > 64 {
		name = name[:64]
	}
	d, ok, err := s.devices.rename(r.PathValue("id"), name)
	switch {
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	case !ok:
		writeError(w, http.StatusNotFound, "no such device")
	default:
		writeJSON(w, http.StatusOK, d)
	}
}

// handleDeviceRevoke is DELETE /api/devices/{id}.
func (s *Server) handleDeviceRevoke(w http.ResponseWriter, r *http.Request) {
	done, err := s.revokeDevices([]string{r.PathValue("id")}, "setup")
	switch {
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	case len(done) == 0:
		writeError(w, http.StatusNotFound, "no such device")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// handleDisconnectAll revokes every device; the certificate stays.
func (s *Server) handleDisconnectAll(w http.ResponseWriter, _ *http.Request) {
	done, err := s.revokeDevices(nil, "setup")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Log(logSource, "web.device.disconnect_all", "", map[string]any{"count": len(done)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(done)})
}

// handleResetPairing revokes every device and replaces the TLS key and
// certificate (the daemon id stays); the pairing code is replaced too.
func (s *Server) handleResetPairing(w http.ResponseWriter, _ *http.Request) {
	done, err := s.revokeDevices(nil, "setup")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	old := s.deps.TLS.Pin()
	if err := s.deps.TLS.Reset(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _, _, _ = s.enroll.current(s.deps.Now(), true)
	s.browserEnroll.expire()
	_ = os.Remove(filepath.Join(s.deps.DataDir, localCodeFile))
	s.log.Log(logSource, "web.device.reset_pairing", "", map[string]any{"count": len(done)})
	s.log.Log(logSource, "web.tls.rotate", "", map[string]any{"old_pin": old, "new_pin": s.deps.TLS.Pin(), "phase": "reset"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(done)})
}

// port is the port of a host:port address ("" when there is none).
func port(addr string) string {
	_, p, _ := net.SplitHostPort(addr)
	return p
}
