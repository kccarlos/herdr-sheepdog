package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

// codexEvent is the subset of one `codex exec --json` JSONL line Runner
// needs (verified 2026-09-21, codex-cli 0.154.0): `thread.started` carries
// the thread id a later `codex exec resume` takes, and the answer is the
// text of the last `agent_message` item (dev/reference/vendors/cli-query-tools.md §1).
type codexEvent struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	// Message is an "error" event's text; Error is a "turn.failed" event's.
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
}

// parseCodexJSONL extracts the answer and the thread id from codex's
// JSONL stdout. ok is false when no line parsed as an event, in which
// case the caller falls back to the raw text (a template without
// --json). Lines that do not parse — a boundary the output cap cut in
// half — are skipped, so the same function reads the kept head and the
// kept tail.
func parseCodexJSONL(stdout string) (answer, threadID string, ok bool) {
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev codexEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.Type == "" {
			continue
		}
		ok = true
		switch {
		case ev.Type == "thread.started" && ev.ThreadID != "":
			threadID = ev.ThreadID
		case ev.Item.Type == "agent_message" && ev.Item.Text != "":
			answer = ev.Item.Text
		}
	}
	return strings.TrimSpace(answer), threadID, ok
}

// codexStdinNotice is what codex prints to stderr when stdin is a pipe. It
// is not an error, but on a failed run it was all sheepdog reported.
const codexStdinNotice = "Reading additional input from stdin"

// stripCodexNotice drops the stdin notice lines from codex's stderr.
func stripCodexNotice(stderr string) string {
	var keep []string
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), codexStdinNotice) {
			continue
		}
		keep = append(keep, line)
	}
	return strings.TrimSpace(strings.Join(keep, "\n"))
}

// codexRetryNotice marks an "error" event that is a retry codex recovers
// from ("Reconnecting... 1/5"), not a failure.
const codexRetryNotice = "Reconnecting"

// codexMessages reads the failure and the last notice from codex's JSONL
// stdout. failed is the last "turn.failed" event's error, else the last
// "error" event that is not a retry notice; notice is the last "error"
// event's text of any kind. Both are plain words, one line, at most 300
// characters, and "" when the stream holds none.
func codexMessages(stdout string) (failed, notice string) {
	var turnFailed, fatal, last string
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev codexEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		switch ev.Type {
		case "turn.failed":
			if m := strings.TrimSpace(ev.Error.Message); m != "" {
				turnFailed = m
			}
		case "error":
			if m := strings.TrimSpace(ev.Message); m != "" {
				last = m
				if !strings.HasPrefix(m, codexRetryNotice) {
					fatal = m
				}
			}
		}
	}
	failed = turnFailed
	if failed == "" {
		failed = fatal
	}
	return oneLine(plainCodexMessage(failed)), oneLine(plainCodexMessage(last))
}

// parseCodexError is why a codex run failed, "" when the stream shows no
// failure (a retry notice alone is not one).
func parseCodexError(stdout string) string {
	failed, _ := codexMessages(stdout)
	return failed
}

// oneLine collapses all whitespace, newlines included, and cuts the text
// to 300 characters, like the claude path's reason.
func oneLine(s string) string {
	return elideRunes(strings.Join(strings.Fields(s), " "), 300)
}

// plainCodexMessage unwraps {"error":{"message":"…"}} or {"message":"…"}
// when msg is such a JSON string, with the HTTP status when it has one.
func plainCodexMessage(msg string) string {
	if !strings.HasPrefix(msg, "{") {
		return msg
	}
	var w struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(msg), &w) != nil {
		return msg
	}
	inner := strings.TrimSpace(w.Error.Message)
	if inner == "" {
		inner = strings.TrimSpace(w.Message)
	}
	if inner == "" {
		return msg
	}
	if w.Status != 0 {
		return fmt.Sprintf("%s (HTTP %d)", inner, w.Status)
	}
	return inner
}
