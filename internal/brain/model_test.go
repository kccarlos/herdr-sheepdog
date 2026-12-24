package brain

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/genai"
)

// ListModels pages through the model list, keeps the
// generateContent models without their "models/" prefix, recommends the
// text models of the gemini / gemma families only, and orders
// recommended first then newest name first; a 429 is one request and
// ErrRateLimited.
func TestGenaiModelListModels(t *testing.T) {
	var hits atomic.Int32
	var limited atomic.Bool
	pages := map[string]string{
		"": `{"models":[
			{"name":"models/gemini-3.5-flash","displayName":"Gemini 3.5 Flash","description":"fast","inputTokenLimit":1048576,"outputTokenLimit":65536,"supportedGenerationMethods":["generateContent","countTokens"]},
			{"name":"models/gemini-3.5-flash-tts","displayName":"TTS","supportedGenerationMethods":["generateContent"]},
			{"name":"models/embedding-001","supportedGenerationMethods":["embedContent"]},
			{"name":"models/gemini-3.8-live","supportedGenerationMethods":["bidiGenerateContent"]}],
			"nextPageToken":"p2"}`,
		"p2": `{"models":[
			{"name":"models/gemini-3.8-flash","displayName":"Gemini 3.8 Flash","inputTokenLimit":2097152,"supportedGenerationMethods":["generateContent"]},
			{"name":"models/gemma-4-27b-it","supportedGenerationMethods":["generateContent"]},
			{"name":"models/gemini-3.5-flash-image","supportedGenerationMethods":["generateContent"]},
			{"name":"models/imagen-5","supportedGenerationMethods":["predict"]},
			{"name":"models/aqa","supportedGenerationMethods":["generateContent"]}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !strings.HasSuffix(r.URL.Path, "/models") {
			http.Error(w, "bad path "+r.URL.Path, 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if limited.Load() {
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"error":{"code":429,"message":"Resource has been exhausted","status":"RESOURCE_EXHAUSTED"}}`))
			return
		}
		if r.URL.Query().Get("pageSize") != "1000" {
			http.Error(w, "pageSize "+r.URL.Query().Get("pageSize"), 400)
			return
		}
		body, ok := pages[r.URL.Query().Get("pageToken")]
		if !ok {
			http.Error(w, "bad page token", 400)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	log := &recLog{}
	m, err := NewGenaiModel("k1", log)
	if err != nil {
		t.Fatal(err)
	}
	m.newClient = func(ctx context.Context, key string) (*genai.Client, error) {
		return genai.NewClient(ctx, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI, HTTPOptions: genai.HTTPOptions{BaseURL: srv.URL}})
	}
	list, err := m.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var rec []bool
	for _, mi := range list {
		names = append(names, mi.Name)
		rec = append(rec, mi.Recommended)
	}
	if got := strings.Join(names, " "); got != "gemma-4-27b-it gemini-3.8-flash gemini-3.5-flash gemini-3.5-flash-tts gemini-3.5-flash-image aqa" {
		t.Errorf("names = %s", got)
	}
	if fmt.Sprint(rec) != "[true true true false false false]" {
		t.Errorf("recommended = %v", rec)
	}
	if f := list[2]; f.DisplayName != "Gemini 3.5 Flash" || f.Description != "fast" || f.InputTokenLimit != 1048576 || f.OutputTokenLimit != 65536 || strings.Join(f.Methods, ",") != "generateContent,countTokens" {
		t.Errorf("gemini-3.5-flash = %+v", f)
	}
	limited.Store(true)
	if _, err := m.ListModels(context.Background()); !errors.Is(err, ErrRateLimited) || hits.Load() != 3 || len(log.ofType("brain.rate_limited")) != 1 {
		t.Errorf("limited: err = %v hits = %d, want 3 (two pages, one 429)", err, hits.Load())
	}
	if _, err := NewGenaiModel("", nil); err == nil {
		t.Error("empty key accepted")
	}
}

// The orchestrator's own client lists and calls models on v1beta, whatever
// the SDK's default is: Google's v1 list has no preview models.
func TestGenaiModelUsesV1beta(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	t.Setenv("GOOGLE_GEMINI_BASE_URL", srv.URL)
	m, err := NewGenaiModel("k1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ListModels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Generate(context.Background(), "gemini-x", genai.Text("hi"), nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths, " "); got != "/v1beta/models /v1beta/models/gemini-x:generateContent" {
		t.Errorf("paths = %s", got)
	}
}

// TestGenaiModelListModelsLive fetches the real catalog once when
// SHEEPDOG_LIVE_CATALOG=1 and a key is set (the model list is a free
// call; it is still one request, so it is opt-in).
func TestGenaiModelListModelsLive(t *testing.T) {
	if os.Getenv("SHEEPDOG_LIVE_CATALOG") != "1" {
		t.Skip("set SHEEPDOG_LIVE_CATALOG=1 to hit the real model list")
	}
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("GEMINI_API_KEY not set")
	}
	m, err := NewGenaiModel(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := m.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ModelInfo{}
	for _, mi := range list {
		byName[mi.Name] = mi
		t.Logf("%-45s recommended=%-5v in=%d display=%q", mi.Name, mi.Recommended, mi.InputTokenLimit, mi.DisplayName)
	}
	for _, want := range []string{"gemini-3.8-flash", "gemini-3.5-flash"} {
		if mi, ok := byName[want]; !ok || !mi.Recommended {
			t.Errorf("%s: listed=%v recommended=%v", want, ok, mi.Recommended)
		}
	}
	for name, mi := range byName {
		if mi.Recommended && (strings.Contains(name, "tts") || strings.Contains(name, "image")) {
			t.Errorf("%s recommended", name)
		}
	}
	if len(list) > 0 && !list[0].Recommended {
		t.Errorf("first entry %q not recommended", list[0].Name)
	}
}
