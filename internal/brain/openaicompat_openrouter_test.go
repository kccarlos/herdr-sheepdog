package brain_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
)

func openRouterModel(t *testing.T, h http.HandlerFunc) *brain.OpenAICompatModel {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	m, err := brain.NewOpenAICompatModel(brain.OpenAICompatConfig{Provider: "openrouter", BaseURL: srv.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// OpenRouter can report a failure in the body of an HTTP 200; it must keep
// its status and words, or a used-up balance is not told to the user.
func TestOpenRouterErrorInA200Body(t *testing.T) {
	m := openRouterModel(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"error":{"code":402,"message":"Insufficient credits"}}`)
	})
	_, err := m.Generate(context.Background(), "a/b", []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}, nil)
	if got := brain.AccountProblemOfErr(err); got != brain.ProblemBalance {
		t.Errorf("problem = %q, err = %v", got, err)
	}
}

// A failure on the choice (finish_reason "error") is not an answer: the
// partial text or tool call that came with it must not be used.
func TestOpenRouterErrorOnTheChoice(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want brain.AccountProblem
	}{
		"partial text": {`{"choices":[{"message":{"content":"I have sent"},"finish_reason":"error"}]}`, brain.ProblemNone},
		"no balance":   {`{"choices":[{"message":{"content":""},"finish_reason":"error","error":{"code":402,"message":"Insufficient credits"}}]}`, brain.ProblemBalance},
		"tool call":    {`{"choices":[{"message":{"tool_calls":[{"id":"c1","type":"function","function":{"name":"approve","arguments":"{}"}}]},"error":{"code":502,"message":"Provider disconnected"}}]}`, brain.ProblemNone},
	} {
		m := openRouterModel(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) })
		resp, err := m.Generate(context.Background(), "a/b", []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}, nil)
		var api *brain.APIError
		if !errors.As(err, &api) || resp != nil || brain.AccountProblemOfErr(err) != tc.want {
			t.Errorf("%s: resp = %v, err = %v", name, resp, err)
		}
	}
}

func TestOpenRouterRateLimitInA200Body(t *testing.T) {
	m := openRouterModel(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"error":{"code":429,"message":"Rate limit reached"}}`)
	})
	_, err := m.Generate(context.Background(), "a/b", []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}, nil)
	if !errors.Is(err, brain.ErrRateLimited) {
		t.Errorf("err = %v", err)
	}
}

// reasoning_details must go back with the tool call it came with (Gemini 3
// through OpenRouter refuses the next step without it), and the model that
// answered is reported.
func TestOpenRouterReasoningDetailsReplayed(t *testing.T) {
	var sent string
	m := openRouterModel(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		_, _ = io.WriteString(w, `{"model":"a/b-0001","choices":[{"message":{"role":"assistant","reasoning_details":[{"type":"reasoning.encrypted","data":"SIG"}],"tool_calls":[{"id":"c1","type":"function","function":{"name":"look","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
	})
	ask := brain.Message{Kind: brain.KindCEOUtterance, Content: "hi", Turn: 1}
	resp, raw, err := m.GenerateMessages(context.Background(), "a/b", []brain.Message{ask}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ModelVersion != "a/b-0001" {
		t.Errorf("served model = %q", resp.ModelVersion)
	}
	call := brain.Message{Kind: brain.KindToolCall, Turn: 1, Provider: "openrouter", Model: "a/b", Raw: raw, ToolCall: &brain.ToolCall{ID: "c1", Name: "look"}}
	result := brain.Message{Kind: brain.KindToolResult, Turn: 1, Content: "ok", ToolResult: &brain.ToolResult{ID: "c1", Name: "look"}}
	if _, _, err := m.GenerateMessages(context.Background(), "a/b", []brain.Message{ask, call, result}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent, `"reasoning_details":[{"type":"reasoning.encrypted","data":"SIG"}]`) {
		t.Errorf("the second step did not send reasoning_details back: %s", sent)
	}
}
