package workerlog

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// agentTail is how much of the end of a sub-agent's transcript is read: a call
// that waits is among its last lines.
const agentTail = 64 << 10

// PendingCommand returns the shell command sess's worker has asked to run and
// has no result for yet, the one that matches accepts. It is "" when there is
// none, when two different ones match, and when one of a sub-agent's matches:
// then nothing says which of them the screen asks about. Only Claude Code's
// transcript is read. No pane's cursor moves.
func (r *Reader) PendingCommand(sess Session, matches func(command string) bool) (string, error) {
	res, err := r.Resolve(sess)
	if err != nil || res.Format != FormatClaude {
		return "", err
	}
	commands, err := waitingCommands(res.Path, TailWindow, true)
	if err != nil {
		return "", err
	}
	found := ""
	for _, c := range commands {
		if !matches(c) || c == found {
			continue
		}
		if found != "" {
			return "", nil
		}
		found = c
	}
	if found == "" {
		return "", nil
	}
	dir := filepath.Join(strings.TrimSuffix(res.Path, ".jsonl"), "subagents")
	agents, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", missing(ReasonUnreadable, err)
	}
	for _, e := range agents {
		if filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		commands, err := waitingCommands(filepath.Join(dir, e.Name()), agentTail, false)
		if err != nil {
			return "", err
		}
		for _, c := range commands {
			if matches(c) {
				return "", nil
			}
		}
	}
	return found, nil
}

// waitingCommands are the Bash calls without a result in the last message of
// the Claude Code transcript at path, from its last window bytes; own leaves
// out lines a sub-agent wrote.
func waitingCommands(path string, window int64, own bool) ([]string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	defer func() { _ = fh.Close() }()
	st, err := fh.Stat()
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	start := max(st.Size()-window, 0)
	w := waiting{own: own}
	if _, err := scan(io.NewSectionReader(fh, start, st.Size()-start), start > 0, w.line); err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	var out []string
	for _, c := range w.calls {
		out = append(out, c.command)
	}
	return out, nil
}

type call struct{ id, command string }

// waiting follows the calls of the last assistant message. Every call of a
// message has its result before the next message, so one left from an earlier
// message (Claude Code was killed) waits for nobody.
type waiting struct {
	own     bool
	message string
	calls   []call
}

func (w *waiting) line(b []byte) {
	var l struct {
		Type        string `json:"type"`
		IsMeta      bool   `json:"isMeta"`
		IsSidechain bool   `json:"isSidechain"`
		Message     struct {
			ID      string          `json:"id"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &l) != nil || l.Type != "assistant" && l.Type != "user" || w.own && l.IsSidechain {
		return
	}
	var blocks []struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
	}
	_ = json.Unmarshal(l.Message.Content, &blocks) // a plain string has no calls
	if l.Type == "assistant" && l.Message.ID != w.message {
		w.message, w.calls = l.Message.ID, nil
	}
	results := false
	for _, bl := range blocks {
		switch bl.Type {
		case "tool_use":
			var in struct {
				Command string `json:"command"`
			}
			if l.Type == "assistant" && bl.Name == "Bash" && json.Unmarshal(bl.Input, &in) == nil {
				w.calls = append(w.calls, call{bl.ID, in.Command})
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
	if l.Type == "user" && !results && !l.IsMeta {
		w.calls = nil // the user spoke: that turn is over
	}
}
