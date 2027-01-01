package workerlog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Catches each record that must not be offered (a sub-agent's, a headless
// run's, one that lies elsewhere or that its program would not find, an empty
// one, one still written to) and a title that is not the record's best, holds
// a secret or has several lines.
func TestEarlier(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	id := func(n int) string { return fmt.Sprintf("0199aaaa-1111-4222-8333-%012d", n) }
	n := 0
	write := func(path string, lines ...string) string {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		n++ // each is older than the one before
		at := now.Add(-time.Duration(n) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	claude := func(i int, lines ...string) string {
		return write("claude/-work-my-shop/"+id(i)+".jsonl", append([]string{`{"type":"mode","mode":"normal"}`}, lines...)...)
	}
	says := func(words, more string) string {
		return `{"type":"user","isSidechain":false,"cwd":"/work/my_shop","entrypoint":"cli"` + more + `,"message":{"role":"user","content":"` + words + `"}}`
	}
	codex := func(i int, meta string, lines ...string) {
		write("codex/2026/09/17/rollout-2026-09-17T10-00-00-"+id(i)+".jsonl", append([]string{
			`{"type":"session_meta","payload":{"id":"` + id(i) + `","cwd":"/work/api"` + meta + `}}`}, lines...)...)
	}
	asked := func(words string) string {
		return `{"type":"event_msg","payload":{"type":"user_message","message":"` + words + `"}}`
	}

	claude(1, says("/clear", ""), says(`Fix the total\nand the tax, key SECRET`, ""))
	claude(2, says("Hello", ""), `{"type":"ai-title","aiTitle":"Tax SECRET fix"}`)
	codex(3, `,"source":"cli"`, asked("<environment_context>x"), asked("Add a changelog"))
	codex(4, `,"source":"vscode"`, asked("Hi"))
	write("session_index.jsonl", `{"id":"`+id(4)+`","thread_name":"Old name"}`, `{"id":"`+id(4)+`","thread_name":"Release notes"}`)
	claude(5, says(strings.Repeat("x", firstWindow), ""), says("and then", "")) // its first words are not read whole

	claude(20, says("a sub-agent's", `,"isSidechain":true`), `{"type":"ai-title","aiTitle":"Its title"}`)
	claude(21, strings.Replace(says("claude -p", ""), `"cli"`, `"sdk-cli"`, 1))
	claude(22, says("a fork", ""), strings.Replace(says("that claude -p made", ""), `"cli"`, `"sdk-cli"`, 1))
	claude(23, strings.Replace(says("moved here", ""), "my_shop", "other", 1))
	claude(24, says("/clear", ""))
	write("claude/-work-my-shop/agent-0199.jsonl", says("another sub-agent's", ""))
	write("claude/-work-my-shop/"+id(25)+"/subagents/"+id(26)+".jsonl", says("and another", ""))
	codex(27, `,"source":"exec"`, asked("codex exec"))
	codex(28, `,"source":{"subagent":"review"}`, asked("review"))
	codex(29, `,"cwd":"api"`, asked("no whole path"))
	codex(30, `,"id":"`+id(31)+`"`, asked("another id inside"))
	away := write("away/"+id(32)+".jsonl", says("behind a link", ""))
	if err := os.Symlink(away, filepath.Join(dir, "claude/-work-my-shop", id(32)+".jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(away), filepath.Join(dir, "claude/-work-my_shop")); err != nil {
		t.Fatal(err)
	}
	fresh := claude(33, says("still open", ""))
	if err := os.Chtimes(fresh, now, now); err != nil {
		t.Fatal(err)
	}

	r := New(Options{ClaudeProjects: filepath.Join(dir, "claude"), CodexSessions: filepath.Join(dir, "codex"), CodexIndex: filepath.Join(dir, "session_index.jsonl")})
	look := func(q EarlierQuery) (got []string) {
		q.Mask = func(s string) string { return strings.ReplaceAll(s, "SECRET", "[hidden]") }
		for _, e := range r.Earlier(context.Background(), q) {
			got = append(got, strings.TrimLeft(e.ID[24:], "0")+" "+string(e.Format)+" "+e.Cwd+" "+e.Title)
		}
		return got
	}
	all := []string{
		"1 claude /work/my_shop Fix the total",
		"2 claude /work/my_shop Tax [hidden] fix",
		"3 codex /work/api Add a changelog",
		"4 codex /work/api Release notes",
		"5 claude /work/my_shop No title",
	}
	if got := look(EarlierQuery{Before: now.Add(-time.Minute), Max: 30}); !reflect.DeepEqual(got, all) {
		t.Errorf("got  %q\nwant %q", got, all)
	}
	if got := look(EarlierQuery{Max: 1, Keep: func(e Earlier) bool { return e.Format == FormatCodex }}); !reflect.DeepEqual(got, all[2:3]) {
		t.Errorf("one of Codex: %q", got)
	}
	if got := look(EarlierQuery{ID: id(4), Max: 1}); !reflect.DeepEqual(got, all[3:4]) {
		t.Errorf("by id: %q", got)
	}
}
