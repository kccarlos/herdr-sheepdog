package workerlog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func (w *chatWorld) search(typed string) (string, bool) {
	w.t.Helper()
	mask := func(s string) string { return strings.ReplaceAll(s, "hunter22", "[REDACTED]") }
	line, whole, err := w.r.Search(context.Background(), w.sess, SearchWords(typed), mask)
	if err != nil {
		w.t.Fatal(err)
	}
	return line, whole
}

func said(role, text string) string {
	return fmt.Sprintf(`{"type":%q,"message":{"role":%q,"content":[{"type":"text","text":%q}]}}`, role, role, text)
}

func TestSearchFindsWhatTheChatShows(t *testing.T) {
	long := strings.Repeat("a ", 40) + "the İstanbul Refund " + strings.Repeat("b ", 80)
	w := newChat(t, FormatClaude,
		said("user", "Fix the refund bug"),
		said("assistant", "请先检查退款流程，然后再改。"),
		said("assistant", "The key is hunter22,\nand it works."),
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make lint"}}]}}`,
		said("assistant", long),
		said("user", "Thanks"),
	)
	for typed, want := range map[string]string{
		"BUG":              "Fix the refund bug",
		"退款":               "请先检查退款流程，然后再改。",
		" works.  ":        "… [REDACTED], and it works.",
		", and   it":       "…he key is [REDACTED], and it works.",
		"hunter22":         "", // a secret is not found, nor a part of it
		"nter2":            "",
		"make lint":        "", // a step, not words
		"refund b":         "… a a a the İstanbul Refund " + strings.Repeat("b ", 50) + "b…",
		"nobody said this": "",
	} {
		if got, whole := w.search(typed); got != want || !whole {
			t.Errorf("%q = %q (whole %v), want %q", typed, got, whole, want)
		}
	}
}

// What the user went back over is gone from the chat, so it is not found: the
// turns before it count, though they do not have the words.
func TestSearchLeavesOutWhatWasTakenBack(t *testing.T) {
	user := func(text string) string {
		return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"user_message","message":%q}}`, text)
	}
	w := newChat(t, FormatCodex, user("Paint it green"), user("Paint it red"), user("Stop"))
	if got, _ := w.search("green"); got != "Paint it green" {
		t.Fatalf("green = %q", got)
	}
	w.write(`{"type":"event_msg","payload":{"type":"thread_rolled_back","num_turns":2}}`)
	red, _ := w.search("red")
	green, _ := w.search("green")
	if red != "" || green != "Paint it green" {
		t.Errorf("after going back: red = %q, green = %q", red, green)
	}
}

func TestSearchIsBounded(t *testing.T) {
	w := newChat(t, FormatClaude, said("user", "marmalade"), strings.Repeat("x", searchReach), said("user", "honey"))
	if got, whole := w.search("marmalade"); got != "" || whole {
		t.Errorf("before the part that is read: %q, whole %v", got, whole)
	}
	if got, _ := w.search("honey"); got != "honey" {
		t.Errorf("in it: %q", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if line, _, err := w.r.Search(ctx, w.sess, "honey", strings.ToLower); !errors.Is(err, context.Canceled) || line != "" {
		t.Errorf("a search that was ended = %q, %v", line, err)
	}
}
