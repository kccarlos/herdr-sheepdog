package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

// fakeRepos counts the looks and clones, and answers err. run, when set, is the clone.
type fakeRepos struct {
	looks, gets int
	there       bool
	err         error
	run         func(context.Context)
}

func (f *fakeRepos) Sweep() {}
func (f *fakeRepos) There(context.Context, plans.Plan) (bool, error) {
	f.looks++
	return f.there, f.err
}
func (f *fakeRepos) Get(ctx context.Context, _ plans.Plan) error {
	f.gets++
	if f.run != nil {
		f.run(ctx)
	}
	return f.err
}

// checkedFactory passes every check and starts plans, or answers err.
type checkedFactory struct {
	*factory.Engine
	checks  int
	results []onboard.Result
	silent  bool
	trust   error
	err     error
}

func (f *checkedFactory) PlanBlocked(string) error { return nil }
func (f *checkedFactory) CheckStart(string, map[string]string) ([]onboard.Result, error) {
	f.checks++
	return f.results, nil
}
func (f *checkedFactory) ClaudeTrust(string) (bool, error) { return f.silent, f.trust }
func (f *checkedFactory) StartPlan(_, _, _ string, repo bool) (string, error) {
	if !repo {
		return "", errors.New("started without the rule for repositories")
	}
	return "p1", errors.Join(f.trust, f.err)
}

// A plan that names a repository: no clone before a paired device presses Start in an app that
// shows it, a failed clone starts nothing, and the name is in no event.
func TestPlanWithARepository(t *testing.T) {
	const canary = "zanzibarquokka"
	repo, folder := "octocat/"+canary, "/code/"+canary
	f := newBrowserEnrolFixture(t, nil)
	store, err := plans.Open(f.dir, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	repos, agents, eng := &fakeRepos{}, &fakeAgents{}, &checkedFactory{
		Engine: factory.New(factory.Paths{DataDir: t.TempDir()}, nil),
		trust:  &factory.Refusal{Code: plans.RefuseRepo, Why: "Look first."}, // which stops no single agent: Claude asks
	}
	f.srv.deps.Plans, f.srv.deps.Repos, f.srv.deps.Supervisor, f.srv.deps.Factory = store, repos, agents, eng
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	propose := func(title string) plans.Plan {
		d := planDraft(folder, title)
		d.Repo = repo
		p, err := store.Propose(d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	post := func(p plans.Plan, action, ticket string, c plans.Choice, want int, has string) {
		t.Helper()
		c.Fingerprint = p.Fingerprint()
		if w := f.doLoopback(http.MethodPost, "/api/plans/"+p.ID+"/"+action, c, ticket); w.Code != want || !strings.Contains(w.Body.String(), has) {
			t.Fatalf("%s = %d %s, want %d %s", action, w.Code, w.Body, want, has)
		}
	}
	p := propose("one")
	if card := f.doLoopback(http.MethodGet, "/api/plans/"+p.ID, nil, ticket); !strings.Contains(card.Body.String(), `"repo": "`+repo+`"`) || repos.looks != 0 {
		t.Fatalf("the card = %s, %d looks", card.Body, repos.looks)
	}
	post(p, "check", ticket, plans.Choice{}, 200, "only after Start has cloned it")
	if eng.checks != 0 {
		t.Error("the factory's checks ran in a folder that is not there")
	}
	agent, old := plans.Choice{As: plans.AsAgent, Kind: "claude", Repo: repo}, plans.Choice{As: plans.AsAgent, Kind: "claude"}
	post(p, "start", "", agent, 403, "proof_required")
	post(p, "start", ticket, old, 409, plans.RefuseRepoShown)
	if repos.gets != 0 {
		t.Fatal("cloned for this computer, or for an app that shows no repository")
	}
	repos.err = &factory.Refusal{Code: plans.RefuseRepo, Why: folder + " is there already."}
	post(p, "check", ticket, plans.Choice{}, 200, "is there already")
	post(p, "start", ticket, agent, 409, "is there already")
	if q, _ := store.Get(p.ID); q.State != plans.Waiting || agents.got.Dir != "" {
		t.Fatalf("after a failed clone the plan is %s, an agent started in %q", q.State, agents.got.Dir)
	}
	repos.err = nil
	post(p, "start", ticket, agent, 200, "w1:p1")
	if agents.got.Dir != folder || !agents.got.NewSpace {
		t.Errorf("the agent = %+v, want a new space", agents.got)
	}

	two, asFactory := propose("two"), plans.Choice{As: plans.AsFactory, Repo: repo}
	repos.there, eng.trust = true, nil
	post(two, "check", ticket, plans.Choice{}, 200, "The checks pass")
	// Nobody has looked at it yet: no check runs in it, and Start leaves the plan waiting with the reason.
	eng.checks, eng.trust = 0, &factory.Refusal{Code: plans.RefuseRepo, Why: "Look at " + folder + " first."}
	post(two, "check", ticket, plans.Choice{}, 200, "Look at "+folder)
	post(two, "start", ticket, asFactory, 409, "Look at "+folder)
	if q, _ := store.Get(two.ID); q.State != plans.Waiting || eng.checks != 0 {
		t.Errorf("not trusted: the plan is %s, %d checks", q.State, eng.checks)
	}
	eng.trust = nil
	eng.results = []onboard.Result{{Name: factory.PushCheck, Status: onboard.Warn, Detail: "gh timed out"}}
	post(two, "check", ticket, plans.Choice{}, 200, "you may push to it: gh timed out")
	eng.results = nil
	const silent = "Claude will not ask"
	if w := f.doLoopback(http.MethodPost, "/api/plans/"+two.ID+"/check", nil, ticket); strings.Contains(w.Body.String(), silent) {
		t.Errorf("Claude asks, but the card = %s", w.Body)
	}
	const atOnce = "agents start to work there at once"
	eng.silent = true
	post(two, "check", ticket, plans.Choice{}, 200, atOnce)
	eng.trust = &factory.Refusal{Code: plans.RefuseRepo, Why: "Look first."}
	if w := f.doLoopback(http.MethodPost, "/api/plans/"+two.ID+"/check", nil, ticket); !strings.Contains(w.Body.String(), silent) || strings.Contains(w.Body.String(), atOnce) {
		t.Errorf("the factory does not start there, but the card = %s", w.Body)
	}
	eng.trust = nil
	repos.there = false
	post(two, "check", ticket, plans.Choice{}, 200, silent)
	repos.there = true
	eng.err = &factory.Refusal{Code: "project_running", Why: canary + " already has a project."}
	post(two, "start", ticket, asFactory, 409, "already has a project")
	eng.err = errors.New("reading " + folder)
	if w := f.doLoopback(http.MethodPost, "/api/plans/"+two.ID+"/start", plans.Choice{As: plans.AsFactory, Repo: repo, Fingerprint: two.Fingerprint()}, ticket); w.Code < 400 {
		t.Errorf("start = %d", w.Code)
	}
	eng.err = nil
	post(two, "start", ticket, asFactory, 200, `"project": "p1"`)
	b, err := json.Marshal(f.log.Tail(0))
	if err != nil || !strings.Contains(string(b), `"error":"repo_not_ready"`) || strings.Contains(string(b), canary) {
		t.Errorf("%v, events %s", err, b)
	}
}

// A clone ends with the daemon: git would go on alone after it.
func TestCloneEndsWithTheDaemon(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	repos := &fakeRepos{err: errors.New("stopped")}
	repos.run = func(ctx context.Context) {
		if ctx.Err() != nil {
			t.Error("ended before the daemon")
		}
		close(f.srv.closing)
		<-ctx.Done()
	}
	f.srv.deps.Repos = repos
	d := planDraft("/code/x", "one")
	d.Repo = "a/x"
	if _, err := f.srv.runPlan(plans.Plan{Draft: d}, plans.Choice{As: plans.AsAgent, Kind: "claude"}); !errors.Is(err, repos.err) {
		t.Fatal(err)
	}
}

// A plan with a repository and a file: Start needs the card that showed both, looks for the
// file before it clones, and the agent is told of both.
func TestPlanWithARepositoryAndAFile(t *testing.T) {
	f, repos := newPlanFiles(t), &fakeRepos{}
	f.srv.deps.Repos = repos
	_, phone := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	d := planDraft("/code/hello", "two")
	d.Repo, d.Files = "octocat/hello", []plans.Listed{{Name: "logo.png"}}
	var err error
	if f.plan, err = f.srv.deps.Plans.Propose(d); err != nil {
		t.Fatal(err)
	}
	var p planView
	if w := f.send("?for=1", "sent.txt", []byte("one"), phone, true); w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Repo != d.Repo || len(p.Files) != 1 || len(p.Added) != 1 {
		t.Fatalf("the card = %d %s", w.Code, w.Body)
	}
	shows := 1
	start := func(print, repo, want string) {
		t.Helper()
		w := f.doRemote(http.MethodPost, "/api/plans/"+f.plan.ID+"/start", plans.Choice{Fingerprint: print, As: plans.AsAgent, Kind: "claude", Repo: repo, Files: shows}, phone)
		if w.Code != 409 || !strings.Contains(w.Body.String(), want) || repos.gets != 0 || f.agents.got.Text != "" {
			t.Fatalf("start = %d %s, %d clones, want %s", w.Code, w.Body, repos.gets, want)
		}
	}
	other := d
	other.Repo = "octocat/other"
	q, err := f.srv.deps.Plans.Propose(other)
	if err != nil {
		t.Fatal(err)
	}
	q.Added = p.Added
	start(f.plan.Fingerprint(), d.Repo, "plan_changed") // the card before the file
	start(q.Fingerprint(), d.Repo, "plan_changed")      // the same card with another repository
	start(p.Fingerprint, "", plans.RefuseRepoShown)     // an app that knows files and no repository
	shows = 0
	start(p.Fingerprint, d.Repo, plans.RefuseFilesShown) // an app that knows the repository and no files
	shows = 1
	path := filepath.Join(f.dir, "plan-files", f.plan.ID, "1-sent.txt")
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	start(p.Fingerprint, d.Repo, plans.RefuseFileChanged)
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if w := f.doRemote(http.MethodPost, "/api/plans/"+f.plan.ID+"/start", plans.Choice{Fingerprint: p.Fingerprint, As: plans.AsAgent, Kind: "claude", Repo: d.Repo, Files: 1}, phone); w.Code != 200 || repos.gets != 1 {
		t.Fatalf("start = %d %s, %d clones", w.Code, w.Body, repos.gets)
	}
	words, sheepdogs, _ := strings.Cut(f.agents.got.Text, "From Sheepdog:")
	if !strings.Contains(words, "> GitHub repository: octocat/hello\n") || !strings.Contains(words, "> - File 1: logo.png\n") || !strings.Contains(sheepdogs, "- "+path+"\n") || strings.Contains(sheepdogs, "octocat") || f.agents.got.Dir != d.Folder {
		t.Errorf("the agent in %s got %s", f.agents.got.Dir, f.agents.got.Text)
	}
}
