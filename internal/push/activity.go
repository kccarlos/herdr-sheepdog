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
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Live Activity push updates (dev/reference/push.md "Live Activity updates").
// While the app runs it updates the voice session's lock-screen banner
// itself; once it has been away (suspended, closed) for a while, the daemon
// keeps the banner current by pushing updates to the activity's push token.
// The agents' names and questions are sealed with the phone's content key
// (the widget opens them); the phase and the counts stay in the clear.

// ActivityRow is one waiting agent, as the app's LiveActivityContent.Row
// encodes it.
type ActivityRow struct {
	Pane     string `json:"pane"`
	Agent    string `json:"agent"`
	Question string `json:"question"`
}

// ActivityState is the activity's content state, as the app's
// LiveActivityContent encodes it. Rows is what the daemon knows; the
// update carries them sealed (Sealed) when the phone has a content key and
// leaves them out when it has none.
type ActivityState struct {
	Phase   string        `json:"phase"`
	Muted   bool          `json:"muted"`
	Rows    []ActivityRow `json:"rows"`
	Waiting int           `json:"waiting"`
	Working int           `json:"working"`
	Done    int           `json:"done"`
	Sealed  *SealedBox    `json:"sealed,omitempty"`
	// WaitingOnly is Activity.WaitingOnly, set when sending: the phone
	// shows no voice buttons.
	WaitingOnly bool `json:"waiting_only,omitempty"`
}

// SealedBox is AES-256-GCM output, as notifications carry it: c is the
// ciphertext with the tag appended, n the 12-byte nonce, both standard
// base64.
type SealedBox struct {
	C string `json:"c"`
	N string `json:"n"`
}

// PhaseAway is the phase the daemon pushes: the app is not connected, so
// the voice is not listening.
const PhaseAway = "away"

// ActivityRowLimit is how many rows an update carries (the banner shows
// three at most).
const ActivityRowLimit = 3

// sealedRows is the plaintext of ActivityState.Sealed.
type sealedRows struct {
	Rows []ActivityRow `json:"rows"`
}

// Activity is a Live Activity's push token, registered by a paired
// device. One per device: a new activity replaces the old one.
type Activity struct {
	Token       string    `json:"token"`
	RelayToken  string    `json:"relay_token,omitempty"`
	Environment string    `json:"environment"`
	DeviceID    string    `json:"device_id"`
	At          time.Time `json:"at"`
	// WaitingOnly: no voice runs behind this banner, it only says who
	// waits, so the daemon ends it when nobody does.
	WaitingOnly bool `json:"waiting_only,omitempty"`
	// StartedAt is when the daemon started this banner; for a start token,
	// the banner it started, until the app speaks up again
	// (activity_start.go).
	StartedAt time.Time `json:"started_at,omitzero"`
}

// ActivitiesFile holds the registered activities under the data
// directory, so a daemon restart (an update while the phone is away)
// keeps updating the banner.
const ActivitiesFile = "push_activities.json"

// ActivityLifetime is how long iOS keeps an activity running: a token
// older than this is dropped.
const ActivityLifetime = 8 * time.Hour

// ErrNoDevice is a Live Activity registration without a paired device.
var ErrNoDevice = errors.New("a Live Activity needs a paired device")

// activities holds the registered activities, persisted to path (""
// keeps them in memory only). A token lives at most life (0: until it is
// forgotten).
type activities struct {
	mu   sync.Mutex
	path string
	life time.Duration
	m    map[string]Activity // by device id
}

// load reads path, dropping activities iOS has surely ended; a missing
// or damaged file is an empty set (the app registers again with its next
// activity).
func (a *activities) load(path string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.path, a.m = path, map[string]Activity{}
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var list []Activity
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, x := range list {
		if x.DeviceID != "" && (a.life == 0 || now.Sub(x.At) < a.life) {
			a.m[x.DeviceID] = x
		}
	}
}

// saveLocked writes the set atomically, mode 0600.
func (a *activities) saveLocked() {
	if a.path == "" {
		return
	}
	list := make([]Activity, 0, len(a.m))
	for _, x := range a.m {
		list = append(list, x)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceID < list[j].DeviceID })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(a.path), 0o700) != nil {
		return
	}
	tmp := a.path + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, a.path)
	}
}

// RegisterActivity stores the activity push token of a paired device's
// Live Activity.
func (s *Sender) RegisterActivity(deviceID, token, environment string, waitingOnly bool) error {
	if s == nil {
		return errors.New("push not available")
	}
	a := Activity{Token: token, Environment: environment, DeviceID: deviceID, WaitingOnly: waitingOnly}
	if waitingOnly {
		for _, st := range s.starts.list() {
			if st.DeviceID == deviceID {
				a.StartedAt = st.StartedAt
			}
		}
	}
	return s.putActivity(&s.acts, "push.activity.registered", a)
}

// putActivity checks a and stores it in set, one per device.
func (s *Sender) putActivity(set *activities, event string, a Activity) error {
	if a.DeviceID == "" {
		return ErrNoDevice
	}
	tok, err := NormalizeToken(a.Token)
	if err != nil {
		return err
	}
	if a.Environment != EnvProduction && a.Environment != EnvSandbox {
		return ErrBadEnvironment
	}
	a.Token, a.At = tok, s.cfg.Now()
	set.mu.Lock()
	defer set.mu.Unlock()
	for id, x := range set.m {
		if x.Token == tok && id != a.DeviceID {
			delete(set.m, id) // the phone was paired again
		}
	}
	old := set.m[a.DeviceID]
	if a.StartedAt.IsZero() && old.WaitingOnly == a.WaitingOnly {
		a.StartedAt = old.StartedAt // a new token does not make it a new banner
	}
	if old.Token == tok && old.Environment == a.Environment {
		if old.WaitingOnly == a.WaitingOnly {
			return nil
		}
		// The voice took the banner over: the same activity.
		a.At, a.RelayToken = old.At, old.RelayToken
	}
	set.m[a.DeviceID] = a
	set.saveLocked()
	s.log.Log(logSource, event, "", map[string]any{"token_tail": tokenTail(tok), "environment": a.Environment})
	return nil
}

// ForgetActivity drops a device's activity (it ended).
func (s *Sender) ForgetActivity(deviceID string) {
	if s == nil {
		return
	}
	s.acts.forget(deviceID, "")
}

// forget drops a device's token; with token set, only while it is still
// that one (the app may have registered another during a request).
func (a *activities) forget(deviceID, token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cur, ok := a.m[deviceID]; ok && (token == "" || cur.Token == token) {
		delete(a.m, deviceID)
		a.saveLocked()
	}
}

// Activities lists the registered activities.
func (s *Sender) Activities() []Activity {
	if s == nil {
		return nil
	}
	return s.acts.list()
}

func (a *activities) list() []Activity {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Activity, 0, len(a.m))
	for _, x := range a.m {
		out = append(out, x)
	}
	return out
}

// ActivityUpdate is one push to an activity.
type ActivityUpdate struct {
	State ActivityState
	// End ends the activity (event "end"), dismissing it at Dismissal.
	End       bool
	Dismissal time.Time
	// Stale is when the banner dims as out of date.
	Stale time.Time
	// Urgent sends at priority 10 (a new question, or one answered);
	// otherwise 5, which iOS does not count against the activity's update
	// budget but may show minutes later.
	Urgent bool
}

// UpdateActivity pushes u to the device's activity, now (the caller runs
// it off the hot path). A token APNs says is gone is forgotten.
func (s *Sender) UpdateActivity(ctx context.Context, deviceID string, u ActivityUpdate) error {
	if !s.Enabled() {
		return errors.New("push not enabled")
	}
	s.acts.mu.Lock()
	a, ok := s.acts.m[deviceID]
	s.acts.mu.Unlock()
	if !ok {
		return errors.New("no Live Activity registered")
	}
	return s.updateActivity(ctx, a, u)
}

// endRevoked takes a revoked device's banner off its screen, in the
// background and once: nothing can update it any more.
func (s *Sender) endRevoked(a Activity) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
		defer cancel()
		_ = s.updateActivity(ctx, a, ActivityUpdate{State: ActivityState{Phase: PhaseAway}, End: true, Dismissal: s.cfg.Now(), Urgent: true})
	}()
}

func (s *Sender) updateActivity(ctx context.Context, a Activity, u ActivityUpdate) error {
	deviceID := a.DeviceID
	state, err := s.sealActivity(deviceID, u.State)
	if err != nil {
		return err
	}
	state.WaitingOnly = a.WaitingOnly
	now := s.cfg.Now()
	body := activityBody{Event: "update", ContentState: state, Timestamp: now.Unix(), Priority: 5}
	if u.End {
		body.Event = "end"
		if !u.Dismissal.IsZero() {
			body.DismissalDate = u.Dismissal.Unix()
		}
	}
	if !u.Stale.IsZero() {
		body.StaleDate = u.Stale.Unix()
	}
	if u.Urgent {
		body.Priority = 10
	}
	p := map[string]any{"mode": s.cfg.Mode, "token_tail": tokenTail(a.Token), "event": body.Event, "priority": body.Priority, "waiting": state.Waiting}
	send := func() (int, error) {
		if s.cfg.Mode == ModeRelay {
			return s.activityRelay(ctx, &s.acts, a, body)
		}
		return s.activityAPNs(ctx, a, body)
	}
	status, err := send()
	// One more try when it may not have arrived: no answer (status 0), or a
	// 500, 503 or 504. Not 502: the relay answers it for Apple's refusals. An
	// update says the whole banner and carries its time, so a second
	// copy of one that did arrive changes nothing. A start is never sent
	// twice: that could make a second banner.
	if err != nil && (status == 0 || status == http.StatusInternalServerError || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout) && ctx.Err() == nil {
		status, err = send()
	}
	if err != nil {
		p["reason"] = err.Error()
		if status != 0 {
			p["status"] = status
		}
		s.log.Log(logSource, "push.activity.failed", "", p)
		if status == http.StatusGone {
			s.acts.forget(deviceID, a.Token)
		}
		return err
	}
	s.log.Log(logSource, "push.activity.sent", "", p)
	if u.End {
		s.acts.forget(deviceID, a.Token)
	}
	return nil
}

// sealActivity moves the rows into Sealed under the device's content key,
// or drops them when the device has none: names and questions never go
// out in the clear.
func (s *Sender) sealActivity(deviceID string, st ActivityState) (ActivityState, error) {
	rows := st.Rows
	if len(rows) > ActivityRowLimit {
		rows = rows[:ActivityRowLimit]
	}
	st.Rows = []ActivityRow{}
	st.Sealed = nil
	if len(rows) == 0 {
		return st, nil
	}
	key := ""
	for _, d := range s.devs.list() {
		if d.DeviceID == deviceID && d.ContentKey != "" {
			key = d.ContentKey
		}
	}
	if key == "" {
		return st, nil
	}
	plain, err := json.Marshal(sealedRows{Rows: rows})
	if err != nil {
		return st, err
	}
	ct, nonce, err := Seal(key, plain)
	if err != nil {
		return st, err
	}
	st.Sealed = &SealedBox{C: base64.StdEncoding.EncodeToString(ct), N: base64.StdEncoding.EncodeToString(nonce)}
	return st, nil
}

// activityBody is the relay's POST /v1/activity body.
type activityBody struct {
	RelayToken    string        `json:"relay_token"`
	Event         string        `json:"event"`
	ContentState  ActivityState `json:"content_state"`
	Timestamp     int64         `json:"timestamp"`
	StaleDate     int64         `json:"stale_date,omitempty"`
	DismissalDate int64         `json:"dismissal_date,omitempty"`
	Priority      int           `json:"priority"`
	// A start's own fields.
	AttributesType string            `json:"attributes_type,omitempty"`
	Attributes     map[string]string `json:"attributes,omitempty"`
	Alert          map[string]string `json:"alert,omitempty"`
}

// activityRelay sends through the relay, getting a relay token for the
// activity token first (the relay seals it like a device token). set is
// where a is stored.
func (s *Sender) activityRelay(ctx context.Context, set *activities, a Activity, body activityBody) (int, error) {
	if a.RelayToken == "" {
		rt, err := s.relay.register(ctx, a.Token, a.Environment, s.cfg.BundleID)
		if err != nil {
			var re *relayError
			if errors.As(err, &re) {
				return re.status, err
			}
			return 0, err
		}
		a.RelayToken = rt
		set.update(a.DeviceID, a.Token, func(x *Activity) { x.RelayToken = rt })
	}
	body.RelayToken = a.RelayToken
	_, err := s.relay.do(ctx, "/v1/activity", body)
	var re *relayError
	if errors.As(err, &re) {
		if re.status == http.StatusUnauthorized { // another relay, or a new relay secret
			set.update(a.DeviceID, a.Token, func(x *Activity) { x.RelayToken = "" })
		}
		return re.status, err
	}
	return 0, err
}

// update applies fn to a device's entry; token is as in forget.
func (a *activities) update(deviceID, token string, fn func(*Activity)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cur, ok := a.m[deviceID]; ok && (token == "" || cur.Token == token) {
		fn(&cur)
		a.m[deviceID] = cur
		a.saveLocked()
	}
}

// activityAPNs sends straight to APNs (mode apns).
func (s *Sender) activityAPNs(ctx context.Context, a Activity, body activityBody) (int, error) {
	aps := map[string]any{"timestamp": body.Timestamp, "event": body.Event, "content-state": body.ContentState}
	if body.StaleDate != 0 {
		aps["stale-date"] = body.StaleDate
	}
	if body.DismissalDate != 0 {
		aps["dismissal-date"] = body.DismissalDate
	}
	if body.Event == "start" {
		aps["input-push-token"], aps["attributes-type"], aps["attributes"], aps["alert"] = 1, body.AttributesType, body.Attributes, body.Alert
	}
	payload, err := json.Marshal(map[string]any{"aps": aps})
	if err != nil {
		return 0, err
	}
	base := s.baseURL[a.Environment]
	if base == "" {
		base = s.cfg.ProductionURL
	}
	for fresh := false; ; fresh = true {
		jwt, err := s.token(fresh)
		if err != nil {
			return 0, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/3/device/"+a.Token, bytes.NewReader(payload))
		if err != nil {
			return 0, err
		}
		req.Header.Set("authorization", "bearer "+jwt)
		req.Header.Set("apns-topic", s.cfg.Topic+".push-type.liveactivity")
		req.Header.Set("apns-push-type", "liveactivity")
		req.Header.Set("apns-priority", fmt.Sprint(body.Priority))
		req.Header.Set("content-type", "application/json")
		resp, err := s.client.Do(req)
		if err != nil {
			return 0, fmt.Errorf("apns: %w", err)
		}
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return 0, nil
		}
		var r struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(rb, &r)
		if resp.StatusCode == http.StatusForbidden && r.Reason == "ExpiredProviderToken" && !fresh {
			continue
		}
		status := resp.StatusCode
		if r.Reason == "BadDeviceToken" {
			status = http.StatusGone // as final
		}
		return status, fmt.Errorf("apns: HTTP %d: %s", resp.StatusCode, r.Reason)
	}
}
