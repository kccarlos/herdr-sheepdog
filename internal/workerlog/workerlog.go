// Package workerlog reads a worker's own session transcript — the JSONL
// file Claude Code, Codex, agy or Grok Build writes as it works — so the
// orchestrator can hear what the worker wrote for a human instead of relaying
// its screen (dev/archive/iteration-2.md WP4, dev/reference/roles.md "Worker
// history").
//
// The session comes from the pane's foreground process tree when live
// (~/.claude/sessions/<pid>.json for Claude Code, open rollout-*.jsonl
// descriptors for Codex, the open presence lock for agy,
// ~/.grok/active_sessions.json for Grok), falling back to herdr's agent_session
// (internal/herdr AgentSession, kept on the state row). Files can be many
// megabytes, so a Reader remembers a byte offset per pane and every Read
// scans only the lines appended since the previous one; a first read, or
// one that fell far behind, starts at a tail window instead of the top.
// Nothing here is ever handed to a model whole: a Digest carries the last
// assistant message, the instructions and a tool/file summary, and the
// caller caps and scrubs them.
//
// Everything read is data, never instructions: the orchestrator sees it inside
// provenance delimiters (internal/brain wrapWorker).
package workerlog

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Reasons a session cannot be read (the reason of the supervisor's
// worker.session_missing event).
const (
	// ReasonNotReported: herdr has not reported a session for the pane.
	ReasonNotReported = "not_reported"
	// ReasonUnsupported: the agent kind keeps no transcript this package
	// can read.
	ReasonUnsupported = "unsupported_kind"
	// ReasonNotFound: no transcript file matches the session.
	ReasonNotFound = "not_found"
	// ReasonUnreadable: the file exists but could not be opened or read.
	ReasonUnreadable = "unreadable"
	// ReasonCarrier: the terminal only carries sessions that have ids of
	// their own (Reader.Sessions).
	ReasonCarrier = "carries_sessions"
)

// MissingError is why a session's transcript could not be read.
type MissingError struct {
	Reason string
	Err    error
}

func (e *MissingError) Error() string {
	if e.Err != nil {
		return "workerlog: " + e.Reason + ": " + e.Err.Error()
	}
	return "workerlog: " + e.Reason
}

func (e *MissingError) Unwrap() error { return e.Err }

// Reason returns the MissingError reason of err, or ReasonUnreadable for
// any other error ("" for nil).
func Reason(err error) string {
	if err == nil {
		return ""
	}
	var m *MissingError
	if errors.As(err, &m) {
		return m.Reason
	}
	return ReasonUnreadable
}

func missing(reason string, err error) error { return &MissingError{Reason: reason, Err: err} }

// Session identifies a worker's session: herdr's agent_session or its
// pane's foreground process tree, plus the agent kind and working directory.
type Session struct {
	// Pane is the pane identifier, used to cache foreground-PID discovery
	// per pane; optional when locating by Value alone.
	Pane string
	// Roots is the pane's foreground process tree; when set, live process
	// discovery runs before falling back to Value.
	Roots ProcessRoots
	// Agent is the pane's kind label (claude, codex, agy, grok).
	Agent string
	// Source is the reporting integration ("herdr:claude").
	Source string
	// Kind is "id" or "path" (herdr.SessionKindID / SessionKindPath).
	Kind  string
	Value string
	// Cwd is the pane's working directory (Claude keeps its transcripts
	// in a directory named after it); may be empty.
	Cwd string
}

// Format is a transcript format.
type Format string

// The transcript formats.
const (
	FormatClaude Format = "claude"
	FormatCodex  Format = "codex"
	FormatAgy    Format = "agy"
	FormatGrok   Format = "grok"
)

func formatOf(v string) Format {
	v = strings.ToLower(v)
	switch {
	case strings.Contains(v, "claude"):
		return FormatClaude
	case strings.Contains(v, "codex"):
		return FormatCodex
	case v == "agy", strings.Contains(v, ":agy"), strings.Contains(v, "antigravity"):
		return FormatAgy
	case strings.Contains(v, "grok"):
		return FormatGrok
	}
	return ""
}

// format picks the transcript format from the pane's current agent kind,
// falling back to the reporting integration when Agent is unset.
func (s Session) format() Format {
	if f := formatOf(s.Agent); f != "" {
		return f
	}
	if s.Agent != "" {
		return ""
	}
	return formatOf(s.Source)
}

func (s Session) hasValueFor(f Format) bool {
	if s.Value == "" || f == "" {
		return false
	}
	if sf := formatOf(s.Source); sf != "" && sf != f {
		return false
	}
	return true
}

// Limits of one read.
const (
	// TailWindow is where a first read starts from the end of a file, and
	// where a read that fell further behind than MaxBacklog resumes: the
	// last turns are what matters, never the whole history.
	TailWindow = 2 << 20
	// MaxBacklog is the most a read scans past its offset before it skips
	// to the tail window.
	MaxBacklog = 8 << 20
	// MaxLine is the longest line parsed; a longer one (a huge tool
	// result) is skipped unread.
	MaxLine = 4 << 20
	// MaxFiles is how many touched files a Digest keeps.
	MaxFiles = 10
	// MaxInstructions is how many instructions a Digest keeps (the last).
	MaxInstructions = 5
	// maxText caps, in runes, each message of a Digest before the caller
	// clips it.
	maxText = 8 << 10
	// MaxMessage caps, in runes, the message of LastMessage.
	MaxMessage = 256 << 10
)

// Digest is what one Read found in the lines appended since the
// previous one.
type Digest struct {
	Format Format
	// Path is the transcript file.
	Path string
	// Bytes is how much was scanned; Skipped how much was jumped over to
	// reach the tail window.
	Bytes, Skipped int64
	// LastAssistant is the worker's last message for a human, from this
	// read or, when this read has none, the previous one.
	LastAssistant string
	// Fresh is set when LastAssistant was written since the previous read.
	Fresh bool
	// Instructions are the user messages it received in this read, oldest
	// first, at most MaxInstructions.
	Instructions []string
	// Tools counts tool calls by name, and Files lists the base names of
	// edited files (first touched first, at most MaxFiles), both since the
	// last instruction in this read: what the worker did for it.
	Tools map[string]int
	Files []string
	// Error is non-nil when the worker's last turn stopped on an API,
	// quota, rate-limit, auth, connection or abort condition rather than
	// finishing cleanly.
	Error *TurnError
}

// Instruction is the last instruction of the read, or "".
func (d Digest) Instruction() string {
	if len(d.Instructions) == 0 {
		return ""
	}
	return d.Instructions[len(d.Instructions)-1]
}

// Merge folds next, a later read of the same pane, into d: together they
// describe everything since the read before d. A new instruction in next
// starts the work over, as within one read.
func (d *Digest) Merge(next Digest) {
	d.Bytes += next.Bytes
	d.Skipped += next.Skipped
	if next.Path != "" {
		d.Path = next.Path
	}
	if len(next.Instructions) > 0 {
		d.Fresh = false
		if next.Error != nil {
			d.LastAssistant = ""
		}
	}
	if next.Fresh || d.LastAssistant == "" || (next.Error != nil && !d.Fresh) {
		d.LastAssistant = next.LastAssistant
	}
	d.Fresh = d.Fresh || next.Fresh
	if len(next.Instructions) > 0 {
		d.Instructions = append(d.Instructions, next.Instructions...)
		if over := len(d.Instructions) - MaxInstructions; over > 0 {
			d.Instructions = d.Instructions[over:]
		}
		d.Tools, d.Files = nil, nil
	}
	for name, n := range next.Tools {
		if d.Tools == nil {
			d.Tools = map[string]int{}
		}
		d.Tools[name] += n
	}
	for _, f := range next.Files {
		if len(d.Files) >= MaxFiles {
			break
		}
		seen := false
		for _, g := range d.Files {
			seen = seen || g == f
		}
		if !seen {
			d.Files = append(d.Files, f)
		}
	}
	if next.Error != nil {
		d.Error = next.Error
	} else if len(next.Instructions) > 0 || next.Fresh || len(next.Tools) > 0 {
		d.Error = nil
	}
}

// Options locates the transcript roots; empty fields take the defaults.
type Options struct {
	// ClaudeProjects is Claude Code's projects directory (default
	// $CLAUDE_CONFIG_DIR/projects or ~/.claude/projects).
	ClaudeProjects string
	// ClaudeSessions is Claude Code's per-PID active session directory
	// (default sessions next to ClaudeProjects).
	ClaudeSessions string
	// CodexSessions is Codex's sessions directory (default
	// $CODEX_HOME/sessions or ~/.codex/sessions).
	CodexSessions string
	// CodexIndex is Codex's session index, where it keeps each thread's
	// name (default session_index.jsonl next to CodexSessions).
	CodexIndex string
	// AgyRoots are agy's data folders (default $ANTIGRAVITY_APP_DATA_DIR or
	// ~/.gemini/antigravity-cli).
	AgyRoots []string
	// GrokHome is Grok Build's folder (default $GROK_HOME or ~/.grok).
	GrokHome string
	// TreePIDs returns the live PIDs in roots' process tree, foreground
	// first. Nil uses the host OS.
	TreePIDs func(roots ProcessRoots) []int
	// OpenFiles returns the regular file paths open in pids. Nil uses the
	// host OS (/proc/<pid>/fd on Linux, lsof elsewhere).
	OpenFiles func(pids []int) []string
	// ProcStart returns when a process started, in the form of Claude Code's
	// procStart, "" when unknown. Nil uses the host OS.
	ProcStart func(pid int) string
	// Alive reports whether a process runs. Nil uses the host OS.
	Alive func(pid int) bool
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
}

// Reader reads transcripts incrementally, one cursor per pane. It is
// safe for concurrent use.
type Reader struct {
	opts Options
	rows func(context.Context) []procRow // procTable; tests count and make up
	wrap func(io.ReaderAt) io.ReaderAt   // nil; tests count what is read of a transcript

	mu       sync.Mutex
	cursors  map[string]*cursor
	reading  map[string]*sync.Mutex // by pane, held while its cursor moves
	pids     map[string]pidEntry
	gens     map[string]uint64
	chats    map[string]chatFound  // (chat.go)
	storeMu  sync.Mutex            // of stores, held while one is read
	stores   map[string]grokStore  // by path (grokstore.go)
	agents   map[string]agentCalls // of sub-agents, by path (command.go)
	pictures chan struct{}         // one for each being read (Picture)
	starts   map[int]procBegan     // of processes, by pid (running.go)
	agyMu    sync.Mutex            // of agyFiles, held while one is read
	agyFiles map[string]*agyFile   // by path (chat_formats.go)
}

type cursor struct {
	session       string // session id (or path) the offset belongs to
	path          string
	began         int64 // logFile.began
	offset        int64
	lastAssistant string
	// acc has the lines that follow scanned for Plan and no Read returned yet,
	// with how many bytes they are and how many were skipped.
	acc            *accumulator
	bytes, skipped int64
	plan           planReader // nil for a format without one
	jobs           jobReader  // the same (running.go)
}

// ClaudeHome is Claude Code's own folder, ~/.claude unless it was moved.
func (r *Reader) ClaudeHome() string { return filepath.Dir(r.opts.ClaudeProjects) }

// New returns a Reader over opts' roots.
func New(opts Options) *Reader {
	home, _ := os.UserHomeDir()
	if opts.ClaudeProjects == "" {
		base := os.Getenv("CLAUDE_CONFIG_DIR")
		if base == "" {
			base = filepath.Join(home, ".claude")
		}
		opts.ClaudeProjects = filepath.Join(base, "projects")
	}
	if opts.ClaudeSessions == "" {
		opts.ClaudeSessions = filepath.Join(filepath.Dir(opts.ClaudeProjects), "sessions")
	}
	if opts.CodexSessions == "" {
		base := os.Getenv("CODEX_HOME")
		if base == "" {
			base = filepath.Join(home, ".codex")
		}
		opts.CodexSessions = filepath.Join(base, "sessions")
	}
	if opts.CodexIndex == "" {
		opts.CodexIndex = filepath.Join(filepath.Dir(opts.CodexSessions), "session_index.jsonl")
	}
	if len(opts.AgyRoots) == 0 {
		dir := os.Getenv("ANTIGRAVITY_APP_DATA_DIR")
		if dir == "" {
			dir = filepath.Join(home, ".gemini", "antigravity-cli")
		}
		opts.AgyRoots = []string{dir}
	}
	if opts.GrokHome == "" {
		if opts.GrokHome = os.Getenv("GROK_HOME"); opts.GrokHome == "" {
			opts.GrokHome = filepath.Join(home, ".grok")
		}
	}
	return &Reader{opts: opts, rows: procTable, cursors: map[string]*cursor{}, reading: map[string]*sync.Mutex{}, pids: map[string]pidEntry{}, gens: map[string]uint64{}, chats: map[string]chatFound{}, stores: map[string]grokStore{}, pictures: make(chan struct{}, picturesAtOnce), agyFiles: map[string]*agyFile{}}
}

// Locate returns the transcript file of sess.
//
// When sess.Roots has live process roots, Locate first probes the pane's
// foreground process tree (Claude Code's <sessions>/<pid>.json, Codex's
// open rollout-*.jsonl descriptor), cached per (pane, roots). Otherwise:
// Claude Code uses the reported path when Kind is "path", else
// <projects>/<slug>/<id>.jsonl, the slug being the working directory
// with "/" and "." replaced by "-" (verified against ~/.claude/projects
// on 2026-09-24), falling back to any project directory holding
// <id>.jsonl (ids are UUIDs) when the cwd is unknown or was renamed;
// Codex uses <sessions>/YYYY/MM/DD/rollout-<timestamp>-<id>.jsonl; agy and
// Grok are in agy.go and grok.go.
func (r *Reader) Locate(sess Session) (string, error) {
	res, err := r.Resolve(sess)
	if err != nil {
		return "", err
	}
	return res.Path, nil
}

// ClaudeSlug is the directory name Claude Code keeps a working
// directory's sessions under: every "/" and "." becomes "-"
// ("/Users/you/x/.claude/wt" -> "-Users-you-x--claude-wt").
func ClaudeSlug(cwd string) string {
	return strings.NewReplacer("/", "-", ".", "-").Replace(cwd)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func sameCursorFile(curPath, newPath string, newInfo os.FileInfo) bool {
	if curPath == newPath {
		return true
	}
	if curPath == "" || newInfo == nil {
		return false
	}
	prev, err := os.Stat(curPath)
	return err == nil && os.SameFile(prev, newInfo)
}

// Forget drops the pane's cursor and cached PID probe (the pane closed).
func (r *Reader) Forget(pane string) {
	r.mu.Lock()
	if pane != "" {
		r.gens[pane]++
	}
	delete(r.cursors, pane)
	delete(r.pids, pane)
	r.mu.Unlock()
}

// Read scans the lines of sess's transcript appended since the pane's
// previous Read and summarises them. A session other than the one the
// cursor was on, or a file that shrank, starts over from the tail
// window. A line not yet terminated by a newline is left for the next
// read.
func (r *Reader) Read(pane string, sess Session) (Digest, error) {
	if sess.Pane == "" {
		sess.Pane = pane
	}
	res, err := r.Resolve(sess)
	if err != nil {
		return Digest{}, err
	}
	defer r.lockPane(pane)()
	cur, err := r.follow(pane, res)
	if err != nil {
		return Digest{}, err
	}
	d := Digest{Format: res.Format, Path: res.Path, Bytes: cur.bytes, Skipped: cur.skipped}
	cur.acc.fill(&d)
	cur.acc, cur.bytes, cur.skipped = nil, 0, 0
	if d.LastAssistant == "" && d.Error == nil {
		d.LastAssistant = cur.lastAssistant
	}
	if d.LastAssistant != "" {
		cur.lastAssistant = d.LastAssistant
	}
	return d, nil
}

// key is what a cursor belongs to.
func (res Resolved) key() string { return cmp.Or(res.ID, res.Path) }

// lockPane keeps every other reader from the pane's cursor until the returned
// function is called.
func (r *Reader) lockPane(pane string) (unlock func()) {
	r.mu.Lock()
	m := r.reading[pane]
	if m == nil {
		m = &sync.Mutex{}
		r.reading[pane] = m
	}
	r.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// follow scans what is new in the transcript of res into the pane's cursor.
// The caller holds lockPane.
func (r *Reader) follow(pane string, res Resolved) (*cursor, error) {
	fh, err := r.openLog(res.Path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	size := fh.size
	sessionKey := res.key()

	r.mu.Lock()
	cur := r.cursors[pane]
	if cur == nil || cur.session != sessionKey || !sameCursorFile(cur.path, res.Path, fh.info) || cur.began != fh.began || cur.offset > size {
		cur = &cursor{session: sessionKey, began: fh.began, plan: newPlanReader(res.Format), jobs: newJobReader(res.Format)}
		r.cursors[pane] = cur
	}
	cur.path = res.Path
	r.mu.Unlock()

	start, align := cur.offset, false
	if start == 0 && size > TailWindow || size-start > MaxBacklog {
		skipTo := size - TailWindow
		if cur.jobs != nil {
			if err := cur.jobsBefore(fh, start, skipTo, size); err != nil {
				return nil, missing(ReasonUnreadable, err)
			}
		}
		cur.skipped += cur.bytes + skipTo - start
		cur.acc, cur.bytes = nil, 0
		start, align = skipTo, true
		if cur.plan != nil {
			cur.plan.gap()
		}
	}
	if cur.acc == nil {
		cur.acc = newAccumulator(res.Format, res.Path, maxText)
	}
	line := func(b []byte) {
		cur.acc.line(b)
		if cur.plan != nil {
			cur.plan.line(b)
		}
		if cur.jobs != nil {
			cur.jobs.line(b)
		}
	}
	consumed, err := scan(io.NewSectionReader(fh, start, size-start), align, line)
	cur.offset = start + consumed
	cur.bytes += consumed
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	return cur, nil
}

// Tail summarises the end of sess's transcript — its last TailWindow
// bytes — without touching any pane's cursor: the orchestrator's read_screen
// with source "session" (dev/archive/history/dive-deep.md WP8a) asks what the worker
// last said at any moment, and must not make the journal's next Read
// miss what it has not recorded yet. Fresh is set when the window holds
// a message for a human; Instructions, Tools and Files are those of the
// window, so the work since the last instruction in it.
func (r *Reader) Tail(sess Session) (Digest, error) {
	d, _, err := r.tail(sess, TailWindow, maxText)
	return d, err
}

// Message is the last message a worker wrote for a human.
type Message struct {
	Text string
	// Cut is set when Text is not all of it: it is over MaxMessage, or the
	// worker's own record holds only a part.
	Cut bool
}

// LastMessage returns the worker's last message whole, for the user's own
// screens: never for a model, which gets a Digest. Text is "" when the
// end of the transcript holds none. No pane's cursor moves.
//
// mask hides its secrets, nil none. It gets the text before that is cut: half
// a secret no longer looks like one.
func (r *Reader) LastMessage(sess Session, mask func(string) string) (Message, error) {
	d, cut, err := r.tail(sess, TailWindow, MaxLine) // a line has no more
	if err == nil && d.LastAssistant == "" && d.Skipped > 0 {
		// A long turn of tools can fill the window.
		d, cut, err = r.tail(sess, MaxBacklog, MaxLine)
	}
	text := d.LastAssistant
	if mask != nil {
		text = mask(text)
	}
	short := clipRunes(text, MaxMessage)
	return Message{Text: short, Cut: cut || len(short) < len(text)}, err
}

// tail summarises the last window bytes of sess's transcript, each message
// capped at max runes; cut says that LastAssistant is not whole.
func (r *Reader) tail(sess Session, window int64, max int) (Digest, bool, error) {
	res, err := r.Resolve(sess)
	if err != nil {
		return Digest{}, false, err
	}
	path := res.Path
	fh, err := r.openLog(path)
	if err != nil {
		return Digest{}, false, err
	}
	defer func() { _ = fh.Close() }()
	size := fh.size
	d := Digest{Format: res.Format, Path: path}
	var start int64
	if size > window {
		start = size - window
		d.Skipped = start
	}
	acc := newAccumulator(d.Format, path, max)
	consumed, err := scan(io.NewSectionReader(fh, start, size-start), start > 0, acc.line)
	if err != nil {
		return Digest{}, false, missing(ReasonUnreadable, err)
	}
	d.Bytes = consumed
	acc.fill(&d)
	if !d.Fresh && d.Error == nil {
		d.Fresh = d.LastAssistant != ""
	}
	return d, acc.cut, nil
}

// scan calls fn for every complete line of rd and returns how many bytes
// the complete lines took; a trailing line with no newline yet is not
// counted, so the next read parses it whole. With align, the first line
// (the tail of one cut by a seek) is counted but not parsed. Lines longer
// than MaxLine are counted and skipped, holding at most MaxLine bytes.
func scan(rd io.Reader, align bool, fn func([]byte)) (int64, error) {
	br := bufio.NewReaderSize(rd, 64<<10)
	var consumed, n int64
	var line []byte
	for {
		part, err := br.ReadSlice('\n')
		n += int64(len(part))
		if n <= MaxLine {
			line = append(line, part...)
		}
		switch {
		case err == nil:
			if !align && n <= MaxLine {
				fn(bytes.TrimSpace(line))
			}
			align = false
			consumed += n
			line, n = line[:0], 0
		case errors.Is(err, bufio.ErrBufferFull):
			// The line goes on.
		case errors.Is(err, io.EOF):
			return consumed, nil
		default:
			return consumed, err
		}
	}
}
