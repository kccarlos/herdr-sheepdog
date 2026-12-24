package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// Model is the one model call the orchestrator makes, in Gemini's terms:
// *GenaiModel implements it over the Gemini API, *OpenAICompatModel
// translates it for an OpenAI-compatible endpoint, and tests inject a
// scripted fake (braintest). The compaction summary and the eval harness
// call it directly with plain contents.
type Model interface {
	Generate(ctx context.Context, model string, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error)
}

// MessageModel is a Model that builds the provider's request from the
// window's own messages instead of genai contents (the loop prefers it
// when the Model implements it). It exists for provider-native data the
// genai types cannot carry: DeepSeek's reasoning_content, which must be
// passed back with every earlier assistant message while tools are
// declared. The adapter re-attaches it from Message.Raw for the messages
// whose Provider and Model are its own, and returns the assistant
// message it got (raw) so the loop can store it on the reply's
// transcript message for the same purpose; raw is nil when there is
// nothing to replay. cfg carries the system instruction, the tools and
// the answer-only tool config exactly as for Generate.
type MessageModel interface {
	GenerateMessages(ctx context.Context, model string, msgs []Message, cfg *genai.GenerateContentConfig) (resp *genai.GenerateContentResponse, raw json.RawMessage, err error)
}

// Provider ids: the key of the orchestrator's provider map, the first half of
// the /debug picker's choice, and Message.Provider on what a model
// produced.
const (
	ProviderGemini   = "gemini"
	ProviderDeepSeek = "deepseek"
	// ProviderVertex is Gemini on Vertex AI: the same GenaiModel and model
	// ids as ProviderGemini, over the [gemini.vertex] key and project.
	ProviderVertex = "vertex"
)

// ModelInfo is one entry of a provider's model catalog, as the /debug
// model picker shows it.
type ModelInfo struct {
	// Name is the id passed to Model.Generate ("gemini-3.5-flash", no
	// "models/" prefix).
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
	// InputTokenLimit / OutputTokenLimit are the provider's limits (0
	// when unknown).
	InputTokenLimit  int `json:"input_token_limit,omitempty"`
	OutputTokenLimit int `json:"output_token_limit,omitempty"`
	// Methods are the generation methods the provider lists for the
	// model; only models supporting generateContent are listed at all.
	Methods []string `json:"methods,omitempty"`
	// Recommended marks a plausible orchestrator model: a text model of the
	// gemini / gemma families that is not a speech, image, video, music,
	// embedding, robotics or live variant. Whether it supports function
	// calling is not discoverable from the list: a bad pick surfaces as a
	// brain.step error and the daemon answers for itself.
	Recommended bool `json:"recommended"`
}

// ModelCatalog lists the models a Model implementation can run; the
// /debug model picker discovers its choices through it. *GenaiModel
// implements it over the Gemini model list.
type ModelCatalog interface {
	ListModels(ctx context.Context) ([]ModelInfo, error)
}

// ErrRateLimited is returned when the provider answered 429.
var ErrRateLimited = errors.New("brain: rate limited")

// ErrNoCatalog is returned by Brain.Models when the model does not
// implement ModelCatalog.
var ErrNoCatalog = errors.New("brain: the model has no catalog")

// catalogPageSize asks for the whole Gemini model list in one page (the
// API's maximum), so a catalog fetch is one request.
const catalogPageSize = 1000

// notRecommended marks the model families the orchestrator cannot use: speech,
// image, video and music generation, transcription, embeddings, robotics,
// computer use and the Live API.
var notRecommended = regexp.MustCompile(`tts|image|transcribe|lyria|robotics|computer-use|omni|antigravity|deep-research|live|embedding|banana`)

// GenaiModel calls Gemini's GenerateContent with one key: a 429 fails the
// call, never a retry here (the free tier needs a cool-down, not a hot
// loop). The client is built lazily. Safe for concurrent use.
type GenaiModel struct {
	key string
	log logging.Logger
	// provider is the id brain.rate_limited names (ProviderGemini or
	// ProviderVertex).
	provider string
	// catalog, when set, is what ListModels returns without a request
	// (Vertex: its model list does not take an API key).
	catalog []ModelInfo
	// noMinimal holds the models that refused thinking level minimal
	// (Generate).
	noMinimal sync.Map

	mu     sync.Mutex
	client *genai.Client
	// newClient overrides the genai constructor (tests).
	newClient func(ctx context.Context, key string) (*genai.Client, error)
}

// NewGenaiModel returns a GenaiModel calling with key. log may be nil.
func NewGenaiModel(key string, log logging.Logger) (*GenaiModel, error) {
	if key == "" {
		return nil, errors.New("brain: no API key configured")
	}
	if log == nil {
		log = logging.NopLogger{}
	}
	return &GenaiModel{key: key, log: log, provider: ProviderGemini, newClient: func(ctx context.Context, key string) (*genai.Client, error) {
		// v1, the SDK's default since 1.79, leaves the preview models out.
		return genai.NewClient(ctx, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI, HTTPOptions: genai.HTTPOptions{APIVersion: "v1beta"}})
	}}, nil
}

// VertexLocation is where the orchestrator calls Gemini on Vertex AI: always
// the global endpoint, whatever gemini.vertex.location says. Checked live
// 2026-10-01 with the API key: the text models (gemini-3.8-flash,
// gemini-3.5-flash, gemini-3.5-flash-lite) answer at global and are "not
// found" at us-central1, while the Live model the voice uses is served
// at us-central1 and not at global (dev/eval/reports/
// 2026-09-29-vertex-live-spike.md), so the two cannot share one location.
const VertexLocation = "global"

// VertexBaseURL is the host of VertexLocation. Set explicitly: the SDK's
// own choice for an API key is the same today, but the orchestrator must not
// follow gemini.vertex.location.
const VertexBaseURL = "https://aiplatform.googleapis.com/"

// VertexModels is the Vertex provider's catalog for the /debug picker: a
// static list, because Vertex's model listing (publishers/google/models,
// and the OpenAI-compatible endpoints/openapi/models) refuses an API key
// (401 / 404). The Flash entries answered generateContent at global on
// 2026-10-01; gemini-3.8-pro, gemini-3.5-pro and gemini-3.8-flash-lite
// did not (404). gemini-4-hydrogen is here from Google's page for it
// (2026-12-22), not from a call.
var VertexModels = []ModelInfo{
	{Name: "gemini-3.8-flash", DisplayName: "Gemini 3.8 Flash", Methods: []string{"generateContent"}, Recommended: true},
	{Name: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen", Methods: []string{"generateContent"}, Recommended: true},
	{Name: "gemini-3.5-flash", DisplayName: "Gemini 3.5 Flash", Methods: []string{"generateContent"}, Recommended: true},
	{Name: "gemini-3.5-flash-lite", DisplayName: "Gemini 3.5 Flash-Lite", Methods: []string{"generateContent"}, Recommended: true},
}

// NewVertexModel returns a GenaiModel calling Gemini on Vertex AI with
// one API key (bound to a service account; no OAuth) in project, at
// VertexLocation. It is the Gemini provider's model, so thought
// signatures round-trip exactly as there (Message.Raw holds the model
// content); a 429 logs brain.rate_limited once and fails the call with
// ErrRateLimited, no retry. log may be nil.
func NewVertexModel(apiKey, project string, log logging.Logger) (*GenaiModel, error) {
	return newVertexModel(apiKey, project, VertexBaseURL, log)
}

func newVertexModel(apiKey, project, baseURL string, log logging.Logger) (*GenaiModel, error) {
	switch {
	case apiKey == "":
		return nil, errors.New("brain: vertex: no API key configured")
	case project == "":
		return nil, errors.New("brain: vertex: no project configured")
	}
	m, err := NewGenaiModel(apiKey, log)
	if err != nil {
		return nil, fmt.Errorf("brain: vertex: %w", err)
	}
	m.provider = ProviderVertex
	m.catalog = VertexModels
	m.newClient = func(ctx context.Context, key string) (*genai.Client, error) {
		return genai.NewClient(ctx, vertexClientConfig(key, project, baseURL))
	}
	return m, nil
}

// vertexClientConfig is the genai configuration for Vertex AI with an
// API key: the SDK sends it as x-goog-api-key, skips Application Default
// Credentials, and builds projects/{project}/locations/global/publishers/
// google/models/{model} from Project and Location.
func vertexClientConfig(apiKey, project, baseURL string) *genai.ClientConfig {
	return &genai.ClientConfig{
		Backend:     genai.BackendVertexAI,
		APIKey:      apiKey,
		Project:     project,
		Location:    VertexLocation,
		HTTPOptions: genai.HTTPOptions{BaseURL: baseURL, APIVersion: "v1beta1"},
	}
}

// Generate implements Model. A model without a minimal thinking level
// (thinkingOff, an event turn's) gets low, its least, rather than a 400
// on every event turn: a Pro model up front, and any other model once it
// has refused minimal (gemini-3.8-flash does, on AI Studio and Vertex,
// checked 2026-10-01): that one 400 is retried at low right away and the
// model remembered, so it costs one extra request per run.
func (m *GenaiModel) Generate(ctx context.Context, model string, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	minimal := cfg != nil && cfg.ThinkingConfig != nil && cfg.ThinkingConfig.ThinkingLevel == genai.ThinkingLevelMinimal
	_, refused := m.noMinimal.Load(model)
	if minimal && (strings.Contains(model, "-pro") || refused) {
		cfg, minimal = thinkingLow(cfg), false
	}
	contents = signCalls(contents)
	var resp *genai.GenerateContentResponse
	call := func(client *genai.Client) error {
		var err error
		resp, err = client.Models.GenerateContent(ctx, model, contents, cfg)
		return err
	}
	err := m.withClient(ctx, model, call)
	if minimal && minimalRefused(err) {
		m.noMinimal.Store(model, true)
		cfg = thinkingLow(cfg)
		err = m.withClient(ctx, model, call)
	}
	return resp, err
}

// signCalls gives a step whose first function call has no thought signature
// (another provider or model made it) Google's value that skips the check.
// Without one helium, 4 Hydrogen and 3.8 Flash answered 400 on AI Studio
// (2026-12-21); with the value all three answered. Not tried on Vertex.
// contents is not changed.
func signCalls(contents []*genai.Content) []*genai.Content {
	out := slices.Clone(contents)
	for i, c := range contents {
		if c == nil || c.Role != genai.RoleModel {
			continue
		}
		j := slices.IndexFunc(c.Parts, func(p *genai.Part) bool { return p != nil && p.FunctionCall != nil })
		if j < 0 || len(c.Parts[j].ThoughtSignature) > 0 {
			continue
		}
		part, signed := *c.Parts[j], *c
		part.ThoughtSignature = []byte("skip_thought_signature_validator")
		signed.Parts = slices.Clone(c.Parts)
		signed.Parts[j], out[i] = &part, &signed
	}
	return out
}

// thinkingLow is cfg at thinking level low.
func thinkingLow(cfg *genai.GenerateContentConfig) *genai.GenerateContentConfig {
	c := *cfg
	c.ThinkingConfig = &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelLow}
	return &c
}

// minimalRefused reports the 400 a model without a minimal thinking
// level answers. The wording has changed: "Thinking level is
// unsupported: THINKING_LEVEL_MINIMAL" (2026-10-01) and, from Vertex on
// 2026-10-03, "Thinking level MINIMAL is not supported for this model.
// Please retry with other thinking level." (seen in the tier-3 bench:
// every announce turn on gemini-3.8-flash fell back).
func minimalRefused(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "thinking level") && strings.Contains(s, "minimal") &&
		(strings.Contains(s, "unsupported") || strings.Contains(s, "not supported"))
}

// ListModels implements ModelCatalog: the Gemini model list (a free
// call, not billed against the per-model quota), filtered to the models
// that support generateContent, recommended ones first then newest name
// first.
func (m *GenaiModel) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if m.catalog != nil {
		return append([]ModelInfo(nil), m.catalog...), nil
	}
	var raw []*genai.Model
	err := m.withClient(ctx, "", func(client *genai.Client) error {
		raw = raw[:0]
		page, err := client.Models.List(ctx, &genai.ListModelsConfig{PageSize: catalogPageSize})
		for err == nil {
			raw = append(raw, page.Items...)
			page, err = page.Next(ctx)
		}
		if errors.Is(err, genai.ErrPageDone) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return catalogFromModels(raw), nil
}

// catalogFromModels maps the provider's list onto ModelInfo (see
// ListModels for the filter and order).
func catalogFromModels(raw []*genai.Model) []ModelInfo {
	out := make([]ModelInfo, 0, len(raw))
	for _, gm := range raw {
		if gm == nil || !supports(gm.SupportedActions, "generateContent") {
			continue
		}
		name := strings.TrimPrefix(gm.Name, "models/")
		out = append(out, ModelInfo{
			Name: name, DisplayName: gm.DisplayName, Description: gm.Description,
			InputTokenLimit: int(gm.InputTokenLimit), OutputTokenLimit: int(gm.OutputTokenLimit),
			Methods: append([]string(nil), gm.SupportedActions...), Recommended: recommended(name),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Recommended != out[j].Recommended {
			return out[i].Recommended
		}
		return out[i].Name > out[j].Name
	})
	return out
}

// RecommendedModel reports whether a Gemini model id looks like a text
// model the orchestrator can run (the setup page's Gemini model picker).
func RecommendedModel(name string) bool { return recommended(name) }

// recommended reports whether name looks like a text model the orchestrator can
// run (ModelInfo.Recommended).
func recommended(name string) bool {
	return (strings.HasPrefix(name, "gemini-") || strings.HasPrefix(name, "gemma-")) && !notRecommended.MatchString(name)
}

func supports(methods []string, want string) bool {
	for _, m := range methods {
		if m == want {
			return true
		}
	}
	return false
}

// withClient runs call with the client, built on first use. A 429 is
// logged (model is for that event only) and fails the call, no retry.
func (m *GenaiModel) withClient(ctx context.Context, model string, call func(*genai.Client) error) error {
	client, err := m.getClient(ctx)
	if err != nil {
		return err
	}
	err = call(client)
	if !isRateLimited(err) || ctx.Err() != nil {
		return err
	}
	wait, _ := retryDelay(err)
	m.log.Log(logSource, "brain.rate_limited", "", map[string]any{
		"provider": m.provider, "model": model, "retry_after_ms": wait.Milliseconds(),
	})
	return fmt.Errorf("%w: %v", ErrRateLimited, err)
}

// getClient returns the client, building it on first use.
func (m *GenaiModel) getClient(ctx context.Context) (*genai.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.client == nil {
		c, err := m.newClient(ctx, m.key)
		if err != nil {
			return nil, fmt.Errorf("brain: client: %w", err)
		}
		m.client = c
	}
	return m.client, nil
}

var (
	// addresses are cut out before an error's words are read: a port, or a
	// project id in a path, can hold "429".
	addresses = regexp.MustCompile(`(wss?|https?)://\S+|[0-9.\]]+:[0-9]+`)
	status429 = regexp.MustCompile(`\b429\b`)
)

// isRateLimited reports whether err is an HTTP 429 / RESOURCE_EXHAUSTED. The
// status of an API error decides; only an error without one is read.
func isRateLimited(err error) bool {
	if err == nil {
		return false
	}
	var api genai.APIError
	if errors.As(err, &api) && api.Code != 0 {
		return api.Code == 429
	}
	var compat *APIError
	if errors.As(err, &compat) {
		return compat.Status == 429
	}
	s := addresses.ReplaceAllString(strings.ToLower(err.Error()), " ")
	for _, needle := range []string{"resource_exhausted", "quota", "rate limit", "too many requests"} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return status429.MatchString(s)
}

var retryDelayRE = regexp.MustCompile(`(?i)(?:retrydelay"?\s*:\s*"?|retry (?:in|after)\s+)(\d+(?:\.\d+)?)\s*s`)

// retryDelay extracts RetryInfo.retryDelay ("30s") from an error message.
func retryDelay(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	m := retryDelayRE.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	secs, perr := strconv.ParseFloat(m[1], 64)
	if perr != nil || secs <= 0 {
		return 0, false
	}
	return time.Duration(secs * float64(time.Second)), true
}
