package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

type fake struct{ err error }

func (f fake) Status(context.Context, Caller) (Status, error) {
	return Status{Computer: "CANARY-computer"}, f.err
}
func (f fake) ProposePlan(_ context.Context, _ Caller, p Proposal) (Proposed, error) {
	return Proposed{ID: p.Title}, f.err
}
func (f fake) ReadPlan(_ context.Context, _ Caller, id string) (Progress, error) {
	return Progress{State: id}, f.err
}

type logLines []string

func (l *logLines) Log(source, typ, pane string, payload any) {
	*l = append(*l, fmt.Sprint(source, typ, pane, payload))
}

func post(t *testing.T, f fake, log *logLines, version, body string) (int, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("MCP-Protocol-Version", version)
	w := httptest.NewRecorder()
	Handler(f, Local, "test", log).ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// An assistant gets exactly these tools, over an interface that can do nothing else, and
// the gateway's copy, which is what assistants on the web get, says the same. A name added here needs the design to say so first.
func TestToolsArePinned(t *testing.T) {
	_, body := post(t, fake{}, &logLines{}, "2025-11-25", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var got struct {
		Result struct{ Tools []map[string]any }
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	names, methods, ours := "", "", map[any]map[string]any{}
	for _, x := range got.Result.Tools {
		names += fmt.Sprint(x["name"], " ")
		ours[x["name"]] = x
		if a := x["annotations"].(map[string]any); a["idempotentHint"] == false {
			delete(a, "idempotentHint") // the SDK writes out the protocol's default
		}
	}
	var gateway []map[string]any
	b, err := os.ReadFile("../../gateway/src/tools.json")
	if err != nil || json.Unmarshal(b, &gateway) != nil || len(gateway) != len(ours) {
		t.Fatalf("gateway/src/tools.json: %v, %d tools, want %d", err, len(gateway), len(ours))
	}
	for _, want := range gateway {
		if !reflect.DeepEqual(ours[want["name"]], want) {
			t.Errorf("the lists differ:\nhere    %v\ngateway %v", ours[want["name"]], want)
		}
	}
	// What an assistant told its person wrong without these words.
	for tool, words := range map[string][]string{
		"status":       {"shows them the question", "not listed here", "read_plan", "Sheepdog's factory", "do not report it"},
		"propose_plan": {"status does not list your plans", "only owner/name", "only after the person presses Start", "sends text only", "name the commit", "the person adds the files"},
		"read_plan":    {"waiting means the person has not started it"},
	} {
		for _, w := range words {
			if d := fmt.Sprint(ours[tool]["description"]); !strings.Contains(d, w) {
				t.Errorf("%s does not say %q: %s", tool, w, d)
			}
		}
	}
	for m := range reflect.TypeFor[Sheepdog]().Methods() {
		methods += m.Name + " "
	}
	if names != "propose_plan read_plan status " || methods != "ProposePlan ReadPlan Status " {
		t.Errorf("an assistant has the tools %q and can reach %q", names, methods)
	}
}

// What a call returns stays out of the log, and an error's text out of the
// answer: it can name a path.
func TestCallKeepsContentOutOfLogsAndErrors(t *testing.T) {
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status","arguments":{"x":"CANARY-argument"}}}`
	var log logLines
	if _, body := post(t, fake{}, &log, "2025-11-25", call); !strings.Contains(body, "CANARY-computer") {
		t.Fatalf("no answer: %s", body)
	}
	_, body := post(t, fake{err: errors.New("CANARY-error")}, &log, "2025-11-25", call)
	if strings.Contains(body, "CANARY") || !strings.Contains(body, "could not answer") || !strings.Contains(body, `"isError":true`) {
		t.Errorf("a failed call answered %s", body)
	}
	if len(log) != 2 || strings.Contains(fmt.Sprint(log), "CANARY") {
		t.Errorf("want two log lines with no content, got %v", log)
	}
}

// Only a refusal's words reach the assistant, and an argument no tool has is refused.
func TestPlanCalls(t *testing.T) {
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"%s","arguments":%s}}`
	for _, c := range []struct {
		tool, args string
		err        error
		want       string
	}{
		{"propose_plan", `{"place":"p","title":"CANARY-title","plan":"x","done_when":["y"]}`, nil, "CANARY-title"},
		{"propose_plan", `{"place":"p","title":"CANARY-title","plan":"x","done_when":["y"],"files":[{"name":"a.zip","bytes":3,"sha256":"00","note":"n"},{"name":"b"}]}`, nil, "CANARY-title"},
		{"propose_plan", `{"repo":"a/b","title":"CANARY-title","plan":"x","done_when":["y"]}`, nil, "CANARY-title"},
		{"propose_plan", `{"repo":"a/b","branch":"CANARY","title":"x","plan":"x","done_when":["y"]}`, nil, "and nothing else"},
		{"propose_plan", `{"place":"p","title":"CANARY-title","plan":"x","done_when":["y"],"start":true}`, nil, "and nothing else"},
		{"propose_plan", `{"place":"p","title":"CANARY-title","plan":"x","done_when":["y"],"files":[{"name":"a","content":"AAAA"}]}`, nil, "and nothing else"},
		{"propose_plan", `{"done_when":"CANARY"}`, nil, "and nothing else"},
		{"propose_plan", `{}`, fmt.Errorf("CANARY: %w", Refusal("too many")), "too many"},
		{"read_plan", `{"id":"pln-1"}`, nil, "pln-1"},
		{"read_plan", `{}`, errors.New("CANARY"), "could not answer"},
	} {
		var log logLines
		_, body := post(t, fake{c.err}, &log, "2025-11-25", fmt.Sprintf(call, c.tool, c.args))
		if !strings.Contains(body, c.want) || strings.Contains(body, "CANARY") != (c.want == "CANARY-title") || strings.Contains(fmt.Sprint(log), "CANARY") {
			t.Errorf("%s %s: want %q in %s, log %v", c.tool, c.args, c.want, body, log)
		}
	}
}

func TestUnknownProtocolVersionIsAPlainError(t *testing.T) {
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, v := range []string{"2023-01-01", "2099-01-01", "nonsense"} {
		code, body := post(t, fake{}, &logLines{}, v, list)
		if code != 400 || !strings.Contains(strings.ToLower(body), "protocol") || strings.Contains(body, `"tools"`) {
			t.Errorf("version %q: %d %s", v, code, body)
		}
	}
}

// One request is one call: a batch of hundreds fits in a small body.
func TestOneCallPerRequest(t *testing.T) {
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status"}}`
	for body, want := range map[string]int{
		"[" + call + "]": 200,
		" [" + call + "," + strings.Replace(call, "1,", "2,", 1) + "]": 400,
		call + strings.Repeat(" ", 64<<10-len(call)):                   200,
		call + strings.Repeat(" ", 64<<10-len(call)+1):                 413,
	} {
		var log logLines
		if code, answer := post(t, fake{}, &log, "2025-03-26", body); code != want || (len(log) == 1) != (want == 200) {
			t.Errorf("%d bytes: %d, want %d, after %d calls: %s", len(body), code, want, len(log), answer)
		}
	}
}
