package workerlog

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// quickTail is the end of a transcript that is read first: the last message
// is seldom longer, and a session can have hundreds of sub-agents.
const quickTail = 64 << 10

// errUnsure: the last message of a transcript was not read whole.
var errUnsure = errors.New("the last message is not whole")

// PendingCommand returns the shell command sess's worker has asked to run and
// has no result for yet, when it is the only waiting call that the screen may
// be about: may is asked for every text of every waiting call, whatever its
// tool, the sub-agents' too. It is "" when none or several may be, and when the
// one is no Bash call. An error means that some call may have been missed. Only
// Claude Code's transcript is read. No pane's cursor moves.
func (r *Reader) PendingCommand(sess Session, may func(text string) bool) (string, error) {
	res, err := r.Resolve(sess)
	if err != nil || res.Format != FormatClaude {
		return "", err
	}
	calls, err := waitingCalls(res.Path, true)
	if err != nil {
		return "", err
	}
	var found *call
	for _, c := range calls {
		if !c.any(may) || found != nil && c.name == found.name && c.command == found.command {
			continue
		}
		if found != nil {
			return "", nil
		}
		found = &c
	}
	if found == nil || found.name != "Bash" {
		return "", nil
	}
	alike := false
	err = r.eachSubagent(res.Path, func(calls []call) {
		for _, c := range calls {
			alike = alike || c.any(may)
		}
	})
	if err != nil || alike {
		return "", err
	}
	return found.command, nil
}

// eachSubagent gives f the waiting calls of each sub-agent of the session whose
// transcript is at path. A file that did not change is not read again: an edit that
// is not found yet is looked for many times in a second.
func (r *Reader) eachSubagent(path string, f func([]call)) error {
	dir := filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents")
	return filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return missing(ReasonUnreadable, err)
		}
		if e.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return missing(ReasonUnreadable, err)
		}
		r.mu.Lock()
		was, known := r.agents[path]
		r.mu.Unlock()
		if known && info.Mode().IsRegular() && was.size == info.Size() && was.at.Equal(info.ModTime()) {
			f(was.calls)
			return nil
		}
		calls, err := waitingCalls(path, false)
		f(calls)
		if err != nil {
			return err
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.agents == nil || len(r.agents) >= agentsMax {
			r.agents = map[string]agentCalls{}
		}
		r.agents[path] = agentCalls{size: info.Size(), at: info.ModTime(), calls: calls}
		return nil
	})
}

// agentCalls are the waiting calls of a sub-agent's transcript, as it was.
type agentCalls struct {
	size  int64
	at    time.Time
	calls []call
}

// agentsMax caps how many of them are kept.
const agentsMax = 1000

// waitingCalls are the calls without a result in the last message of the Claude
// Code transcript at path. own is false for a sub-agent's.
func waitingCalls(path string, own bool) ([]call, error) {
	fh, err := openRegular(path)
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	defer func() { _ = fh.Close() }()
	st, err := fh.Stat()
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	for _, window := range []int64{quickTail, TailWindow} {
		start := max(st.Size()-window, 0)
		w := waiting{own: own, whole: start == 0}
		n, err := scan(io.NewSectionReader(fh, start, st.Size()-start), start > 0, w.line)
		if err != nil {
			return nil, missing(ReasonUnreadable, err)
		}
		if n != st.Size()-start {
			break // a line is being written
		}
		if w.whole {
			return w.calls, nil
		}
	}
	return nil, missing(ReasonUnreadable, errUnsure)
}

// call is a tool call; texts are all strings of its input.
type call struct {
	id, name, command string
	texts             []string
	input             json.RawMessage
	at                time.Time // when it was written, zero when the record does not say
}

func (c call) any(may func(string) bool) bool {
	for _, t := range c.texts {
		if may(t) {
			return true
		}
	}
	return false
}

// waiting follows the calls of the last assistant message. Every call of a
// message has its result before the next message, so one left from an earlier
// message (Claude Code was killed) waits for nobody.
type waiting struct {
	own     bool
	whole   bool // nothing of the last message was missed
	message string
	calls   []call
}

func (w *waiting) line(b []byte) {
	if len(b) == 0 {
		return
	}
	var l struct {
		Type        string `json:"type"`
		IsMeta      bool   `json:"isMeta"`
		IsSidechain bool   `json:"isSidechain"`
		Timestamp   string `json:"timestamp"`
		Message     struct {
			ID      string          `json:"id"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &l) != nil {
		w.whole = false
		return
	}
	if l.Type != "assistant" && l.Type != "user" {
		return
	}
	if w.own && l.IsSidechain {
		w.whole = false // a sub-agent's call may wait here too
		return
	}
	var blocks []struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
	}
	bad := len(l.Message.Content) > 0 && l.Message.Content[0] == '[' && json.Unmarshal(l.Message.Content, &blocks) != nil
	if l.Type == "assistant" && l.Message.ID != w.message {
		w.whole = w.whole || w.message != ""
		w.message, w.calls = l.Message.ID, nil
	}
	results := false
	for _, bl := range blocks {
		switch bl.Type {
		case "tool_use":
			if l.Type == "assistant" {
				c := newCall(bl.ID, bl.Name, bl.Input)
				c.at, _ = time.Parse(time.RFC3339, l.Timestamp)
				w.calls = append(w.calls, c)
			}
		case "tool_result":
			results = true
			for i, c := range w.calls {
				if c.id == bl.ToolUseID {
					w.calls = append(w.calls[:i:i], w.calls[i+1:]...)
					break
				}
			}
		}
	}
	if l.Type == "user" && !results && !l.IsMeta && !bad {
		w.whole, w.calls = true, nil // the user spoke: that turn is over
	}
	if bad {
		w.whole = false
	}
}

func newCall(id, name string, input json.RawMessage) call {
	c := call{id: id, name: name, input: input}
	var in any
	_ = json.Unmarshal(input, &in) // part of a line that was read
	if m, ok := in.(map[string]any); ok {
		c.command, _ = m["command"].(string)
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			c.texts = append(c.texts, v)
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(in)
	return c
}
