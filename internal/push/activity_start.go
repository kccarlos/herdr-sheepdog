package push

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// Starting the banner by push (dev/design/0021-waiting-banner.md). The app
// registers a push-to-start token; when an agent waits and the app is
// closed, the daemon starts the banner with it. iOS then hands the app the
// new activity's own token, which arrives through RegisterActivity.

// ActivityStartsFile holds the start tokens under the data directory.
const ActivityStartsFile = "push_activity_starts.json"

// activityAttributesType is the app's ActivityAttributes type.
const activityAttributesType = "VoiceSessionAttributes"

// startAlert is the alert Apple requires on a start. The relay and Apple
// read it, so it names no agent and no question. It has no sound: the
// notification about the same agent has one.
var startAlert = map[string]string{"title": "Sheepdog", "body": "An agent is waiting for you"}

// RegisterActivityStart stores a paired device's push-to-start token.
func (s *Sender) RegisterActivityStart(deviceID, token, environment string) error {
	if s == nil {
		return errors.New("push not available")
	}
	return s.putActivity(&s.starts, "push.activity.start_registered", Activity{Token: token, Environment: environment, DeviceID: deviceID})
}

// ForgetActivityStart drops a device's start token.
func (s *Sender) ForgetActivityStart(deviceID string) {
	if s != nil {
		s.starts.forget(deviceID, "")
	}
}

// ActivityStarts lists the start tokens.
func (s *Sender) ActivityStarts() []Activity {
	if s == nil {
		return nil
	}
	return s.starts.list()
}

// ActivityStartSettled notes that the app spoke up after a start (it is
// connected, or registered the banner): nothing is under way any more.
func (s *Sender) ActivityStartSettled(a Activity) {
	s.starts.update(a.DeviceID, "", func(x *Activity) { x.StartedAt = time.Time{} })
}

// StartActivity starts the banner on a's device. A token APNs says is gone
// is forgotten. A relay older than 1.2.0 answers 400: no banner, and the
// notification has told the user anyway.
func (s *Sender) StartActivity(ctx context.Context, a Activity, st ActivityState, stale time.Time) error {
	if !s.Enabled() {
		return errors.New("push not enabled")
	}
	state, err := s.sealActivity(a.DeviceID, st)
	if err != nil {
		return err
	}
	now := s.cfg.Now()
	body := activityBody{Event: "start", ContentState: state, Timestamp: now.Unix(), StaleDate: stale.Unix(), Priority: 10,
		// A name the user gave the voice stays home.
		AttributesType: activityAttributesType, Attributes: map[string]string{"voiceName": config.DefaultVoiceName}, Alert: startAlert}
	var status int
	if s.cfg.Mode == ModeRelay {
		status, err = s.activityRelay(ctx, &s.starts, a, body)
	} else {
		status, err = s.activityAPNs(ctx, a, body)
	}
	p := map[string]any{"mode": s.cfg.Mode, "token_tail": tokenTail(a.Token), "event": "start", "waiting": state.Waiting}
	if err != nil {
		p["reason"], p["status"] = err.Error(), status
		s.log.Log(logSource, "push.activity.failed", "", p)
		switch status {
		case http.StatusGone:
			s.starts.forget(a.DeviceID, a.Token)
		case http.StatusUnauthorized: // another relay, or a new relay secret
			s.starts.update(a.DeviceID, a.Token, func(x *Activity) { x.RelayToken = "" })
		}
		return err
	}
	s.starts.update(a.DeviceID, "", func(x *Activity) { x.StartedAt = now })
	s.log.Log(logSource, "push.activity.sent", "", p)
	return nil
}
