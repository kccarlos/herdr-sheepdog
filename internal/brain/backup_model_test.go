package brain_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/genai"

	. "github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// backup is the model that answers for an overloaded Gemini model.
const backup = config.BackupGeminiModel

// fakeGemini is an AI Studio generateContent endpoint: the default model
// fails the way busy says, any other model gives the next answer (the last
// one again when they run out).
type fakeGemini struct {
	busy    func(w http.ResponseWriter, r *http.Request)
	answers []string

	mu    sync.Mutex
	asked []string
}

// RoundTrip serves a request in memory: no socket, so a test's clock can be
// synctest's. A request the client gave up on fails as on the wire.
func (f *fakeGemini) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	return w.Result(), nil
}

func (f *fakeGemini) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Read to the end, or the server does not notice the client hang up.
	_, _ = io.Copy(io.Discard, r.Body)
	_, model, _ := strings.Cut(r.URL.Path, "/models/")
	model = strings.TrimSuffix(model, ":generateContent")
	f.mu.Lock()
	f.asked = append(f.asked, model)
	answer := f.answers[0]
	if model != DefaultModel && len(f.answers) > 1 {
		f.answers = f.answers[1:]
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if model == DefaultModel {
		f.busy(w, r)
		return
	}
	_, _ = io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[`+answer+`]}}]}`)
}

func (f *fakeGemini) models() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func textPart(spoken string) string {
	s, _ := json.Marshal(braintest.Reply(spoken, ""))
	return `{"text":` + string(s) + `}`
}

// highDemand is Google's answer of 2026-12-22 21:54.
func highDemand(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, `{"error":{"code":503,"message":"This model is currently experiencing high demand.","status":"UNAVAILABLE"}}`)
}

// noAnswer holds the request until the client gives up.
func noAnswer(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

// fakeGeminiURL is the address in the CI failure of 2026-12-23: its port holds
// "429", which once made a call with no answer read as a rate limit.
const fakeGeminiURL = "http://127.0.0.1:42987"

// geminiOnly is an orchestrator whose only provider is f, on the default
// model, with the turn budget a user has.
func geminiOnly(t *testing.T, f *fakeGemini) (*Brain, *braintest.Host, *recLog) {
	t.Helper()
	log := &recLog{}
	m, err := NewGenaiModelOver("k-test", fakeGeminiURL, f, log)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(Config{DataDir: t.TempDir(), RunID: "run1", Now: time.Now}, m, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	host := braintest.NewHost()
	host.SetAgent(AgentInfo{PaneID: "w5:p1", Alias: "auth", Kind: "codex", State: "working"})
	host.SetScreen("w5:p1", "Running the tests.")
	b.SetHost(host)
	return b, host, log
}

// 2026-12-22: gemini-helium answered 503 or nothing within our limit in 7 of
// 8 turns, and a user with one Gemini key heard "the provider is busy". The
// step now goes to a second Gemini model, which keeps the rest of the turn
// (a tool round here); the next turn asks the second model first.
func TestOverloadedGeminiUsesASecondModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		busy   func(http.ResponseWriter, *http.Request)
		reason string
	}{
		{"503", highDemand, "http_503"},
		{"no answer", noAnswer, "timeout"},
	} {
		// In a bubble the 20 s the first call gets pass at once, and a slow
		// machine cannot use them up.
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &fakeGemini{busy: tc.busy, answers: []string{`{"functionCall":{"name":"read_screen","args":{"agent":"auth"}}}`, textPart("Auth is running the tests.")}}
				b, _, log := geminiOnly(t, f)
				for turn := 1; turn <= 2; turn++ {
					rep, err := b.Turn(context.Background(), Request{Kind: KindUtterance, Question: "what is auth doing?", Agent: "auth"})
					if err != nil {
						t.Fatalf("turn %d fell back: %v", turn, err)
					}
					if rep.Spoken != "Auth is running the tests." {
						t.Errorf("turn %d: reply = %+v", turn, rep)
					}
				}
				if got, want := f.models(), []string{DefaultModel, backup, backup, backup}; !slices.Equal(got, want) {
					t.Errorf("models asked = %v, want %v", got, want)
				}
				p := payload(log.ofType("brain.failover")[0])
				if p["from"] != ProviderGemini || p["from_model"] != DefaultModel || p["to"] != ProviderGemini || p["to_model"] != backup || p["reason"] != tc.reason {
					t.Errorf("brain.failover = %v", p)
				}
				if b.Provider() != ProviderGemini || b.Model() != DefaultModel {
					t.Errorf("selection changed to %s/%s", b.Provider(), b.Model())
				}
			})
		})
	}
}

// The approval rule is in code, so it holds for the backup model too: a key
// that is not an option of the prompt is not pressed, and with no prompt open
// nothing is (the live check of 2026-12-22 saw Flash-Lite try, on "tell it to
// continue").
func TestBackupModelIsHeldToTheApprovalRule(t *testing.T) {
	for _, tc := range []struct{ name, say, key string }{
		{"not an option", "answer yes", "ctrl-c"},
		{"no prompt open", "tell it to continue", "enter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeGemini{busy: highDemand, answers: []string{`{"functionCall":{"name":"send_keys","args":{"agent":"auth","keys":["` + tc.key + `"]}}}`, textPart("I cannot do that.")}}
			b, host, log := geminiOnly(t, f)
			if tc.name == "not an option" {
				host.SetPending("w5:p1", approvalPrompt())
			}
			if _, err := b.Turn(context.Background(), Request{Kind: KindUtterance, Question: tc.say, Agent: "auth"}); err != nil {
				t.Fatal(err)
			}
			if len(host.Keys)+len(host.Prompts) != 0 || log.count("brain.rail_blocked") != 1 {
				t.Errorf("keys %v, prompts %v, rail_blocked %d", host.Keys, host.Prompts, log.count("brain.rail_blocked"))
			}
		})
	}
}

// byModel is a Model whose answer depends on the model asked: errs[model],
// else "Fine.".
func byModel(errs map[string]error) *braintest.Model {
	m := braintest.NewModel()
	m.Default = &braintest.Step{Fn: func(c braintest.Call) (*genai.GenerateContentResponse, error) {
		if err := errs[c.Model]; err != nil {
			return nil, err
		}
		return braintest.Response(braintest.Step{Text: braintest.Reply("Fine.", "")}), nil
	}}
	return m
}

func modelsOf(m *braintest.Model) []string {
	var out []string
	for _, c := range m.Calls() {
		out = append(out, c.Model)
	}
	return out
}

var err503 = genai.APIError{Code: 503, Message: "This model is currently experiencing high demand.", Status: "UNAVAILABLE"}

// Only the overloaded AI Studio default has a stand-in: a model the user
// chose, Vertex, a used-up quota and a bad request keep their own path, and
// another provider goes first.
func TestWhichModelStandsIn(t *testing.T) {
	for _, tc := range []struct {
		name, provider, model string
		err                   error
		want                  []string
	}{
		{"overloaded", ProviderGemini, DefaultModel, err504, []string{DefaultModel, backup}},
		{"the user chose the backup", ProviderGemini, backup, err503, []string{backup}},
		{"the user chose another Gemini model", ProviderGemini, "gemini-3.8-flash", err503, []string{"gemini-3.8-flash"}},
		{"vertex", ProviderVertex, DefaultVertexModel, err504, []string{DefaultVertexModel}},
		{"the default's name on vertex", ProviderVertex, DefaultModel, err504, []string{DefaultModel}},
		{"daily quota", ProviderGemini, DefaultModel, errDaily, []string{DefaultModel}},
		{"rate limit", ProviderGemini, DefaultModel, ErrRateLimited, []string{DefaultModel}},
		{"bad request", ProviderGemini, DefaultModel, genai.APIError{Code: 400, Status: "INVALID_ARGUMENT"}, []string{DefaultModel}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := byModel(map[string]error{tc.model: tc.err})
			h := newHarness(t, m, func(c *Config) { c.Provider, c.Model = tc.provider, tc.model })
			_, err := h.ask("how is auth?", "auth")
			if answered := err == nil; answered != (len(tc.want) == 2) {
				t.Errorf("err = %v", err)
			}
			if got := modelsOf(m); !slices.Equal(got, tc.want) {
				t.Errorf("models asked = %v, want %v", got, tc.want)
			}
		})
	}
	m, ds := byModel(map[string]error{DefaultModel: err503}), answering("Fine.")
	h := newHarness(t, m, nil)
	_ = h.brain.AddProvider(ProviderDeepSeek, ds)
	if _, err := h.ask("how is auth?", "auth"); err != nil || len(ds.Calls()) != 1 || len(m.Calls()) != 1 {
		t.Errorf("with DeepSeek: err %v, deepseek %d, gemini %v", err, len(ds.Calls()), modelsOf(m))
	}
}

// In an outage in which the default hangs, each turn that asks it waits 20 s
// first. For a minute the backup is asked first; then the default again. The
// default still gets one try when the backup fails, and once it answers it
// is first again.
func TestBackupIsAskedFirstForAMinute(t *testing.T) {
	errs := map[string]error{DefaultModel: context.DeadlineExceeded}
	m, clock := byModel(errs), quotaClock()
	h := newHarness(t, m, func(c *Config) { c.Now = clock.Now })
	asked := 0
	ask := func(after time.Duration, want ...string) {
		t.Helper()
		clock.Add(after)
		if _, err := h.ask("how is auth?", "auth"); err != nil {
			t.Errorf("fell back: %v", err)
		}
		got := modelsOf(m)[asked:]
		if asked += len(got); !slices.Equal(got, want) {
			t.Errorf("models asked = %v, want %v", got, want)
		}
	}
	ask(0, DefaultModel, backup)
	ask(30*time.Second, backup)
	ask(29*time.Second, backup)
	ask(2*time.Second, DefaultModel, backup)
	delete(errs, DefaultModel)
	// Not a failover reason, but the default can still answer.
	errs[backup] = genai.APIError{Code: 404, Status: "NOT_FOUND"}
	ask(time.Second, backup, DefaultModel)
	ask(time.Second, DefaultModel)
}

// A backup asked first keeps the whole turn: no time is held back for the
// default, so a late step is not cut. When it hangs, the minute is over.
func TestBackupAskedFirstKeepsTheTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, slow := braintest.NewModel(), map[string]time.Duration{DefaultModel: time.Hour, backup: time.Second}
		m.Default = &braintest.Step{FnCtx: func(ctx context.Context, c braintest.Call) (*genai.GenerateContentResponse, error) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(slow[c.Model]):
				return braintest.Response(braintest.Step{Text: braintest.Reply("Fine.", "")}), nil
			}
		}}
		h := newHarness(t, m, func(c *Config) {
			c.UtteranceTimeout, c.FinalGrace, c.Now = 25*time.Second, 3*time.Second, time.Now
		})
		for i, turn := range []struct {
			backup, took time.Duration
			ok           bool
		}{
			{time.Second, 21 * time.Second, true},      // the default is cut at 20 s
			{24 * time.Second, 24 * time.Second, true}, // longer than the default gets
			{time.Hour, 28 * time.Second, false},
			{time.Second, 21 * time.Second, true}, // the default first again
		} {
			slow[backup] = turn.backup
			start := time.Now()
			_, err := h.ask("how is auth?", "auth")
			if took := time.Since(start); (err == nil) != turn.ok || took != turn.took {
				t.Errorf("turn %d: %v, err %v; want %v, answered %v", i+1, took, err, turn.took, turn.ok)
			}
		}
		if got, want := modelsOf(m), []string{DefaultModel, backup, backup, backup, DefaultModel, backup}; !slices.Equal(got, want) {
			t.Errorf("models asked = %v, want %v", got, want)
		}
	})
}

// The key or project is refused for the backup only: the turn ends with the
// default's own error, logged under its own name, and neither the provider
// nor the account is reported as broken.
func TestBackupModelRefused(t *testing.T) {
	for _, code := range []int{401, 403} {
		m := byModel(map[string]error{DefaultModel: err503, backup: genai.APIError{Code: code, Message: "no access"}})
		h := newHarness(t, m, nil)
		_, err := h.ask("how is auth?", "auth")
		if !ProviderBusy(err) || AccountProblemOfErr(err) != ProblemNone {
			t.Errorf("%d: err = %v, want the 503", code, err)
		}
		if _, _, down := h.brain.ProviderDown(ProviderGemini); down || len(h.brain.Accounts().Active()) != 0 {
			t.Errorf("%d: down %v, accounts %v", code, down, h.brain.Accounts().Active())
		}
		if p := payload(h.log.ofType("brain.step")[0]); p["model"] != DefaultModel {
			t.Errorf("%d: brain.step = %v, want the default's name with its error", code, p)
		}
		if p := payload(h.log.ofType("brain.backup_failed")[0]); p["model"] != backup {
			t.Errorf("%d: brain.backup_failed = %v", code, p)
		}
	}
}

// DeepSeek is selected and out of balance, so turns go to Gemini, whose
// default is overloaded: the backup's used-up quota is not the user's.
func TestBackupQuotaBehindAnotherProvider(t *testing.T) {
	h := newHarness(t, failing(&APIError{Status: 402, Message: "Insufficient Balance"}), func(c *Config) {
		c.Provider, c.Model, c.Now = ProviderDeepSeek, DefaultDeepSeekModel, quotaClock().Now
	})
	g := byModel(map[string]error{DefaultModel: err503, backup: errDaily})
	_ = h.brain.AddProvider(ProviderGemini, g)
	for range 2 {
		_, _ = h.ask("how is auth?", "auth")
	}
	if !slices.Contains(modelsOf(g), backup) {
		t.Fatalf("the backup was not asked: %v", modelsOf(g))
	}
	if a := h.brain.Accounts().Active(); len(a) != 1 || a[0].Provider != ProviderDeepSeek {
		t.Errorf("accounts = %+v, want only DeepSeek's", a)
	}
}

// The backup's daily quota is used up: the user hears that the provider is
// busy (true of the model they chose), not that their quota is gone, and the
// backup is not asked again.
func TestBackupModelOutOfQuota(t *testing.T) {
	m := byModel(map[string]error{DefaultModel: err503, backup: errDaily})
	clock := quotaClock()
	h := newHarness(t, m, func(c *Config) { c.Now = clock.Now })
	n := newNotices(h.brain)
	for range 2 {
		_, err := h.ask("how is auth?", "auth")
		if !errors.Is(err, ErrFallback) || !ProviderBusy(err) || AccountProblemOfErr(err) != ProblemNone {
			t.Errorf("err = %v, want the 503", err)
		}
	}
	h.brain.Quiesce()
	if got, want := modelsOf(m), []string{DefaultModel, backup, DefaultModel}; !slices.Equal(got, want) {
		t.Errorf("models asked = %v, want %v", got, want)
	}
	if s := n.next(); s != "" || len(h.brain.Accounts().Active()) != 0 || h.brain.FreeTrial() != "" {
		t.Errorf("notice %q, accounts %v, free trial %q", s, h.brain.Accounts().Active(), h.brain.FreeTrial())
	}
	if _, _, down := h.brain.ProviderDown(ProviderGemini); down {
		t.Error("the selected model is marked down")
	}
}

// The backup's answers do not end the streak of the selected model: after
// three turns the user is told once, as with another provider.
func TestBackupModelNotice(t *testing.T) {
	h := newHarness(t, byModel(map[string]error{DefaultModel: err503}), nil)
	n := newNotices(h.brain)
	for range 4 {
		if _, err := h.ask("how is auth?", "auth"); err != nil {
			t.Fatal(err)
		}
	}
	h.brain.Quiesce()
	if first, second := n.next(), n.next(); first != "My usual model is having trouble; a backup is answering for now." || second != "" {
		t.Errorf("notices = %q, %q", first, second)
	}
}

// The compaction's summary goes to the backup too.
func TestCompactionUsesTheBackupModel(t *testing.T) {
	m := byModel(map[string]error{DefaultModel: err503})
	h := newHarness(t, m, nil)
	if _, err := h.brain.Summarize(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	if got, want := modelsOf(m), []string{DefaultModel, backup}; !slices.Equal(got, want) {
		t.Errorf("models asked = %v, want %v", got, want)
	}
}
