package workerlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	agyID  = "aaaaaaaa-1111-4222-8333-444444444444"
	grokID = "bbbbbbbb-1111-4222-8333-444444444444"
)

func agySession() Session {
	return Session{Agent: "agy", Source: "herdr:antigravity_cli", Kind: "id", Value: agyID}
}

func grokSession() Session {
	return Session{Agent: "grok", Source: "herdr:grok", Kind: "id", Value: grokID}
}

// The user's words, the worker's words, its tools and its files are read the
// same way from agy and Grok as from Claude Code and Codex.
func TestReadAgyAndGrok(t *testing.T) {
	for _, c := range []struct {
		name  string
		sess  Session
		start string
		tools map[string]int
		files []string
	}{
		{"agy", agySession(), "# Report", map[string]int{"view_file": 1, "nothing": 1, "replace_file_content": 1, "write_to_file": 1}, []string{"total.go", "total_test.go"}},
		{"grok", grokSession(), "The total now rounds half up.", map[string]int{"read_file": 1, "search_replace": 1, "run_terminal_command": 1}, []string{"total.go"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := fixtureReader().Read("w1:p1", c.sess)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(d.LastAssistant, c.start) || !strings.HasSuffix(d.LastAssistant, "The screenshot is at /tmp/shots/total.png") {
				t.Errorf("LastAssistant = %q", d.LastAssistant)
			}
			if want := []string{"Fix the rounding bug in the total."}; !reflect.DeepEqual(d.Instructions, want) {
				t.Errorf("Instructions = %q, want %q (nothing the program added, nothing taken back)", d.Instructions, want)
			}
			if !reflect.DeepEqual(d.Tools, c.tools) || !reflect.DeepEqual(d.Files, c.files) {
				t.Errorf("Tools = %v, Files = %v", d.Tools, d.Files)
			}
			if !d.Fresh || d.Error != nil || string(d.Format) != c.name {
				t.Errorf("Fresh %v, Error %v, Format %q", d.Fresh, d.Error, d.Format)
			}
			if title, err := fixtureReader().Title(c.sess); title != "" || err != nil {
				t.Errorf("Title = %q, %v", title, err)
			}
		})
	}
}

// The user's own screens get the last message whole from all four, where a
// Digest is capped.
// slow: reads past TailWindow (2 MiB) in four formats and a message over MaxMessage, the limits it checks.
func TestLastMessageIsWhole(t *testing.T) {
	long := "Outcome first.\n\n" + strings.Repeat("一行 of the findings\n", 2000) + "Last line."
	q, _ := json.Marshal(long)
	dir := t.TempDir()
	r := New(Options{AgyRoots: []string{dir}, GrokHome: dir})
	files := map[Format][]string{
		FormatClaude: {`{"type":"user","message":{"content":"Go."}}`, `{"type":"assistant","message":{"content":[{"type":"text","text":%s}]}}`},
		FormatCodex:  {`{"type":"event_msg","payload":{"type":"user_message","message":"Go."}}`, `{"type":"event_msg","payload":{"type":"task_complete","last_agent_message":%s}}`},
		FormatAgy:    {`{"step_index":0,"type":"USER_INPUT","content":"<USER_REQUEST>\nGo.\n</USER_REQUEST>"}`, `{"step_index":1,"type":"PLANNER_RESPONSE","content":%s}`},
		FormatGrok:   {`{"type":"user","content":[{"type":"text","text":"Go."}]}`, `{"type":"assistant","content":%s}`},
	}
	for f, lines := range files {
		path := filepath.Join(dir, string(f)+".jsonl")
		// More tool output after the message than the first window holds.
		noise := strings.Repeat(`{"type":"noise","text":"`+strings.Repeat("x", 1000)+`"}`+"\n", TailWindow/1000+10)
		writeJSONFile(t, path, lines[0]+"\n"+fmt.Sprintf(lines[1], q)+"\n"+noise)
		sess := Session{Agent: string(f), Kind: "path", Value: path}
		m, err := r.LastMessage(sess, nil)
		if err != nil || m.Text != long || m.Cut {
			t.Errorf("%s: LastMessage = %d runes, cut %v, %v; want all %d", f, len([]rune(m.Text)), m.Cut, err, len([]rune(long)))
		}
		if d, _ := r.Read(string(f), sess); len([]rune(d.LastAssistant)) > maxText {
			t.Errorf("%s: a Digest has %d runes", f, len([]rune(d.LastAssistant)))
		}
	}
	path := filepath.Join(dir, "huge.jsonl")
	writeJSONFile(t, path, fmt.Sprintf(files[FormatGrok][1], `"`+strings.Repeat("y", MaxMessage+5)+`"`)+"\n")
	if m, err := r.LastMessage(Session{Agent: "grok", Kind: "path", Value: path}, nil); err != nil || len(m.Text) != MaxMessage || !m.Cut {
		t.Errorf("huge: %d, cut %v, %v", len(m.Text), m.Cut, err)
	}
}

// agy cuts a long message short in its transcript: the whole one comes from
// the file beside it, and without that file the message says that it is cut.
func TestAgyLongMessage(t *testing.T) {
	m, err := fixtureReader().LastMessage(agySession(), nil)
	if err != nil || m.Cut || !strings.Contains(m.Text, "- row 39: rounds half up") || strings.Contains(m.Text, "<truncated") {
		t.Errorf("LastMessage = %+v, %v", m, err)
	}
	data, err := os.ReadFile(agyLog(filepath.Join("testdata", "agy"), agyID))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeJSONFile(t, agyLog(root, agyID), string(data))
	m, err = New(Options{AgyRoots: []string{root}}).LastMessage(agySession(), nil)
	if err != nil || !m.Cut || !strings.HasPrefix(m.Text, "# Report") {
		t.Errorf("alone: %+v, %v", m, err)
	}
}

// Of many messages that agy cut short, only the last is looked for in the other
// file, also when the user has written since.
func TestAgyLongMessages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	var short, whole []string
	for i := range 300 {
		short = append(short, fmt.Sprintf(`{"step_index":%d,"type":"PLANNER_RESPONSE","content":"start %d","truncated_fields":["content"]}`, i, i))
		whole = append(whole, fmt.Sprintf(`{"step_index":%d,"type":"PLANNER_RESPONSE","content":"start %d %s"}`, i, i, strings.Repeat("x", 9000)))
	}
	writeJSONFile(t, path, strings.Join(short, "\n")+"\n")
	writeJSONFile(t, filepath.Join(dir, "transcript_full.jsonl"), strings.Join(whole, "\n")+"\n")
	sess := Session{Agent: "agy", Kind: "path", Value: path}
	for _, after := range []string{"", `{"step_index":300,"type":"USER_INPUT","content":"And?"}` + "\n"} {
		appendLines(t, path, after)
		start := time.Now()
		m, err := New(Options{}).LastMessage(sess, nil)
		if err != nil || m.Cut || len(m.Text) != 9010 {
			t.Errorf("LastMessage = %.20q, %d, cut %v, %v", m.Text, len(m.Text), m.Cut, err)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("it took %s", took)
		}
	}
}

// Going back to an earlier message in agy drops the answers after it.
func TestAgyRewind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	writeJSONFile(t, path, strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"<USER_REQUEST>\none\n</USER_REQUEST>"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","content":"answer one"}`,
		`{"step_index":2,"type":"USER_INPUT","content":"<USER_REQUEST>\ntwo\n</USER_REQUEST>"}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","content":"answer two"}`,
		`{"step_index":2,"type":"USER_INPUT","content":"<USER_REQUEST>\ntwo again\n</USER_REQUEST>"}`,
	}, "\n")+"\n")
	d, err := New(Options{}).Tail(Session{Agent: "agy", Kind: "path", Value: path})
	if err != nil || d.LastAssistant != "answer one" || d.Fresh == false || !reflect.DeepEqual(d.Instructions, []string{"one", "two again"}) {
		t.Errorf("Tail = %+v, %v", d, err)
	}
	appendLines(t, path, `{"step_index":3,"type":"ERROR_MESSAGE","error":"API error (attempt 3): rate limit"}`+"\n")
	if d, _ := New(Options{}).Tail(Session{Agent: "agy", Kind: "path", Value: path}); d.Error == nil || d.Error.Kind != StopRateLimit {
		t.Errorf("Error = %+v", d.Error)
	}
}

// What Grok adds to a conversation is not something the user said.
func TestGrokUserWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat_history.jsonl")
	writeJSONFile(t, path, strings.Join([]string{
		`{"type":"user","content":[{"type":"text","text":"Start."}]}`,
		`{"type":"assistant","content":"On it."}`,
		`{"type":"user","content":[{"type":"text","text":"Also the docs."}],"synthetic_reason":"interjection"}`,
		`{"type":"user","content":[{"type":"text","text":"Keep going."}],"synthetic_reason":"auto_continue"}`,
		`{"type":"user","content":[{"type":"text","text":"Look.<system-reminder>x</system-reminder>"},{"type":"image","url":"data:image/png;base64,AA"}]}`,
	}, "\n")+"\n")
	d, err := New(Options{}).Tail(Session{Agent: "grok", Kind: "path", Value: path})
	if want := []string{"Start.", "Also the docs.", "Look."}; err != nil || !reflect.DeepEqual(d.Instructions, want) {
		t.Errorf("Instructions = %q, %v; want %q", d.Instructions, err, want)
	}
}

// The running program names the conversation: the presence lock agy holds
// open, the last session Grok opened for its pid. herdr's older report does
// not win over it.
func TestDiscoverAgyAndGrokFromPID(t *testing.T) {
	base, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	stale := "eeeeeeee-1111-4222-8333-444444444444"
	r := New(Options{
		AgyRoots: []string{t.TempDir()}, GrokHome: filepath.Join(base, "grok"),
		TreePIDs: func(roots ProcessRoots) []int { return []int{roots.PID, 700} },
		OpenFiles: func([]int) []string {
			return []string{"/dev/null", filepath.Join(base, "agy", "log", agyID+".lock"), filepath.Join(base, "agy", "presence", agyID+".lock")}
		},
	})
	for _, c := range []struct{ kind, id, source string }{{"agy", agyID, "pid:agy"}, {"grok", grokID, "pid:grok"}} {
		for range 2 { // the second from the cache
			res, err := r.Resolve(Session{Pane: "w1:" + c.kind, Roots: ProcessRoots{PID: 600}, Agent: c.kind, Kind: "id", Value: stale})
			if err != nil || res.ID != c.id || res.Source != c.source || !res.FromPID || !strings.Contains(res.Path, c.id) {
				t.Errorf("%s: %+v, %v", c.kind, res, err)
			}
		}
		if disc, ok := r.Discovered("w1:" + c.kind); !ok || disc.ID != c.id {
			t.Errorf("%s: Discovered %+v", c.kind, disc)
		}
	}
}

// A conversation just opened has no transcript yet: that is not_found, never
// the one before.
func TestDiscoverNewConversationIsNotTheOldOne(t *testing.T) {
	dir := t.TempDir()
	fresh := "ffffffff-1111-4222-8333-444444444444"
	lock := filepath.Join(dir, "presence", fresh+".lock")
	writeJSONFile(t, lock, "")
	writeJSONFile(t, agyLog(dir, agyID), "{}\n")
	writeJSONFile(t, filepath.Join(dir, "sessions", "x", grokID, "chat_history.jsonl"), "{}\n")
	writeJSONFile(t, filepath.Join(dir, "active_sessions.json"), fmt.Sprintf(`[{"session_id":%q,"pid":600},{"session_id":%q,"pid":600}]`, grokID, fresh))
	r := New(Options{
		AgyRoots: []string{dir}, GrokHome: dir,
		TreePIDs:  func(roots ProcessRoots) []int { return []int{roots.PID} },
		OpenFiles: func([]int) []string { return []string{lock} },
	})
	for kind, old := range map[string]string{"agy": agyID, "grok": grokID} {
		if res, err := r.Resolve(Session{Pane: kind, Roots: ProcessRoots{PID: 600}, Agent: kind, Kind: "id", Value: old}); Reason(err) != ReasonNotFound {
			t.Errorf("%s: %+v, %v", kind, res, err)
		}
	}
}

func TestFormatOfAgyAndGrok(t *testing.T) {
	for v, want := range map[string]Format{"agy": FormatAgy, "antigravity": FormatAgy, "herdr:antigravity_cli": FormatAgy, "pid:agy": FormatAgy, "grok": FormatGrok, "herdr:grok": FormatGrok, "legacy": "", "cursor": ""} {
		if got := formatOf(v); got != want {
			t.Errorf("formatOf(%q) = %q, want %q", v, got, want)
		}
	}
}
