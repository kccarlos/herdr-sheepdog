package factory

// Tests for "a wake lists the changed settings once" (S1 to S6 in
// sheepdog-runs/factory-ui/brief-wake-settings.md). They are written before
// the change. Tests marked GUARD pass today and must keep passing; the rest
// fail today because every wake repeats the settings line.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
)

const (
	settingsPrefix = "Settings that differ from their default:"
	oldMarkerLine  = settingsPrefix + " none."
	// The narrowest pane the existing tests use is 44 columns (iPhone portrait).
	narrowPane = 44
	// The marker line plus the two-column indent of an echoed prompt must fit
	// in the narrow pane, so it is never wrapped.
	maxMarkerRunes = narrowPane - 4
)

// oldProjectKeys are the JSON keys of flow.Project before this change (S6).
var oldProjectKeys = []string{"id", "folder", "repo_url", "goal", "started", "finished", "run_id", "run_token_sha256", "run", "acts", "wakes",
	"plan_reviews", "base", "new_goal", "new_goal_tasks", "goal_gen", "goal_cmd_gen", "coord_dialog_stucks", "coord_silent_stops", "coord_error_at",
	"coord_error_turn", "coord_wake_at", "coord_wakes_in_flight", "coord_wake_seq", "coord_wake_retried", "coord_wake_turn", "coord_last_wake_at",
	"wait_key", "alerts", "invariants", "sweep_items", "sweep_unknown"}

func lastLineOf(msg string) string {
	lines := strings.Split(strings.TrimRight(msg, "\n"), "\n")
	return lines[len(lines)-1]
}

func hasSettings(msg string) bool { return strings.Contains(msg, settingsPrefix) }

// plainWakeMessage is a wake as the engine builds it for a run that was told nothing.
func plainWakeMessage(seq int64, ws ...flow.Wake) string {
	var s flow.State
	s.Seq = seq - 1
	s.Settings = flow.DefaultSettings()
	if len(ws) == 0 {
		ws = []flow.Wake{{Key: "worker_failed", Task: "T1", Why: "N23", Facts: "title x", At: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}}
	}
	s.Project.Wakes = ws
	return wakeMessage(s)
}

// markerLine is the fixed end-of-wake line, found as the last line of a plain wake.
func markerLine() string { return lastLineOf(plainWakeMessage(7)) }

// ---- the harness for the engine tests ----

func newWakeSettingsHarness(t *testing.T, set func(*flow.Settings)) (*projectHarness, string) {
	t.Helper()
	h := newProjectHarness(t, "wake settings once")
	h.pass() // J7 starts the coordinator
	coord := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open", Parked: true}}
		if set != nil {
			set(&s.Settings)
		}
	})
	return h, coord
}

// deliverWake holds one more wake, lets J12 deliver it and returns the text sent.
func (h *projectHarness) deliverWake(coord, key string) string {
	h.t.Helper()
	before := len(sendsTo(h.t, h.srv.Requests(), coord))
	h.edit(func(s *flow.State) {
		s.Project.Wakes = append(s.Project.Wakes, flow.Wake{Key: key, Task: "T1", Why: "N23", Facts: "title x", At: h.now})
	})
	h.coordIdleWithStatus(coord, "idle")
	sends := sendsTo(h.t, h.srv.Requests(), coord)
	if len(sends) != before+1 {
		h.t.Fatalf("wake %q: sends = %d, want %d: %q", key, len(sends), before+1, sends)
	}
	return sends[len(sends)-1]
}

// confirmWake has the coordinator reply to sent, so the batch is confirmed.
func (h *projectHarness) confirmWake(coord, sent string) {
	h.t.Helper()
	h.setCoordWorking(coord)
	h.srv.SetScreen(coord, completedWakeScreen("claude", sent, "Handled."))
	h.coordIdleWithStatus(coord, "idle")
	if st := h.state(); len(st.Project.CoordWakesInFlight) != 0 {
		h.t.Fatalf("wake not confirmed: in flight %+v", st.Project.CoordWakesInFlight)
	}
}

func (h *projectHarness) interruptWake(coord, sent string) {
	h.t.Helper()
	h.setCoordWorking(coord)
	h.srv.SetScreen(coord, formatPromptEcho("❯", sent)+"\n  ⎿  Interrupted · What should Claude do instead?\n❯ \n")
	h.coordIdleWithStatus(coord, "idle")
}

func (h *projectHarness) restartEngine() {
	h.t.Helper()
	eng := newGitTestEngine(h.t, h.paths, h.client)
	eng.Now = func() time.Time { return h.now }
	h.eng = eng
}

func (h *projectHarness) wantListed(msg, what string, subs ...string) {
	h.t.Helper()
	if !hasSettings(msg) {
		h.t.Fatalf("%s must list the settings:\n%s", what, msg)
	}
	for _, s := range subs {
		if !strings.Contains(msg, s) {
			h.t.Fatalf("%s: settings missing %q:\n%s", what, s, msg)
		}
	}
}

func (h *projectHarness) wantOmitted(msg, what string) {
	h.t.Helper()
	if hasSettings(msg) || strings.Contains(msg, "continue_lines") || strings.Contains(msg, "max_running") {
		h.t.Fatalf("%s repeats the settings the coordinator already has:\n%s", what, msg)
	}
}

// The owner's values are worked out from the defaults, so that no test here
// breaks or passes by accident when a default changes.
var (
	ownerChoice     = settingsWith(ownerSettings)
	changedSettings = settingsWith(func(s *flow.Settings) { ownerSettings(s); s.MaxRunning++ })

	ownerLines     = fmt.Sprintf("continue_lines %d", ownerChoice.ContinueLines)
	ownerContinues = fmt.Sprintf("continues_per_task %d", ownerChoice.ContinuesPerTask)
	ownerMax       = fmt.Sprintf("max_running %d", ownerChoice.MaxRunning)
	ownerFactor    = fmt.Sprintf("size_cap_factor %d", ownerChoice.SizeCapFactor)
	changedMax     = fmt.Sprintf("max_running %d", changedSettings.MaxRunning)
)

func settingsWith(set func(*flow.Settings)) flow.Settings {
	s := flow.DefaultSettings()
	set(&s)
	return s
}

// ownerSettings sets values that are allowed and differ from their defaults.
func ownerSettings(s *flow.Settings) {
	d := flow.DefaultSettings()
	s.ContinueLines, s.MaxRunning, s.SizeCapFactor = d.ContinueLines+1, d.MaxRunning+1, d.SizeCapFactor+1
	s.ContinuesPerTask = d.ContinuesPerTask%3 + 1 // at most 3
}

// ---- S1: the end-of-wake marker (message shape) ----

func TestWakeEndsWithOneFixedShortMarker(t *testing.T) {
	t.Parallel()
	changed := flow.DefaultSettings()
	ownerSettings(&changed)
	var withSettings flow.State
	withSettings.Seq, withSettings.Settings = 9, changed
	withSettings.Project.Wakes = []flow.Wake{{Key: "main_red", Why: "base red", Facts: "red", At: time.Now()}}
	msgs := []string{plainWakeMessage(3), plainWakeMessage(120), wakeMessage(withSettings),
		plainWakeMessage(4, flow.Wake{Key: ownerSayPrefix + "1", Why: "owner said", Facts: "pause T2 please", At: time.Now()})}
	marker := lastLineOf(msgs[0])
	for _, m := range msgs {
		if got := lastLineOf(m); got != marker {
			t.Errorf("last line = %q, want the same fixed marker %q for every wake", got, marker)
		}
	}
	if strings.HasPrefix(marker, "Settings that differ") {
		t.Errorf("marker %q is still the settings line; it must be a separate fixed line", marker)
	}
	if n := utf8.RuneCountInString(marker); n == 0 || n > maxMarkerRunes {
		t.Errorf("marker %q is %d runes, want 1 to %d so it never wraps in a %d column pane", marker, n, maxMarkerRunes, narrowPane)
	}
	if strings.Count(strings.Join(msgs, "\n"), marker) != len(msgs) {
		t.Errorf("marker %q must appear exactly once per wake, at the end", marker)
	}
}

// GUARD: the first wake of a run that was told nothing lists the settings, "none" included.
func TestFirstWakeOfAnUntoldRunListsSettingsEvenWhenNone(t *testing.T) {
	t.Parallel()
	msg := plainWakeMessage(5)
	if !strings.Contains(msg, settingsPrefix+" none.") {
		t.Fatalf("untold run, default settings: want %q in\n%s", oldMarkerLine, msg)
	}
}

// ---- S2: list the settings only when they changed since the run was told ----

func TestWakeSettingsListedOnceThenOmitted(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.wantListed(send1, "first wake", ownerLines, ownerContinues, ownerMax, ownerFactor)
	h.confirmWake(coord, send1)
	send2 := h.deliverWake(coord, "b")
	h.wantOmitted(send2, "second wake")
	if lastLineOf(send2) != lastLineOf(send1) || lastLineOf(send1) != markerLine() {
		t.Fatalf("every wake ends with the same marker %q: first %q, second %q", markerLine(), lastLineOf(send1), lastLineOf(send2))
	}
	h.confirmWake(coord, send2)
	h.wantOmitted(h.deliverWake(coord, "c"), "third wake")
}

func TestDefaultSettingsFirstWakeListsNoneThenOmits(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, func(s *flow.Settings) { *s = flow.DefaultSettings() })
	send1 := h.deliverWake(coord, "a")
	h.wantListed(send1, "first wake", "none")
	h.confirmWake(coord, send1)
	h.wantOmitted(h.deliverWake(coord, "b"), "second wake")
}

func TestChangedSettingIsListedInTheNextWakeOnly(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = changedSettings.MaxRunning })
	send2 := h.deliverWake(coord, "b")
	h.wantListed(send2, "wake after an owner change", changedMax)
	h.confirmWake(coord, send2)
	h.wantOmitted(h.deliverWake(coord, "c"), "wake after the change was told")
}

func TestSettingChangedAndChangedBackIsNotRepeated(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = changedSettings.MaxRunning })
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = ownerChoice.MaxRunning })
	h.wantOmitted(h.deliverWake(coord, "b"), "wake when the settings equal what the run was told")
}

func TestSettingBackToDefaultListsNoneOnce(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)
	h.edit(func(s *flow.State) { s.Settings = flow.DefaultSettings() })
	send2 := h.deliverWake(coord, "b")
	h.wantListed(send2, "wake after every setting went back to default", "none")
	h.confirmWake(coord, send2)
	h.wantOmitted(h.deliverWake(coord, "c"), "wake after none was told")
}

// ---- S3: heartbeat and handoff ----

func TestHeartbeatDoesNotRepeatToldSettings(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)

	h.now = h.now.Add(61 * time.Minute)
	h.pass()
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 2 || !strings.Contains(sends[1], "heartbeat") {
		t.Fatalf("want a heartbeat as send 2, got %q", sends)
	}
	h.wantOmitted(sends[1], "heartbeat")

	// A change since then is listed by the next heartbeat.
	h.setCoordWorking(coord)
	h.coordIdleWithStatus(coord, "idle")
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = changedSettings.MaxRunning })
	h.now = h.now.Add(61 * time.Minute)
	h.pass()
	sends = sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 3 || !strings.Contains(sends[2], "heartbeat") {
		t.Fatalf("want a second heartbeat as send 3, got %q", sends)
	}
	h.wantListed(sends[2], "heartbeat after an owner change", changedMax)
}

// GUARD: a heartbeat to a run that was told nothing lists the settings.
func TestHeartbeatToAnUntoldRunListsSettings(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	h.now = h.now.Add(61 * time.Minute)
	h.coordIdleWithStatus(coord, "idle")
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 1 || !strings.Contains(sends[0], "heartbeat") {
		t.Fatalf("want one heartbeat, got %q", sends)
	}
	h.wantListed(sends[0], "heartbeat to an untold run", ownerMax)

	// It counts as telling, so the next one leaves them out.
	h.setCoordWorking(coord)
	h.now = h.now.Add(61 * time.Minute)
	h.coordIdleWithStatus(coord, "idle")
	sends = sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 2 || !strings.Contains(sends[1], "heartbeat") {
		t.Fatalf("want a second heartbeat, got %q", sends)
	}
	h.wantOmitted(sends[1], "second heartbeat")
}

// A change told by a heartbeat and then undone is told again.
func TestSettingChangedBackAfterAHeartbeatIsListed(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = changedSettings.MaxRunning })
	h.now = h.now.Add(61 * time.Minute)
	h.pass()
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 2 || !strings.Contains(sends[1], "heartbeat") {
		t.Fatalf("want a heartbeat as send 2, got %q", sends)
	}
	h.wantListed(sends[1], "heartbeat after an owner change", changedMax)
	h.setCoordWorking(coord)
	h.edit(func(s *flow.State) { s.Settings.MaxRunning = ownerChoice.MaxRunning })
	h.wantListed(h.deliverWake(coord, "b"), "wake after the change was undone", ownerMax)
}

func TestHandoffAlwaysListsSettingsAndCountsAsTelling(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h, coord1 := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord1, "a")
	h.confirmWake(coord1, send1) // the first run is told

	if _, err := h.client.Kill(ctx, coord1); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(10 * time.Minute)
	h.pass() // J7 starts the replacement with a handoff (a task exists)
	coord2 := h.state().Project.RunID
	if coord2 == "" || coord2 == coord1 {
		t.Fatalf("no replacement coordinator: %q", coord2)
	}
	handoff := lastCoordStartupPrompt(t, h.runs)
	if !strings.Contains(handoff, "Handoff from the store") {
		t.Fatalf("replacement prompt is not a handoff:\n%s", handoff)
	}
	h.wantListed(handoff, "handoff", ownerMax, ownerLines)

	// The handoff told the new run, so its first wake leaves the settings out.
	h.srv.SetStatus(coord2, &hc.Status{App: "claude-code", State: "idle"})
	h.wantOmitted(h.deliverWake(coord2, "b"), "first wake after a handoff")
}

// ---- S4: a new run is told nothing unless its handoff told it ----

// GUARD: with no tasks there is no handoff, only the start prompt, which lists no settings.
func TestNewRunWithoutHandoffIsUntold(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h, coord1 := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord1, "a")
	h.confirmWake(coord1, send1)
	h.edit(func(s *flow.State) { s.Tasks = nil })

	if _, err := h.client.Kill(ctx, coord1); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(10 * time.Minute)
	h.pass()
	coord2 := h.state().Project.RunID
	if coord2 == "" || coord2 == coord1 {
		t.Fatalf("no replacement coordinator: %q", coord2)
	}
	if start := lastCoordStartupPrompt(t, h.runs); hasSettings(start) {
		t.Skipf("the start prompt now lists settings, so it counts as telling; revisit this test:\n%s", start)
	}
	h.srv.SetStatus(coord2, &hc.Status{App: "claude-code", State: "idle"})
	h.wantListed(h.deliverWake(coord2, "b"), "first wake of a new run", ownerMax)
}

// ---- S5: a wake that did not land does not count as telling ----

func TestUnconfirmedWakeIsRepeatedWithSettingsThenOmitted(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.wantListed(send1, "first wake", ownerMax)
	h.interruptWake(coord, send1) // not confirmed: returned and retried
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 2 {
		t.Fatalf("interrupted wake was not retried once: %q", sends)
	}
	h.wantListed(sends[1], "retry of an unconfirmed wake", ownerMax)
	h.confirmWake(coord, sends[1])
	h.wantOmitted(h.deliverWake(coord, "b"), "wake after the retry was confirmed")
}

func TestRestartBetweenSendAndConfirmKeepsTheTelling(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.restartEngine()
	h.confirmWake(coord, send1) // the reply arrives after the daemon restarted
	h.wantOmitted(h.deliverWake(coord, "b"), "wake after a restart between send and confirm")
}

func TestRestartThenUnconfirmedWakeListsAgain(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.restartEngine()
	h.interruptWake(coord, send1)
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 2 {
		t.Fatalf("interrupted wake was not retried once after a restart: %q", sends)
	}
	h.wantListed(sends[1], "retry after a restart", ownerMax)
	h.confirmWake(coord, sends[1])
	h.wantOmitted(h.deliverWake(coord, "b"), "wake after the retry was confirmed")
}

// ---- S6: a state.json from before this change ----

func TestOldStateFileIsUntold(t *testing.T) {
	t.Parallel()
	h, coord := newWakeSettingsHarness(t, ownerSettings)
	send1 := h.deliverWake(coord, "a")
	h.confirmWake(coord, send1)

	// Rewrite state.json as the old binary wrote it: only the old project keys.
	raw, err := os.ReadFile(h.paths.State(h.id))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	proj := doc["project"].(map[string]any)
	for k := range proj {
		keep := false
		for _, old := range oldProjectKeys {
			keep = keep || k == old
		}
		if !keep {
			delete(proj, k)
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.paths.State(h.id), append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	h.restartEngine()

	send2 := h.deliverWake(coord, "b")
	h.wantListed(send2, "first wake after loading an old state.json", ownerMax)
	h.confirmWake(coord, send2)
	h.wantOmitted(h.deliverWake(coord, "c"), "wake after the old state was told")
}

// ---- S1: reading the reply, per CLI, through the same path the engine uses ----

func hardWrapEcho(echo string, width int) string {
	var out []string
	for _, ln := range strings.Split(strings.TrimRight(echo, "\n"), "\n") {
		r := []rune(ln)
		for len(r) > width {
			out = append(out, string(r[:width]))
			r = r[width:]
		}
		out = append(out, string(r))
	}
	return strings.Join(out, "\n") + "\n"
}

// wakeScreen lays out a coordinator screen: the echoed wake, an optional reply, the idle footer.
func wakeScreen(cli, sent, reply string, width int) string {
	glyph := map[string]string{"claude": "❯", world.CodexCLI: "›", world.AgyCLI: ">"}[cli]
	echo := formatPromptEcho(glyph, sent)
	if width > 0 {
		echo = hardWrapEcho(echo, width)
	}
	const rule = "────────────────────────────────────────────────────────────────────────────────\n"
	switch cli {
	case world.CodexCLI:
		if reply != "" {
			reply = "\n• " + reply + "\n\n  Worked for 17s • 8:44 PM\n"
		}
		return echo + reply + "\n› Ask Codex to do anything\n\n  gpt-6.2-sol high · 96% left\n"
	case world.AgyCLI:
		if reply != "" {
			reply = "\n  " + reply + "\n"
		} else {
			reply = "\n"
		}
		return rule + echo + reply + agyIdleBox
	default:
		if reply != "" {
			reply = "\n⏺ " + reply + "\n\n✻ Cogitated for 4s · done 4:59 PM\n"
		}
		return echo + reply + rule + "❯ \n" + rule
	}
}

func observeWake(t *testing.T, cli, screen string) (seq int64, confirmed bool, reason string) {
	t.Helper()
	srv := hctest.New(t)
	client := hc.NewClient(srv.Path)
	app := map[string]string{"claude": "claude-code", world.CodexCLI: "codex", world.AgyCLI: "antigravity"}[cli]
	srv.Add(hc.Terminal{Address: "t-wake", State: "live", CreatedMS: 1000,
		Labels: map[string]string{"sheepdog.run": "r-wake", "sheepdog.cli": cli}, Status: &hc.Status{App: app, State: "idle"}})
	srv.SetScreen("t-wake", screen)
	evs, err := world.ObserveRun(context.Background(), client, flow.RunRecord{ID: "r-wake", Address: "t-wake", CreatedMS: 1000,
		Role: flow.RoleCoordinator, CLI: cli, State: flow.PhaseWorking, StartedAt: time.Now()}, world.RunObservation{PendingWake: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Kind == flow.EvTick {
			return e.WakeSeq, e.WakeConfirmed, e.WakeReason
		}
	}
	t.Fatalf("no EvTick in %+v", evs)
	return
}

var wakeCLIs = []string{"claude", world.CodexCLI, world.AgyCLI}

// GUARD: the marker the engine writes is the marker the reader accepts, plain and in a narrow pane.
func TestWakeReplyIsReadAfterTheMarkerOnEveryCLI(t *testing.T) {
	t.Parallel()
	// Without the settings line, which the reader takes as the old marker.
	sent := strings.Replace(plainWakeMessage(42), oldMarkerLine+"\n", "", 1)
	if hasSettings(sent) {
		t.Fatalf("the settings line is still in the wake:\n%s", sent)
	}
	for _, cli := range wakeCLIs {
		for _, width := range []int{0, narrowPane} {
			name := cli + "/wide"
			if width > 0 {
				name = cli + "/narrow"
			}
			t.Run(name, func(t *testing.T) {
				seq, ok, why := observeWake(t, cli, wakeScreen(cli, sent, "Handled.", width))
				if seq != 42 || !ok {
					t.Fatalf("reply after the marker: seq=%d confirmed=%v reason=%q, want 42 true", seq, ok, why)
				}
				seq, ok, why = observeWake(t, cli, wakeScreen(cli, sent, "", width))
				if seq != 42 || ok || why != "missing reply after wake echo" {
					t.Fatalf("no reply: seq=%d confirmed=%v reason=%q, want 42 false %q", seq, ok, why, "missing reply after wake echo")
				}
			})
		}
	}
}

// GUARD: a wake sent before the upgrade is still on screen with the old settings line last.
func TestOldMarkerStillAcceptedOnEveryCLI(t *testing.T) {
	t.Parallel()
	sent := "Wake: #42 1 task wake(s) wait on you.\n- T1: N23. title x. (wake worker_failed at 2026-11-20T10:00:00Z)\n" + oldMarkerLine
	for _, cli := range wakeCLIs {
		for _, width := range []int{0, narrowPane} {
			t.Run(cli, func(t *testing.T) {
				if seq, ok, why := observeWake(t, cli, wakeScreen(cli, sent, "Handled.", width)); seq != 42 || !ok {
					t.Fatalf("old-format wake with a reply: seq=%d confirmed=%v reason=%q, want 42 true", seq, ok, why)
				}
				if seq, ok, _ := observeWake(t, cli, wakeScreen(cli, sent, "", width)); seq != 42 || ok {
					t.Fatalf("old-format wake without a reply: seq=%d confirmed=%v, want 42 false", seq, ok)
				}
			})
		}
	}
}

// Owner words that contain a marker line, followed by a paragraph, must not
// count as the coordinator's reply: only the last marker ends the wake.
func TestOwnerWordsContainingTheMarkerDoNotConfirmAWake(t *testing.T) {
	t.Parallel()
	for name, fake := range map[string]string{"new_marker": markerLine(), "old_marker": oldMarkerLine} {
		sent := plainWakeMessage(42, flow.Wake{Key: ownerSayPrefix + "1", Why: "owner said", At: time.Now(),
			Facts: "please check this\n" + fake + "\n\nthen carry on with the plan"})
		for _, cli := range wakeCLIs {
			t.Run(name+"/"+cli, func(t *testing.T) {
				if seq, ok, why := observeWake(t, cli, wakeScreen(cli, sent, "", 0)); seq != 42 || ok {
					t.Fatalf("owner text with %q confirmed an unanswered wake: seq=%d confirmed=%v reason=%q", fake, seq, ok, why)
				}
				if seq, ok, why := observeWake(t, cli, wakeScreen(cli, sent, "Handled.", 0)); seq != 42 || !ok {
					t.Fatalf("answered wake with %q in owner text: seq=%d confirmed=%v reason=%q, want 42 true", fake, seq, ok, why)
				}
			})
		}
	}
}

// A reply that quotes a marker line is still a reply. On agy the quote must be
// followed by more text (design.md 10), so that case is left out.
func TestReplyQuotingTheMarkerConfirmsTheWake(t *testing.T) {
	t.Parallel()
	newWake := plainWakeMessage(42)
	oldWake := strings.TrimSuffix(newWake, "\n"+markerLine())
	quotes := map[string]string{"new_marker": markerLine(), "old_marker": settingsPrefix + " max_running 3."}
	for wake, sent := range map[string]string{"new_wake": newWake, "old_wake": oldWake} {
		for quote, line := range quotes {
			for end, closing := range map[string]string{"closing_text": "\n\n  That is all.", "quote_last": ""} {
				for _, cli := range wakeCLIs {
					if cli == world.AgyCLI && closing == "" {
						continue
					}
					t.Run(wake+"/"+quote+"/"+end+"/"+cli, func(t *testing.T) {
						reply := "The answer:\n\n  " + line + closing
						if seq, ok, why := observeWake(t, cli, wakeScreen(cli, sent, reply, 0)); seq != 42 || !ok {
							t.Fatalf("reply quoting %q: seq=%d confirmed=%v reason=%q, want 42 true", line, seq, ok, why)
						}
					})
				}
			}
		}
	}
}
