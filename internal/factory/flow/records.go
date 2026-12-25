// Package flow holds the engine's records, settings and rule tables. It is
// pure: no I/O and no clock; the time comes in as an argument
// (dev/reference/factory/design.md sections 2.1 and 13).
package flow

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Roles of Slice 1 (design.md 9.1).
const (
	RoleCoordinator = "coordinator"
	RoleWorker      = "worker"
	RoleReviewer    = "reviewer"
)

// Round kinds of slices 2, 11 and 12 (design.md 3, 4.6, 11.7).
const (
	RoundFull, RoundDelta, RoundRetro, RoundPlan = "full", "delta", "retro", "plan"
	RoundSendBack                                = "send_back" // the coordinator's "changes", with a why (design.md 4.9)
)

// Retro and plan-review verdicts and change kinds (design.md 3, 4.6, 7.2, 11.7).
const (
	VerdictShip, VerdictFix, VerdictRedesign, VerdictUnavailable = "ship", "fix", "redesign", "unavailable"
	ChangeKindCheck, ChangeKindBrief                             = "check", "brief"
)

// PlanFindingKinds is the fixed finding-kind set for plan reviews (prompts.md 3.2, 5.2).
var PlanFindingKinds = []string{"delete", "shrink", "merge", "split", "design-first"}

// Plan-finding close reasons (design.md 3, 11.7).
const (
	PlanClosedDropped, PlanClosedAmended     = "dropped", "amended"
	PlanClosedRejected, PlanClosedUnanswered = "rejected", "unanswered"
)

// ParsePlanFindings parses <kind>: <task> <why> lines for tasks under review (design.md 7.2).
func ParsePlanFindings(raw string, tasks []string) (out []PlanFinding, _ error) {
	for line := range strings.Lines(raw) {
		kind, rest, ok := strings.Cut(strings.TrimLeft(line, " \t"), ":")
		if !ok || !slices.Contains(PlanFindingKinds, kind) {
			continue
		}
		task, why, _ := strings.Cut(CleanText(rest), " ")
		if task == "" || why == "" {
			return nil, fmt.Errorf("finding %q must be %s: <task> <why>", CleanText(line), kind)
		}
		if !slices.Contains(tasks, task) {
			return nil, fmt.Errorf("finding names task %q outside this plan review (%s)", task, strings.Join(tasks, ", "))
		}
		out = append(out, PlanFinding{Kind: kind, Task: task, Why: CapRunes(why, MaxActErrRunes)})
	}
	return out, nil
}

// PlanFinding is one finding on a planned task inside a PlanReview (design.md 3, 11.7).
type PlanFinding struct {
	Kind      string `json:"kind"`
	Task      string `json:"task"`
	Why       string `json:"why"`
	Closed    string `json:"closed,omitempty"`
	RejectWhy string `json:"reject_why,omitempty"`
}

// PlanReview is one project-level plan review record (design.md 3, 11.7).
type PlanReview struct {
	N        int           `json:"n"`
	Tasks    []string      `json:"tasks"`
	Reviewer Reviewer      `json:"reviewer,omitempty"`
	Verdict  string        `json:"verdict,omitempty"`
	Why      string        `json:"why,omitempty"`
	Findings []PlanFinding `json:"findings,omitempty"`
	Run      *ReviewRun    `json:"run,omitempty"`
	Started  time.Time     `json:"started,omitempty"`
	At       time.Time     `json:"at,omitempty"`
	Accepted time.Time     `json:"accepted,omitempty"`
}

// RetroCauses is the fixed 8-cause set for retro reports (design.md 7.2, KB-RET-15).
var RetroCauses = []string{
	"task-too-big",
	"wrong-seam",
	"vague-brief",
	"design-needed-first",
	"patch-shaped-fix",
	"worker-model",
	"reviewer-narrow",
	"none",
}

// Retro is one persisted retro outcome on a task, joined to its RoundRetro
// record in Attempt.Rounds by Attempt (1-based) and Round (design.md 3, 7.2).
type Retro struct {
	Attempt               int       `json:"attempt"`
	Round                 int       `json:"round"`
	Cause                 string    `json:"cause"`
	WorkerChange          string    `json:"worker_change"`
	WorkerChangeKind      string    `json:"worker_change_kind"`
	CoordinatorChange     string    `json:"coordinator_change"`
	CoordinatorChangeKind string    `json:"coordinator_change_kind"`
	At                    time.Time `json:"at"`
}

// State is one project's state.json. Seq counts the inputs committed to it.
type State struct {
	Seq      int64    `json:"seq"`
	Project  Project  `json:"project"`
	Settings Settings `json:"settings"`
	Tasks    []Task   `json:"tasks"`
	Asks     []Ask    `json:"asks,omitempty"`
}

// Alert kinds (design.md 6, 7.3).
const (
	AlertNoPool, AlertDisk, AlertConsentPrompt, AlertMainRed                    = "no_pool", "disk", "consent_prompt", "main_red"
	AlertCIStalled, AlertAgentsDown, AlertGitHubUnavailable, AlertHCUnavailable = "ci_stalled", "agents_down", "github_unavailable", "hc_unavailable"
	AlertOwnerAsks                                                              = "owner_asks" // workers' open owner asks hold every slot
)

// Alert is one persisted project alert or outage episode (design.md 6, 7.3).
type Alert struct {
	Kind  string    `json:"kind"`
	Cause string    `json:"cause"`
	At    time.Time `json:"at"`
	Fix   string    `json:"fix,omitempty"`
	Rule  string    `json:"rule,omitempty"`
	Scope string    `json:"scope,omitempty"`
}

func (a Alert) IsStopping() bool {
	return a.Kind == AlertNoPool || a.Kind == AlertDisk || a.Kind == AlertConsentPrompt
}
func StoppingAlert(alerts map[string]Alert) *Alert {
	for _, k := range slices.Sorted(maps.Keys(alerts)) {
		if a := alerts[k]; a.IsStopping() {
			return &a
		}
	}
	return nil
}
func RunLive(id string, r *RunRecord) bool {
	return r != nil && r.State != PhaseEnded || r == nil && id != ""
}
func (p Project) HasAlert(kind string) bool {
	if _, ok := p.Alerts[kind]; ok {
		return true
	}
	for _, a := range p.Alerts {
		if a.Kind == kind {
			return true
		}
	}
	return false
}
func (p Project) CoordSignOutHold() bool {
	a, ok := p.Alerts[AlertAgentsDown]
	return ok && strings.HasPrefix(a.Scope, "signed_out:")
}

// BaseState is the persisted base-branch red spell (design.md 7.3, N38).
type BaseState struct {
	Red     bool      `json:"red,omitempty"`
	Since   time.Time `json:"since,omitempty"`
	SpellID string    `json:"spell_id,omitempty"`
}

// Project is the project record of the skeleton.
type Project struct {
	ID                 string            `json:"id"`
	Folder             string            `json:"folder,omitempty"`
	RepoURL            string            `json:"repo_url,omitempty"`
	Goal               string            `json:"goal,omitempty"`
	Plan               string            `json:"plan,omitempty"`        // id of the assistant's plan that gave the goal
	PlanTasks          int               `json:"plan_tasks,omitempty"`  // task count when Goal was set
	OwnerTrust         bool              `json:"owner_trust,omitempty"` // Claude's record trusted Folder before the factory first ran there and wrote it itself
	Started            bool              `json:"started,omitempty"`
	Finished           bool              `json:"finished,omitempty"`         // J4: project finished with no live coordinator
	RunID              string            `json:"run_id,omitempty"`           // coordinator terminal identity
	RunTokenHash       string            `json:"run_token_sha256,omitempty"` // SHA-256 hex of the coordinator's SHEEPDOG_RUN_TOKEN
	Run                *RunRecord        `json:"run,omitempty"`
	PlanReviewerReady  bool              `json:"-"` // J16's last answer, set by the engine's view only (never stored)
	Acts               []Act             `json:"acts,omitempty"`
	Wakes              []Wake            `json:"wakes,omitempty"` // held until J12 delivers them
	PlanReviews        []PlanReview      `json:"plan_reviews,omitempty"`
	Base               *BaseState        `json:"base,omitempty"`
	NewGoal            bool              `json:"new_goal,omitempty"`            // J4: owner gave a new goal after a plan existed, or to a waiting coordinator
	NewGoalTasks       int               `json:"new_goal_tasks,omitempty"`      // J4: task count when NewGoal was set
	GoalGen            uint64            `json:"goal_gen,omitempty"`            // J4/J12: persisted goal generation, bumped by Start on a new goal
	GoalCmdGen         uint64            `json:"goal_cmd_gen,omitempty"`        // J4: GoalGen of the latest qualifying coordinator command
	CoordDialogStucks  int               `json:"coord_dialog_stucks,omitempty"` // J10: consecutive R29 dialog-stuck ends
	CoordSilentStops   int               `json:"coord_silent_stops,omitempty"`  // J9: consecutive silent coordinator stops
	CoordErrorAt       time.Time         `json:"coord_error_at,omitempty"`      // J8: when coordinator was last told to go on
	CoordErrorTurn     uint64            `json:"coord_error_turn,omitempty"`    // J8: coordinator turn at last go-on tell
	CoordWakeAt        time.Time         `json:"coord_wake_at,omitempty"`       // J9: oldest delivered wake awaiting a turn
	CoordWakesInFlight []Wake            `json:"coord_wakes_in_flight,omitempty"`
	CoordWakeSeq       int64             `json:"coord_wake_seq,omitempty"`
	CoordWakeRetried   bool              `json:"coord_wake_retried,omitempty"` // summary of the in-flight batch
	CoordWakeTurn      uint64            `json:"coord_wake_turn,omitempty"`    // J9: coordinator turn when CoordWakeAt was sent
	CoordLastWakeAt    time.Time         `json:"coord_last_wake_at,omitempty"` // J13: last wake or heartbeat delivered
	CoordTold          string            `json:"coord_told,omitempty"`         // J7/J12: run ID and the settings line that run was told
	WaitKey            string            `json:"wait_key,omitempty"`           // episode key for J4/J6/J7 wait deduplication
	Alerts             map[string]Alert  `json:"alerts,omitempty"`             // active persisted alert/outage episodes (design.md 6, 7.3)
	Invariants         map[string]string `json:"invariants,omitempty"`         // active violation per invariant rule and subject (I1–I5)
	SweepItems         map[string]string `json:"sweep_items,omitempty"`        // active sweep wake key -> probe name
	SweepUnknown       map[string]string `json:"sweep_unknown,omitempty"`      // active unknown sweep probe -> reason
}

// Wake is a held wake for the coordinator (design.md 10, J12): queued once
// per task and key, delivered in one batch when the coordinator is idle.
// Facts are the task's facts when it was queued, built in code.
type Wake struct {
	Key     string    `json:"key"`
	Task    string    `json:"task,omitempty"`
	Why     string    `json:"why"`
	Facts   string    `json:"facts"`
	GoalGen uint64    `json:"goal_gen,omitempty"`
	At      time.Time `json:"at"`
	Retried bool      `json:"retried,omitempty"`
}

// Outcome is one verifiable result of a task (design.md 3, 11.7; prompts.md 3.1):
// what is true when done and how it will be proved (cmd:, test:, or manual:).
type Outcome struct {
	Text     string `json:"text"`
	ProvedBy string `json:"proved_by"`
}

// UnmarshalJSON accepts both {text, proved_by} and legacy plain-string
// outcomes from stored state written before PR 3.2.
func (o *Outcome) UnmarshalJSON(data []byte) error {
	*o = Outcome{}
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &o.Text)
	}
	type alias Outcome
	return json.Unmarshal(data, (*alias)(o))
}

// PriorityUrgent marks a task for priority scheduling and the extra urgent slot (design.md 4.10).
const (
	PriorityUrgent = "urgent"
	TaskKindDesign = "design"
	GateOwner      = "owner"
)

// Task is a planned task. It has no phase field: rows derive where it is.
type Task struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind,omitempty"`
	Gate     string    `json:"gate,omitempty"`
	Brief    string    `json:"brief"`
	Outcomes []Outcome `json:"outcomes"`
	After    []string  `json:"after,omitempty"`
	Priority string    `json:"priority,omitempty"`
	// Scope fields of design.md 3, 11.7 (prompts.md 3.1).
	ForWhom   string `json:"for_whom,omitempty"`
	IfSkipped string `json:"if_skipped,omitempty"`
	Smallest  string `json:"smallest,omitempty"`
	NotDoing  string `json:"not_doing,omitempty"`
	// EstimateLines is the plan's estimate of changed lines (design.md 11.5).
	EstimateLines int                    `json:"estimate_lines"`
	Request       map[string][]Candidate `json:"request,omitempty"`
	SplitFrom     string                 `json:"split_from,omitempty"`
	Done          *Merged                `json:"done,omitempty"`
	Closed        *Closed                `json:"closed,omitempty"`
	Dropped       *Dropped               `json:"dropped,omitempty"`
	Split         *Split                 `json:"split,omitempty"`
	Parked        bool                   `json:"parked,omitempty"`
	Unreviewed    bool                   `json:"unreviewed,omitempty"`
	HoldWhy       string                 `json:"hold_why,omitempty"`
	HoldKey       string                 `json:"hold_key,omitempty"`
	LastRow       string                 `json:"last_row,omitempty"`
	Recaps        []Recap                `json:"recaps,omitempty"`
	Retros        []Retro                `json:"retros,omitempty"`
	Acts          []Act                  `json:"acts,omitempty"`
	Attempts      []Attempt              `json:"attempts"`
}

// CIFail records the first time a task commit was observed with a failing check run (N13).
type CIFail struct {
	Head string    `json:"head"`
	At   time.Time `json:"at"`
}

// Merged is the done mark: the task's PR merged at this commit.
type Merged struct {
	MergedCommit string `json:"merged_commit"`
}

// Closed marks a task closed without a merge.
type Closed struct {
	Why string `json:"why"`
}

// Dropped marks a task dropped by the coordinator (design.md 3, 4.9).
type Dropped struct {
	Why string `json:"why"`
}

// Split marks a task split into child tasks (design.md 3, 4.9).
type Split struct {
	Children []string `json:"children"`
}

// Recap is a non-convergence or limit stop waiting on the coordinator (design.md 3).
type Recap struct {
	Trigger string         `json:"trigger"`
	Allowed []string       `json:"allowed"`
	Decided *RecapDecision `json:"decided,omitempty"`
	Amended bool           `json:"amended,omitempty"` // a plan amend changed the brief or outcomes since it opened
}

// RecapDecision is the coordinator's decision closing a recap.
type RecapDecision struct {
	Choice string    `json:"choice"`
	Why    string    `json:"why"`
	At     time.Time `json:"at,omitempty"`
}

// Recap choices and triggers (design.md 4.3, 4.9).
const (
	ChoiceContinue = "continue"
	TriggerReview  = "review"
	TriggerSize    = "size"
	TriggerCI      = "ci"
	TriggerTime    = "time"
	TriggerOwnerNo = "owner_no"
)

// SizeRecapAllowed is a size recap's choices: continue only while the task
// has used fewer than continues_per_task and this attempt's newest counted
// retro verdict is not FIX (design.md 4.3, KB-RET-4).
func SizeRecapAllowed(t Task, s Settings) []string {
	if a := OpenAttempt(t); a != nil {
		if rs := AttemptRetros(*a); len(rs) > 0 && rs[len(rs)-1].Verdict == VerdictFix {
			return []string{"split", "new", "drop"}
		}
	}
	used := 0
	for _, r := range t.Recaps {
		if r.Decided != nil && r.Decided.Choice == ChoiceContinue {
			used++
		}
	}
	if used < s.ContinuesPerTask {
		return []string{ChoiceContinue, "split", "new", "drop"}
	}
	return []string{"split", "new", "drop"}
}

// Ended reports whether t carries a terminal mark (design.md 4.1, N1).
func Ended(t Task) bool {
	return t.Done != nil || t.Closed != nil || t.Dropped != nil || t.Split != nil
}

// OpenRecap returns t's undecided recap, or nil when none is open.
func OpenRecap(t Task) *Recap {
	for i := len(t.Recaps) - 1; i >= 0; i-- {
		if t.Recaps[i].Decided == nil {
			return &t.Recaps[i]
		}
	}
	return nil
}

// Attempt is one try at a task, from its base commit.
type Attempt struct {
	BaseCommit   string     `json:"base_commit"`
	Branch       string     `json:"branch"`
	Worktree     string     `json:"worktree"`
	PR           int        `json:"pr"`
	RunID        string     `json:"run_id"`                     // the run's terminal identity
	RunTokenHash string     `json:"run_token_sha256,omitempty"` // SHA-256 hex of the run's SHEEPDOG_RUN_TOKEN
	Run          *RunRecord `json:"run,omitempty"`
	Review       *ReviewRun `json:"review,omitempty"`
	Ready        []Ready    `json:"ready"`
	Rejects      []Reject   `json:"rejects,omitempty"`
	Rounds       []Round    `json:"rounds"`
	Overrides    []Override `json:"overrides,omitempty"`
	Accepts      []Accept   `json:"accepts"`
	Acts         []Act      `json:"acts"`
	Restarts     int        `json:"restarts,omitempty"`
	Held         []string   `json:"held,omitempty"`
	HandoffPools []string   `json:"handoff_pools,omitempty"`
	// NothingToChange is the worker's reason for "nothing to change"; a later
	// ready or send-back clears it (design.md 3.2).
	NothingToChange string `json:"nothing_to_change,omitempty"`
	// Boundary is how many rounds were recorded when a plan amend last
	// changed the brief or outcomes: those rounds no longer cover (design.md 3.1).
	Boundary int    `json:"boundary,omitempty"`
	Closed   string `json:"closed,omitempty"` // the note a recap's "new" closed this attempt with
	// SizeCap is N12's limit on changed lines at the tip (design.md 3, 11.5).
	SizeCap int `json:"size_cap"`
	// MergeOnly are H's moves to a tip or PR head that was ahead of it by
	// merges of the base only (N20, N40, design.md 3.1), in order.
	MergeOnly []Advance `json:"merge_only,omitempty"`
	// CIFails records distinct commits of this attempt seen with a failing check run (N13).
	CIFails       []CIFail       `json:"ci_fails,omitempty"`
	PendingChecks *PendingChecks `json:"pending_checks,omitempty"`
	// Working is accumulated PhaseWorking time in this attempt since the last recap decision (N14).
	Working time.Duration `json:"working,omitempty"`
}

// PendingChecks records the first observation of a pending spell at a PR head.
type PendingChecks struct {
	Head  string    `json:"head"`
	Since time.Time `json:"since"`
}

// Advance is one merge_only move of H, observed with git when it was made.
type Advance struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// OpenAttempt is t's current attempt, or nil before the first or once a
// recap's "new" closed it.
func OpenAttempt(t Task) *Attempt {
	if n := len(t.Attempts); n > 0 && t.Attempts[n-1].Closed == "" {
		return &t.Attempts[n-1]
	}
	return nil
}

// Counted is a's rounds after its boundary: the only ones that can cover.
func Counted(a Attempt) []Round { return a.Rounds[min(a.Boundary, len(a.Rounds)):] }

// ReviewRun is the active reviewer run started for the attempt's next round.
type ReviewRun struct {
	RunID        string        `json:"run_id,omitempty"`
	RunTokenHash string        `json:"run_token_sha256,omitempty"`
	Run          *RunRecord    `json:"run,omitempty"`
	Round        int           `json:"round"`
	Kind         string        `json:"kind,omitempty"`
	Head         string        `json:"head"`
	Code         string        `json:"code"`
	Reviewer     Reviewer      `json:"reviewer"`
	Retries      int           `json:"retries,omitempty"`
	FailedModels []string      `json:"failed_models,omitempty"`
	RefusalSent  bool          `json:"refusal_sent,omitempty"`
	Age          time.Duration `json:"age,omitempty"`
}

// Role returns RoleRetro, RolePlanReviewer, or RoleReviewer for a review slot.
func (r *ReviewRun) Role() string {
	switch {
	case r != nil && r.Kind == RoundRetro:
		return RoleRetro
	case r != nil && r.Kind == RoundPlan:
		return RolePlanReviewer
	default:
		return RoleReviewer
	}
}

func (p Project) lastPlanReview() *PlanReview {
	if n := len(p.PlanReviews); n > 0 {
		return &p.PlanReviews[n-1]
	}
	return nil
}

// PlanReviewHold says what J16 waits for before it starts the next plan review ("" if it is not
// holding): it starts one only when the coordinator is idle, and only when a plan reviewer resolves.
func (p Project) PlanReviewHold(s Settings) string {
	pr := p.lastPlanReview()
	if s.PlanReviewRounds == 0 || !p.PlanReviewerReady || pr != nil && pr.Accepted.IsZero() {
		return ""
	}
	switch {
	case p.Run == nil || p.Run.State == PhaseEnded:
		return "start"
	case p.Run.State == PhaseWorking:
		return "finish its turn"
	case p.Run.State == PhaseIdle:
		return ""
	}
	return "be ready"
}

// OpenPlanFindings returns the open findings on p's newest unaccepted plan review.
func OpenPlanFindings(p Project) (out []PlanFinding) {
	if pr := p.lastPlanReview(); pr != nil && pr.Accepted.IsZero() {
		for _, f := range pr.Findings {
			if f.Closed == "" {
				out = append(out, f)
			}
		}
	}
	return out
}

// Proof is one outcome's evidence attached to a ready report (design.md 3, 7.2):
// either a command run by the report client or a manual artifact path.
type Proof struct {
	Outcome    string `json:"outcome"`
	Command    string `json:"command,omitempty"`
	Exit       int    `json:"exit"`
	OutputPath string `json:"output_path,omitempty"`
	Artifact   string `json:"artifact,omitempty"`
}

// Ready is the worker's "done at this commit".
type Ready struct {
	Head    string  `json:"head"`
	Proofs  []Proof `json:"proofs,omitempty"`
	Touched string  `json:"touched,omitempty"`
	Skipped *string `json:"skipped,omitempty"`
}

// Reject is the worker's rejection of every finding of a reviewer's round at
// Head with no new commit (design.md 3: "A reject is not a round").
type Reject struct {
	Head  string `json:"head"`
	Round int    `json:"round"`
	Why   string `json:"why"`
}

// Reviewer names who reviewed a round.
type Reviewer struct {
	CLI    string `json:"cli"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// Round is one review round (kind: full, delta, retro or send_back).
type Round struct {
	N               int      `json:"n"`
	Kind            string   `json:"kind"`
	Head            string   `json:"head"`
	Reviewer        Reviewer `json:"reviewer"`
	Verdict         string   `json:"verdict"`
	Majors          int      `json:"majors"`
	SelfCheckMisses *int     `json:"self_check_misses,omitempty"`
	Class           string   `json:"class,omitempty"`
	Deletable       string   `json:"deletable,omitempty"`
	NotRun          string   `json:"not_run,omitempty"`
	ReportPath      string   `json:"report_path"`
	Why             string   `json:"why,omitempty"` // a send-back's reason
}

// FirstLookPassRate returns how many tasks passed their first reviewed round
// and how many tasks have at least one reviewed round (design.md 11.2,
// prompts.md 1.2). Coordinator send-backs are not reviewed rounds.
func FirstLookPassRate(tasks []Task) (passed, reviewed int) {
	for _, t := range tasks {
	attempts:
		for _, a := range t.Attempts {
			for _, r := range a.Rounds {
				if !isReviewerRound(r) {
					continue
				}
				reviewed++
				if r.Verdict == VerdictPass {
					passed++
				}
				break attempts
			}
		}
	}
	return passed, reviewed
}

// Override records the owner's yes to an override card for this task at the
// commit and checks state the card showed (design.md 3, 4.3b, plan.md 7.1).
type Override struct {
	Head        string `json:"head"`
	ChecksShown Checks `json:"checks_shown"`
	Spent       bool   `json:"spent,omitempty"`
	ProofID     string `json:"proof_id,omitempty"`
}

// Accept records that the bar (or an override) accepted a commit.
type Accept struct {
	Head    string   `json:"head"`
	By      string   `json:"by"` // bar or override
	Rounds  []int    `json:"rounds"`
	Waived  []string `json:"waived,omitempty"`
	ProofID string   `json:"proof_id,omitempty"`
}

// Failure classes and retry marker of section 8 (design.md 4.9, 8).
const (
	ClassTransient, ClassSettled, ClassTimeout, AskRetry = "transient", "settled", "timeout", "retry"
	MaxActErrRunes                                       = 500
)

// Act is one entry of the engine's own ledger: a thing it did or tried.
type Act struct {
	Key       string    `json:"key"`
	Result    string    `json:"result"`
	Class     string    `json:"class,omitempty"`
	Err       string    `json:"err,omitempty"`
	Uncounted bool      `json:"uncounted,omitempty"`
	Tries     int       `json:"tries,omitempty"`
	At        time.Time `json:"at"`
}

// CleanText collapses whitespace and control/format characters to single spaces.
func CleanText(raw string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, raw)), " ")
}

// CapRunes truncates s to at most limit runes.
func CapRunes(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

// CleanErr cleans and caps an act's error text for storing and wakes.
func CleanErr(raw string) string { return CapRunes(CleanText(raw), MaxActErrRunes) }

// SinceRetry returns the acts recorded after the latest retry act (or all acts).
func SinceRetry(acts []Act) []Act {
	for i := len(acts) - 1; i >= 0; i-- {
		if acts[i].Key == AskRetry {
			return acts[i+1:]
		}
	}
	return acts
}

func actFailures(acts []Act, key string) (last, cause *Act, tries, counted int, settled bool) {
	s := SinceRetry(acts)
	for i := len(s) - 1; i >= 0; i-- {
		switch {
		case s[i].Key != key:
		case s[i].Result != "failed":
			if last == nil {
				last = &s[i]
			}
			return last, cause, tries, counted, settled
		default:
			if last == nil {
				last = &s[i]
			}
			tries += max(1, s[i].Tries)
			if !s[i].Uncounted {
				if cause == nil {
					cause = &s[i]
				}
				counted, settled = counted+1, settled || s[i].Class == ClassSettled
			}
		}
	}
	return last, cause, tries, counted, settled
}

// ActRetry returns the latest act and the number of tries since success or retry.
func ActRetry(acts []Act, key string) (last *Act, tries int) {
	last, _, tries, _, _ = actFailures(acts, key)
	return last, tries
}

func doneActs(acts []Act, key string) []Act {
	if strings.HasPrefix(key, AskMerge+"@") || strings.HasPrefix(key, AskUpdateBranch+"@") || strings.HasPrefix(key, AskTellDiverged+"@") ||
		strings.HasPrefix(key, AskNudgeReview+"@") || strings.HasPrefix(key, AskStopReview+"@") ||
		strings.HasPrefix(key, AskNudgeRetro+"@") || strings.HasPrefix(key, AskStopRetro+"@") {
		return SinceRetry(acts)
	}
	return acts
}

// Exhausted reports whether key has hit ensure_failures in a row or a settled
// failure since the last success or retry (design.md 8, N5).
func Exhausted(acts []Act, key string, s Settings) bool {
	_, _, _, n, settled := actFailures(acts, key)
	return settled || n > 0 && n >= s.EnsureFailures
}

// HasExhausted reports whether any key in acts is currently exhausted
// (design.md 8, N5).
func HasExhausted(acts []Act, s Settings) bool {
	seen := map[string]bool{}
	for i := len(acts) - 1; i >= 0 && acts[i].Key != AskRetry; i-- {
		k := acts[i].Key
		if acts[i].Result == "failed" && !seen[k] {
			seen[k] = true
			if Exhausted(acts, k, s) {
				return true
			}
		}
	}
	return false
}

// Done reports whether an act with key succeeded ("done").
func Done(acts []Act, key string) bool {
	for _, a := range acts {
		if a.Key == key && a.Result == "done" {
			return true
		}
	}
	return false
}

// Count is how many times key was tried, whatever the result.
func Count(acts []Act, key string) int {
	n := 0
	for _, a := range acts {
		if a.Key == key {
			n++
		}
	}
	return n
}

// LastAct returns the newest act with key, or nil if none exists.
func LastAct(acts []Act, key string) *Act {
	for i := len(acts) - 1; i >= 0; i-- {
		if acts[i].Key == key {
			return &acts[i]
		}
	}
	return nil
}
