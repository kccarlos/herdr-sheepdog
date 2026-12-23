package gemini

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Errors surfaced through Start, Send* and EventError.
var (
	// ErrRateLimited wraps a connect error that keyRefused names.
	ErrRateLimited = errors.New("gemini: rate limited")
	// ErrNotStarted is returned by Send* before Start.
	ErrNotStarted = errors.New("gemini: session not started")
	// ErrClosed is returned after Close.
	ErrClosed = errors.New("gemini: session closed")
	// ErrNotConnected is returned by SendText while reconnecting.
	ErrNotConnected = errors.New("gemini: not connected")
)

// HandshakeError is a Live socket that Google refused to open, before the
// key, the model or a resumption handle was looked at. Err names the address.
type HandshakeError struct {
	Status int
	Err    error
}

func (e *HandshakeError) Error() string {
	if e.Status == 404 {
		return "Google has no Gemini Live at the address this version of Sheepdog uses, HTTP 404: update Sheepdog; your key is not the cause"
	}
	hint := ""
	if e.Status == 401 || e.Status == 403 {
		hint = ": check your Gemini key"
	}
	return "Google refused to open the Live connection, HTTP " + strconv.Itoa(e.Status) + hint
}

func (e *HandshakeError) Unwrap() error { return e.Err }

// isRateLimited reports whether err looks like an HTTP 429 /
// RESOURCE_EXHAUSTED, whether it arrived as a WebSocket close frame, an
// error frame or a handshake failure message.
func isRateLimited(err error) bool {
	if err == nil {
		return false
	}
	s := addresses.ReplaceAllString(strings.ToLower(err.Error()), " ")
	for _, needle := range []string{"resource_exhausted", "quota", "rate limit", "rate-limit", "too many requests"} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return status429.MatchString(s)
}

var (
	// addresses are cut out before an error's words are read: a port or a
	// path can hold "429".
	addresses = regexp.MustCompile(`(wss?|https?)://\S+|[0-9.\]]+:[0-9]+`)
	status429 = regexp.MustCompile(`\b429\b`)
)

// keyRefused reports whether a connect failure needs the long wait of a
// rate limit: one, or a WebSocket handshake rejection whose HTTP status
// stayed unknown ("bad handshake"; a known one is a HandshakeError).
func keyRefused(err error) bool {
	return isRateLimited(err) || (err != nil && strings.Contains(err.Error(), "bad handshake"))
}

// isServerInternalError reports whether err looks like the server closed
// the connection with WebSocket close code 1011 (internal server error):
// seen live 2026-09-23, every attempt to resume a session across one
// itself failed with the same 1011, ~30 s each, forever, until the
// resumption handle was dropped and a fresh connect went through.
func isServerInternalError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, needle := range []string{"close 1011", "internal server error", "internal error encountered"} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

var retryDelayRE = regexp.MustCompile(`(?i)(?:retrydelay"?\s*:\s*"?|retry (?:in|after)\s+)(\d+(?:\.\d+)?)\s*s`)

// retryDelay extracts RetryInfo.retryDelay ("30s") or "retry in 12.5s"
// from an error message; ok is false when there is none.
func retryDelay(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	m := retryDelayRE.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	secs, perr := strconv.ParseFloat(m[1], 64)
	if perr != nil || secs <= 0 {
		return 0, false
	}
	return time.Duration(secs * float64(time.Second)), true
}

// isSessionGone reports whether the server dropped the session: a live
// connection closed with 1008 "Requested entity was not found" (AI
// Studio: 60 minutes after the fresh connect, 4 of 4 hours on
// 2026-10-20, and at other times too, 8 to 45 minutes into fresh
// sessions on 2026-10-08..16), or a resume refused with "session not
// found or expired". The handle is dead with it: every resume tried
// after such a close was refused (live log 2026-10-08..16, 8 of 8). The
// daemon goes by the error, not by the session's age.
func isSessionGone(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "requested entity was not found") || strings.Contains(s, "session not found or expired")
}
