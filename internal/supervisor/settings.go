package supervisor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/lang"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// Chattiness is the push policy: how much the supervisor volunteers
// without being asked (docs/config.md, supervisor.chattiness).
type Chattiness string

// The three levels, quietest first.
const (
	// Quiet pushes only what needs the user: an agent's question (blocked)
	// and an agent exiting or crashing while busy.
	Quiet Chattiness = "quiet"
	// Normal adds informational blocks, finishes (with a one-line result)
	// of agents the user dealt with recently, and the "dropping the earlier
	// question" replacement phrasing.
	Normal Chattiness = "normal"
	// Chatty adds every finish and "<alias> started on …" when an
	// instruction the user sent is picked up.
	Chatty Chattiness = "chatty"
)

// Levels lists the accepted values in order.
var Levels = []Chattiness{Quiet, Normal, Chatty}

// ParseChattiness accepts a level name, case-insensitively.
func ParseChattiness(s string) (Chattiness, error) {
	v := Chattiness(strings.ToLower(strings.TrimSpace(s)))
	for _, l := range Levels {
		if v == l {
			return l, nil
		}
	}
	return "", fmt.Errorf("supervisor: chattiness %q: want quiet, normal or chatty", s)
}

// pushKind classifies a proactive push for the policy table.
type pushKind int

const (
	// pushQuestion: an agent is asking something (blocked with a question,
	// or a done screen that ends in a question).
	pushQuestion pushKind = iota
	// pushExit: an agent exited, crashed or lost its pane while busy.
	pushExit
	// pushBlockedInfo: blocked, but not a question (trust dialog, idle
	// prompt, error), or the screen could not be read.
	pushBlockedInfo
	// pushReplacement: the "dropping the earlier question …" phrasing when
	// a new question displaces an unanswered one.
	pushReplacement
	// pushDoneInvolved: a finish of an agent the user dealt with recently.
	pushDoneInvolved
	// pushDoneOther: a finish of an agent the user has not dealt with.
	pushDoneOther
	// pushStarted: an instruction the user sent was picked up.
	pushStarted
	// pushPromiseOnly: a working/idle sentence that is never announced
	// on its own, only spoken as a kept promise.
	pushPromiseOnly
)

// allows is the policy table: which pushes each level speaks. "idle
// again" is never announced at any level.
func (l Chattiness) allows(k pushKind) bool {
	switch k {
	case pushQuestion, pushExit:
		return true
	case pushBlockedInfo, pushReplacement, pushDoneInvolved:
		return l != Quiet
	case pushDoneOther, pushStarted:
		return l == Chatty
	default:
		return false
	}
}

// Settings is the runtime-changeable part of the supervisor's behaviour.
//
// As an update (SetSettings) a zero field means "unchanged": an empty
// Chattiness keeps the level, a nil Languages keeps the preference (a
// non-nil empty one clears it), a nil KeepAwake keeps that choice, so a
// client can change one setting without knowing the others.
type Settings struct {
	Chattiness Chattiness `json:"chattiness,omitempty"`
	// Languages is the user's language preference, most preferred
	// first (internal/lang codes). Information for the voice and the orchestrator: the
	// orchestrator's state block and the voice's system instruction say
	// it, and a change reaches a running voice session as silent context.
	Languages []string `json:"languages"`
	// KeepAwake keeps the computer awake while agents work
	// (internal/awake).
	KeepAwake *bool `json:"keep_awake,omitempty"`
}

// Settings returns the current runtime settings.
func (s *Supervisor) Settings() Settings {
	awake := s.KeepAwake()
	return Settings{Chattiness: s.chattiness(), Languages: s.Languages(), KeepAwake: &awake}
}

// KeepAwake reports whether the user wants the computer kept awake while
// agents work.
func (s *Supervisor) KeepAwake() bool { return s.store.Snapshot().Session.KeepAwake }

// SetSettings applies new runtime settings: each given field is
// validated, persisted in the state file's session (so a restart keeps
// it) and logged as supervisor.settings. A changed language preference
// is also pushed to the voice as silent context (languages.go).
func (s *Supervisor) SetSettings(in Settings) error {
	var level Chattiness
	if in.Chattiness != "" {
		l, err := ParseChattiness(string(in.Chattiness))
		if err != nil {
			return err
		}
		level = l
	}
	var langs []string
	if in.Languages != nil {
		l, err := lang.Normalize(in.Languages)
		if err != nil {
			return fmt.Errorf("supervisor: %w", err)
		}
		langs = l
	}
	oldLevel, oldLangs := s.chattiness(), s.Languages()
	if level == "" && in.Languages == nil && in.KeepAwake == nil {
		return nil
	}
	if err := s.store.UpdateSession(func(ss *state.Session) {
		if level != "" {
			ss.Chattiness = string(level)
		}
		if in.Languages != nil {
			ss.Languages = langs
		}
		if in.KeepAwake != nil {
			ss.KeepAwake = *in.KeepAwake
		}
	}); err != nil {
		return err
	}
	p := map[string]any{}
	if level != "" {
		p["chattiness"], p["previous"] = string(level), string(oldLevel)
	}
	if in.Languages != nil {
		p["languages"], p["previous_languages"] = langs, oldLangs
	}
	if in.KeepAwake != nil {
		p["keep_awake"] = *in.KeepAwake
	}
	s.log.Log(logSource, "supervisor.settings", "", p)
	if in.Languages != nil && !slices.Equal(langs, oldLangs) {
		s.pushLanguages(langs)
	}
	return nil
}

// chattiness returns the effective level: the session's runtime choice,
// else the configured initial value.
func (s *Supervisor) chattiness() Chattiness {
	if v := s.store.Snapshot().Session.Chattiness; v != "" {
		if l, err := ParseChattiness(v); err == nil {
			return l
		}
	}
	return s.cfg.chattiness
}

// allows reports whether the current level speaks pushes of kind k.
func (s *Supervisor) allows(k pushKind) bool { return s.chattiness().allows(k) }

// doneKind classifies a finish: involved when the user dealt with the
// agent within RecentWindow (state.Agent.LastInteraction, or a spoken
// briefing that named it).
func (s *Supervisor) doneKind(row state.Agent) pushKind {
	now := s.cfg.Now()
	s.mu.Lock()
	mentioned, ok := s.mentioned[row.PaneID]
	s.mu.Unlock()
	if ok && now.Sub(mentioned) <= s.cfg.RecentWindow {
		return pushDoneInvolved
	}
	if row.LastInteraction != nil && now.Sub(*row.LastInteraction) <= s.cfg.RecentWindow {
		return pushDoneInvolved
	}
	return pushDoneOther
}

// touch records that the user dealt with paneID just now.
func (s *Supervisor) touch(paneID string) {
	now := s.cfg.Now()
	if _, err := s.store.Update(paneID, func(a *state.Agent) { a.LastInteraction = &now }); err != nil {
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
}
