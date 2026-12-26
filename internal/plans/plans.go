// Package plans keeps the plans an assistant proposed until the person starts or
// declines them (dev/design/0019-connect-assistants.md, section 6). A waiting plan's
// words go nowhere: this package has no logger, no orchestrator, no voice and no push.
// It only tells Store.Arrived that a plan came in.
package plans

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// The limits. Characters are counted after cleaning, maxBytes before it.
const (
	maxBytes   = 64 << 10
	maxTitle   = 80
	maxText    = 8000
	maxDone    = 8
	maxDoneLen = 200
	maxGap     = 40 // spaces in a row
	maxWaiting = 5  // on this computer
	maxPerHour = 10 // per connection
	maxFile    = 32 << 20
	waitFor    = 14 * 24 * time.Hour
	keepFor    = 90 * 24 * time.Hour // a plan that is over
)

// State is where a plan stands. Starting is saved before anything starts, so a
// daemon that dies during Start leaves it behind and never starts twice.
type State string

const (
	Waiting  State = "waiting"
	Starting State = "starting"
	Started  State = "started"
	Declined State = "declined"
	Expired  State = "expired"
)

// How the person starts a plan.
const (
	AsFactory = "factory"
	AsAgent   = "agent"
)

// Draft is a plan as it arrives. Connection and Source come from the daemon, never
// from the assistant's words: Source is what the card says it is from.
type Draft struct {
	Connection string   `json:"connection"`
	Source     string   `json:"source"`
	Folder     string   `json:"folder"`
	Repo       string   `json:"repo,omitempty"` // owner/name on GitHub; Folder is then where Start puts it (repo.go)
	Title      string   `json:"title"`
	Text       string   `json:"text,omitempty"`
	DoneWhen   []string `json:"done_when,omitempty"`
	Files      []Listed `json:"files,omitempty"`
}

// Plan is one kept plan. Its words are cleaned once, on arrival, and never change.
type Plan struct {
	ID string `json:"id"`
	Draft
	State     State     `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	ChangedAt time.Time `json:"changed_at"`
	As        string    `json:"as,omitempty"`
	Added     []File    `json:"added,omitempty"`
	FileSeq   int       `json:"file_seq,omitempty"` // the last File.N given
	Result

	filesDir string // the store's, set by Start for Goal
}

// Result is what a start made: a factory project or an agent's pane.
type Result struct {
	Project string `json:"project,omitempty"`
	PaneID  string `json:"pane_id,omitempty"`
}

// Inbox is all the assistants' tools get: propose and read, nothing else.
type Inbox interface {
	Propose(d Draft) (Plan, error)
	Read(connection, id string) (Plan, error)
}

var _ Inbox = (*Store)(nil)

// Fingerprint names all that is on the card: the words, the folder, the repository and the
// files that were added. Start takes only the one that was shown.
func (p Plan) Fingerprint() string { return hashOf(p.words(), p.Added) }

// words names only what the assistant sent: the same plan sent again is the same card,
// whatever was added to it since.
func (p Plan) words() string { return hashOf(p.Folder, p.Repo, p.Title, p.Text, p.DoneWhen, p.Files) }

func hashOf(parts ...any) string {
	b, _ := json.Marshal(parts)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Goal is what runs after Start. The id is made after the plan's text, so the text
// cannot close the marks around it early. The repository's name is the assistant's
// word too, so it stands inside them.
func (p Plan) Goal() string {
	repo := ""
	if p.Repo != "" {
		repo = "\n\nGitHub repository: " + p.Repo
	}
	return factory.PlanGoal(p.ID, p.Title, p.Text+"\n\nDone when:\n- "+strings.Join(p.DoneWhen, "\n- ")+repo+p.listedNames()) + p.filesNote()
}

var longGap = regexp.MustCompile(fmt.Sprintf(`[\t\p{Zs}]{%d,}`, maxGap))

// clean removes what a person cannot see, by Unicode category, so that what is
// shown is what is sent. Runs of blank lines become one, and a long gap maxGap spaces.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r == '\r' || unicode.In(r, unicode.Zl, unicode.Zp):
			return '\n'
		case r == 0x2800: // the empty braille cell: no Unicode property says that it is blank
			return ' '
		case r == utf8.RuneError, !unicode.IsGraphic(r), unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return -1 // IsGraphic is false for control, format, private-use and unassigned
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = longGap.ReplaceAllString(strings.TrimRightFunc(line, unicode.IsSpace), strings.Repeat(" ", maxGap)); line != "" || len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, line)
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }

func refuse(code, format string, a ...any) error {
	return &factory.Refusal{Code: code, Why: fmt.Sprintf(format, a...)}
}

// accept cleans d and checks its size. A refusal never repeats the plan's words.
func accept(d Draft) (Draft, error) {
	size := len(d.Title) + len(d.Text) + len(strings.Join(d.DoneWhen, ""))
	for _, f := range d.Files {
		size += len(f.Name) + len(f.SHA256) + len(f.Note)
	}
	if size > maxBytes {
		return d, refuse("too_long", "The plan is over 64 KB.")
	}
	d.Source, d.Title, d.Text = oneLine(d.Source), oneLine(d.Title), clean(d.Text)
	var done []string
	for _, l := range d.DoneWhen {
		if l = oneLine(l); l != "" {
			done = append(done, l)
		}
		if utf8.RuneCountInString(l) > maxDoneLen {
			return d, refuse("too_long", "A done_when line has at most %d characters.", maxDoneLen)
		}
	}
	d.DoneWhen = done
	var err error
	if d.Files, err = acceptFiles(d.Files); err != nil {
		return d, err
	}
	if d.Repo != "" {
		if err := checkRepo(d.Repo); err != nil {
			return d, err
		}
	}
	switch {
	case d.Connection == "" || d.Source == "" || !filepath.IsAbs(d.Folder):
		return d, refuse("bad_plan", "The plan needs a connection, a source and a folder.")
	case d.Title == "" || d.Text == "" || len(done) == 0:
		return d, refuse("bad_plan", "The plan needs a title, a text and at least one done_when line.")
	case utf8.RuneCountInString(d.Title) > maxTitle || utf8.RuneCountInString(d.Text) > maxText || len(done) > maxDone:
		return d, refuse("too_long", "A plan has at most %d characters of title, %d of text and %d done_when lines.", maxTitle, maxText, maxDone)
	}
	return d, nil
}

// Store is the plans of this computer, in one file with mode 0600.
type Store struct {
	// Arrived, when set, is told of each new plan; set it before the store is used. It runs
	// under the store's lock: calling back into the store deadlocks, and it must not block.
	Arrived func(Plan)

	path    string
	files   string // <dataDir>/plan-files, absolute
	blocked func(folder string) error

	mu    sync.Mutex
	plans []Plan
	busy  map[string]bool // a start running in this process
	left  map[string]bool // of those, the ones whose connection ended meanwhile
}

// Open reads <dataDir>/plans.json ("" keeps plans in memory). blocked says why a
// folder cannot take a plan now, from stored state only.
func Open(dataDir string, blocked func(folder string) error) (*Store, error) {
	s := &Store{blocked: blocked, busy: map[string]bool{}, left: map[string]bool{}}
	if dataDir == "" {
		return s, nil
	}
	s.path = filepath.Join(dataDir, "plans.json")
	var err error
	if s.files, err = filepath.Abs(filepath.Join(dataDir, "plan-files")); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(s.path); err == nil && fi.Size() > maxFile {
		return nil, fmt.Errorf("%s is over %d MB", s.path, maxFile>>20)
	}
	switch err := factory.ReadJSON(s.path, &s.plans); {
	case os.IsNotExist(err):
	case err != nil:
		return nil, err
	case s.plans == nil: // the file says null: this package writes [] for no plans
		return nil, fmt.Errorf("%s holds no list of plans", s.path)
	}
	return s, nil
}

// Check is what doctor says of a plans.json that Open refuses; nothing when it can be read.
func Check(dataDir string) []onboard.Result {
	if _, err := Open(dataDir, nil); err != nil {
		return []onboard.Result{{Name: "plans", Status: onboard.Warn, Detail: "no plan can be sent, shown or started: " + strings.TrimPrefix(err.Error(), "factory: "),
			Fix: "move " + filepath.Join(dataDir, "plans.json") + " away, then run sheepdog restart; Sheepdog then forgets the plans in it"}}
	}
	return nil
}

// saveLocked makes next the stored plans, on disk first.
func (s *Store) saveLocked(next []Plan) error {
	if s.path != "" {
		if err := factory.WriteJSON(s.path, next); err != nil {
			return err
		}
	}
	s.plans = next
	s.sweepLocked(next)
	return nil
}

// currentLocked is a copy of the plans as of now: old waiting ones expired, long
// finished ones gone.
func (s *Store) currentLocked() []Plan {
	now := time.Now()
	out := make([]Plan, 0, len(s.plans)+1)
	for _, p := range s.plans {
		if p.State == Waiting && now.Sub(p.CreatedAt) >= waitFor {
			p.State, p.ChangedAt = Expired, p.CreatedAt.Add(waitFor)
		}
		if p.State == Waiting || p.State == Starting || now.Sub(p.ChangedAt) < keepFor {
			out = append(out, p)
		}
	}
	return out
}

// idPrefix begins every plan's id, and so the name of its folder of files.
const idPrefix = "pln-"

// Propose keeps d as a waiting plan. The same plan sent again while it waits is
// the same card.
func (s *Store) Propose(d Draft) (Plan, error) {
	d, err := accept(d)
	if err != nil {
		return Plan{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	p := Plan{ID: idPrefix + strings.ToLower(rand.Text()[:16]), Draft: d, State: Waiting, CreatedAt: now, ChangedAt: now}
	cur, open, recent := s.currentLocked(), 0, 0
	for _, q := range cur {
		if q.State == Waiting || q.State == Starting {
			if q.Connection == p.Connection && q.words() == p.words() {
				return q, nil
			}
			open++
		}
		if q.Connection == p.Connection && now.Sub(q.CreatedAt) < time.Hour {
			recent++
		}
	}
	switch {
	case open >= maxWaiting:
		return Plan{}, refuse("too_many", "%d plans already wait in Sheepdog. Start or decline one there first.", open)
	case recent >= maxPerHour:
		return Plan{}, refuse("too_many", "At most %d plans an hour. Try again later.", maxPerHour)
	}
	if err := s.blocked(p.Folder); err != nil {
		return Plan{}, err
	}
	if err = s.saveLocked(append(cur, p)); err == nil && s.Arrived != nil {
		s.Arrived(p)
	}
	return p, err
}

// List is every kept plan, newest first.
func (s *Store) List() []Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.currentLocked()
	s.sweepLocked(out)
	slices.Reverse(out)
	return out
}

func find(ps []Plan, id string) (int, error) {
	if i := slices.IndexFunc(ps, func(p Plan) bool { return p.ID == id }); i >= 0 {
		return i, nil
	}
	return -1, refuse("not_found", "No such plan.")
}

// Get is the person's view of one plan.
func (s *Store) Get(id string) (Plan, error) {
	ps := s.List()
	i, err := find(ps, id)
	if err != nil {
		return Plan{}, err
	}
	return ps[i], nil
}

// Read is a connection's view: another connection's plan does not exist.
func (s *Store) Read(connection, id string) (Plan, error) {
	p, err := s.Get(id)
	if err == nil && p.Connection != connection {
		return Plan{}, refuse("not_found", "No such plan.")
	}
	return p, err
}

// Choice is what the person pressed. Again says they looked after a start that
// was cut off, and want to press once more.
type Choice struct {
	Fingerprint string `json:"fingerprint"`
	As          string `json:"as"`
	Kind        string `json:"kind"` // the agent program, for AsAgent
	Again       bool   `json:"again"`
	Repo        string `json:"repo"`  // the repository the card showed: an app that knows none sends none
	Files       int    `json:"files"` // how many added files the card showed: an app that shows none sends none
}

// openLocked finds a plan the person can still decide on.
func (s *Store) openLocked(id string) ([]Plan, int, error) {
	cur := s.currentLocked()
	i, err := find(cur, id)
	switch {
	case err != nil:
	case s.busy[id]:
		err = refuse(flow.RefuseClosed, "This plan is starting now.")
	case cur[i].State != Waiting && cur[i].State != Starting:
		err = refuse(flow.RefuseClosed, "This plan is already %s.", cur[i].State)
	}
	return cur, i, err
}

// Start runs run once for the plan with the shown words. The caller has checked
// that a paired device asks. An error from run puts the plan back where it was: after
// a start that was cut off, that is Starting, because the first one may still run.
func (s *Store) Start(id string, c Choice, run func(Plan) (Result, error)) (Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, i, err := s.openLocked(id)
	switch {
	case err != nil:
		return Plan{}, err
	case c.As != AsFactory && c.As != AsAgent, (c.As == AsAgent) != (c.Kind != ""): // herdr knows the kinds: supervisor.UserNewAgent
		return Plan{}, refuse("bad_choice", "Start the plan as a factory, or as an agent of one kind.")
	case c.Fingerprint != cur[i].Fingerprint():
		return Plan{}, refuse("plan_changed", "This is not the text on your screen. Open the plan again.")
	case c.Repo != cur[i].Repo:
		return Plan{}, refuse(RefuseRepoShown, "This app does not show that Start clones a repository. Update the app or reload the page, then open the plan again.")
	case c.Files != len(cur[i].Added):
		return Plan{}, refuse(RefuseFilesShown, "This app does not show the files that came with this plan. Update the app or reload the page, then open the plan again.")
	case cur[i].State == Starting && !c.Again:
		return Plan{}, refuse("start_unclear", "Sheepdog stopped while this plan was starting. Look whether it runs before you press Start again.")
	}
	if err := s.filesAsAdded(cur[i]); err != nil {
		return Plan{}, err
	}
	before := cur[i]
	cur[i].State, cur[i].As, cur[i].ChangedAt = Starting, c.As, time.Now()
	if err := s.saveLocked(cur); err != nil {
		return Plan{}, err
	}
	p := cur[i]
	p.filesDir = s.files
	var res Result
	gone := false
	func() {
		s.busy[id] = true
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.busy, id)
			gone = s.left[id]
			delete(s.left, id)
		}()
		res, err = run(p)
	}()
	p.State, p.Result, p.ChangedAt = Started, res, time.Now()
	if err != nil {
		p.State, p.As, p.Result = before.State, before.As, Result{}
		if gone && p.State == Waiting { // as DeclineFrom does with one that waits
			p.State = Declined
		}
	}
	cur = slices.Clone(s.plans)
	if i, ferr := find(cur, id); ferr == nil {
		cur[i] = p
	}
	if serr := s.saveLocked(cur); err == nil {
		err = serr
	}
	return p, err
}

// Decline ends a plan nobody will start.
func (s *Store) Decline(id string) (Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, i, err := s.openLocked(id)
	if err != nil {
		return Plan{}, err
	}
	cur[i].State, cur[i].ChangedAt = Declined, time.Now()
	return cur[i], s.saveLocked(cur)
}

// DeclineFrom ends what still waits from a connection that is over, and says which. One the
// person pressed Start for stays, unless that start fails.
func (s *Store) DeclineFrom(connection string) (ids []string, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.currentLocked()
	for i, p := range cur {
		if p.Connection == connection && p.State == Waiting {
			cur[i].State, cur[i].ChangedAt = Declined, time.Now()
			ids = append(ids, p.ID)
		}
		if p.Connection == connection && s.busy[p.ID] {
			s.left[p.ID] = true
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if err := s.saveLocked(cur); err != nil {
		return nil, err
	}
	return ids, nil
}

// Advice is the card's recommendation with its reason.
type Advice struct {
	Recommend string `json:"recommend"`
	Reason    string `json:"reason"`
	Fix       string `json:"fix,omitempty"`
}

// Advise is the rule: factory when the checks pass and there are two or more
// results to reach, otherwise one agent. A full disk only warns, but the factory waits for
// space; a failed check comes before it.
func (p Plan) Advise(checks []onboard.Result) Advice {
	if i := slices.IndexFunc(checks, func(r onboard.Result) bool { return r.Status == onboard.Fail }); i >= 0 {
		return Advice{AsAgent, "The factory cannot start here: " + checks[i].Name + ": " + checks[i].Detail, checks[i].Fix}
	}
	if i := slices.IndexFunc(checks, func(r onboard.Result) bool { return r.Name == factory.DiskCheck }); i >= 0 {
		full := strings.TrimSuffix(checks[i].Detail, factory.DiskHolds)
		return Advice{AsAgent, "The " + full + ", so the factory would wait. One agent can start.", checks[i].Fix}
	}
	if len(p.DoneWhen) < 2 {
		return Advice{Recommend: AsAgent, Reason: "There is one result to reach."}
	}
	return Advice{Recommend: AsFactory, Reason: fmt.Sprintf("The checks pass and there are %d results to reach. It merges what passes review.", len(p.DoneWhen))}
}
