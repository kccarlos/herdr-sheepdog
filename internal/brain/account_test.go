package brain_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	. "github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
)

// err402 is DeepSeek's answer once the prepaid balance is used up.
var err402 = &APIError{Provider: ProviderDeepSeek, Status: 402, Message: "Insufficient Balance"}

func TestAccountProblemOf(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
		want   AccountProblem
	}{
		{401, "Authentication Fails", ProblemInvalidKey},
		{403, "PERMISSION_DENIED", ProblemInvalidKey},
		{400, "API key not valid. Please pass a valid API key.", ProblemInvalidKey},
		{400, "bad tool schema", ProblemNone},
		{402, "Insufficient Balance", ProblemBalance},
		{429, "Quota exceeded for metric", ProblemQuota},
		{429, "Rate limit reached, slow down", ProblemNone},
		{503, "overloaded", ProblemNone},
		// Google words a per-minute limit like a used-up quota; only
		// the quota id tells them apart.
		{429, "You exceeded your current quota, please check your plan and billing details. quotaId:GenerateRequestsPerMinutePerProjectPerModel-FreeTier", ProblemNone},
		{429, "You exceeded your current quota, please check your plan and billing details. quotaId:GenerateRequestsPerDayPerProjectPerModel-FreeTier", ProblemQuota},
		// Vertex's shared capacity is transient.
		{429, "Resource exhausted. Please try again later.", ProblemNone},
		// Text only: a Live close frame, a realtime error event.
		{0, "failed to receive setup complete: websocket: close 1007 (invalid payload data): API key not valid. Please pass a valid API key.", ProblemInvalidKey},
		{0, "gptlive: invalid_api_key: Incorrect API key provided", ProblemInvalidKey},
		{0, "gptlive: insufficient_quota: You exceeded your current quota", ProblemQuota},
		{0, "websocket: close 1011: internal error encountered", ProblemNone},
		{0, "websocket: bad handshake", ProblemNone},
	} {
		if got := AccountProblemOf(tc.status, tc.msg); got != tc.want {
			t.Errorf("%d %q = %q, want %q", tc.status, tc.msg, got, tc.want)
		}
	}
}

func TestAccountProblemOfErr(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want AccountProblem
	}{
		{nil, ProblemNone},
		{err402, ProblemBalance},
		{fmt.Errorf("%w (model_error): %w", ErrFallback, err402), ProblemBalance},
		{genai.APIError{Code: 400, Message: "API key not valid.", Status: "INVALID_ARGUMENT"}, ProblemInvalidKey},
		{err403, ProblemInvalidKey},
		{err504, ProblemNone},
		{context.DeadlineExceeded, ProblemNone},
		{errors.New("gptlive: insufficient_quota: x"), ProblemQuota},
	} {
		if got := AccountProblemOfErr(tc.err); got != tc.want {
			t.Errorf("%v = %q, want %q", tc.err, got, tc.want)
		}
	}
}

// The alert names the service and the fix: the screen line may carry
// the variable and the console, the spoken one carries neither.
func TestNewAccountAlert(t *testing.T) {
	a := NewAccountAlert(RoleOrchestrator, ProviderDeepSeek, ProblemBalance, true)
	if !strings.Contains(a.Message, "DeepSeek") || !strings.Contains(a.Message, "orchestrator") {
		t.Errorf("message = %q", a.Message)
	}
	if a.Fix != "top up the account (https://platform.deepseek.com)" {
		t.Errorf("fix = %q", a.Fix)
	}
	if !strings.Contains(a.Spoken.English, "DeepSeek") || !strings.Contains(a.Spoken.English, "a backup model answers for now") {
		t.Errorf("spoken = %q", a.Spoken.English)
	}
	for _, s := range []string{a.Spoken.English, a.Spoken.Chinese} {
		if strings.Contains(s, "http") || strings.Contains(s, "_API_KEY") {
			t.Errorf("spoken line carries a URL or a variable: %q", s)
		}
	}
	v := NewAccountAlert(RoleVoice, "openai", ProblemInvalidKey, true)
	if !strings.Contains(v.Message, "OpenAI rejected the API key, so the voice") || strings.Contains(v.Spoken.English, "backup") {
		t.Errorf("voice alert = %+v", v)
	}
	if !strings.Contains(v.Fix, "OPENAI_API_KEY") {
		t.Errorf("voice fix = %q", v.Fix)
	}
	if x := NewAccountAlert(RoleOrchestrator, "myproxy", ProblemQuota, false); !strings.Contains(x.Message, "myproxy") || !strings.Contains(x.Fix, "myproxy's console") {
		t.Errorf("generic alert = %+v", x)
	}
	if (NewAccountAlert(RoleVoice, "gemini", ProblemNone, false) != AccountAlert{}) {
		t.Error("ProblemNone gives an alert")
	}
}

// A problem is news once per role and provider until it is cleared.
func TestAccountAlertsOnce(t *testing.T) {
	s := NewAccountAlerts()
	var seen []string
	s.Subscribe(func(a AccountAlert, active bool) {
		seen = append(seen, fmt.Sprintf("%s/%s/%s/%v", a.Role, a.Provider, a.Problem, active))
	})
	bal := NewAccountAlert(RoleOrchestrator, ProviderDeepSeek, ProblemBalance, false)
	if !s.Report(bal) || s.Report(bal) {
		t.Fatal("the same problem was news twice")
	}
	if !s.Report(NewAccountAlert(RoleVoice, ProviderGemini, ProblemQuota, false)) {
		t.Fatal("another role's problem was not news")
	}
	if got := s.Active(); len(got) != 2 || got[0].Role != RoleOrchestrator {
		t.Errorf("active = %+v", got)
	}
	later := NewAccountAlert(RoleVoice, ProviderGemini, ProblemQuota, false)
	later.Message = "used up until 3:00 AM"
	if !s.Report(later) || s.Report(later) {
		t.Error("the same problem in other words is news once")
	}
	if !s.Clear(RoleOrchestrator, ProviderDeepSeek) || s.Clear(RoleOrchestrator, ProviderDeepSeek) {
		t.Error("clear")
	}
	if !s.Report(bal) {
		t.Error("not news again after it was cleared")
	}
	want := "orchestrator/deepseek/balance/true voice/gemini/quota/true voice/gemini/quota/true orchestrator/deepseek/balance/false orchestrator/deepseek/balance/true"
	if got := strings.Join(seen, " "); got != want {
		t.Errorf("subscriber saw %q", got)
	}
	var nilSet *AccountAlerts
	if nilSet.Report(bal) || nilSet.Active() != nil {
		t.Error("nil set")
	}
}

// The tier-1 shape: one orchestrator provider and its balance is used
// up. The user's own turn falls back (the supervisor's answer then says
// why, from AccountAlertFor), the notice is not spoken on top of it, and
// event turns do not tell it again; once the provider answers, a new
// failure is news again.
func TestAccountProblemAlone(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)}
	ds := failing(err402)
	h := newHarness(t, ds, func(c *Config) { c.Provider, c.Model, c.Now = ProviderDeepSeek, DefaultDeepSeekModel, clock.Now })
	n := newNotices(h.brain)

	_, err := h.ask("how is auth?", "auth")
	if !errors.Is(err, ErrFallback) {
		t.Fatalf("err = %v, want ErrFallback", err)
	}
	h.brain.Quiesce()
	if s := n.next(); s != "" {
		t.Errorf("notice on top of the failed user turn: %q", s)
	}
	a, ok := h.brain.AccountAlertFor(err)
	if !ok || a.Provider != ProviderDeepSeek || a.Problem != ProblemBalance || strings.Contains(a.Spoken.English, "backup") {
		t.Fatalf("AccountAlertFor = %+v, %v", a, ok)
	}
	if ev := h.log.ofType("brain.account_problem"); len(ev) != 1 || payload(ev[0])["problem"] != "balance" {
		t.Errorf("brain.account_problem = %v", ev)
	}
	if ev := h.log.ofType("brain.provider_down"); len(ev) != 1 || payload(ev[0])["problem"] != "balance" {
		t.Errorf("brain.provider_down = %v", ev)
	}

	for i := 0; i < 3; i++ {
		clock.Add(time.Minute)
		if _, err := h.brain.Turn(context.Background(), Request{Kind: KindAnnounce, Agent: "auth", Event: "done", Template: "auth finished."}); err == nil {
			t.Fatal("event turn answered")
		}
		h.brain.Quiesce()
	}
	if s := n.next(); s != "" {
		t.Errorf("told again on event turns: %q", s)
	}
	if c := h.log.count("brain.account_problem"); c != 1 {
		t.Errorf("brain.account_problem count = %d", c)
	}

	// Topped up: it answers, the problem ends, and a later failure is
	// told again (this time from an event turn, which speaks it).
	ds.Add(braintest.Step{Text: braintest.Reply("Fine.", "")})
	if err := h.brain.SetModel(ProviderDeepSeek, "deepseek-pro", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ask("and now?", "auth"); err != nil {
		t.Fatal(err)
	}
	if got := h.brain.Accounts().Active(); len(got) != 0 {
		t.Errorf("still active after it answered: %+v", got)
	}
	if _, err := h.brain.Turn(context.Background(), Request{Kind: KindAnnounce, Agent: "auth", Event: "done", Template: "auth finished."}); err == nil {
		t.Fatal("event turn answered")
	}
	h.brain.Quiesce()
	if s := n.next(); !strings.HasPrefix(s, "DeepSeek says the account balance is used up") {
		t.Errorf("notice = %q", s)
	}
}

// With a backup, the user's turn is answered by it and the problem is
// told once, after the answer, saying a backup answers; the failing
// streak's vaguer notice is not added.
func TestAccountProblemWithBackup(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)}
	h := newHarness(t, failing(err402), func(c *Config) { c.Provider, c.Model, c.Now = ProviderDeepSeek, DefaultDeepSeekModel, clock.Now })
	_ = h.brain.AddProvider(ProviderGemini, answering("Fine."))
	n := newNotices(h.brain)
	for i := 0; i < 4; i++ {
		if rep, err := h.ask("how is auth?", "auth"); err != nil || rep.Spoken != "Fine." {
			t.Fatalf("turn %d: %+v, %v", i, rep, err)
		}
		h.brain.Quiesce()
		clock.Add(time.Minute)
	}
	if s := n.next(); s != "DeepSeek says the account balance is used up, so the orchestrator can't use it and a backup model answers for now. Top up the DeepSeek account." {
		t.Errorf("notice = %q", s)
	}
	if s := n.next(); s != "" {
		t.Errorf("second notice: %q", s)
	}
	if ev := h.log.ofType("brain.failover"); len(ev) == 0 || payload(ev[0])["reason"] != "account_balance" {
		t.Errorf("brain.failover = %v", ev)
	}
}

// The fix line of an orchestrator account problem names the variable the
// provider's entry reads its key from (Config.KeyVars): the OpenAI
// orchestrator's own OPENAI_ORCH_API_KEY, or OPENAI_API_KEY when it
// reuses the voice's key. The voice's alert for openai is unchanged.
func TestAccountFixNamesTheEntrysKeyVar(t *testing.T) {
	err401 := &APIError{Provider: "openai", Status: 401, Message: "Incorrect API key provided"}
	for _, c := range []struct{ keyVar, want string }{
		{"OPENAI_ORCH_API_KEY", "OPENAI_ORCH_API_KEY"},
		{"OPENAI_API_KEY", "OPENAI_API_KEY"},
		{"", "OPENAI_API_KEY"},
	} {
		h := newHarness(t, failing(err401), func(cf *Config) {
			cf.Provider, cf.Model = "openai", "gpt-9-mini"
			if c.keyVar != "" {
				cf.KeyVars = map[string]string{"openai": c.keyVar}
			}
		})
		_, err := h.ask("how is auth?", "auth")
		if !errors.Is(err, ErrFallback) {
			t.Fatalf("%s: err = %v, want ErrFallback", c.keyVar, err)
		}
		h.brain.Quiesce()
		a, ok := h.brain.AccountAlertFor(err)
		if !ok || a.Problem != ProblemInvalidKey || !strings.Contains(a.Fix, "put a valid key in "+c.want+" ") {
			t.Errorf("%q: alert = %+v, %v", c.keyVar, a.Fix, ok)
		}
	}
	if v := NewAccountAlert(RoleVoice, "openai", ProblemInvalidKey, false); !strings.Contains(v.Fix, "OPENAI_API_KEY ") {
		t.Errorf("voice fix = %q", v.Fix)
	}
}

// errDaily is Google's answer once the day's free requests are used up (the
// wording seen on 2026-12-21; the retry time is made up and is not the reset).
var errDaily = fmt.Errorf("%w: %v", ErrAllKeysRateLimited, genai.APIError{Code: 429, Status: "RESOURCE_EXHAUSTED", Message: "You exceeded your current quota. Quota exceeded for metric: generate_content_free_tier_requests, limit: 20, model: gemini-helium, description: Generate content requests per day limit exceeded on Free Tier. Please retry in 14s."})

const quotaAlone = "The orchestrator's Gemini quota is used up until 3:00 AM. To go on now, add a DeepSeek or Anthropic key in the sheepdog setup."

// quotaClock is 1:06 AM in New York, 22:06 in California: Google's day ends
// at midnight Pacific, 3:00 AM here.
func quotaClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 22, 1, 6, 0, 0, time.FixedZone("EST", -5*3600))}
}

// No backup: the user is told once, and the provider is asked at most every
// 30 minutes. An answer (billing was turned on) ends the block at once.
func TestDailyQuotaIsAskedEveryHalfHour(t *testing.T) {
	clock := quotaClock()
	m := failing(errDaily)
	h := newHarness(t, m, func(c *Config) { c.Now = clock.Now })
	n := newNotices(h.brain)
	event := Request{Kind: KindAnnounce, Agent: "auth", Event: "done", Template: "auth finished."}
	for i := 0; i < 4; i++ { // at 0, 10, 20 and 30 minutes
		_, _ = h.brain.Turn(context.Background(), event)
		_, err := h.ask("how is auth?", "auth")
		if a, ok := h.brain.AccountAlertFor(err); !ok || a.Spoken.English != quotaAlone {
			t.Errorf("question %d: alert %+v, %v (%v)", i, a, ok, err)
		}
		if want := 1 + i/3; len(m.Calls()) != want {
			t.Errorf("question %d: %d calls, want %d", i, len(m.Calls()), want)
		}
		clock.Add(10 * time.Minute)
	}
	h.brain.Quiesce()
	if first, second := n.next(), n.next(); first != quotaAlone || second != "" {
		t.Errorf("notices = %q, %q; want the first only once", first, second)
	}
	clock.Add(20 * time.Minute)
	m.Add(braintest.Step{Fn: func(braintest.Call) (*genai.GenerateContentResponse, error) {
		h.brain.MarkDown(ProviderGemini, h.brain.Model(), errDaily) // an older call's refusal
		return braintest.Response(braintest.Step{Text: braintest.Reply("Fine.", "")}), nil
	}})
	rep, err := h.ask("and now?", "auth")
	if _, _, down := h.brain.ProviderDown(ProviderGemini); down || err != nil || rep.Spoken != "Fine." || len(h.brain.Accounts().Active()) != 0 {
		t.Errorf("after billing: %+v, %v, down %v, alerts %+v", rep, err, down, h.brain.Accounts().Active())
	}
}

// The quota is per model: a model picked while a call to the old one still
// runs is not blocked by that call's refusal.
func TestDailyQuotaBlocksOnlyItsModel(t *testing.T) {
	m := braintest.NewModel()
	h := newHarness(t, m, nil)
	m.Add(braintest.Step{Fn: func(braintest.Call) (*genai.GenerateContentResponse, error) {
		return nil, errors.Join(errDaily, h.brain.SetModel(ProviderGemini, "gemini-3.5-flash-lite", "test"))
	}}, braintest.Step{Text: braintest.Reply("Fine.", "")})
	_, _ = h.ask("how is auth?", "auth")
	if rep, err := h.ask("and now?", "auth"); err != nil || rep.Spoken != "Fine." {
		t.Errorf("after the change: %+v, %v", rep, err)
	}
}

// With a backup the user hears that it answers until the reset, but not when
// the backup fails too.
func TestDailyQuotaWithBackup(t *testing.T) {
	for _, tc := range []struct {
		backup *braintest.Model
		want   string
	}{
		{answering("Fine."), "The orchestrator's Gemini quota is used up until 3:00 AM. A backup model answers until then."},
		{failing(err504), quotaAlone},
		{failing(err402), quotaAlone},
	} {
		clock := quotaClock()
		h := newHarness(t, failing(errDaily), func(c *Config) { c.Now = clock.Now })
		_ = h.brain.AddProvider(ProviderDeepSeek, tc.backup)
		n := newNotices(h.brain)
		_, _ = h.brain.Turn(context.Background(), Request{Kind: KindAnnounce, Agent: "auth", Event: "done", Template: "auth finished."})
		h.brain.Quiesce()
		// The backup's own account problem is told too, in either order.
		if first, second := n.next(), n.next(); first != tc.want && second != tc.want {
			t.Errorf("notices = %q, %q; want %q", first, second, tc.want)
		}
		_, err := h.ask("how is auth?", "auth")
		if a, ok := h.brain.AccountAlertFor(err); ok && a.Spoken.English != quotaAlone {
			t.Errorf("failed question's answer = %q", a.Spoken.English)
		}
	}
}

// The quota runs out in another call after the turn chose its provider: the
// step still goes to the backup, without asking Gemini.
func TestDailyQuotaFoundDuringTheTurn(t *testing.T) {
	m, ds := failing(errDaily), answering("Fine.")
	h := newHarness(t, m, nil)
	_ = h.brain.AddProvider(ProviderDeepSeek, ds)
	rep, err := h.brain.Turn(context.Background(), Request{Kind: KindUtterance, Question: "how is auth?", Agent: "auth", Facts: func() EventFacts {
		h.brain.MarkDown(ProviderGemini, h.brain.Model(), errDaily)
		return EventFacts{}
	}})
	if err != nil || rep.Spoken != "Fine." || len(m.Calls()) != 0 || len(ds.Calls()) != 1 {
		t.Errorf("%+v, %v; gemini %d, deepseek %d calls", rep, err, len(m.Calls()), len(ds.Calls()))
	}
}

// The compaction does not ask a used-up provider either; ten minutes before
// the reset, the block ends at the reset.
func TestDailyQuotaBlocksTheCompaction(t *testing.T) {
	m, clock := failing(errDaily), quotaClock()
	clock.Add(104 * time.Minute) // 2:50 AM
	h := newHarness(t, m, func(c *Config) { c.Now = clock.Now })
	h.brain.MarkDown(ProviderGemini, h.brain.Model(), errDaily)
	if _, until, down := h.brain.ProviderDown(ProviderGemini); !down || until.Sub(clock.Now()) != 10*time.Minute {
		t.Errorf("down %v until %v", down, until)
	}
	if _, err := h.brain.Summarize(context.Background(), "x"); AccountProblemOfErr(err) != ProblemQuota || len(m.Calls()) != 0 {
		t.Errorf("err %v, %d calls", err, len(m.Calls()))
	}
}
