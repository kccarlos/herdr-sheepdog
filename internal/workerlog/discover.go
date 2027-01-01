package workerlog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const probeTimeout = 2 * time.Second

// ProcessRoots identifies a pane's foreground process tree.
type ProcessRoots struct {
	PID      int
	Pgrp     int
	ShellPID int
	// RemoteControl: Pgrp is `claude remote-control` (Reader.Sessions).
	RemoteControl bool
}

// HasPID reports whether any process root is known.
func (r ProcessRoots) HasPID() bool {
	return r.PID > 0 || r.Pgrp > 0 || r.ShellPID > 0
}

// Direct returns the non-zero root PIDs themselves, foreground first,
// deduplicated.
func (r ProcessRoots) Direct() []int {
	var out []int
	for _, p := range []int{r.PID, r.Pgrp, r.ShellPID} {
		if p > 0 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Resolved identifies a worker session and its transcript file.
type Resolved struct {
	Format  Format
	ID      string
	Source  string
	Path    string
	FromPID bool
}

type pidEntry struct {
	roots      ProcessRoots
	format     Format
	agentPID   int
	sessionID  string
	path       string
	reportedID string
}

// SupportsKind reports whether kind is an agent whose session transcripts
// this package can read.
func SupportsKind(kind string) bool {
	return Session{Agent: kind}.format() != ""
}

// Resolve locates sess's transcript and session id, probing sess.Roots'
// foreground process tree first when present and falling back to sess.Value.
func (r *Reader) Resolve(sess Session) (Resolved, error) {
	f := sess.format()
	if f == "" && (sess.Agent != "" || sess.Source != "") {
		if sess.Value == "" && !sess.Roots.HasPID() {
			return Resolved{}, missing(ReasonNotReported, nil)
		}
		return Resolved{}, missing(ReasonUnsupported, fmt.Errorf("agent %q", sess.Agent))
	}
	if sess.Roots.HasPID() {
		if res, handled, err := r.discoverByPID(sess, f); handled {
			return res, err
		}
	}
	return r.resolveByValue(sess, f)
}

// Discovered returns the last PID-discovered session for pane, if any.
func (r *Reader) Discovered(pane string) (Resolved, bool) {
	if pane == "" {
		return Resolved{}, false
	}
	r.mu.Lock()
	e, ok := r.pids[pane]
	r.mu.Unlock()
	if !ok || e.sessionID == "" {
		return Resolved{}, false
	}
	return Resolved{
		Format:  e.format,
		ID:      e.sessionID,
		Source:  "pid:" + string(e.format),
		Path:    e.path,
		FromPID: true,
	}, true
}

// Invalidate drops any cached PID probe for pane so the next read re-probes
// the pane's foreground process tree.
func (r *Reader) Invalidate(pane string) {
	if pane == "" {
		return
	}
	r.mu.Lock()
	r.gens[pane]++
	delete(r.pids, pane)
	r.mu.Unlock()
}

func (r *Reader) discoverByPID(sess Session, f Format) (Resolved, bool, error) {
	r.mu.Lock()
	gen := r.gens[sess.Pane]
	cached, hasCached := r.pids[sess.Pane]
	r.mu.Unlock()

	var pids []int
	havePIDs := false
	getPIDs := func() []int {
		if !havePIDs {
			pids = r.treePIDs(sess.Roots)
			havePIDs = true
		}
		return pids
	}

	if f == FormatClaude || f == "" {
		finish := func(pid int, sid, p string) (Resolved, bool, error) {
			r.storePIDCache(sess.Pane, gen, pidEntry{
				roots:      sess.Roots,
				format:     FormatClaude,
				agentPID:   pid,
				sessionID:  sid,
				path:       p,
				reportedID: sess.Value,
			})
			if p == "" {
				return Resolved{}, true, missing(ReasonNotFound, nil)
			}
			return Resolved{Format: FormatClaude, ID: sid, Source: "pid:claude", Path: p, FromPID: true}, true, nil
		}
		if sess.Roots.RemoteControl {
			ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
			carried, err := r.Sessions(ctx, []ProcessRoots{sess.Roots})
			cancel()
			if err != nil {
				return Resolved{}, true, missing(ReasonUnreadable, err)
			}
			if len(carried[0]) > 0 {
				return Resolved{}, true, missing(ReasonCarrier, nil)
			}
		}
		if sess.Pane != "" && hasCached && cached.roots == sess.Roots && cached.format == FormatClaude && cached.agentPID > 0 {
			if s, ok := r.readClaudePIDFile(cached.agentPID); ok {
				p := cached.path
				if s.ID != cached.sessionID || p == "" || !fileExists(p) {
					p = r.locateClaudeID(s.ID, sess.Cwd, s.Cwd)
				}
				return finish(cached.agentPID, s.ID, p)
			}
		}
		for _, pid := range getPIDs() {
			if s, ok := r.readClaudePIDFile(pid); ok {
				return finish(pid, s.ID, r.locateClaudeID(s.ID, sess.Cwd, s.Cwd))
			}
		}
	}

	if f == FormatGrok {
		id := r.grokSessionOf(getPIDs())
		if id == "" {
			return Resolved{}, false, nil
		}
		p := r.locateGrokID(id)
		r.storePIDCache(sess.Pane, gen, pidEntry{roots: sess.Roots, format: FormatGrok, sessionID: id, path: p, reportedID: sess.Value})
		if p == "" {
			return Resolved{}, true, missing(ReasonNotFound, nil)
		}
		return Resolved{Format: FormatGrok, ID: id, Source: "pid:grok", Path: p, FromPID: true}, true, nil
	}

	if f == FormatAgy {
		if sess.Pane != "" && hasCached && cached.roots == sess.Roots && cached.format == FormatAgy && !reportedElse(sess, cached) && fileExists(cached.path) {
			return Resolved{Format: FormatAgy, ID: cached.sessionID, Source: "pid:agy", Path: cached.path, FromPID: true}, true, nil
		}
		list := getPIDs()
		if len(list) == 0 {
			return Resolved{}, false, nil
		}
		id, p := agyFromOpenFiles(r.openFiles(list))
		if id == "" {
			return Resolved{}, false, nil
		}
		r.storePIDCache(sess.Pane, gen, pidEntry{roots: sess.Roots, format: FormatAgy, sessionID: id, path: p, reportedID: sess.Value})
		if p == "" {
			return Resolved{}, true, missing(ReasonNotFound, nil)
		}
		return Resolved{Format: FormatAgy, ID: id, Source: "pid:agy", Path: p, FromPID: true}, true, nil
	}

	if f == FormatCodex || f == "" {
		if sess.Pane != "" && hasCached && cached.roots == sess.Roots && cached.format == FormatCodex && cached.path != "" {
			if !reportedElse(sess, cached) && fileExists(cached.path) {
				return Resolved{Format: FormatCodex, ID: cached.sessionID, Source: "pid:codex", Path: cached.path, FromPID: true}, true, nil
			}
		}
		if list := getPIDs(); len(list) > 0 {
			bestPath := newestRolloutFile(r.openFiles(list))
			if bestPath != "" {
				sid := codexIDFromPath(bestPath)
				r.storePIDCache(sess.Pane, gen, pidEntry{
					roots:      sess.Roots,
					format:     FormatCodex,
					sessionID:  sid,
					path:       bestPath,
					reportedID: sess.Value,
				})
				return Resolved{Format: FormatCodex, ID: sid, Source: "pid:codex", Path: bestPath, FromPID: true}, true, nil
			}
		}
	}

	return Resolved{}, false, nil
}

// reportedElse reports whether herdr names another session than when the
// probe was cached.
func reportedElse(sess Session, e pidEntry) bool {
	return sess.Value != "" && sess.Value != e.reportedID && sess.Value != e.sessionID && sess.Value != e.path
}

func (r *Reader) storePIDCache(pane string, gen uint64, entry pidEntry) {
	if pane == "" {
		return
	}
	r.mu.Lock()
	if r.gens[pane] == gen {
		r.pids[pane] = entry
	}
	r.mu.Unlock()
}

// otherProcess reports whether recorded, the procStart of Claude Code's file for
// a pid, is not when the process that has the pid now started (real, from
// procStart). What cannot be compared tells nothing.
//
// Claude Code does not document it. On Linux it is field 22 of
// /proc/<pid>/stat, the clock ticks from boot to the start ("141", seen with
// 2.1.358); on macOS ps's lstart in UTC ("Mon Aug 17 05:43:19 2026", as others
// saw it: github.com/mjjo16/marmonitor/pull/71). Should a version write local
// time, that is taken too.
func otherProcess(recorded, real string) bool {
	a, errA := strconv.ParseUint(recorded, 10, 64)
	b, errB := strconv.ParseUint(real, 10, 64)
	if errA == nil && errB == nil {
		return a != b
	}
	began, ok := parseLstart(real, time.UTC)
	if !ok {
		return false
	}
	for _, zone := range []*time.Location{time.UTC, time.Local} {
		at, ok := parseLstart(recorded, zone)
		if !ok || at.Sub(began).Abs() <= 2*time.Second {
			return false
		}
	}
	return true
}

func parseLstart(s string, zone *time.Location) (time.Time, bool) {
	t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(s), " "), zone)
	return t, err == nil
}

func (r *Reader) procStart(pid int) string {
	if r.opts.ProcStart != nil {
		return r.opts.ProcStart(pid)
	}
	return defaultProcStart(pid)
}

// defaultProcStart is when a process started, as Claude Code writes it on this
// system, or "".
func defaultProcStart(pid int) string {
	if data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		return statStart(data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// statStart is when the process of a /proc/<pid>/stat started.
func statStart(data []byte) string {
	// The name, in parentheses, may hold spaces; the state after it is field 3.
	if f := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:])); len(f) > 19 {
		return f[19]
	}
	return ""
}

func (r *Reader) locateClaudeID(id, cwd, fallbackCwd string) string {
	for _, dir := range []string{cwd, fallbackCwd} {
		if dir == "" {
			continue
		}
		p := filepath.Join(r.opts.ClaudeProjects, ClaudeSlug(dir), id+".jsonl")
		if fileExists(p) {
			return p
		}
	}
	if m, _ := filepath.Glob(filepath.Join(r.opts.ClaudeProjects, "*", id+".jsonl")); len(m) > 0 {
		return m[0]
	}
	return ""
}

func (r *Reader) locateCodexID(id string) string {
	if m, _ := filepath.Glob(filepath.Join(r.opts.CodexSessions, "*", "*", "*", "*-"+id+".jsonl")); len(m) > 0 {
		return m[len(m)-1]
	}
	return ""
}

func (r *Reader) resolveByValue(sess Session, f Format) (Resolved, error) {
	if !sess.hasValueFor(f) {
		return Resolved{}, missing(ReasonNotReported, nil)
	}
	if sess.Kind == "path" {
		if !fileExists(sess.Value) {
			return Resolved{}, missing(ReasonNotFound, nil)
		}
		return Resolved{
			Format: f,
			ID:     idFromTranscriptPath(f, sess.Value),
			Source: sess.Source,
			Path:   sess.Value,
		}, nil
	}
	if strings.ContainsAny(sess.Value, `/\*?[`) {
		return Resolved{}, missing(ReasonNotFound, fmt.Errorf("session id %q is not a plain id", sess.Value))
	}
	var p string
	switch f {
	case FormatClaude:
		p = r.locateClaudeID(sess.Value, sess.Cwd, "")
	case FormatCodex:
		p = r.locateCodexID(sess.Value)
	case FormatAgy:
		p = r.locateAgyID(sess.Value)
	case FormatGrok:
		p = r.locateGrokID(sess.Value)
	}
	if p == "" {
		return Resolved{}, missing(ReasonNotFound, nil)
	}
	return Resolved{Format: f, ID: sess.Value, Source: sess.Source, Path: p}, nil
}

// newestRolloutFile is the rollout among paths, the open files of a pane, that
// the pane shows: the one written last, never a sub-agent's, and one of a
// Codex that was not started by a person (codex exec, an MCP server: a command
// of the agent's may run it) only when there is no other.
func newestRolloutFile(paths []string) string {
	var bestPath string
	var bestMod time.Time
	bestOwn := false
	for _, p := range paths {
		base := filepath.Base(p)
		if !strings.HasPrefix(base, "rollout-") || !strings.HasSuffix(base, ".jsonl") {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		subAgent, own := rolloutOrigin(p)
		if subAgent || bestOwn && !own {
			continue
		}
		mt := st.ModTime()
		if bestPath == "" || own && !bestOwn || mt.After(bestMod) || (mt.Equal(bestMod) && p > bestPath) {
			bestPath, bestMod, bestOwn = p, mt, own
		}
	}
	return bestPath
}

// rolloutOrigin reads who started a rollout's session from its first line. A
// line that is not written yet is nobody's own; a record that does not say
// (an older Codex's) is.
func rolloutOrigin(path string) (subAgent, own bool) {
	f, err := openRegular(path)
	if err != nil {
		return false, false
	}
	defer func() { _ = f.Close() }()
	m := rolloutMeta(io.LimitReader(f, MaxLine))
	return m.subAgent, m.own
}

// rolloutStart is what the first line of a rollout says.
type rolloutStart struct {
	id, cwd       string
	subAgent, own bool
}

func rolloutMeta(rd io.Reader) rolloutStart {
	var line struct {
		Type    string `json:"type"`
		Payload struct {
			ID  string `json:"id"`
			Cwd string `json:"cwd"`
			// Source is a word, or an object for a sub-agent.
			Source       any    `json:"source"`
			ThreadSource any    `json:"thread_source"`
			Parent       string `json:"parent_thread_id"`
		} `json:"payload"`
	}
	if json.NewDecoder(rd).Decode(&line) != nil {
		return rolloutStart{}
	}
	if line.Type != "session_meta" {
		return rolloutStart{own: true}
	}
	m := rolloutStart{id: line.Payload.ID, cwd: line.Payload.Cwd}
	src, _ := line.Payload.Source.(map[string]any)
	if src["subagent"] != nil || line.Payload.Source == "subagent" || line.Payload.ThreadSource == "subagent" || line.Payload.Parent != "" {
		m.subAgent = true
		return m
	}
	m.own = line.Payload.Source != "exec" && line.Payload.Source != "mcp"
	return m
}

func idFromTranscriptPath(f Format, p string) string {
	switch f {
	case FormatCodex:
		return codexIDFromPath(p)
	case FormatAgy:
		return agyIDFromPath(p)
	case FormatGrok:
		return grokIDFromPath(p)
	}
	cand := strings.TrimSuffix(filepath.Base(p), ".jsonl")
	if isUUIDLike(cand) {
		return cand
	}
	return ""
}

func codexIDFromPath(p string) string {
	base := strings.TrimSuffix(filepath.Base(p), ".jsonl")
	if len(base) < 36 {
		return ""
	}
	cand := base[len(base)-36:]
	if isUUIDLike(cand) {
		return cand
	}
	return ""
}

func isUUIDLike(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}

// TreePIDs are the live processes of roots' tree, as the discovery uses them.
func (r *Reader) TreePIDs(roots ProcessRoots) []int { return r.treePIDs(roots) }

func (r *Reader) treePIDs(roots ProcessRoots) []int {
	if r.opts.TreePIDs != nil {
		return r.opts.TreePIDs(roots)
	}
	return defaultTreePIDs(roots, r.rows)
}

func (r *Reader) openFiles(pids []int) []string {
	if r.opts.OpenFiles != nil {
		return r.opts.OpenFiles(pids)
	}
	return defaultOpenFiles(pids)
}

type procRow struct {
	pid  int
	ppid int
	pgid int
	// start is as procStart, "" when the table does not say.
	start string
}

// procTable reads the processes of this computer once.
func procTable(ctx context.Context) []procRow {
	if rows := readLinuxProcTable(); len(rows) > 0 {
		return rows
	}
	cmd := exec.CommandContext(ctx, "ps", "-ax", "-o", "pid=,ppid=,pgid=,lstart=")
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC") // as defaultProcStart
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parsePsTable(out)
}

func defaultTreePIDs(roots ProcessRoots, table func(context.Context) []procRow) []int {
	direct := roots.Direct()
	if len(direct) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	rows := table(ctx)
	cancel()
	if len(rows) > 0 {
		return walkProcessTree(roots, rows)
	}
	pgrp := roots.Pgrp
	if pgrp <= 0 {
		pgrp = roots.PID
	}
	if pgrp > 0 {
		lctx, lcancel := context.WithTimeout(context.Background(), probeTimeout)
		lout, _ := exec.CommandContext(lctx, "lsof", "-n", "-P", "-a", "-d", "cwd", "-Fp", "-g", strconv.Itoa(pgrp)).Output()
		lcancel()
		for _, p := range parseLsofPIDs(lout) {
			if !slices.Contains(direct, p) {
				direct = append(direct, p)
			}
		}
	}
	return direct
}

func readLinuxProcTable() []procRow {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var rows []procRow
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		if row, ok := parseProcStat(pid, data); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func parseProcStat(pid int, data []byte) (procRow, bool) {
	end := bytes.LastIndexByte(data, ')')
	if end < 0 || end+2 >= len(data) {
		return procRow{}, false
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 3 {
		return procRow{}, false
	}
	ppid, err1 := strconv.Atoi(fields[1])
	pgid, err2 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil {
		return procRow{}, false
	}
	return procRow{pid: pid, ppid: ppid, pgid: pgid, start: statStart(data)}, true
}

func parsePsTable(out []byte) []procRow {
	var rows []procRow
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		pgid, err3 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 {
			continue
		}
		rows = append(rows, procRow{pid: pid, ppid: ppid, pgid: pgid, start: strings.Join(f[3:], " ")})
	}
	return rows
}

func walkProcessTree(roots ProcessRoots, rows []procRow) []int {
	children := make(map[int][]int, len(rows))
	var pgrpMembers []int
	for _, r := range rows {
		children[r.ppid] = append(children[r.ppid], r.pid)
		if roots.Pgrp > 0 && r.pgid == roots.Pgrp {
			pgrpMembers = append(pgrpMembers, r.pid)
		}
	}
	var out []int
	seen := map[int]bool{}
	visit := func(seed int) {
		if seed <= 0 {
			return
		}
		queue := []int{seed}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if cur <= 0 || seen[cur] {
				continue
			}
			seen[cur] = true
			out = append(out, cur)
			queue = append(queue, children[cur]...)
		}
	}
	visit(roots.PID)
	for _, p := range pgrpMembers {
		visit(p)
	}
	visit(roots.ShellPID)
	for _, p := range roots.Direct() {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func defaultOpenFiles(pids []int) []string {
	var parts []string
	var clean []int
	for _, p := range pids {
		if p > 0 && !slices.Contains(clean, p) {
			clean = append(clean, p)
			parts = append(parts, strconv.Itoa(p))
		}
	}
	if len(clean) == 0 {
		return nil
	}
	if st, err := os.Stat("/proc/self/fd"); err == nil && st.IsDir() {
		return readLinuxOpenFiles(clean)
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	out, _ := exec.CommandContext(ctx, "lsof", "-n", "-P", "-a", "-d", "0-999", "-Fn", "-p", strings.Join(parts, ",")).Output()
	cancel()
	return parseLsofFiles(out)
}

func readLinuxOpenFiles(pids []int) []string {
	var out []string
	seen := map[string]bool{}
	for _, pid := range pids {
		dir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			target, err := os.Readlink(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			target = strings.TrimSuffix(target, " (deleted)")
			if strings.HasPrefix(target, "/") && !seen[target] {
				seen[target] = true
				out = append(out, target)
			}
		}
	}
	return out
}

func parseLsofPIDs(out []byte) []int {
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) < 2 || line[0] != 'p' {
			continue
		}
		if p, err := strconv.Atoi(strings.TrimSpace(line[1:])); err == nil && p > 0 && !slices.Contains(pids, p) {
			pids = append(pids, p)
		}
	}
	return pids
}

func parseLsofFiles(out []byte) []string {
	var files []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 2 || line[0] != 'n' || line[1] != '/' {
			continue
		}
		p := line[1:]
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	return files
}
