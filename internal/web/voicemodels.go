package web

// The live voice model lists behind GET /api/voice/providers: fetched
// from each provider's API (Google AI Studio's model list, OpenAI's
// /models) in the background, cached, and never waited on by a plain GET.

import (
	"context"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// VoiceModelFetcher lists voice provider id's Live models from its API
// (Deps.VoiceModels). An error is shown to the user, so it must not hold
// a key.
type VoiceModelFetcher func(ctx context.Context, provider string) ([]string, error)

const (
	// voiceModelsTTL is how long a fetched list (or a failed fetch) is
	// kept before a GET starts a new fetch.
	voiceModelsTTL = 10 * time.Minute
	// voiceModelsFetchTimeout bounds one fetch.
	voiceModelsFetchTimeout = 10 * time.Second
	// voiceModelsRefreshWait bounds how long GET ?refresh=1 waits for a
	// fetch before it answers what it has.
	voiceModelsRefreshWait = 5 * time.Second
)

// voiceModelCache is each provider's last fetched list. One fetch per
// provider runs at a time.
type voiceModelCache struct {
	mu      sync.Mutex
	entries map[string]*voiceModelEntry
}

type voiceModelEntry struct {
	models    []string
	fetchedAt time.Time // the last successful fetch; zero: none yet
	tried     time.Time // when the last fetch ended
	err       string    // the last fetch's error ("": it worked)
	running   chan struct{}
}

// refreshVoiceModels starts a background fetch of provider id's list
// when it has none, its last fetch is older than voiceModelsTTL, or force
// is set and the last fetch failed or none worked yet. It returns a
// channel closed when the running fetch ends (nil: none runs).
func (s *Server) refreshVoiceModels(id string, force bool) <-chan struct{} {
	c := &s.voiceModels
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]*voiceModelEntry{}
	}
	e := c.entries[id]
	if e == nil {
		e = &voiceModelEntry{}
		c.entries[id] = e
	}
	if e.running != nil {
		return e.running
	}
	due := e.tried.IsZero() || s.deps.Now().Sub(e.tried) >= voiceModelsTTL || (force && (e.err != "" || e.fetchedAt.IsZero()))
	if !due {
		return nil
	}
	done := make(chan struct{})
	e.running = done
	fetch := s.deps.VoiceModels
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), voiceModelsFetchTimeout)
		models, err := fetch(ctx, id)
		cancel()
		if err == nil && s.deps.VoiceSwitch != nil {
			// Before the cache says "live", so a GET never shows a live
			// source without its models.
			s.deps.VoiceSwitch.SetLiveModels(id, models)
		}
		c.mu.Lock()
		e.running, e.tried = nil, s.deps.Now()
		if err != nil {
			e.err = err.Error()
		} else {
			e.models, e.fetchedAt, e.err = append([]string(nil), models...), e.tried, ""
		}
		c.mu.Unlock()
	}()
	return done
}

// withLiveModels sets each fetchable provider's models_source,
// models_error and models_fetched_at from the cache, starting a fetch
// where one is due. With wait, it first waits (at most
// voiceModelsRefreshWait, or until ctx ends) for the fetches it started
// or found running. The models themselves come from the switcher
// (SetLiveModels).
func (s *Server) withLiveModels(ctx context.Context, providers []voice.ProviderInfo, wait bool) []voice.ProviderInfo {
	if s.deps.VoiceModels == nil {
		return providers
	}
	var pending []<-chan struct{}
	for _, p := range providers {
		if p.ModelsSource != "builtin" || !p.Available {
			continue
		}
		if ch := s.refreshVoiceModels(p.ID, wait); ch != nil {
			pending = append(pending, ch)
		}
	}
	if wait && len(pending) > 0 {
		timer := time.NewTimer(voiceModelsRefreshWait)
		defer timer.Stop()
	waiting:
		for _, ch := range pending {
			select {
			case <-ch:
			case <-timer.C:
				break waiting
			case <-ctx.Done():
				break waiting
			}
		}
		// The fetches set the switcher's lists: read them again.
		providers = s.deps.VoiceSwitch.Providers()
	}
	c := &s.voiceModels
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, p := range providers {
		e := c.entries[p.ID]
		if p.ModelsSource != "builtin" || !p.Available || e == nil {
			continue
		}
		providers[i].ModelsError = e.err
		if !e.fetchedAt.IsZero() {
			at := e.fetchedAt.UTC()
			providers[i].ModelsFetchedAt = &at
			providers[i].ModelsSource = "live"
			if e.err != "" {
				providers[i].ModelsSource = "stale"
			}
		}
	}
	return providers
}
