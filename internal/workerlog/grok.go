package workerlog

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Grok Build. A session is a folder with the conversation as the model
// sees it, one item per line:
//
//	<home>/sessions/<working directory, encoded>/<id>/chat_history.jsonl
//
// and <home>/active_sessions.json lists the open ones with the pid of the
// terminal program that shows each (xai-org/grok-build, Apache-2.0:
// xai-grok-active-sessions, xai-grok-sampling-types conversation.rs). The
// lines carry no time and no errors, so a stop on an API error is not seen
// here. Grok writes the file anew when it compacts the conversation or the
// user goes back; Read then starts over from the tail window. Newer versions
// keep a database instead (grokstore.go).

func (r *Reader) locateGrokID(id string) string {
	if m, _ := filepath.Glob(filepath.Join(r.opts.GrokHome, "sessions", "*", id, "chat_history.jsonl")); len(m) > 0 {
		return m[0]
	}
	// host-daemon is where the desktop app keeps its own.
	for _, host := range []string{"agent-host", "agent-host-daemon"} {
		if p := filepath.Join(r.opts.GrokHome, host, "sessions", id, grokStoreName); fileExists(p) {
			return p
		}
	}
	return ""
}

// grokIDFromPath is the session of a transcript's path, or "".
func grokIDFromPath(p string) string {
	if id := filepath.Base(filepath.Dir(p)); isUUIDLike(id) {
		return id
	}
	return ""
}

// grokSessionOf is the session that one of pids shows: Grok appends a
// session as it opens it, so the last one.
func (r *Reader) grokSessionOf(pids []int) string {
	data, err := os.ReadFile(filepath.Join(r.opts.GrokHome, "active_sessions.json"))
	if err != nil {
		return ""
	}
	var open []struct {
		SessionID string `json:"session_id"`
		PID       int    `json:"pid"`
	}
	if json.Unmarshal(data, &open) != nil {
		return ""
	}
	for _, s := range slices.Backward(open) {
		if isUUIDLike(s.SessionID) && slices.Contains(pids, s.PID) {
			return s.SessionID
		}
	}
	return ""
}

// grokLine is the part of a chat_history.jsonl line read here.
type grokLine struct {
	Type            string          `json:"type"`
	Content         json.RawMessage `json:"content"`
	SyntheticReason string          `json:"synthetic_reason"`
	ToolCalls       []struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"tool_calls"`
}

// grok folds one line. A user item with a synthetic_reason is Grok's own
// (a reminder, a compaction summary), but for an interjection, which the
// user typed while it worked.
func (a *accumulator) grok(b []byte) {
	var l grokLine
	if json.Unmarshal(b, &l) != nil {
		return
	}
	text, _, _ := claudeContentText(l.Content)
	switch l.Type {
	case "user":
		switch l.SyntheticReason {
		case "", "human", "interjection":
			a.instruction(grokUserText(text))
		}
	case "assistant":
		a.assistant(text, false)
		for _, c := range l.ToolCalls {
			a.tool(c.Name)
			switch strings.ToLower(c.Name) {
			case "write", "search_replace", "strreplace":
			default:
				continue
			}
			var args struct {
				FilePath string `json:"file_path"`
				Path     string `json:"path"`
			}
			if json.Unmarshal([]byte(c.Arguments), &args) == nil {
				a.file(cmp.Or(args.FilePath, args.Path))
			}
		}
	}
}

// grokUserText is what the user typed: the <user_query> when there is one,
// else the text without the reminders Grok adds. What is left of a message
// of Grok's own starts with "<", which instruction drops.
func grokUserText(text string) string {
	if _, rest, ok := strings.Cut(text, "<user_query>"); ok {
		query, _, _ := strings.Cut(rest, "</user_query>")
		return query
	}
	const open, end = "<system-reminder>", "</system-reminder>"
	for {
		i := strings.Index(text, open)
		if i < 0 {
			return text
		}
		_, after, _ := strings.Cut(text[i:], end)
		text = text[:i] + after
	}
}
