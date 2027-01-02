package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// PushService is the device registry and status of the phone
// notification sender (*push.Sender).
type PushService interface {
	RegisterDevice(push.Registration) (push.Device, error)
	Unregister(token string) error
	Status() push.Status
	ForgetDevices(ids []string) error
	Notify(push.Notification)
	// Live Activity push tokens and updates (activity.go).
	RegisterActivity(deviceID, token, environment string, waitingOnly bool) error
	ForgetActivity(deviceID string)
	Activities() []push.Activity
	UpdateActivity(ctx context.Context, deviceID string, u push.ActivityUpdate) error
	// Push-to-start tokens (activity_start.go).
	RegisterActivityStart(deviceID, token, environment string) error
	ForgetActivityStart(deviceID string)
	ActivityStarts() []push.Activity
	ActivityStartSettled(a push.Activity)
	// HoldsStart: the start waits while the user is at the computer.
	HoldsStart(ctx context.Context, deviceID string, since time.Time) bool
	StartActivity(ctx context.Context, a push.Activity, st push.ActivityState, stale time.Time) error
}

// pushRegisterRequest is the body of POST and DELETE /api/push/register.
type pushRegisterRequest struct {
	Token       string `json:"token"`
	RelayToken  string `json:"relay_token"`
	Environment string `json:"environment"`
	Device      string `json:"device"`
	Finishes    bool   `json:"finishes"` // plain finishes too; an old app says nothing
	Silent      bool   `json:"silent"`   // the app knows the silent push about an answered question
	When        string `json:"when"`     // "always", or "away": wait while the user is at the computer
}

// pushRegisterResponse answers POST /api/push/register: the phone's
// end-to-end content key, which the app keeps for its notification
// service extension (dev/reference/push.md "End-to-end encryption").
type pushRegisterResponse struct {
	OK         bool   `json:"ok"`
	ContentKey string `json:"content_key"`
	Encryption string `json:"encryption"`
}

// handlePushRegister stores the iOS app's device token or relay token
// (idempotent) and answers with the phone's content key.
func (s *Server) handlePushRegister(w http.ResponseWriter, r *http.Request) {
	if s.deps.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push not available")
		return
	}
	var req pushRegisterRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	deviceID := deviceOf(r)
	if deviceID == localDevice {
		deviceID = ""
	}
	dev, err := s.deps.Push.RegisterDevice(push.Registration{Token: req.Token, RelayToken: req.RelayToken, Environment: req.Environment, Name: req.Device, DeviceID: deviceID, Finishes: req.Finishes, Silent: req.Silent, When: req.When})
	if err != nil {
		writePushError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pushRegisterResponse{OK: true, ContentKey: dev.ContentKey, Encryption: "aes-256-gcm"})
}

// handlePushUnregister removes a device token; an unknown one is fine.
func (s *Server) handlePushUnregister(w http.ResponseWriter, r *http.Request) {
	if s.deps.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push not available")
		return
	}
	var req pushRegisterRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	tok := req.Token
	if tok == "" {
		tok = req.RelayToken
	}
	if err := s.deps.Push.Unregister(tok); err != nil {
		writePushError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePushStatus reports whether notifications are sent, why not, and
// how many devices are registered.
func (s *Server) handlePushStatus(w http.ResponseWriter, r *http.Request) {
	if s.deps.Push == nil {
		writeJSON(w, http.StatusOK, push.Status{Reason: "push not available"})
		return
	}
	writeJSON(w, http.StatusOK, s.deps.Push.Status())
}

func writePushError(w http.ResponseWriter, err error) {
	if errors.Is(err, push.ErrBadToken) || errors.Is(err, push.ErrBadRelayToken) || errors.Is(err, push.ErrBadEnvironment) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

// forgetPush drops the push registrations of revoked devices (each
// registration carries the device id it was made with).
func (s *Server) forgetPush(ids []string) {
	if s.deps.Push == nil || len(ids) == 0 {
		return
	}
	if err := s.deps.Push.ForgetDevices(ids); err != nil {
		s.log.Log(logSource, "push.forget_failed", "", map[string]any{"error": err.Error()})
	}
}

// devicePaired tells every other paired device that a new one paired
// (dev/design/0008-security.md "The new-device push"); tapping it shows
// how to revoke.
func (s *Server) devicePaired(d Device) {
	if s.deps.Push == nil {
		return
	}
	s.deps.Push.Notify(push.Notification{
		EventID:      "device-paired:" + d.ID,
		Kind:         push.KindDevicePaired,
		Text:         devicePairedText(s.deps.Computer.Name),
		NeedsYou:     true,
		ExceptDevice: d.ID,
	})
}

// devicePairedText is the new-device push's words.
func devicePairedText(computer string) string {
	if computer == "" {
		computer = "your computer"
	}
	return "New device paired to " + computer + ". Not you? Open the computer's setup page to revoke."
}
