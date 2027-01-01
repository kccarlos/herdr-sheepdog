package workerlog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	pngBytes = []byte("\x89PNG\r\n\x1a\nnot much of a picture")
	png64    = base64.StdEncoding.EncodeToString(pngBytes)
)

// chatWorld is a session file that a test writes and reads as a chat.
type chatWorld struct {
	t    *testing.T
	r    *Reader
	path string
	sess Session
}

func newChat(t *testing.T, f Format, lines ...string) *chatWorld {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	w := &chatWorld{t: t, r: New(Options{}), path: filepath.Join(dir, "logs", "transcript.jsonl")}
	w.sess = Session{Agent: string(f), Kind: "path", Value: w.path, Cwd: filepath.Join(dir, "repo")}
	for _, d := range []string{"logs", "repo"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	w.write(lines...)
	return w
}

func (w *chatWorld) write(lines ...string) {
	w.t.Helper()
	fh, err := os.OpenFile(w.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = fh.Close() }()
	for _, l := range lines {
		if _, err := fh.WriteString(l + "\n"); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *chatWorld) get(q ChatQuery) ChatPage {
	w.t.Helper()
	p, err := w.r.Chat(w.sess, q)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// short is a page as lines a test can read.
func short(p ChatPage) []string {
	out := []string{}
	for _, it := range p.Items {
		s := it.Kind + ": " + it.Text
		if it.Tool != nil {
			s = fmt.Sprintf("%s %s: %s", it.Tool.What, it.Tool.State, it.Tool.Title)
			if it.Tool.Input != "" {
				s += " < " + it.Tool.Input
			}
			if it.Tool.Output != "" {
				s += " > " + it.Tool.Output
			}
		}
		for _, pic := range it.Images {
			s += " [" + pic.Name + "]"
		}
		out = append(out, s)
	}
	return out
}

func (w *chatWorld) want(p ChatPage, want ...string) {
	w.t.Helper()
	if got := short(p); !reflect.DeepEqual(got, append([]string{}, want...)) {
		w.t.Errorf("chat\n got %q\nwant %q", got, want)
	}
}

func user(text string) string {
	q, _ := json.Marshal(text)
	return fmt.Sprintf(`{"type":"user","timestamp":"2026-12-26T09:00:00.123Z","message":{"content":%s}}`, q)
}

func answer(text string) string {
	q, _ := json.Marshal(text)
	return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":%s}]}}`, q)
}

func TestChatOfClaude(t *testing.T) {
	w := newChat(t, FormatClaude,
		user("<system-reminder>be brief</system-reminder>Fix the total."),
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"Rounding."},{"type":"text","text":"Looking."},{"type":"tool_use","id":"a","name":"Bash","input":{"command":"go test ./...\ngo vet"}},{"type":"tool_use","id":"b","name":"Edit","input":{"file_path":"REPO/a.go","old_string":"x\ny","new_string":"z"}}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"A subagent's."}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":true,"content":[{"type":"text","text":"\u001b[31mFAIL\u001b[0m"}]}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b","content":[{"type":"text","text":"ok"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+png64+`"}}]}]}}`,
		`{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Also the tax."}}`,
		`{"type":"attachment","attachment":{"type":"queued_command","commandMode":"task-notification","prompt":"<task-notification>"}}`,
		user("<command-name>/model</command-name><command-args>opus</command-args>"),
		user("<local-command-stdout>Set model to opus</local-command-stdout>"),
		user("<bash-input>git status</bash-input>"),
		user("\n\n<pasted_content id=\"e084\">\nTwo lines:\n\n  <pasted_content id=\"e084\"> stays\n</pasted_content id=\"e084\">\n"),
		user("<task-notification>done</task-notification>"),
		user("[Request interrupted by user]"),
		user("[Request interrupted by user for tool use]"),
		`{"type":"user","isCompactSummary":true,"message":{"content":"The summary."}}`,
		`{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"type":"text","text":"Usage limit reached"}]}}`,
	)
	p := w.get(ChatQuery{})
	w.want(p,
		"user: Fix the total.",
		"thinking: Rounding.",
		"assistant: Looking.",
		"run failed: go test ./... < go test ./...\ngo vet > FAIL",
		"edit done: REPO/a.go < -x\n-y\n+z > ok [picture.png]",
		"user: Also the tax.",
		"user: /model opus",
		"notice: Set model to opus",
		"user: ! git status",
		"user: Two lines:\n\n  <pasted_content id=\"e084\"> stays",
		"notice: Interrupted",
		"notice: Conversation compacted",
		"notice: Usage limit reached",
	)
	if p.Items[0].At != "2026-12-26T09:00:00Z" || p.More || p.Reset || p.Unchanged {
		t.Errorf("at %q, page %+v", p.Items[0].At, p)
	}
	seen := map[string]bool{}
	for _, it := range p.Items {
		if seen[it.ID] {
			t.Errorf("id %q twice", it.ID)
		}
		seen[it.ID] = true
	}
	pic, err := w.r.Picture(t.Context(), w.sess, p.Items[4].Images[0].Ref, nil)
	if err != nil || string(pic.Data) != string(pngBytes) {
		t.Errorf("Picture = %q, %v", pic.Data, err)
	}
}

// Codex writes one of two histories; both read the same.
func TestChatOfCodex(t *testing.T) {
	older := newChat(t, FormatCodex,
		`{"type":"session_meta","payload":{"id":"s"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>"}]}}`,
		`{"type":"event_msg","payload":{"type":"user_message","message":"# Context\n## My request for Codex:\nFix the total.","images":["data:image/png;base64,`+png64+`"]}}`,
		`{"type":"event_msg","payload":{"type":"agent_reasoning","text":"Rounding."}}`,
		`{"type":"response_item","payload":{"type":"function_call","call_id":"a","name":"shell_command","arguments":"{\"command\":\"go test\"}"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"Exit code: 1\nWall time: 1 s\nOutput:\nFAIL"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","call_id":"b","name":"apply_patch","input":"*** Begin Patch\n*** Update File: a.go\n-x\n+z\n*** End Patch"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"b","output":"{\"output\":\"Done\",\"metadata\":{\"exit_code\":0}}"}}`,
		`{"type":"event_msg","payload":{"type":"agent_message","message":"Fixed."}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Fixed."}]}}`,
	)
	older.want(older.get(ChatQuery{}),
		"user: Fix the total. [picture.png]",
		"thinking: Rounding.",
		"run failed: go test > FAIL",
		"edit done: a.go < *** Begin Patch\n*** Update File: a.go\n-x\n+z\n*** End Patch > Done",
		"assistant: Fixed.",
	)
	newer := newChat(t, FormatCodex,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","id":"u","content":[{"type":"text","text":"Fix the total."},{"type":"image","image_url":"data:image/png;base64,`+png64+`"}]}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"Reasoning","id":"r","summary_text":["Rounding."]}}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","call_id":"c","name":"exec","input":"await tools.exec({cmd: \"go test\"})"}}`,
	)
	p := newer.get(ChatQuery{})
	newer.want(p, "user: Fix the total. [picture.png]", "thinking: Rounding.", "run running: go test")
	newer.write(
		`{"type":"response_item","payload":{"type":"function_call","call_id":"e0","name":"shell_command","arguments":"{\"command\":\"ls\"}"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"e0","command":"ls","aggregated_output":"a.go","exit_code":0,"status":"completed"}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"e1","command":["/bin/zsh","-lc","go test"],"aggregated_output":"FAIL","exit_code":1,"status":"failed"}}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c","output":"FAIL"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":"e2","changes":{"REPO/a.go":{"type":"update","unified_diff":"@@\n-x\n+z"}},"status":"completed"}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","id":"m","content":[{"type":"Text","text":"Fixed."}]}}}`,
	)
	from := p.Items[2].Line
	newer.want(newer.get(ChatQuery{Rev: p.Rev, From: &from}),
		"run done: ls > a.go",
		"run failed: go test > FAIL",
		"edit done: REPO/a.go < @@\n-x\n+z",
		"assistant: Fixed.",
	)
}

// Catches: the whole session's tokens, or tokens without the 12,000 that Codex
// leaves out, taken for the context; a count that says nothing, or an older page's,
// taken for the newest; and news that do not bring the new one.
func TestChatOfCodexSaysHowFullTheContextIs(t *testing.T) {
	count := func(info string) string {
		return `{"type":"event_msg","payload":{"type":"token_count","info":` + info + `,"rate_limits":null}}`
	}
	tokens := func(last, window string) string {
		return count(`{"total_token_usage":{"total_tokens":900000},"last_token_usage":{"total_tokens":` + last + `},"model_context_window":` + window + `}`)
	}
	w := newChat(t, FormatCodex, `{"type":"event_msg","payload":{"type":"user_message","message":"Fix it"}}`, tokens("162000", "252000"))
	check := func(p ChatPage, want string) {
		t.Helper()
		got, _ := json.Marshal(p.ContextUsed)
		if string(got) != want {
			t.Errorf("context used = %s, want %s", got, want)
		}
	}
	p := w.get(ChatQuery{})
	check(p, "62")
	w.write(tokens("252001", "252000"), count("null"), tokens("0", "252000"), tokens("5", "null"))
	from := p.Items[0].Line
	p = w.get(ChatQuery{Rev: p.Rev, From: &from})
	check(p, "100")
	w.write(`{"type":"event_msg","payload":{"type":"agent_message","message":"Done"}}`, tokens("9000", "252000"))
	p = w.get(ChatQuery{Rev: p.Rev, From: &from})
	check(p, "0")
	check(w.get(ChatQuery{Rev: p.Rev, Before: &p.Items[1].Line}), "null")
}

// Going back in Codex takes the turns away; when they are older than what the
// client asked for, it gets the whole page anew.
func TestChatGoesBack(t *testing.T) {
	said := func(s string) string {
		return `{"type":"event_msg","payload":{"type":"user_message","message":"` + s + `"}}`
	}
	w := newChat(t, FormatCodex, said("one"), said("two"), said("three"))
	p := w.get(ChatQuery{})
	from := p.Items[2].Line
	w.write(`{"type":"event_msg","payload":{"type":"thread_rolled_back","num_turns":2}}`, said("four"))
	got := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(got, "user: one", "user: four")
	if !got.Reset {
		t.Error("the client was not told to drop what it had")
	}
	w.write(`{"type":"event_msg","payload":{"type":"thread_rolled_back","num_turns":1}}`)
	from = got.Items[0].Line
	again := w.get(ChatQuery{Rev: got.Rev, From: &from})
	w.want(again, "user: one")
	if again.Reset {
		t.Error("what changed was after from: no reset")
	}
}

func agyChatLine(i int, kind, rest string) string {
	return fmt.Sprintf(`{"step_index":%d,"type":%q,"status":"DONE","created_at":"2026-12-26T09:00:%02dZ"%s}`, i, kind, i, rest)
}

func TestChatOfAgy(t *testing.T) {
	w := newChat(t, FormatAgy,
		agyChatLine(0, "USER_INPUT", `,"content":"<USER_REQUEST>\nFix the total.\n</USER_REQUEST>\n<ADDITIONAL_METADATA>x</ADDITIONAL_METADATA>"`),
		agyChatLine(1, "PLANNER_RESPONSE", `,"thinking":"Rounding.","content":"Looking.","tool_calls":[{"name":"run_command","args":{"CommandLine":"\"go test\""}},{"name":"view_file","args":{"AbsolutePath":"/w/a.go"}},{"name":"run_command","args":{"CommandLine":"\"make\""}},{"name":"grep_search","args":{"Query":"total"}}]`),
		agyChatLine(2, "GENERIC", `,"content":"Created At: x\nCompleted At: y\n\nPASS"`),
		`{"step_index":3,"type":"GENERIC","status":"ERROR","error":"no such file"}`,
		`{"step_index":4,"type":"GENERIC","status":"CANCELED","content":"Created At: x\nCompleted At: y\n\nhalf"}`,
	)
	p := w.get(ChatQuery{})
	w.want(p, "user: Fix the total.", "thinking: Rounding.", "assistant: Looking.",
		"run done: go test > PASS", "read failed: /w/a.go > no such file", "run failed: make > half", "search running: total")
	// The user went back to the question and asked another.
	from := p.Items[3].Line
	w.write(agyChatLine(0, "USER_INPUT", `,"content":"<USER_REQUEST>\nFix the tax.\n</USER_REQUEST>"`))
	got := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(got, "user: Fix the tax.")
	if !got.Reset {
		t.Error("the client was not told to drop what it had")
	}
}

// agy cuts a long step short, and writes it whole into another file a moment
// later.
func TestChatOfAgyFindsTheWholeStep(t *testing.T) {
	cut := agyChatLine(1, "PLANNER_RESPONSE", `,"content":"The start","truncated_fields":["content"]`)
	w := newChat(t, FormatAgy, agyChatLine(0, "USER_INPUT", `,"content":"Go."`), cut)
	p := w.get(ChatQuery{})
	w.want(p, "user: Go.", "assistant: The start")
	if !p.Items[1].Cut {
		t.Error("a cut message does not say so")
	}
	writeJSONFile(t, filepath.Join(filepath.Dir(w.path), "transcript_full.jsonl"), agyChatLine(1, "PLANNER_RESPONSE", `,"content":"The start and the end"`)+"\n")
	from := p.Items[1].Line
	got := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(got, "assistant: The start and the end")
	if got.Items[0].Cut || !w.get(ChatQuery{Rev: got.Rev, From: &from}).Unchanged {
		t.Error("the whole message still reads as cut, or as news")
	}
	// It never came: the file is read no more for it.
	w = newChat(t, FormatAgy, cut)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(w.path, old, old); err != nil {
		t.Fatal(err)
	}
	p, zero := w.get(ChatQuery{}), int64(0)
	if !w.get(ChatQuery{Rev: p.Rev, From: &zero}).Unchanged {
		t.Error("an old cut step is read again and again")
	}
}

func TestChatOfGrok(t *testing.T) {
	w := newChat(t, FormatGrok,
		`{"type":"system","content":"You are Grok."}`,
		`{"type":"user","content":[{"type":"text","text":"<user_info>mac</user_info>"}]}`,
		`{"type":"user","content":[{"type":"text","text":"<user_query>\nFix the total.\n</user_query>"},{"type":"image","url":"data:image/png;base64,`+png64+`"}]}`,
		`{"type":"reasoning","summary":[{"type":"summary_text","text":"Rounding."}]}`,
		`{"type":"assistant","content":"Looking.","tool_calls":[{"id":"a","name":"run_terminal_command","arguments":"{\"command\":\"go test\"}"},{"id":"b","name":"search_replace","arguments":"{\"file_path\":\"a.go\",\"old_string\":\"x\",\"new_string\":\"z\"}"}]}`,
		`{"type":"tool_result","tool_call_id":"b","content":"ok"}`,
		`{"type":"user","synthetic_reason":"system_reminder","content":[{"type":"text","text":"Be brief."}]}`,
		`{"type":"user","synthetic_reason":"interjection","content":[{"type":"text","text":"Also the tax."}]}`,
		`{"type":"assistant","content":"Will do."}`,
	)
	w.want(w.get(ChatQuery{}),
		"user: Fix the total. [picture.png]", "thinking: Rounding.", "assistant: Looking.",
		"run done: go test", // Grok went on after the user had, so it runs no more
		"edit done: a.go < -x\n+z > ok",
		"user: Also the tax.",
		"assistant: Will do.")
}

// A page is the newest items; older ones come a page at a time, each with the
// results that its tools got later, and none twice or left out.
// A long session costs a poll and an older page no more than a short one: only
// what is new of agy's files is read. (Counted in allocations, of which each line
// read makes some.)
func TestChatOfALongAgySession(t *testing.T) {
	step := func(i int, more string) string {
		return fmt.Sprintf(`{"step_index":%d,"type":"PLANNER_RESPONSE","created_at":"t%d"%s}`, i, i, more)
	}
	costs := func(steps int) (poll, older float64) {
		var short, whole []string
		add := func(i int) {
			short = append(short, step(i, `,"content":"start","truncated_fields":["content"]`))
			whole = append(whole, step(i, fmt.Sprintf(`,"content":"start and end %d"`, i)))
		}
		for i := range steps {
			add(i)
		}
		w := newChat(t, FormatAgy, short...)
		full := filepath.Join(filepath.Dir(w.path), "transcript_full.jsonl")
		writeJSONFile(t, full, strings.Join(whole, "\n")+"\n")
		p := w.get(ChatQuery{})
		poll = testing.AllocsPerRun(10, func() {
			short, whole = nil, nil
			add(steps)
			w.write(short...)
			appendLines(t, full, whole[0]+"\n")
			from := p.Items[len(p.Items)-1].Line
			p = w.get(ChatQuery{Rev: p.Rev, From: &from})
			w.want(p, fmt.Sprintf("assistant: start and end %d", steps-1), fmt.Sprintf("assistant: start and end %d", steps))
			steps++
		})
		before := int64(len(step(0, `,"content":"start","truncated_fields":["content"]`)) + 1)
		older = testing.AllocsPerRun(10, func() {
			w.want(w.get(ChatQuery{Rev: p.Rev, Before: &before}), "assistant: start and end 0")
		})
		return poll, older
	}
	shortPoll, shortOlder := costs(50)
	longPoll, longOlder := costs(3000)
	if longPoll > 2*shortPoll || longOlder > 2*shortOlder {
		t.Errorf("a poll makes %.0f allocations and an older page %.0f; in a short session %.0f and %.0f", longPoll, longOlder, shortPoll, shortOlder)
	}
}

// What was read of agy's files before still holds when the user goes back, when
// a page further up is asked for, and when a file is written anew.
func TestChatOfAgyFilesThatChange(t *testing.T) {
	line := func(i int, text string) string {
		return agyChatLine(i, "USER_INPUT", fmt.Sprintf(`,"content":%q`, text))
	}
	w := newChat(t, FormatAgy, line(0, "old 0"), line(1, "old 1"), line(2, "old 2"), line(1, "new 1"), line(2, "new 2"), line(3, "new 3"))
	p := w.get(ChatQuery{})
	older := func(i int) ChatPage { return w.get(ChatQuery{Rev: p.Rev, Before: &p.Items[i].Line}) }
	w.want(older(3), "user: old 0", "user: new 1", "user: new 2")
	w.want(older(1), "user: old 0")
	w.write(line(1, "newer 1"))
	w.want(older(3), "user: old 0")

	full := filepath.Join(filepath.Dir(w.path), "transcript_full.jsonl")
	w.write(agyChatLine(2, "USER_INPUT", `,"content":"start","truncated_fields":["content"]`))
	newest := func(last string) {
		t.Helper()
		w.want(w.get(ChatQuery{}), "user: old 0", "user: newer 1", "user: "+last)
	}
	whole := line(2, "start and end") + "\n"
	writeJSONFile(t, full, whole[:20])
	newest("start")
	appendLines(t, full, whole[20:])
	newest("start and end")
	writeJSONFile(t, full, line(1, "x")+"\n"+line(2, "start and another end")+"\n")
	newest("start") // at the next look it is there
	newest("start and another end")
}

func TestChatPages(t *testing.T) {
	w := newChat(t, FormatClaude)
	const all = 130
	pad := strings.Repeat("x", 20000) // so that a page is more than the first window
	for i := range all {
		w.write(answer(fmt.Sprintf("message %d", i)), `{"type":"progress","text":"`+pad+`"}`)
	}
	w.write(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"sleep"}}]}}`)
	for i := all; i < all+chatItems; i++ {
		w.write(answer(fmt.Sprintf("message %d", i)))
	}
	w.write(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"slept"}]}}`)
	p := w.get(ChatQuery{})
	if len(p.Items) != chatItems || !p.More || p.Items[0].Text != fmt.Sprintf("message %d", all) {
		t.Fatalf("the first page has %d items from %q, more %v", len(p.Items), p.Items[0].Text, p.More)
	}
	next, tools := all-1, 0
	for p.More {
		before := p.Items[0].Line
		older := w.get(ChatQuery{Rev: p.Rev, Before: &before})
		if older.Rev != p.Rev || older.Reset {
			t.Errorf("an older page changes what the client has read: %q, then %q", p.Rev, older.Rev)
		}
		p = older
		if len(p.Items) == 0 {
			t.Fatal("an empty page, with more before it")
		}
		for i := len(p.Items) - 1; i >= 0; i-- {
			if it := p.Items[i]; it.Tool != nil {
				if tools++; it.Tool.State != ToolDone || it.Tool.Output != "slept" {
					t.Errorf("the tool at the end of a page: %+v", it.Tool)
				}
				continue
			}
			if want := fmt.Sprintf("message %d", next); p.Items[i].Text != want {
				t.Fatalf("item %q, want %q", p.Items[i].Text, want)
			}
			next--
		}
	}
	if next != -1 || tools != 1 {
		t.Errorf("the pages end at message %d with %d tools", next+1, tools)
	}
}

// A page has all the items of a line or none, and says that there is more also
// when the first window ends just before it.
func TestChatPageEnds(t *testing.T) {
	w := newChat(t, FormatClaude, answer("first"), `{"type":"progress","text":"`+strings.Repeat("x", 2*chatWindow)+`"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"a"},{"type":"text","text":"b"},{"type":"text","text":"c"}]}}`)
	for range chatItems - 1 {
		w.write(answer("more"))
	}
	p := w.get(ChatQuery{})
	if len(p.Items) != chatItems+2 || p.Items[0].Text != "a" || !p.More {
		t.Fatalf("%d items from %q, more %v", len(p.Items), p.Items[0].Text, p.More)
	}
	before := p.Items[0].Line
	p = w.get(ChatQuery{Rev: p.Rev, Before: &before})
	w.want(p, "assistant: first")
	if p.More {
		t.Error("more before the first")
	}
}

// An older page of agy leaves out what the user took back later on.
func TestChatPagesOfAgyThatWentBack(t *testing.T) {
	w := newChat(t, FormatAgy)
	for i := range 30 {
		w.write(agyChatLine(i, "USER_INPUT", fmt.Sprintf(`,"content":"old %d"`, i)))
	}
	for i := range chatItems {
		w.write(agyChatLine(2+i, "USER_INPUT", fmt.Sprintf(`,"content":"new %d"`, i)))
	}
	p := w.get(ChatQuery{})
	if p.Items[0].Text != "new 0" {
		t.Fatalf("the page starts at %q", p.Items[0].Text)
	}
	before := p.Items[0].Line
	w.want(w.get(ChatQuery{Rev: p.Rev, Before: &before}), "user: old 0", "user: old 1")
}

func TestChatNews(t *testing.T) {
	w := newChat(t, FormatClaude, user("Go."), answer("One."))
	p := w.get(ChatQuery{})
	from := p.Items[1].Line
	if got := w.get(ChatQuery{Rev: p.Rev, From: &from}); !got.Unchanged || len(got.Items) != 0 || got.Rev != p.Rev {
		t.Errorf("nothing new: %+v", got)
	}
	// Half a line is not there yet.
	fh, _ := os.OpenFile(w.path, os.O_APPEND|os.O_WRONLY, 0)
	two := answer("Two.")
	_, _ = fh.WriteString(two[:20])
	half := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(half, "assistant: One.")
	_, _ = fh.WriteString(two[20:] + "\n")
	_ = fh.Close()
	w.want(w.get(ChatQuery{Rev: half.Rev, From: &from}), "assistant: One.", "assistant: Two.")

	// The file was written anew (Grok, compacting): all of it is news.
	b, _ := os.ReadFile(w.path)
	if err := os.WriteFile(w.path+".new", b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(w.path+".new", w.path); err != nil {
		t.Fatal(err)
	}
	got := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(got, "user: Go.", "assistant: One.", "assistant: Two.")
	if !got.Reset {
		t.Error("another file, but no reset")
	}
	// What no daemon sent is as good as nothing.
	for _, rev := range []string{"x", "x.y.z", strings.TrimSuffix(got.Rev, ".") + "9999"} {
		odd := int64(-7)
		if g := w.get(ChatQuery{Rev: rev, From: &odd}); len(g.Items) != 3 || !g.Reset {
			t.Errorf("rev %q: %+v", rev, g)
		}
	}
}

// A picture whose path an agent names shows, however the path is written; one
// that is not there, or an address, does not.
func TestChatPicturesByPath(t *testing.T) {
	w := newChat(t, FormatClaude)
	home := filepath.Dir(filepath.Dir(w.path))
	for _, name := range []string{"a.png", "b shot.JPG", "c.webp", "d.gif", "e.png", "repo/out/f.png", "repo/图 g.png", "h.png.txt", "i.png",
		"j.png", "k.png", "l m.png", "n o.png", "shot (1).png"} {
		full := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, pngBytes, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := strings.ReplaceAll("图在这里：H/a.png。另一张 `H/b shot.JPG`, (H/c.webp), and ~/d.gif.\n"+
		"![e](file://H/e.png \"e\") and [f](out/f.png), `图%20g.png`, ![g](%E5%9B%BE%20g.png)\n"+
		"Not: H/gone.png, H/h.png.txt, https://example.com/a.png, ![x](https://example.com/H/a.png), out/f.png, a/H/a.png\n"+
		"Again H/a.png and then H/i.png", "H", home)
	w.write(answer(text), answer(strings.ReplaceAll("`cp x.png H/j.png`, H/a.png,H/k.png file://H/l%20m.png \"H/n o.png\" ![](H/shot (1).png)", "H", home)))
	p := w.get(ChatQuery{})
	if got := short(p)[1]; !strings.HasSuffix(got, " [j.png] [a.png] [k.png] [l m.png] [n o.png] [shot (1).png]") {
		t.Errorf("in other forms: %q", got)
	}
	var names []string
	for _, pic := range p.Items[0].Images {
		names = append(names, pic.Name)
	}
	if want := []string{"a.png", "b shot.JPG", "c.webp", "d.gif", "e.png", "f.png", "图 g.png", "i.png"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("pictures %q\nwant     %q", names, want)
	}
	last := p.Items[0].Images[7]
	// A ref is of the same picture when one before it is gone, or is there now.
	_ = os.Remove(filepath.Join(home, "a.png"))
	_ = os.WriteFile(filepath.Join(home, "gone.png"), pngBytes, 0o600)
	pic, err := w.r.Picture(t.Context(), w.sess, last.Ref, nil)
	if err != nil || pic.Path != filepath.Join(home, "i.png") || pic.Data != nil {
		t.Errorf("Picture = %+v, %v", pic, err)
	}
	if got := w.get(ChatQuery{}).Items[0].Images; got[len(got)-1].Ref != last.Ref {
		t.Errorf("the ref changed from %q to %q", last.Ref, got[len(got)-1].Ref)
	}
	for _, ref := range []string{"", "x", "x.0.0", last.Ref + "9", strings.Replace(last.Ref, ".", ".9", 1), "/etc/passwd"} {
		if _, err := w.r.Picture(t.Context(), w.sess, ref, nil); !errors.Is(err, ErrPictureGone) {
			t.Errorf("Picture(%q) = %v", ref, err)
		}
	}
}

// Only so many pictures are read at once; the next one waits, and not for a
// client that has left.
func TestChatPicturesWait(t *testing.T) {
	w := newChat(t, FormatClaude, `{"type":"user","message":{"content":[{"type":"text","text":"Look."},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+png64+`"}}]}}`)
	ref := w.get(ChatQuery{}).Items[0].Images[0].Ref
	reading, goOn, done := make(chan bool), make(chan bool), make(chan error)
	for range picturesAtOnce {
		go func() {
			// The text is masked in the middle of the read.
			_, err := w.r.Picture(context.Background(), w.sess, ref, func(s string) string {
				reading <- true
				<-goOn
				return s
			})
			done <- err
		}()
	}
	for range picturesAtOnce {
		<-reading
	}
	gone, leave := context.WithCancel(context.Background())
	leave()
	if pic, err := w.r.Picture(gone, w.sess, ref, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("one more was read at the same time: %+v, %v", pic, err)
	}
	close(goOn)
	for range picturesAtOnce {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if _, err := w.r.Picture(context.Background(), w.sess, ref, nil); err != nil {
		t.Errorf("after the others: %v", err)
	}
}

func TestChatHasLimits(t *testing.T) {
	long := strings.Repeat("字", 100000)
	q, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
		map[string]any{"type": "text", "text": long + long + long},
		map[string]any{"type": "thinking", "thinking": long},
		map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{"command": long}},
	}}})
	w := newChat(t, FormatClaude, string(q), "not json", `{"type":"assistant","message":[]}`, `{"type":5}`)
	p := w.get(ChatQuery{})
	if len(p.Items) != 3 {
		t.Fatalf("%d items", len(p.Items))
	}
	for i, most := range []int{MaxMessage, chatThought} {
		if n := len([]rune(p.Items[i].Text)); n != most || !p.Items[i].Cut {
			t.Errorf("item %d has %d runes, cut %v", i, n, p.Items[i].Cut)
		}
	}
	tool := p.Items[2].Tool
	if len([]rune(tool.Title)) > chatTitle+1 || len([]rune(tool.Input)) > chatDetail || !strings.Contains(tool.Input, "characters left out") {
		t.Errorf("title %d runes, input %d", len([]rune(tool.Title)), len([]rune(tool.Input)))
	}
	if p := newChat(t, FormatClaude).get(ChatQuery{}); p.Items == nil || len(p.Items) != 0 {
		t.Errorf("an empty record: %+v", p)
	}
	w.sess.Agent = "cursor"
	if _, err := w.r.Chat(w.sess, ChatQuery{}); Reason(err) == "" {
		t.Errorf("a program with no record that can be read: %v", err)
	}
}

func codexEnded(item string) string {
	return `{"type":"event_msg","payload":{"type":"item_completed","item":` + item + `}}`
}

func codexCallLine(id, command string) string {
	return `{"type":"response_item","payload":{"type":"function_call","call_id":"` + id + `","name":"exec_command","arguments":"{\"cmd\":\"` + command + `\"}"}}`
}

func codexRan(id, command, output string) string {
	return codexEnded(`{"type":"CommandExecution","id":"` + id + `","command":"` + command + `","aggregated_output":"` + output + `","exit_code":0,"status":"completed"}`)
}

// The older history records some items beside the calls; the calls stay.
func TestChatOfCodexKeepsItsSteps(t *testing.T) {
	w := newChat(t, FormatCodex,
		`{"type":"session_meta","payload":{"id":"s","history_mode":"legacy"}}`,
		`{"type":"event_msg","payload":{"type":"user_message","message":"Go."}}`,
		codexCallLine("a", "make"),
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"ok"}}`,
		codexEnded(`{"type":"ImageView","id":"v","path":"/x.png"}`),
	)
	w.want(w.get(ChatQuery{}), "user: Go.", "run done: make > ok")
}

// Calls at the same time end in any order, and the client asks in between; it
// has each once. One that goes on in the background runs until its item comes.
func TestChatOfCodexCallsAtOnce(t *testing.T) {
	w := newChat(t, FormatCodex, `{"type":"session_meta","payload":{"id":"s","history_mode":"paginated"}}`,
		codexEnded(`{"type":"UserMessage","id":"u","content":[{"type":"text","text":"Go."}]}`),
		codexCallLine("a", "make a"), codexCallLine("b", "make b"))
	var held []ChatItem
	rev := ""
	poll := func() ChatPage {
		t.Helper()
		q := ChatQuery{Rev: rev}
		if len(held) > 0 {
			q.From = &held[len(held)-1].Line
			for i := len(held) - 1; i >= 0; i-- {
				if held[i].Tool != nil && held[i].Tool.State == ToolRunning {
					q.From = &held[i].Line
				}
			}
		}
		p := w.get(q)
		rev = p.Rev
		if q.From != nil && !p.Unchanged && !p.Reset {
			for len(held) > 0 && held[len(held)-1].Line >= *q.From {
				held = held[:len(held)-1]
			}
			p.Items = append(held, p.Items...)
		} else if p.Unchanged {
			p.Items = held
		}
		held = p.Items
		return p
	}
	w.want(poll(), "user: Go.", "run running: make a", "run running: make b")
	w.write(codexRan("a", "make a", "A"))
	w.want(poll(), "user: Go.", "run running: make b", "run done: make a > A")
	w.write(codexRan("b", "make b", "B"))
	w.want(poll(), "user: Go.", "run done: make a > A", "run done: make b > B")
	w.write(codexEnded(`{"type":"AgentMessage","id":"m","content":[{"type":"Text","text":"Built."}]}`))
	w.want(poll(), "user: Go.", "run done: make a > A", "run done: make b > B", "assistant: Built.")

	w.write(codexCallLine("c", "serve"),
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"c","output":"Wall time: 1 s\nProcess running with session ID 7\nOutput:\nup"}}`)
	w.want(poll(), "user: Go.", "run done: make a > A", "run done: make b > B", "assistant: Built.", "run running: serve")
	w.write(codexRan("c", "serve", "down"))
	w.want(poll(), "user: Go.", "run done: make a > A", "run done: make b > B", "assistant: Built.", "run done: serve > down")
}

// Secrets are hidden before a text is cut, so none can lose the part that tells
// it is one.
func TestChatHidesSecretsBeforeItCuts(t *testing.T) {
	secret := "correct-horse-battery"
	at := func(cut int) string { return strings.Repeat("x", cut-10) + secret + strings.Repeat("y", chatDetail) }
	half := chatDetail/2 - 20
	calls, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
		map[string]any{"type": "thinking", "thinking": at(chatThought)},
		map[string]any{"type": "tool_use", "id": "a", "name": "Bash", "input": map[string]any{"command": at(half)}},
		map[string]any{"type": "tool_use", "id": "b", "name": "Grep", "input": map[string]any{"pattern": at(chatTitle)}},
	}}})
	result, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": "a", "content": at(half)},
	}}})
	w := newChat(t, FormatClaude, string(calls), string(result))
	b, _ := json.Marshal(w.get(ChatQuery{Mask: func(s string) string { return strings.ReplaceAll(s, secret, "*") }}))
	if strings.Contains(string(b), "correct") || strings.Contains(string(b), "battery") {
		t.Errorf("part of the secret is there: %s", b)
	}
}

// A step that still runs far above does not make the client lose its place.
// slow: writes and reads more than chatNews (16 MiB) of records, the limit it checks.
func TestChatNewsOfALongWait(t *testing.T) {
	w := newChat(t, FormatClaude, user("Go."),
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Task","input":{"description":"Look"}}]}}`)
	from := w.get(ChatQuery{}).Items[1].Line
	noise := `{"type":"progress","text":"` + strings.Repeat("x", 1<<20) + `"}`
	for i := range chatNews>>20 + 2 {
		w.write(answer(fmt.Sprintf("message %d", i)), noise)
	}
	p := w.get(ChatQuery{})
	last := p.Items[len(p.Items)-1].Line
	w.write(answer("the last"))
	got := w.get(ChatQuery{Rev: p.Rev, From: &from})
	if got.Reset || got.From == nil || *got.From <= from || *got.From > last {
		t.Fatalf("reset %v, from %v; want a line between %d and %d", got.Reset, got.From, from, last)
	}
	if n := len(got.Items); n < 2 || got.Items[n-1].Text != "the last" || got.Items[0].Line < *got.From {
		t.Errorf("%d items from line %d", n, got.Items[0].Line)
	}
	// A client that is far behind starts over.
	for range chatNewsItems + 1 {
		w.write(answer("more"))
	}
	if got = w.get(ChatQuery{Rev: got.Rev, From: &last}); !got.Reset || len(got.Items) > chatItems {
		t.Errorf("%d items, reset %v", len(got.Items), got.Reset)
	}
}

// What the user writes while a tool runs can stand before the tool's result.
func TestChatOfWordsWhileAToolRuns(t *testing.T) {
	call := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"make"}}]}}`
	w := newChat(t, FormatClaude, user("Go."), call, `{"type":"attachment","attachment":{"type":"queued_command","prompt":"Faster."}}`)
	p := w.get(ChatQuery{})
	w.want(p, "user: Go.", "run running: make", "user: Faster.")
	w.write(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":true,"content":"no"}]}}`)
	from := p.Items[1].Line
	w.want(w.get(ChatQuery{Rev: p.Rev, From: &from}), "run failed: make > no", "user: Faster.")

	// Stopped: no result ever comes. The older page knows it from what follows.
	w = newChat(t, FormatClaude, user("Go."), call, user("Again."))
	for range chatItems {
		w.write(answer("more"))
	}
	p = w.get(ChatQuery{})
	before := p.Items[0].Line
	w.want(w.get(ChatQuery{Rev: p.Rev, Before: &before}), "user: Go.", "run done: make", "user: Again.")
	w = newChat(t, FormatClaude, user("Go."), call)
	w.write(user("Again."))
	for range chatItems - 1 {
		w.write(answer("more"))
	}
	p = w.get(ChatQuery{})
	before = p.Items[0].Line
	w.want(w.get(ChatQuery{Rev: p.Rev, Before: &before}), "user: Go.", "run done: make")
}

// Another session in the same program is noticed, without a look at the
// processes at each question.
func TestChatFindsTheSessionAnew(t *testing.T) {
	r := fixtureReader()
	looks := 0
	open := filepath.Join(t.TempDir(), "rollout-2026-12-26T09-00-00-"+agyID+".jsonl")
	writeJSONFile(t, open, `{"type":"event_msg","payload":{"type":"user_message","message":"one"}}`+"\n")
	r.opts.TreePIDs = func(ProcessRoots) []int { return []int{7} }
	r.opts.OpenFiles = func([]int) []string { looks++; return []string{open} }
	sess := Session{Pane: "w1:p1", Agent: "codex", Roots: ProcessRoots{PID: 7}}
	text := func() string {
		t.Helper()
		p, err := r.Chat(sess, ChatQuery{})
		if err != nil || len(p.Items) != 1 {
			t.Fatalf("%+v, %v", p, err)
		}
		return p.Items[0].Text
	}
	for range 3 {
		if got := text(); got != "one" || looks != 1 {
			t.Errorf("%q after %d looks", got, looks)
		}
	}
	open = strings.Replace(open, agyID, grokID, 1)
	writeJSONFile(t, open, `{"type":"event_msg","payload":{"type":"user_message","message":"two"}}`+"\n")
	r.mu.Lock()
	for k, f := range r.chats {
		f.at = f.at.Add(-2 * chatFind)
		r.chats[k] = f
	}
	r.mu.Unlock()
	if got := text(); got != "two" {
		t.Errorf("still %q", got)
	}
}

// A sub-agent's rollout, or that of a codex exec the agent runs, is open in the
// same process tree and written later: the chat stays with the agent's own, and
// still moves on to a new session.
func TestChatOfCodexStaysWithTheAgent(t *testing.T) {
	dir := t.TempDir()
	var open []string
	begin := time.Now().Add(-time.Hour)
	rollout := func(n int, meta string) string {
		t.Helper()
		path := filepath.Join(dir, fmt.Sprintf("rollout-2026-12-26T09-00-%02d-01a0c000-0000-7000-8000-%012d.jsonl", n, n))
		line := fmt.Sprintf(`{"type":"event_msg","payload":{"type":"user_message","message":"session %d"}}`, n)
		if meta != "" {
			line = fmt.Sprintf(`{"type":"session_meta","payload":{%s}}`, meta) + "\n" + line
		}
		writeJSONFile(t, path, line+"\n")
		at := begin.Add(time.Duration(n) * time.Minute)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		open = append(open, path)
		return path
	}
	want := func(why, path string) {
		t.Helper()
		// A new Reader looks at the processes, as one does every chatFind.
		r := New(Options{CodexSessions: dir, TreePIDs: func(ProcessRoots) []int { return []int{7} }, OpenFiles: func([]int) []string { return open }})
		sess := Session{Pane: "w1:p1", Agent: "codex", Roots: ProcessRoots{PID: 7}}
		if got, err := r.findChat(sess); got.Path != path || (err != nil) != (path == "") {
			t.Errorf("%s: %q, %v; want %q", why, got.Path, err, path)
		}
	}
	rollout(9, `"id":"x","source":{"subagent":{"thread_spawn":{"parent_thread_id":"p","depth":1}}}`)
	want("only a sub-agent's", "")
	open = nil
	exec := rollout(1, `"id":"x","source":"exec"`)
	want("codex exec in the pane itself", exec)
	own := rollout(2, `"id":"x","source":"cli"`)
	want("the agent's own", own)
	for i, meta := range []string{
		`"id":"x","source":{"subagent":"review"}`,
		`"id":"x","source":"cli","parent_thread_id":"p"`,
		`"id":"x","source":"cli","thread_source":"subagent"`,
		`"id":"x","source":"exec"`,
		`"id":"x","source":"mcp"`,
	} {
		rollout(3+i, meta)
		want(meta, own)
	}
	own = rollout(10, `"id":"x","source":"cli","forked_from_id":"p"`)
	want("a new session", own)
	own = rollout(11, "")
	want("a record that does not say", own)
}
