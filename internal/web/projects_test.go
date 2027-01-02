package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// fakeProjects answers with the samples of the contract and keeps what it got.
type fakeProjects struct {
	heads []projects.Head
	view  projects.View
	page  workerlog.ChatPage
	pic   workerlog.Picture
	reply projects.Reply
	err   error

	got []any // dev, then what came with it, of the last call
}

func (f *fakeProjects) Heads() []projects.Head { return f.heads }
func (f *fakeProjects) View(id string) (projects.View, error) {
	f.got = []any{id}
	return f.view, f.err
}
func (f *fakeProjects) Create(_ context.Context, dev string, in projects.Create) (projects.Head, error) {
	f.got = []any{dev, in}
	return f.view.Head, f.err
}
func (f *fakeProjects) Say(_ context.Context, dev, id string, w projects.Words) (projects.Said, error) {
	f.got = []any{dev, id, w}
	return projects.Said{Kind: projects.SaidSent, Included: 2}, f.err
}
func (f *fakeProjects) Act(_ context.Context, dev, id string, a projects.Act) (projects.View, error) {
	f.got = []any{dev, id, a}
	return f.view, f.err
}
func (f *fakeProjects) Chat(_ context.Context, id string, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	f.got = []any{id, q}
	return f.page, f.err
}
func (f *fakeProjects) Picture(_ context.Context, id, ref string) (workerlog.Picture, error) {
	f.got = []any{id, ref}
	return f.pic, f.err
}
func (f *fakeProjects) Report(_ context.Context, c projects.Command) (projects.Reply, error) {
	f.got = []any{c}
	return f.reply, f.err
}
func (f *fakeProjects) Poke(string) {}
func (f *fakeProjects) RoleOf(pane string) (projects.Tag, bool) {
	return projects.Tag{ID: "p3k9", Role: projects.RoleThread, Thread: "t2"}, pane == "fake:1"
}

// projectSample reads a sample of the contract into v and returns it as it is.
func projectSample(t *testing.T, name string, v any) any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "projects", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
	return raw
}

type projectFixture struct {
	*harness
	api    *fakeProjects
	dev    string
	ticket string
	sample any // view.json
}

func newProjectFixture(t *testing.T) *projectFixture {
	t.Helper()
	f := &projectFixture{harness: newHarness(t, harnessOpts{}), api: &fakeProjects{}}
	f.sample = projectSample(t, "view.json", &f.api.view)
	d := f.pairDevice()
	f.dev, f.ticket = d.id, d.ticket
	f.srv.deps.Projects = f.api
	return f
}

// call is a request of the paired device; body is JSON, "" for none.
func (f *projectFixture) call(method, path, body string) (int, any) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.http.URL+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+ticketPrefix+f.ticket)
	var out any
	code, _ := f.do(req, &out)
	return code, out
}

// Guards against a local program, such as an agent, that acts as the owner, and
// against a device that passes for the voice. It walks routeTable, so a new
// route of a project is covered by itself.
func TestProjectOwnerRoutesNeedADevice(t *testing.T) {
	f := newProjectFixture(t)
	table, err := f.srv.routeTable()
	if err != nil {
		t.Fatal(err)
	}
	walked := 0
	for _, rt := range table {
		method, path := samplePath(rt.pattern)
		if !strings.HasPrefix(path, "/api/projects") || method == http.MethodGet {
			continue
		}
		if path == "/api/projects/report" {
			if rt.access != accessLoopback {
				t.Errorf("%s has access %d, want loopback only", rt.pattern, rt.access)
			}
			continue
		}
		walked++
		refused := func(who string, w *httptest.ResponseRecorder) {
			t.Helper()
			var body projects.Refused
			_ = json.Unmarshal(w.Body.Bytes(), &body)
			if w.Code != http.StatusForbidden || body != (projects.Refused{Code: "proof_required", Error: "proof_required"}) {
				t.Errorf("%s by %s = %d %s, want 403 proof_required", rt.pattern, who, w.Code, w.Body)
			}
		}
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7777"
		w := httptest.NewRecorder()
		f.srv.Handler().ServeHTTP(w, r)
		refused("this computer", w)
		for _, dev := range []string{"", projects.DevVoice} {
			w = httptest.NewRecorder()
			r = httptest.NewRequest(method, path, strings.NewReader("{}"))
			rt.h(w, r.WithContext(context.WithValue(r.Context(), deviceCtxKey{}, dev)))
			refused("device "+`"`+dev+`"`, w)
		}
	}
	if walked < 16 {
		t.Errorf("walked only %d owner routes, the contract has 16", walked)
	}
	if f.api.got != nil {
		t.Errorf("the engine was asked: %v", f.api.got)
	}
}

// Guards against a route that gives the engine another act than the one the
// owner tapped, or lets a client say what only the voice may (heard).
func TestProjectActs(t *testing.T) {
	f := newProjectFixture(t)
	zero := 0
	act := func(a projects.Act) []any { return []any{f.dev, "p3k9", a} }
	for _, c := range []struct {
		route, body string
		want        []any
	}{
		{"POST ", `{"folder":"/g","goal":"Move it","kind":"codex","heard":"x","Heard":"x","-":"x"}`, []any{f.dev, projects.Create{Folder: "/g", Goal: "Move it", Kind: "codex"}}},
		{"POST ", `{"folder":"/g"}`, []any{f.dev, projects.Create{Folder: "/g"}}}, // the goal comes as the first message
		{"POST /p3k9/say", `{"text":"Go on","heard":"go on","Heard":"x"}`, []any{f.dev, "p3k9", projects.Words{Text: "Go on"}}},
		{"POST /p3k9/stop", `{}`, act(projects.Act{Verb: "stop"})},
		{"POST /p3k9/continue", ``, act(projects.Act{Verb: "continue"})},
		{"POST /p3k9/lead", `{"how":"fresh"}`, act(projects.Act{Verb: "lead", Target: "fresh"})},
		{"POST /p3k9/settings", `{"name":"Garden","at_once":5}`, act(projects.Act{Verb: "settings", Text: "Garden", N: 5})},
		{"POST /p3k9/archive", `{"on":true}`, act(projects.Act{Verb: "archive", On: true})},
		{"POST /p3k9/archive", `{"on":false}`, act(projects.Act{Verb: "archive"})},
		{"POST /p3k9/opened", `{"ready_at":"2027-01-02T10:52:00Z"}`, act(projects.Act{Verb: "opened", At: time.Date(2027, 1, 2, 10, 52, 0, 0, time.UTC)})},
		{"POST /p3k9/decisions/3", `{"option":0}`, act(projects.Act{Verb: "decide", N: 3, Option: &zero})},
		{"POST /p3k9/decisions/3", `{"text":"Both"}`, act(projects.Act{Verb: "decide", N: 3, Text: "Both"})},
		{"POST /p3k9/decisions/3", `{"dismiss":true}`, act(projects.Act{Verb: "decide", N: 3, On: true})},
		{"POST /p3k9/notes", `{"text":"Old site stays","pinned":true}`, act(projects.Act{Verb: "note", Text: "Old site stays", On: true})},
		{"POST /p3k9/notes/2", `{"pinned":false}`, act(projects.Act{Verb: "note_pin", N: 2})},
		{"DELETE /p3k9/notes/2", ``, act(projects.Act{Verb: "note_delete", N: 2})},
		{"POST /p3k9/threads/t2/stop", `{}`, act(projects.Act{Verb: "thread_stop", Target: "t2"})},
		{"POST /p3k9/threads/t2/close", `{}`, act(projects.Act{Verb: "thread_close", Target: "t2"})},
		{"POST /p3k9/suggestions/2/start", `{"items":["s4","s5"]}`, act(projects.Act{Verb: "suggest_start", N: 2, Items: []string{"s4", "s5"}})},
		{"POST /p3k9/threads/t2/say", `{"id":"m-1","text":"Go on","device":"x","told":true}`, act(projects.Act{Verb: "thread_say", Target: "t2", ID: "m-1", Text: "Go on"})},
		// An act that is not said clearly is none: {} would end the archive, or unpin.
		{"POST /p3k9/archive", `{}`, nil},
		{"POST /p3k9/notes/2", `{}`, nil},
		{"POST /p3k9/opened", `{}`, nil},
		{"POST /p3k9/lead", `{"how":"new"}`, nil},
		{"POST /p3k9/decisions/3", `{}`, nil},
		{"POST /p3k9/decisions/3", `{"option":0,"text":"Both"}`, nil},
		{"POST /p3k9/suggestions/2/start", `{}`, nil},
		{"POST /p3k9/suggestions/2/start", `{"items":"s4"}`, nil},
		{"POST /p3k9/threads/t2/say", `{"text":"Go on"}`, nil}, // a repeat could not be told from a second message
		{"POST /p3k9/threads/t2/say", `{"id":1,"text":"Go on"}`, nil},
		{"POST /p3k9/say", `Go on`, nil},
		{"POST ", `[]`, nil},
	} {
		f.api.got = nil
		method, path, _ := strings.Cut(c.route, " ")
		code, body := f.call(method, "/api/projects"+path, c.body)
		if !reflect.DeepEqual(f.api.got, c.want) {
			t.Errorf("%s %s gave the engine %+v, want %+v", c.route, c.body, f.api.got, c.want)
		}
		want, answer := http.StatusOK, f.sample
		switch {
		case c.want == nil:
			if m, _ := body.(map[string]any); code != http.StatusBadRequest || m["code"] != projects.CodeBadInput || m["error"] == "" {
				t.Errorf("%s %s = %d %v, want 400 bad_input", c.route, c.body, code, body)
			}
			continue
		case path == "":
			want, answer = http.StatusCreated, projectSample(t, "head.json", &projects.Head{})
			m := f.sample.(map[string]any)
			head := map[string]any{}
			for k := range answer.(map[string]any) { // the Head of this View
				head[k] = m[k]
			}
			answer = head
		case path == "/p3k9/say":
			answer = map[string]any{"kind": "sent", "included": 2.0}
		}
		if code != want || !reflect.DeepEqual(body, answer) {
			t.Errorf("%s = %d %v, want %d %v", c.route, code, body, want, answer)
		}
	}
	if code, body := f.call("POST", "/api/projects/p3k9/decisions/x", `{"option":0}`); code != http.StatusNotFound {
		t.Errorf("a decision without a number = %d %v", code, body)
	}
	for _, ev := range f.log.Tail(0) {
		if strings.Contains(string(ev.Payload), "Go on") || strings.Contains(string(ev.Payload), "Old site stays") {
			t.Errorf("%s has the owner's words: %s", ev.Type, ev.Payload)
		}
	}
}

// Guards against a refusal with another status or shape than the clients were
// built for.
func TestProjectRefusals(t *testing.T) {
	f := newProjectFixture(t)
	var sample struct {
		Owner []struct {
			Status int              `json:"status"`
			Body   projects.Refused `json:"body"`
		} `json:"owner"`
	}
	raw := projectSample(t, "refusals.json", &sample).(map[string]any)["owner"].([]any)
	if len(raw) < 20 {
		t.Fatalf("only %d refusals in the sample", len(raw))
	}
	for i, c := range sample.Owner {
		f.api.err = &factory.Refusal{Code: c.Body.Code, Why: c.Body.Error, Fix: c.Body.Fix}
		want := raw[i].(map[string]any)["body"]
		for _, route := range []string{"GET /p3k9", "GET /p3k9/chat", "GET /p3k9/chat/image?ref=x", "POST /p3k9/stop", "POST /p3k9/say", "POST /p3k9/threads/t2/say"} {
			method, path, _ := strings.Cut(route, " ")
			if code, body := f.call(method, "/api/projects"+path, `{"id":"m-1","text":"x"}`); code != c.Status || !reflect.DeepEqual(body, want) {
				t.Errorf("%s with %s = %d %v, want %d %v", route, c.Body.Code, code, body, c.Status, want)
			}
		}
	}
}

// Guards against reads that differ from the samples, and a chat that is not
// answered as an agent's is.
func TestProjectReads(t *testing.T) {
	f := newProjectFixture(t)
	head := f.api.view.Head
	old := head
	old.ID, old.Archived = "p2aa", true
	f.api.heads = []projects.Head{head, old}

	if code, body := f.call("GET", "/api/projects/p3k9", ""); code != http.StatusOK || !reflect.DeepEqual(body, f.sample) {
		t.Errorf("view = %d %v", code, body)
	}
	var list projects.List
	if code, _ := f.do(f.authedRequest("GET", "/api/projects", f.ticket, nil, nil), &list); code != http.StatusOK || !reflect.DeepEqual(list, projects.List{Projects: []projects.Head{head}, Archived: []projects.Head{old}}) {
		t.Errorf("list = %d %+v", code, list)
	}
	f.api.heads = nil
	if _, body := f.call("GET", "/api/projects", ""); !reflect.DeepEqual(body, map[string]any{"projects": []any{}, "archived": []any{}}) {
		t.Errorf("empty list = %v, want two lists, not null", body)
	}

	var chats []struct {
		Answer workerlog.ChatPage `json:"answer"`
	}
	raw := projectSample(t, "chat.json", &chats).([]any)
	before := int64(2)<<40 | 7 // a line of the second lead
	for i, c := range chats {
		f.api.page = c.Answer
		code, body := f.call("GET", "/api/projects/p3k9/chat?rev=2~9&before=2199023255559", "")
		if code != http.StatusOK || !reflect.DeepEqual(body, raw[i].(map[string]any)["answer"]) {
			t.Errorf("chat %d = %d %v", i, code, body)
		}
	}
	if want := []any{"p3k9", workerlog.ChatQuery{Rev: "2~9", Before: &before}}; !reflect.DeepEqual(f.api.got, want) {
		t.Errorf("the engine got %+v, want %+v", f.api.got, want)
	}
	if code, _ := f.call("GET", "/api/projects/p3k9/chat?from=x", ""); code != http.StatusBadRequest {
		t.Errorf("a from that is no line = %d", code)
	}
	f.api.pic = workerlog.Picture{Data: []byte(chatPNG)}
	res, err := http.DefaultClient.Do(f.authedRequest("GET", "/api/projects/p3k9/chat/image?ref=2~a", f.ticket, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if b, _ := io.ReadAll(res.Body); string(b) != chatPNG || res.Header.Get("Content-Type") != "image/png" || !reflect.DeepEqual(f.api.got, []any{"p3k9", "2~a"}) {
		t.Errorf("picture = %d %q, asked with %v", res.StatusCode, b, f.api.got)
	}
	f.api.err = &supervisor.ReasonError{Reason: "not_reported", Err: errors.New("no chat yet")}
	if code, body := f.call("GET", "/api/projects/p3k9/chat", ""); code != http.StatusNotFound || body.(map[string]any)["reason"] != "not_reported" {
		t.Errorf("a chat the lead has not yet = %d %v", code, body)
	}
}

// Guards against a daemon without the engine that offers projects or changes
// what a client reads today, and a daemon with it that tells no client.
func TestProjectsInState(t *testing.T) {
	f := newProjectFixture(t)
	trackWorking(t, f.harness, "fake:1", "auth", "working")
	trackWorking(t, f.harness, "fake:2", "docs", "working")
	head := f.api.view.Head
	old := head
	old.Archived = true
	f.api.heads = []projects.Head{old, head}
	state := func() (raw string, st StateResponse) {
		t.Helper()
		_, body := f.sendJSON(http.MethodGet, "/api/state", nil, &st)
		return body, st
	}

	raw, st := state()
	if !reflect.DeepEqual(st.Projects, []projects.Head{head}) || strings.Count(raw, `"project": {`) != 1 {
		t.Errorf("state has projects %+v and %d tags, want the open one and 1 tag", st.Projects, strings.Count(raw, `"project": {`))
	}
	for _, a := range st.Agents {
		if got := a.Project != nil; got != (a.PaneID == "fake:1") {
			t.Errorf("agent %s has the tag %+v", a.PaneID, a.Project)
		}
	}
	if has := f.srv.features(); !slices.Contains(has, wsproto.FeatureProjects) || !slices.Contains(has, wsproto.FeatureProjectGoalOptional) || !slices.Contains(has, wsproto.FeatureProjectSuggest) || !slices.Contains(has, wsproto.FeatureProjectThreadSay) {
		t.Error("a feature is not listed")
	}
	if resp := f.getJSON("/api/events?kinds=project", nil); resp != http.StatusOK {
		t.Errorf("events of the family project = %d", resp)
	}

	f.srv.deps.Projects = nil
	if raw, _ := state(); strings.Contains(raw, `"project": `) || strings.Contains(raw, `"projects": `) {
		t.Errorf("without the engine the state still has projects: %s", raw)
	}
	if slices.Contains(f.srv.features(), wsproto.FeatureProjects) {
		t.Error("the feature is listed without the engine")
	}
	table, err := f.srv.routeTable()
	if err != nil {
		t.Fatal(err)
	}
	for _, rt := range table {
		method, path := samplePath(rt.pattern)
		if !strings.HasPrefix(path, "/api/projects") {
			continue
		}
		if code, body := f.call(method, path, "{}"); code != http.StatusServiceUnavailable {
			t.Errorf("%s without the engine = %d %v, want 503", rt.pattern, code, body)
		}
	}
}

// Guards against a key in an answer or the log, and a refused command that
// comes back as an HTTP error, which the mailbox could not say.
func TestProjectReport(t *testing.T) {
	f := newProjectFixture(t)
	const key = "p3k9.t2.c5n8r2vd6j4p"
	cmd := projects.Command{ID: "c-1", Key: key, Verb: "result", Text: "Two dead links.", Flags: map[string][]string{"path": {"links.md"}}}
	report := func(v any) (int, string) {
		t.Helper()
		return f.postJSON("/api/projects/report", v, nil)
	}
	f.api.reply = projects.Reply{OK: true, Say: "The lead gets it."}
	if code, body := report(cmd); code != http.StatusOK || !strings.Contains(body, "The lead gets it.") || !reflect.DeepEqual(f.api.got, []any{cmd}) {
		t.Errorf("report = %d %s; the engine got %+v", code, body, f.api.got)
	}
	f.api.reply = projects.Reply{Code: projects.CodeBadKey, Why: "This run has ended. Stop and tell the user."}
	code, refused := report(cmd)
	if code != http.StatusOK || !strings.Contains(refused, `"ok": false`) || !strings.Contains(refused, "bad_key") {
		t.Errorf("a refused command = %d %s, want 200 with the reply", code, refused)
	}
	f.api.err = errors.New("no run has " + key)
	code, failed := report(cmd)
	if code != http.StatusInternalServerError {
		t.Errorf("a command that failed = %d %s", code, failed)
	}
	f.api.got = nil
	code, unread := report(map[string]any{"key": key, "text": strings.Repeat("x", projects.MailMaxBytes)})
	if code != http.StatusOK || !strings.Contains(unread, projects.CodeBadInput) || f.api.got != nil {
		t.Errorf("a command above 64 KiB = %d %s", code, unread)
	}
	_, wrong := report(map[string]any{"verb": []string{key}})
	for _, said := range []string{refused, failed, unread, wrong} {
		if strings.Contains(said, key) {
			t.Errorf("an answer has the key: %s", said)
		}
	}
	logged := false
	for _, ev := range f.log.Tail(0) {
		logged = logged || ev.Type == "web.project_report_failed"
		if strings.Contains(string(ev.Payload), key) {
			t.Errorf("%s has the key: %s", ev.Type, ev.Payload)
		}
	}
	if !logged {
		t.Error("nothing in the log says that a command failed")
	}
}
