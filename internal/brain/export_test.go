package brain

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// QueuedTurns exposes the turn-lock waiter count to the external test
// package so concurrency tests can synchronise without sleeping.
func (b *Brain) QueuedTurns() int { return b.lock.waiting() }

// QueuedCEOTurns returns how many user turns wait for the lock.
func (b *Brain) QueuedCEOTurns() int { return b.lock.ceoWaiting() }

// ToolDeclarations exposes the orchestrator's tool surface to the external test
// package (the adapter's golden tools file is rendered from it).
var ToolDeclarations = toolDeclarations

// waiting reports how many turns are queued behind the current one
// (both priorities), so tests can synchronise without sleeping.
func (l *turnLock) waiting() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ceo) + len(l.event)
}

// NewVertexModelAt is NewVertexModel against baseURL (a fake server).
var NewVertexModelAt = newVertexModel

// NewGenaiModelAt is NewGenaiModel against baseURL (a fake server).
func NewGenaiModelAt(key, baseURL string, log logging.Logger) (*GenaiModel, error) {
	m, err := NewGenaiModel(key, log)
	if err == nil {
		m.newClient = func(ctx context.Context, key string) (*genai.Client, error) {
			return genai.NewClient(ctx, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI, HTTPOptions: genai.HTTPOptions{BaseURL: baseURL}})
		}
	}
	return m, err
}

// NewGenaiModelOver is NewGenaiModelAt over rt in place of the network, so a
// test can run it in a synctest bubble.
func NewGenaiModelOver(key, baseURL string, rt http.RoundTripper, log logging.Logger) (*GenaiModel, error) {
	m, err := NewGenaiModel(key, log)
	if err == nil {
		m.newClient = func(ctx context.Context, key string) (*genai.Client, error) {
			return genai.NewClient(ctx, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI, HTTPClient: &http.Client{Transport: rt}, HTTPOptions: genai.HTTPOptions{BaseURL: baseURL}})
		}
	}
	return m, err
}

// SetFailoverReserve shrinks the failover reserve and the minimum first
// attempt (on a failing streak, and healthy) for a test; the returned
// func restores them.
func SetFailoverReserve(reserve, minAttempt, healthyAttempt time.Duration) func() {
	r, m, h := failoverReserve, failoverMinAttempt, failoverHealthyAttempt
	failoverReserve, failoverMinAttempt, failoverHealthyAttempt = reserve, minAttempt, healthyAttempt
	return func() { failoverReserve, failoverMinAttempt, failoverHealthyAttempt = r, m, h }
}

// IsTransportError exposes isTransportError to the external tests.
var IsTransportError = isTransportError

// Recall runs the recall tool and returns its result text.
func (b *Brain) Recall(query, from string) string { return b.recall(query, from).result }

// StateNow is the state block the next model call would carry.
func (b *Brain) StateNow() string { return b.stateNow() }

// MarkDown marks provider's model down on err, as a call that got it would.
func (b *Brain) MarkDown(provider, model string, err error) {
	b.markDown(nil, provider, model, false, AccountProblemOfErr(err), err)
}

// Summarize is the compaction's model call.
func (b *Brain) Summarize(ctx context.Context, text string) (string, error) {
	return b.summarize(ctx, text)
}
