package brain_test

import (
	"context"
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
