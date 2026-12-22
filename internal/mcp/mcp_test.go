package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type fake struct{ err error }

func (f fake) Status(context.Context, Caller) (Status, error) {
	return Status{Computer: "CANARY-computer"}, f.err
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

// An assistant gets exactly these tools, over an interface that can do
// nothing else. A name added here needs the design to say so first.
func TestToolsArePinned(t *testing.T) {
	_, body := post(t, fake{}, &logLines{}, "2025-11-25", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var got struct {
		Result struct{ Tools []sdk.Tool }
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	names, methods := "", ""
	for _, x := range got.Result.Tools {
		names += x.Name + " "
		if x.Title == "" || !x.Annotations.ReadOnlyHint || *x.Annotations.DestructiveHint {
			t.Errorf("%s needs a title and the read-only hint: %+v", x.Name, x)
		}
	}
	for m := range reflect.TypeFor[Sheepdog]().Methods() {
		methods += m.Name + " "
	}
	if names != "status " || methods != "Status " {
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
