package push

import (
	"cmp"
	"time"
)

// The sheepdog.kind values.
const (
	KindApproval     = "approval"      // a pending answer-prompt action the app can answer
	KindBlocked      = "blocked"       // an agent waiting at something with no answerable options
	KindDone         = "done"          // a finish
	KindFailed       = "failed"        // an agent that stopped on an error or exited while busy
	KindIdle         = "idle"          // an idle the user asked to hear about
	KindDevicePaired = "device_paired" // a new device paired with this computer
	// KindAssistantConnected: an assistant on the web may ask this computer now.
	KindAssistantConnected = "assistant_connected"
	KindPlan               = "plan" // a plan came in and waits for Start or Decline
	// KindProject: a project (internal/projects) has something for the user.
	// PaneID is its lead's, so an app that does not know projects opens that.
	KindProject = "project"
)

// The aps.category values (the app registers matching
// UNNotificationCategory ids).
const (
	CategoryApproval = "APPROVAL"
	CategoryAgent    = "AGENT"
)

// Option is one choice of a pending approval prompt (1-based index, as
// POST /api/pending/answer takes it).
type Option struct {
	Index int    `json:"index"`
	Label string `json:"label"`
}

// Notification is one event the user should hear about.
type Notification struct {
	// EventID is the supervisor's worker event id ("" when none was
	// minted); PendingID the answer_prompt action the event created.
	EventID, PendingID string
	PaneID             string
	// PlanID is the waiting plan of a KindPlan notification.
	PlanID string
	// ProjectID is the project of a KindProject notification.
	ProjectID string
	// Agent is the agent's alias ("" for none: the title is "Sheepdog").
	Agent string
	// Kind is KindApproval, KindBlocked, KindDone, ….
	Kind string
	// Text is the spoken sentence: the same line the voice says.
	Text string
	// Options are the pending prompt's choices (approval only).
	Options []Option
	// NeedsYou marks a decision or action the user must take: it is
	// sent time-sensitive. Otherwise (a kept promise) the alert is
	// active. Both go at priority 10: a kept promise is something the
	// user asked to hear about, so it must not wait for power batching.
	NeedsYou bool
	// Finish marks a plain finish, which only the phones that asked for
	// every finish get (Registration.Finishes).
	Finish bool
	// Replaces is the pending id of a notification whose place this one takes:
	// its question is gone, and an old app would still show its buttons.
	Replaces string
	// ExceptDevice skips the registrations of this paired device (the new
	// one, for KindDevicePaired).
	ExceptDevice string
	// Computer is the daemon id (sheepdog.computer), filled in by the
	// Sender from Config.ComputerID.
	Computer string
	// Since is when the turn of a finish ended, zero when it goes out at once.
	Since time.Time
	// AlsoPanes are the other agents of a finish that stands for several.
	AlsoPanes []string
	// waiting is how many agents need the user as the alert goes out, at the
	// time at (milliseconds); nil leaves both out.
	waiting *int
	at      int64
}

// Key is the dedupe key: the event id, else the pending id, else none.
func (n Notification) Key() string {
	if n.EventID != "" {
		return "evt:" + n.EventID
	}
	if n.PendingID != "" {
		return "pending:" + n.PendingID
	}
	return ""
}

// CollapseID is the apns-collapse-id: the one it replaces, the pending id, else the event id
// (at most 64 bytes, APNs' limit).
func (n Notification) CollapseID() string {
	id := cmp.Or(n.Replaces, n.PendingID)
	if id == "" {
		id = n.EventID
	}
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}

func (n Notification) title() string { return cmp.Or(n.Agent, "Sheepdog") }

func (n Notification) priority() string { return "10" }

// Payload is the APNs JSON body (dev/reference/push.md).
func (n Notification) Payload() map[string]any {
	category := CategoryAgent
	if n.PendingID != "" && len(n.Options) > 0 {
		category = CategoryApproval
	}
	aps := map[string]any{
		"alert":    map[string]any{"title": n.title(), "body": n.Text},
		"sound":    "default",
		"category": category,
	}
	if n.PaneID != "" {
		aps["thread-id"] = n.PaneID
	}
	if n.NeedsYou {
		aps["interruption-level"] = "time-sensitive"
	} else {
		aps["interruption-level"] = "active"
	}
	sd := map[string]any{"kind": n.Kind, "pane_id": n.PaneID, "agent": n.Agent}
	if n.PendingID != "" {
		sd["pending_id"] = n.PendingID
	}
	if n.EventID != "" {
		sd["event_id"] = n.EventID
	}
	if n.PlanID != "" {
		sd["plan_id"] = n.PlanID
	}
	if n.ProjectID != "" {
		sd["project"] = n.ProjectID
	}
	if len(n.Options) > 0 {
		sd["options"] = n.Options
	}
	if n.Computer != "" {
		sd["computer"] = n.Computer
	}
	if n.waiting != nil {
		sd["needs_you"], sd["at"] = *n.waiting, n.at
	}
	return map[string]any{"aps": aps, "sheepdog": sd}
}
