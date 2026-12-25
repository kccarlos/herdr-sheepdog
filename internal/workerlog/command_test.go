package workerlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func asks(message, id, command string) string {
	b, _ := json.Marshal(command)
	return `{"type":"assistant","message":{"id":"` + message + `","content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":` + string(b) + `}}]}}`
}

// other is a call of a tool that is not Bash and has the text deep in its input.
func other(message, id, text string) string {
	b, _ := json.Marshal(text)
	return `{"type":"assistant","message":{"id":"` + message + `","content":[{"type":"tool_use","id":"` + id + `","name":"Watch","input":{"steps":[{"run":` + string(b) + `}]}}]}}`
}

// long is a call of the same message whose line has n bytes and more.
func long(message string, n int) string { return other(message, "long", strings.Repeat("x", n)) }

func answered(id string) string {
	return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]}}`
}

// Regression: a command nobody is asked about reaches an approval card: one
// that has run, one of another turn or of a sub-agent, or one of two alike.
func TestPendingCommand(t *testing.T) {
	const user = `{"type":"user","message":{"content":"go on"}}`
	edit := `{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"e","name":"Edit","input":{"command":"make a","file_path":"/x"}}]}}`
	side := strings.Replace(asks("m9", "s", "make a"), `{`, `{"isSidechain":true,`, 1)
	for name, tc := range map[string]struct {
		lines, agent []string
		cut          bool // the last line has no newline yet
		unsure       bool // an error: a call may have been missed
		want         string
	}{
		"waits":                         {lines: []string{user, asks("m1", "1", "make a")}, want: "make a"},
		"nothing asked yet":             {lines: []string{user}},
		"has run":                       {lines: []string{asks("m1", "1", "make a"), answered("1")}},
		"is still being written":        {lines: []string{user, asks("m1", "1", "make a")}, cut: true, unsure: true},
		"another one does not match":    {lines: []string{asks("m1", "1", "ls"), asks("m1", "2", "make a")}, want: "make a"},
		"the first of two waits":        {lines: []string{asks("m1", "1", "make a"), asks("m1", "2", "make b"), answered("2")}, want: "make a"},
		"two that match":                {lines: []string{asks("m1", "1", "make a"), asks("m1", "2", "make b")}},
		"the same one twice":            {lines: []string{asks("m1", "1", "make a"), asks("m1", "2", "make a")}, want: "make a"},
		"left by an earlier message":    {lines: []string{asks("m1", "1", "make a"), asks("m2", "2", "ls")}},
		"left by an earlier turn":       {lines: []string{asks("m1", "1", "make a"), user}},
		"another tool":                  {lines: []string{edit}},
		"a sub-agent's line":            {lines: []string{user, side}, unsure: true},
		"another tool with a command":   {lines: []string{asks("m1", "1", "make a"), other("m1", "2", "make b")}},
		"another tool, same command":    {lines: []string{asks("m1", "1", "make a"), other("m1", "2", "make a")}},
		"only another tool":             {lines: []string{other("m1", "2", "make a")}},
		"another tool, other words":     {lines: []string{asks("m1", "1", "make a"), other("m1", "2", "ls")}, want: "make a"},
		"a long line after it":          {lines: []string{user, asks("m1", "1", "make a"), long("m1", quickTail)}, want: "make a"},
		"a short line after a long one": {lines: []string{user, asks("m1", "1", "make a"), long("m1", quickTail), other("m1", "2", "ls")}, want: "make a"},
		"a line that can't be read":     {lines: []string{asks("m1", "1", "make a"), "{"}, unsure: true},
		"a sub-agent's, far up":         {lines: []string{asks("m1", "1", "make a")}, agent: []string{asks("a1", "7", "make b"), long("a1", quickTail)}},
		"a sub-agent's, out of reach":   {lines: []string{asks("m1", "1", "make a")}, agent: []string{asks("a1", "7", "make b"), long("a1", TailWindow)}, unsure: true},
		"a sub-agent's other tool":      {lines: []string{asks("m1", "1", "make a")}, agent: []string{other("a1", "7", "make b")}},
		"a sub-agent's line, half":      {lines: []string{asks("m1", "1", "make a")}, agent: []string{"{"}, unsure: true},
		"a sub-agent asks alike":        {lines: []string{asks("m1", "1", "make a")}, agent: []string{asks("a1", "7", "make b")}},
		"only a sub-agent asks":         {lines: []string{user}, agent: []string{asks("a1", "7", "make b")}},
		"a sub-agent's command has run": {lines: []string{asks("m1", "1", "make a")}, agent: []string{asks("a1", "7", "make b"), answered("7")}, want: "make a"},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "s.jsonl")
		text := strings.Join(tc.lines, "\n")
		if !tc.cut {
			text += "\n"
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if tc.agent != nil {
			if err := os.MkdirAll(filepath.Join(dir, "s", "subagents"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "s", "subagents", "agent-1.jsonl"), []byte(strings.Join(tc.agent, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := New(Options{}).PendingCommand(Session{Agent: "claude", Kind: "path", Value: path},
			func(c string) bool { return strings.HasPrefix(c, "make") })
		if (err != nil) != tc.unsure || got != tc.want {
			t.Errorf("%s: PendingCommand = %q, %v, want %q, unsure %v", name, got, err, tc.want, tc.unsure)
		}
	}
}
