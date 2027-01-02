package workerlog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Several Claude Code sessions in one terminal
// (dev/design/0025-sessions-in-one-terminal.md): `claude remote-control` runs
// each in a process of its own.

// entrypointSDK is the entrypoint of a session that another program started:
// no terminal is its screen. Claude Code does not document it.
const entrypointSDK = "sdk-cli"

// LiveSession is what Claude Code's file says of a session that runs.
type LiveSession struct {
	PID int
	// Unread: the file is there but not whole, so nothing below is known now.
	Unread bool

	ID  string
	Cwd string
	// Name is "" when Claude Code only made one up.
	Name string
	// Status is Claude Code's word: "busy", "idle" or "waiting" (for the
	// user's answer) as far as is known.
	Status string
	// Started and Since (of Status) are zero when not known.
	Started, Since time.Time

	entrypoint string
}

// Sessions returns the sessions that each terminal only carries: the topmost
// ones below its foreground process, when that is `claude remote-control`,
// no session itself, and another program started them all. What a session runs
// in its own shell is not looked at. The processes are read once for all the
// terminals; an error says that they could not be.
func (r *Reader) Sessions(ctx context.Context, terminals []ProcessRoots) ([][]LiveSession, error) {
	out := make([][]LiveSession, len(terminals))
	var tree func(ProcessRoots) []int
	var start func(int) string
	for i, t := range terminals {
		if !t.RemoteControl || t.Pgrp <= 0 {
			continue
		}
		if tree == nil {
			if tree, start = r.processes(ctx); tree == nil {
				return nil, errors.New("the processes could not be read")
			}
		}
		out[i] = r.carried(t.Pgrp, tree, start)
	}
	return out, nil
}

// processes reads the process table: the tree below a process, the process
// itself first, and when one started. Both are nil when it cannot be read.
func (r *Reader) processes(ctx context.Context) (tree func(ProcessRoots) []int, start func(int) string) {
	if r.opts.TreePIDs != nil {
		return r.opts.TreePIDs, r.procStart
	}
	rows := r.rows(ctx)
	if len(rows) == 0 {
		return nil, nil
	}
	starts := make(map[int]string, len(rows))
	for _, p := range rows {
		starts[p.pid] = p.start
	}
	return func(t ProcessRoots) []int { return walkProcessTree(t, rows) }, func(pid int) string { return starts[pid] }
}

func (r *Reader) carried(top int, tree func(ProcessRoots) []int, start func(int) string) []LiveSession {
	if _, found := r.claudeFile(top, start); found {
		return nil
	}
	var out []LiveSession
	below := map[int]bool{}
	for _, pid := range tree(ProcessRoots{PID: top}) { // a parent comes before its children
		if below[pid] {
			continue
		}
		s, found := r.claudeFile(pid, start)
		if !found {
			continue
		}
		if !s.Unread && s.entrypoint != entrypointSDK {
			return nil
		}
		out = append(out, s)
		for _, p := range tree(ProcessRoots{PID: pid}) {
			below[p] = true
		}
	}
	return out
}

// MayCarrySessions reports whether any session file, also of a process that
// has ended, is of a session another program started, or cannot be read now.
// It asks no process.
func (r *Reader) MayCarrySessions() bool {
	files, _ := filepath.Glob(filepath.Join(r.opts.ClaudeSessions, "*.json"))
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil && (!json.Valid(data) || liveSession(data).entrypoint == entrypointSDK) {
			return true
		}
	}
	return false
}

// ClaudeRuns reports whether a Claude Code that runs on this computer, in
// herdr or not, says that it has session id open.
func (r *Reader) ClaudeRuns(id string) bool {
	files, _ := filepath.Glob(filepath.Join(r.opts.ClaudeSessions, "*.json"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		pid, notPID := strconv.Atoi(strings.TrimSuffix(filepath.Base(f), ".json"))
		if err != nil || notPID != nil || !strings.Contains(string(data), id) {
			continue
		}
		if s, found := r.claudeFile(pid, r.procStart); found && s.ID == id && r.procStart(pid) != "" {
			return true // one that has ended has no start
		}
	}
	return false
}

// ClaudeSession is the session that the file of a Claude Code in a terminal
// names, also when nothing was said in it yet. It is "" when there is no such
// file or it is not whole.
func (r *Reader) ClaudeSession(terminal ProcessRoots) string {
	for _, pid := range append([]int{terminal.PID}, r.treePIDs(terminal)...) {
		if s, found := r.claudeFile(pid, r.procStart); found {
			return s.ID // "" when it is not whole
		}
	}
	return ""
}

// readClaudePIDFile is claudeFile for one process, when its session is known.
func (r *Reader) readClaudePIDFile(pid int) (LiveSession, bool) {
	s, found := r.claudeFile(pid, r.procStart)
	return s, found && !s.Unread
}

// claudeFile reads the session file of a process; start tells when that began.
func (r *Reader) claudeFile(pid int, start func(int) string) (s LiveSession, found bool) {
	if pid <= 0 || r.opts.ClaudeSessions == "" {
		return LiveSession{}, false
	}
	data, err := os.ReadFile(filepath.Join(r.opts.ClaudeSessions, strconv.Itoa(pid)+".json"))
	if err != nil {
		return LiveSession{}, false
	}
	var doc struct {
		SessionID string `json:"sessionId"`
		Cwd       string `json:"cwd"`
		ProcStart any    `json:"procStart"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return LiveSession{PID: pid, Unread: true}, true
	}
	if began, _ := doc.ProcStart.(string); began != "" && otherProcess(began, start(pid)) {
		return LiveSession{}, false // left by an earlier process with this pid
	}
	s = liveSession(data)
	s.PID, s.ID, s.Cwd = pid, strings.TrimSpace(doc.SessionID), strings.TrimSpace(doc.Cwd)
	if s.ID == "" || strings.ContainsAny(s.ID, `/\*?[`) {
		return LiveSession{}, false
	}
	return s, true
}

// liveSession reads the fields that a session can do without. One of another
// type than expected is left out.
func liveSession(data []byte) LiveSession {
	var doc map[string]any
	_ = json.Unmarshal(data, &doc)
	word := func(key string) string { s, _ := doc[key].(string); return strings.TrimSpace(s) }
	at := func(key string) time.Time {
		if ms, _ := doc[key].(float64); ms > 0 {
			return time.UnixMilli(int64(ms))
		}
		return time.Time{}
	}
	s := LiveSession{Name: word("name"), Status: word("status"), Started: at("startedAt"), Since: at("statusUpdatedAt"), entrypoint: word("entrypoint")}
	if word("nameSource") == "derived" {
		s.Name = ""
	}
	return s
}

// firstWindow is how much of the beginning of a record FirstWords reads.
const firstWindow = 256 << 10

// FirstWords is the first line of what the user first said in a Claude Code
// session, as its chat has it (chatParser), past commands; "" when there is
// none. final: that will not change, for the beginning of the record is full.
func (r *Reader) FirstWords(id, cwd string, mask func(string) string) (words string, final bool) {
	f, err := r.openChat(Session{Agent: string(FormatClaude), Kind: "id", Value: id, Cwd: cwd}, mask)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	words, err = f.firstWords()
	return words, err == nil && (words != "" || f.size >= firstWindow)
}

func (f *chatFile) firstWords() (words string, err error) {
	p := f.parser()
	_, err = scanLines(io.NewSectionReader(f, 0, min(f.size, firstWindow)), false, func(at int64, b []byte) bool {
		p.read(at, b)
		for _, it := range p.items {
			if it.Kind == ChatUser && it.Text != "" && !strings.ContainsAny(it.Text[:1], "/!") {
				words, _, _ = strings.Cut(it.Text, "\n")
				return false
			}
		}
		p.items = nil
		return true
	})
	return strings.TrimSpace(words), err
}
