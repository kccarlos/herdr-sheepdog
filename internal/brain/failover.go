package brain

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// Provider failover (pipecat's ServiceSwitcherStrategyFailover): when a
// model call fails with a rate limit, a server error, a timeout or a
// broken connection (after one retry on the same provider), the step is
// retried once on the next registered provider. The transcript
// is provider-neutral and sameOrigin gates what provider-native data is
// replayed, so the other provider can take the window as it is. The
// switch lasts for the rest of the turn only; the selected provider
// (SetModel, the state file) is never changed. With no other provider to
// go to, the overloaded Gemini default is retried on a second model of the
// same key instead (retryTarget).
const (
	// DefaultDeepSeekModel is the DeepSeek model a failover uses when
	// this run has not used DeepSeek yet.
	DefaultDeepSeekModel = config.DefaultDeepSeekModel
	// failoverStreakWindow and failoverStreakNotice: this many
	// consecutive failovers away from the selected provider within the
	// window, and the user is told once.
	failoverStreakWindow = 10 * time.Minute
	failoverStreakNotice = 3
	// failoverNoticeEvery bounds the notice to one per this long.
	failoverNoticeEvery = 30 * time.Minute
)

// Variables only so tests can shrink them.
var (
	// failoverReserve is what a step's first attempt leaves for the
	// retry on another provider: the fallback's typical step. Measured
	// on the daemon's brain.step events (2026-09-18 – 10-03): DeepSeek
	// deepseek-flash p50 2.3 s, p90 6.7 s, p95 8.3 s, max 12.6 s (486
	// steps); Vertex gemini-3.8-flash p50 2.3 s, p90 6.7 s, p95 8.6 s,
	// max 15.6 s (144). 8 s is about the p95 of either. Tier-3 bench
	// 2026-10-03 #7: Vertex answered 504 after about 20 s and the
	// DeepSeek retry had about 1 s left.
	failoverReserve = 8 * time.Second
	// failoverMinAttempt is the least the first attempt keeps while the
	// selected provider is on a failing streak (it has just failed, so
	// its attempt may be short); with less the reserve is not taken.
	failoverMinAttempt = 2 * time.Second
	// failoverHealthyAttempt is the least the first attempt keeps when
	// the provider is not on a streak: as much as the reserve, so a
	// healthy but slow first call is not cut for a retry it does not
	// need (an owed announce turn of 15 s + 3 s grace keeps 10 s; the
	// 25 s utterance turn's first step keeps 20 s, above every step
	// measured).
	failoverHealthyAttempt = 8 * time.Second
	// providerDownFor is how long a provider that refused the daemon's
	// credentials (401, 403) is left out of failover and routed around
	// (brain.provider_down). 2026-10-08 00:16: DeepSeek timed out, the
	// step failed over to Vertex, whose project was blocked ("403
	// PERMISSION_DENIED: Request rejected in accordance with our terms of
	// use"), and the turn fell back although the Gemini key would
	// have answered. Such a refusal does not clear within seconds; half
	// an hour keeps every turn in between off it, and selecting the
	// provider again (SetModel) retries it at once.
	providerDownFor = 30 * time.Minute
	// backupFirstFor is how long after the Gemini default was overloaded
	// turns ask its backup first (routeAroundOverload): when the default
	// hangs, one turn a minute waits for it, not every turn.
	backupFirstFor = time.Minute
)

// failoverOrder is the order candidates are tried in after the failing
// provider is left out: another vendor before the same model on another
// endpoint (Vertex failing → DeepSeek, then the Gemini key, whose
// quota is the scarcest); providers not listed follow, sorted.
var failoverOrder = []string{ProviderVertex, ProviderDeepSeek, ProviderGemini}

// Notice is something the orchestrator tells the user about itself, in both
// languages the daemon speaks: the notifier picks the one the user last
// spoke (supervisor.ceoLanguage).
type Notice struct {
	English string
	Chinese string
}

// failoverNotice is the line for a failing streak. It names no vendor
// (tier-2 bench 2026-10-03 #7: "DeepSeek is failing; using Vertex for
// now." made the simulated user ask about "the Vertex worker"): which
// model answers is the daemon's business, that answers may differ is
// the user's.
var failoverNotice = Notice{
	English: "My usual model is having trouble; a backup is answering for now.",
	Chinese: "我平时用的模型出了点问题，现在先由备用模型回答。",
}

// providerDown is one provider left out of failover until Until, with
// the error that put it there (Brain.down).
type providerDown struct {
	Until  time.Time
	Reason string
	// Problem is the account problem behind it (every mark is one).
	Problem AccountProblem
	// Daily is the answer when the daily quota of Model is used up. Google
	// counts it per model, so only Model is down (dailyQuota).
	Daily error
	Model string
}

// failoverState is the run's record of failovers away from the selected
// provider (under Brain.mu).
type failoverState struct {
	// from is the selected provider the streak is about; at holds the
	// times of its consecutive failovers, newest last.
	from string
	at   []time.Time
	// noticed is when the user was last told.
	noticed time.Time
}

// failoverReason classifies a model-call error as worth retrying on
// another provider: a rate limit, a 5xx (504 DEADLINE_EXCEEDED
// included), a transport timeout or another transport error (a broken
// connection, isTransportError; generateStep retries that once on the
// same provider first). Never when the turn itself is over
// (ctx ended): that is the turn's own timeout or cancellation.
func failoverReason(ctx context.Context, err error) (string, bool) {
	if err == nil || ctx.Err() != nil {
		return "", false
	}
	if errors.Is(err, ErrRateLimited) || isRateLimited(err) {
		return "rate_limited", true
	}
	if code := refusedCode(err); code != 0 {
		return fmt.Sprintf("http_%d", code), true
	}
	var api genai.APIError
	if errors.As(err, &api) && api.Code >= 500 {
		return fmt.Sprintf("http_%d", api.Code), true
	}
	var compat *APIError
	if errors.As(err, &compat) && compat.Status >= 500 {
		return fmt.Sprintf("http_%d", compat.Status), true
	}
	if p := AccountProblemOfErr(err); p != ProblemNone {
		// A used-up balance (402) or quota: no retry on this provider
		// helps, another one may answer.
		return "account_" + string(p), true
	}
	var nerr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &nerr) && nerr.Timeout()) {
		return "timeout", true
	}
	if isTransportError(err) {
		return "transport", true
	}
	return "", false
}

// isTransportError reports a request that broke on the wire before any
// answer came back: a connection reset, a closed or broken connection
// (EOF, broken pipe), a failed dial, DNS lookup or TLS handshake, or a
// response body cut off mid-read. 2026-10-08 03:04:59: DeepSeek's
// "read tcp …: read: connection reset by peer" 20 ms into an utterance
// turn fell straight back to "Sorry, I couldn't get an answer just now"
// although the next request would most likely have gone through. Such
// an error says nothing about the provider's answer, so the step is
// retried once on the same provider (a fresh connection), then fails
// over like a timeout (generateStep). Timeouts are classified before
// this (failoverReason), and an HTTP status is never one.
func isTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var api genai.APIError
	var compat *APIError
	if errors.As(err, &api) || errors.As(err, &compat) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, net.ErrClosed) {
		return true
	}
	var nerr net.Error
	if errors.As(err, &nerr) && !nerr.Timeout() {
		// *url.Error, *net.OpError, *net.DNSError: whatever the HTTP
		// client returns when the request never got an answer.
		return true
	}
	var rec tls.RecordHeaderError
	if errors.As(err, &rec) {
		return true
	}
	// Errors that lost their chain (a provider SDK formatting with %v).
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"connection reset", "broken pipe", "unexpected eof", "connection refused", "tls handshake", "use of closed network connection"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// refusedCode is 401 or 403 when err is the provider refusing the
// daemon's credentials or project (UNAUTHENTICATED, PERMISSION_DENIED):
// the same request fails the same way until someone fixes the account,
// so the provider is marked down (markDown) and the next one is tried.
// 0 otherwise.
func refusedCode(err error) int {
	var api genai.APIError
	if errors.As(err, &api) && (api.Code == 401 || api.Code == 403) {
		return api.Code
	}
	var compat *APIError
	if errors.As(err, &compat) && (compat.Status == 401 || compat.Status == 403) {
		return compat.Status
	}
	return 0
}

// markDown leaves provider out of failover, and routes turns around it
// when it is the selected one, for providerDownFor, or until its daily quota
// resets when that is sooner (brain.provider_down),
// and records the account problem p behind it (noteAccount). t is the
// turn that found it, nil for the compaction. standIn says model answers
// for the Gemini default (retryTarget): its failure says nothing about the
// user's own model.
func (b *Brain) markDown(t *turn, provider, model string, standIn bool, p AccountProblem, err error) {
	if b.dailyQuota(provider, model) != nil {
		return // marked already; the model was not asked again
	}
	now := b.cfg.Now()
	d := providerDown{Until: now.Add(providerDownFor), Reason: oneLine(err.Error()), Problem: p, Model: model}
	reset, daily := quotaReset(provider, err, now)
	if standIn && !daily {
		return // not a reason to leave out the user's own model
	}
	if daily {
		// Not blocked for the whole day: billing may be turned on, or the
		// refusal may belong to the day that just ended.
		d.Daily = err
		if reset.Before(d.Until) {
			d.Until = reset
		}
	}
	b.mu.Lock()
	if b.down == nil {
		b.down = map[string]providerDown{}
	}
	b.down[provider] = d
	b.mu.Unlock()
	b.log.Log(logSource, "brain.provider_down", "", map[string]any{
		"provider": provider, "model": model, "problem": string(p), "error": err.Error(), "until": d.Until.UTC().Format(time.RFC3339), "for_s": int(d.Until.Sub(now).Seconds()),
	})
	if standIn {
		return // the user's own model still has its quota
	}
	b.noteFreeTier(provider, err)
	b.noteAccount(t, provider, model, p, reset)
}

// dailyQuota is the error of the used-up daily quota of provider's model,
// nil when it may be asked (at most every providerDownFor until it answers).
func (b *Brain) dailyQuota(provider, model string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.isDownLocked(provider, model) {
		return b.down[provider].Daily
	}
	return nil
}

// noteAccount records account problem p of provider (an orchestrator
// provider) in the shared set, with the time its daily quota resets (zero
// when that is not the problem or not known). When it is news, it is logged
// (brain.account_problem) and told once: after the turn t (tellAccount),
// or at once when there is no turn. Information only: what the
// orchestrator does next is unchanged.
func (b *Brain) noteAccount(t *turn, provider, model string, p AccountProblem, reset time.Time) {
	_, _, _, backup := b.failoverTarget(provider, model)
	s := b.serviceOf(provider)
	a, alone := newAccountAlert(RoleOrchestrator, provider, s, p, backup), newAccountAlert(RoleOrchestrator, provider, s, p, false)
	if !reset.IsZero() {
		a, alone = a.untilReset(s, reset, backup), alone.untilReset(s, reset, false)
	}
	a.alone = alone.Spoken
	if !b.accounts.Report(a) {
		return
	}
	b.log.Log(logSource, "brain.account_problem", "", map[string]any{
		"provider": provider, "model": model, "problem": string(p), "backup": backup, "message": a.Message, "fix": a.Fix, "text": a.Spoken.English,
	})
	if t != nil {
		t.alerts = append(t.alerts, a)
		return
	}
	b.tell(a.Spoken)
}

// tellAccount tells the user the account problems turn t found first,
// once each. Not when the turn is the user's own and failed on one:
// the fallback answer says it instead (AccountAlertFor), so it is not
// heard twice in a row.
func (b *Brain) tellAccount(t *turn, err error) {
	if len(t.alerts) == 0 {
		return
	}
	if err != nil && t.req.Kind == KindUtterance && t.req.Trigger == TriggerCEO && AccountProblemOfErr(err) != ProblemNone {
		return
	}
	for _, a := range t.alerts {
		if err != nil {
			a.Spoken = a.alone
		}
		b.tell(a.Spoken)
	}
}

// tell hands a notice to the notifier off the caller's goroutine (see
// noteFailover).
func (b *Brain) tell(n Notice) {
	b.mu.Lock()
	notify := b.notify
	b.mu.Unlock()
	if notify == nil {
		return
	}
	b.after.Add(1)
	go func() {
		defer b.after.Done()
		notify(n)
	}()
}

// Accounts is the set of account problems in force.
func (b *Brain) Accounts() *AccountAlerts { return b.accounts }

// AccountAlertFor is the orchestrator's account problem behind err, a
// failed turn's error: the selected provider's when one is in force,
// else any orchestrator provider's. ok is false when err is not an
// account problem or none is recorded.
func (b *Brain) AccountAlertFor(err error) (AccountAlert, bool) {
	if AccountProblemOfErr(err) == ProblemNone {
		return AccountAlert{}, false
	}
	provider, _, _ := b.current()
	if a, ok := b.accounts.Get(RoleOrchestrator, provider); ok {
		a.Spoken = a.alone
		return a, true
	}
	for _, a := range b.accounts.Active() {
		if a.Role == RoleOrchestrator {
			a.Spoken = a.alone
			return a, true
		}
	}
	return AccountAlert{}, false
}

// answered ends provider's account problem, the mark on model and the
// free-limit notice, if one was in force: it answered, so the account was
// fixed and a later failure is news. A backup's answer (standIn) ends
// nothing: the default model is still failing.
func (b *Brain) answered(provider, model string, standIn bool) {
	if standIn {
		return
	}
	b.mu.Lock()
	if b.isDownLocked(provider, model) {
		delete(b.down, provider)
	}
	if provider == ProviderGemini {
		b.freeTierSeen, b.backupUntil = time.Time{}, time.Time{}
	}
	b.mu.Unlock()
	b.failoverSucceeded(provider)
	b.accounts.Clear(RoleOrchestrator, provider)
}

// isDownLocked reports whether provider is marked down now for model
// (b.mu held): for every model, or for the one whose daily quota is used up.
func (b *Brain) isDownLocked(provider, model string) bool {
	d, ok := b.down[provider]
	return ok && b.cfg.Now().Before(d.Until) && (d.Daily == nil || d.Model == model)
}

// ProviderDown reports whether provider is marked down (it refused the
// daemon's credentials), why and until when, for the model picker.
func (b *Brain) ProviderDown(provider string) (reason string, until time.Time, down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.isDownLocked(provider, b.failoverModelLocked(provider, b.curModel)) {
		return "", time.Time{}, false
	}
	d := b.down[provider]
	return d.Reason, d.Until, true
}

// isCancelled499 reports a request the model's server cancelled (HTTP
// 499 CANCELLED: "The operation was cancelled."): seen three times on
// Vertex in the 2026-10-05 baseline, each time falling back to the
// template text. A transport failure, retried once per turn
// (generateStep); not a failover reason.
func isCancelled499(err error) bool {
	var api genai.APIError
	if errors.As(err, &api) && api.Code == 499 {
		return true
	}
	var compat *APIError
	return errors.As(err, &compat) && compat.Status == 499
}

// retryReason is why a failed call is retried once on the same
// provider (brain.retry reason): cancelled_499 or transport; "" when it
// is not.
func retryReason(err error) string {
	switch {
	case err == nil:
		return ""
	case isCancelled499(err):
		return "cancelled_499"
	case isTransportError(err):
		return "transport"
	}
	return ""
}

// failoverTarget picks the provider and model a failed step is retried
// on: the first registered provider other than from and the ones in
// tried, and not marked down, in failoverOrder. ok is false when there
// is none.
func (b *Brain) failoverTarget(from, fromModel string, tried ...string) (provider, model string, impl Model, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	skip := func(id string) bool {
		return id == from || contains(tried, id) || b.isDownLocked(id, b.failoverModelLocked(id, fromModel))
	}
	var cands []string
	for _, id := range failoverOrder {
		if _, reg := b.models[id]; reg && !skip(id) {
			cands = append(cands, id)
		}
	}
	var rest []string
	for id := range b.models {
		if !skip(id) && !contains(failoverOrder, id) {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	cands = append(cands, rest...)
	if len(cands) == 0 {
		return "", "", nil, false
	}
	provider = cands[0]
	return provider, b.failoverModelLocked(provider, fromModel), b.models[provider], true
}

// retryTarget is failoverTarget or, when that has none and the AI Studio
// default is only overloaded (503, 504, no answer in time), a second Gemini
// model on the same key: capacity and daily quota are per model. Another
// model the user chose is not replaced. 2026-12-22: gemini-helium failed 7 of 8 turns
// this way, and a user with one Gemini key had nowhere else to go. standIn
// says fromModel is that second model, asked first (routeAroundOverload):
// then the default is the one to try.
func (b *Brain) retryTarget(from, fromModel, reason string, standIn bool, tried ...string) (provider, model string, impl Model, ok bool) {
	if provider, model, impl, ok = b.failoverTarget(from, fromModel, tried...); ok {
		return provider, model, impl, true
	}
	overloaded := reason == "http_503" || reason == "http_504" || reason == "timeout"
	switch {
	case standIn:
		model = DefaultModel
	case overloaded && from == ProviderGemini && fromModel == DefaultModel:
		model = config.BackupGeminiModel
	default:
		return "", "", nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.isDownLocked(from, model) {
		return "", "", nil, false
	}
	return from, model, b.models[from], true
}

// failoverModelLocked is the model a failover to provider runs: the
// same id between the two Gemini endpoints (to Vertex only when Vertex
// serves it), else the model this run last used on provider, else the
// provider's default.
func (b *Brain) failoverModelLocked(provider, fromModel string) string {
	gemini := provider == ProviderGemini || provider == ProviderVertex
	served := provider != ProviderVertex || slices.ContainsFunc(VertexModels, func(m ModelInfo) bool { return m.Name == fromModel })
	if gemini && strings.HasPrefix(fromModel, "gemini-") && served {
		return fromModel
	}
	if m := b.lastModel[provider]; m != "" {
		return m
	}
	if d, ok := b.models[provider].(interface{ DefaultModel() string }); ok && d.DefaultModel() != "" {
		return d.DefaultModel()
	}
	if m := config.DefaultModelFor(provider); m != "" {
		return m
	}
	return fromModel
}

// ownWords reports whether an OK in the user's own words may answer a factory
// question when this model reads it. Not a Gemini, whoever serves it: on
// 2026-12-24 gemini-helium took 2 of 7 utterances that were no
// answer as one ("okay, and what about the tests?") and missed 3 of 8 clear
// OKs; Claude Sonnet 5.6 and DeepSeek took no such words.
func ownWords(provider, model string) bool {
	return provider != ProviderGemini && provider != ProviderVertex && !strings.Contains(strings.ToLower(model), "gemini")
}

// OwnWords is ownWords for the model that answers the running turn, a backup
// included.
func (b *Brain) OwnWords() bool { return b.ownWords.Load() }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// onFailingStreak reports whether provider (the selected one) failed
// over within failoverStreakWindow: its next first attempt may be cut
// to failoverMinAttempt to leave the retry its reserve.
func (b *Brain) onFailingStreak(provider string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	f := &b.failover
	if f.from != provider || len(f.at) == 0 {
		return false
	}
	return b.cfg.Now().Sub(f.at[len(f.at)-1]) < failoverStreakWindow
}

// generateStep is one model call of the turn with failover: the turn's
// provider first, then — once per turn, on a failoverReason error — the
// failover target, which stays the turn's provider for its remaining
// steps. A provider that refuses the credentials (401, 403) is marked
// down and the next candidate is tried as well, at any attempt: a
// refusal is not a slow or busy provider, and the turn's deadline still
// bounds the chain. When a target exists, the first attempt leaves
// failoverReserve of the turn's deadline for the retry (firstAttempt).
func (b *Brain) generateStep(ctx context.Context, t *turn, step int, msgs []Message, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, json.RawMessage, error) {
	actx := ctx
	if !t.failedOver {
		var cancel context.CancelFunc
		actx, cancel = b.firstAttempt(ctx, t.provider, t.model, t.tried...)
		defer cancel()
	}
	var resp *genai.GenerateContentResponse
	var raw json.RawMessage
	err := b.dailyQuota(t.provider, t.model) // its answer, without asking
	if err == nil {
		resp, raw, err = b.generate(actx, t, msgs, cfg)
	}
	if reason := retryReason(err); reason != "" && !t.retried && ctx.Err() == nil && actx.Err() == nil {
		// One retry on the same provider, within the attempt's budget
		// (rail / robustness): a 499 or a broken connection is a
		// dropped request, not an answer, and the next try usually
		// works. A transport error that repeats then fails over below.
		t.retried = true
		b.log.Log(logSource, "brain.retry", "", map[string]any{
			"provider": t.provider, "model": t.model, "reason": reason, "error": err.Error(), "turn": t.n, "step": step,
		})
		resp, raw, err = b.generate(actx, t, msgs, cfg)
	}
	for {
		if err == nil {
			b.answered(t.provider, t.model, t.standIn)
			return resp, raw, nil
		}
		reason, ok := failoverReason(ctx, err)
		problem := AccountProblemOfErr(err)
		refused := ok && problem != ProblemNone
		if refused {
			b.markDown(t, t.provider, t.model, t.standIn, problem, err)
		}
		if t.standIn && !t.failedOver && !errors.Is(ctx.Err(), context.Canceled) {
			// The backup was asked first and failed, whatever the error: the
			// default gets this turn, if there is time, and the next ones.
			b.mu.Lock()
			b.backupUntil = time.Time{}
			b.mu.Unlock()
			if !ok && ctx.Err() == nil {
				reason, ok = "backup_failed", true
			}
		}
		if t.overload != nil && ctx.Err() == nil {
			// The backup on the same key failed too: the user hears what is
			// wrong with their own model, not with one they did not pick.
			b.log.Log(logSource, "brain.backup_failed", "", map[string]any{
				"provider": t.provider, "model": t.model, "error": err.Error(), "turn": t.n, "step": step,
			})
			t.model, t.standIn = DefaultModel, false // the model the error is about
			return nil, nil, t.overload
		}
		if !ok || (t.failedOver && !refused) {
			return nil, nil, err
		}
		t.tried = append(t.tried, t.provider)
		to, model, impl, ok := b.retryTarget(t.provider, t.model, reason, t.standIn, t.tried...)
		if !ok {
			return nil, nil, err
		}
		from, fromModel := t.provider, t.model
		back := to == from && t.standIn // from the backup to the default
		t.standIn = to == from && !back
		if t.standIn {
			t.overload = err
			b.mu.Lock()
			b.backupUntil = b.cfg.Now().Add(backupFirstFor)
			b.mu.Unlock()
		}
		b.log.Log(logSource, "brain.failover", "", map[string]any{
			"from": from, "from_model": fromModel, "to": to, "to_model": model, "reason": reason, "error": err.Error(),
			"turn": t.n, "step": step, "call": "turn",
		})
		t.provider, t.model, t.impl, t.failedOver = to, model, impl, true
		if !back {
			b.noteFailover(from, to)
		}
		if own := ownWords(to, model); own != ownWords(from, fromModel) { // other tools, other roster
			b.ownWords.Store(own)
			cfg.Tools = b.turnConfig(t.req.Kind, t.req.Trigger, to, model).Tools
			msgs[len(msgs)-1].Content = b.stateNow() // withState's own copy
		}
		resp, raw, err = b.generate(ctx, t, msgs, cfg)
	}
}

// routeAroundDown moves a turn whose selected provider is marked down
// onto the failover target before its first step (brain.failover
// {reason: provider_down}), so every turn in the down window does not
// first pay for the refusal. The turn may still fail over once more.
func (b *Brain) routeAroundDown(t *turn) {
	b.mu.Lock()
	down := b.isDownLocked(t.provider, t.model)
	b.mu.Unlock()
	if !down {
		return
	}
	to, model, impl, ok := b.failoverTarget(t.provider, t.model)
	if !ok {
		return
	}
	from, fromModel := t.provider, t.model
	b.log.Log(logSource, "brain.failover", "", map[string]any{
		"from": from, "from_model": fromModel, "to": to, "to_model": model, "reason": "provider_down", "turn": t.n, "step": 0, "call": "turn",
	})
	t.tried = append(t.tried, from)
	t.provider, t.model, t.impl = to, model, impl
	b.noteFailover(from, to)
}

// routeAroundOverload starts a turn on the backup when the default was
// overloaded within backupFirstFor. The turn may still go to the default once.
func (b *Brain) routeAroundOverload(t *turn) {
	b.mu.Lock()
	until := b.backupUntil
	b.mu.Unlock()
	if until.IsZero() || !b.cfg.Now().Before(until) {
		return
	}
	to, model, _, ok := b.retryTarget(t.provider, t.model, "timeout", false, t.tried...)
	if !ok || to != t.provider {
		return
	}
	b.log.Log(logSource, "brain.failover", "", map[string]any{
		"from": to, "from_model": t.model, "to": to, "to_model": model, "reason": "recent_overload", "turn": t.n, "step": 0, "call": "turn",
	})
	t.model, t.standIn = model, true
	b.noteFailover(to, to)
}

// firstAttempt is the context of a call's first attempt on provider:
// ctx cut failoverReserve before its deadline when a failover target is
// registered and the attempt still keeps its minimum — failoverMinAttempt
// while provider is on a failing streak, failoverHealthyAttempt otherwise
// — so a provider that hangs until it answers 504 leaves the retry a
// real budget; else ctx itself.
func (b *Brain) firstAttempt(ctx context.Context, provider, model string, tried ...string) (context.Context, context.CancelFunc) {
	dl, ok := ctx.Deadline()
	if !ok {
		return ctx, func() {}
	}
	least := failoverHealthyAttempt
	if b.onFailingStreak(provider) {
		least = failoverMinAttempt
	}
	if time.Until(dl)-failoverReserve < least {
		return ctx, func() {}
	}
	// Not for a backup asked first (routeAroundOverload): it keeps the turn.
	if _, _, _, ok := b.retryTarget(provider, model, "timeout", false, tried...); !ok {
		return ctx, func() {}
	}
	return context.WithDeadline(ctx, dl.Add(-failoverReserve))
}

// generateSummary is the compaction's summary call with the same
// failover as a turn's step: the selected provider first (its target
// when it is marked down), then once the failover target (logged as
// brain.failover {call: compaction}); a refusal (401, 403) marks the
// provider down and moves on to the next candidate.
func (b *Brain) generateSummary(ctx context.Context, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	provider, model, impl := b.current()
	var tried []string
	b.mu.Lock()
	down := b.isDownLocked(provider, model)
	b.mu.Unlock()
	if down {
		if to, toModel, toImpl, ok := b.failoverTarget(provider, model); ok {
			tried = append(tried, provider)
			provider, model, impl = to, toModel, toImpl
		}
	}
	actx, cancel := b.firstAttempt(ctx, provider, model, tried...)
	defer cancel()
	var resp *genai.GenerateContentResponse
	err := b.dailyQuota(provider, model)
	if err == nil {
		resp, err = impl.Generate(actx, model, contents, cfg)
	}
	failedOver, standIn := false, false
	for {
		if err == nil {
			b.answered(provider, model, standIn)
			return resp, nil
		}
		reason, ok := failoverReason(ctx, err)
		if !ok {
			return nil, err
		}
		problem := AccountProblemOfErr(err)
		refused := problem != ProblemNone
		if refused {
			b.markDown(nil, provider, model, standIn, problem, err)
		}
		if failedOver && !refused {
			return nil, err
		}
		tried = append(tried, provider)
		to, toModel, toImpl, ok := b.retryTarget(provider, model, reason, false, tried...)
		if !ok {
			return nil, err
		}
		b.log.Log(logSource, "brain.failover", "", map[string]any{
			"from": provider, "from_model": model, "to": to, "to_model": toModel, "reason": reason, "error": err.Error(), "call": "compaction",
		})
		b.noteFailover(provider, to)
		standIn = to == provider
		provider, model, impl, failedOver = to, toModel, toImpl, true
		resp, err = impl.Generate(ctx, model, contents, cfg)
	}
}

// failoverSucceeded ends the failing streak when the selected provider
// answered.
func (b *Brain) failoverSucceeded(provider string) {
	b.mu.Lock()
	if b.failover.from == provider {
		b.failover.at = nil
	}
	b.mu.Unlock()
}

// noteFailover records a failover away from from (to is where the step
// went). A failover away from a provider that is not the selected one
// (the selection changed during the turn) does not count. After
// failoverStreakNotice consecutive ones within failoverStreakWindow the
// user is told once, at most every failoverNoticeEvery.
func (b *Brain) noteFailover(from, to string) {
	b.mu.Lock()
	now := b.cfg.Now()
	f := &b.failover
	if from != b.curProvider {
		b.mu.Unlock()
		return
	}
	if f.from != from {
		f.from, f.at = from, nil
	}
	f.at = append(f.at, now)
	if len(f.at) > failoverStreakNotice {
		f.at = f.at[len(f.at)-failoverStreakNotice:]
	}
	// A provider down on an account problem was named already
	// (noteAccount): "having trouble" would only repeat it vaguely.
	due := len(f.at) == failoverStreakNotice && now.Sub(f.at[0]) <= failoverStreakWindow &&
		(f.noticed.IsZero() || now.Sub(f.noticed) >= failoverNoticeEvery) && b.notify != nil && !b.isDownLocked(from, b.curModel)
	notify, n := b.notify, len(f.at)
	if due {
		f.noticed = now
	}
	b.mu.Unlock()
	if !due {
		return
	}
	notice := failoverNotice
	b.log.Log(logSource, "brain.failover_notice", "", map[string]any{"from": from, "to": to, "failovers": n, "text": notice.English})
	// Off the turn: the notice path is the supervisor's push, which must
	// not run under whatever the turn's caller holds. Tracked as
	// after-turn work, so Close waits for it before closing the
	// transcript it lands in (safe here: inside the turn's inFlight).
	b.after.Add(1)
	go func() {
		defer b.after.Done()
		notify(notice)
	}()
}

// SetNotifier sets how the orchestrator tells the user something about itself
// (a provider failing over and over): the daemon's spoken push, in the
// user's language. nil turns notices off.
func (b *Brain) SetNotifier(f func(n Notice)) {
	b.mu.Lock()
	b.notify = f
	b.mu.Unlock()
}

// FailureReason is a turn's failure in plain words, for the voice to
// tell the user (the supervisor's fallback facts): what broke, never the
// vendor, the endpoint or the raw error.
func FailureReason(err error) string {
	var api genai.APIError
	var compat *APIError
	switch {
	case err == nil:
		return ""
	case AccountProblemOfErr(err) == ProblemInvalidKey:
		return "the orchestrator's model provider refused the daemon's key or credentials; the user must fix the account, a retry will not help"
	case AccountProblemOfErr(err) == ProblemQuota:
		return "the orchestrator's model provider says the quota is used up; a retry will not help until it resets"
	case AccountProblemOfErr(err) == ProblemBalance:
		return "the orchestrator's model provider says the account balance is used up; the user must top it up, a retry will not help"
	case errors.Is(err, ErrRateLimited) || isRateLimited(err):
		return "the orchestrator's model is rate-limited"
	case isTransportError(err):
		return "the connection to the orchestrator's model broke"
	case errors.Is(err, context.DeadlineExceeded):
		return "the orchestrator's model did not answer in time"
	case (errors.As(err, &api) && api.Code >= 500) || (errors.As(err, &compat) && compat.Status >= 500):
		return "the orchestrator's model had a server error"
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return "the orchestrator's model did not answer in time"
	}
	return "the orchestrator's model returned an error"
}
