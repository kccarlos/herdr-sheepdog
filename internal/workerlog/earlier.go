package workerlog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The conversations that Claude Code and Codex have on this computer, also
// those that no agent of ours had (dev/reference/ws-contract.md "Earlier
// conversations"). The files are looked at only when somebody asks, and
// nothing is kept.

const (
	// earlierFiles is how many records one look lists, and earlierRead how many
	// it opens, the ones written last first. Of each it reads at most
	// firstWindow from either end.
	earlierFiles = 20_000
	earlierRead  = 2000
	// earlierTitle caps a title, in runes.
	earlierTitle = 120
)

// Earlier is one conversation.
type Earlier struct {
	Format Format
	// ID is a UUID, and Cwd an absolute path: nothing else is taken.
	ID, Cwd string
	// Title is the record's own, else the first line the user wrote.
	Title string
	// Written is when the record was written last.
	Written time.Time
}

// EarlierQuery is one look for conversations.
type EarlierQuery struct {
	// ID looks only for this one.
	ID string
	// Before leaves out the records written at that time or later; zero, none.
	Before time.Time
	// Keep, when set, is asked for each, still without its title.
	Keep func(Earlier) bool
	// Max is how many to return.
	Max int
	// Mask hides the secrets of a title.
	Mask func(string) string
}

// earlierFile is a record that is listed and not read.
type earlierFile struct {
	root   *os.Root
	name   string // below root
	format Format
	id     string
	at     time.Time
}

// Earlier lists the conversations a person had, the one written last first.
// Left out are those of sub-agents, those that another program ran (claude -p,
// codex exec) and those in which nothing was said. A record that a symbolic
// link leads to is not read.
func (r *Reader) Earlier(ctx context.Context, q EarlierQuery) []Earlier {
	var files []earlierFile
	for _, from := range []struct {
		format Format
		dir    string
		depth  int
	}{{FormatClaude, r.opts.ClaudeProjects, 1}, {FormatCodex, r.opts.CodexSessions, 3}} {
		root, err := os.OpenRoot(from.dir)
		if err != nil {
			continue
		}
		defer func() { _ = root.Close() }()
		left := earlierFiles / 2
		listRecords(ctx, root, ".", from.depth, &left, func(name string, e fs.DirEntry) {
			id := idFromTranscriptPath(from.format, name)
			if id == "" || q.ID != "" && id != q.ID || from.format == FormatCodex && !strings.HasPrefix(e.Name(), "rollout-") {
				return
			}
			if st, err := e.Info(); err == nil && (q.Before.IsZero() || st.ModTime().Before(q.Before)) {
				files = append(files, earlierFile{root, name, from.format, id, st.ModTime()})
			}
		})
	}
	slices.SortStableFunc(files, func(a, b earlierFile) int { return b.at.Compare(a.at) })

	var out []Earlier
	var names map[string]string // Codex's, read once
	for _, f := range files[:min(len(files), earlierRead)] {
		if len(out) >= q.Max || ctx.Err() != nil {
			break
		}
		e, ok := r.readEarlier(f, q, func(id string) string {
			if names == nil {
				names = r.codexNames()
			}
			return names[id]
		})
		if ok {
			out = append(out, e)
		}
	}
	return out
}

// listRecords calls fn with the .jsonl files that lie depth folders below dir,
// the last folder first: Codex names them by date. Links are not followed.
func listRecords(ctx context.Context, root *os.Root, dir string, depth int, left *int, fn func(name string, e fs.DirEntry)) {
	entries, _ := fs.ReadDir(root.FS(), dir)
	for _, e := range slices.Backward(entries) {
		if *left <= 0 || ctx.Err() != nil {
			return
		}
		name := path.Join(dir, e.Name())
		switch {
		case depth > 0 && e.IsDir():
			listRecords(ctx, root, name, depth-1, left, fn)
		case depth == 0 && e.Type().IsRegular() && strings.HasSuffix(name, ".jsonl"):
			*left--
			fn(name, e)
		}
	}
}

// readEarlier reads what a record says of itself; ok is false for one that is
// not listed.
func (r *Reader) readEarlier(f earlierFile, q EarlierQuery, codexName func(id string) string) (e Earlier, ok bool) {
	fh, err := f.root.Open(f.name)
	if err != nil {
		return e, false
	}
	defer func() { _ = fh.Close() }()
	st, err := fh.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return e, false
	}
	head := func() io.Reader { return io.NewSectionReader(fh, 0, min(st.Size(), firstWindow)) }
	e = Earlier{Format: f.format, ID: f.id, Written: f.at}
	if f.format == FormatCodex {
		m := rolloutMeta(head())
		if !m.own || m.id != "" && m.id != f.id {
			return e, false
		}
		e.Cwd = m.cwd
	} else {
		// A first message with a picture is longer than head; a later line has the
		// folder too.
		tail := io.NewSectionReader(fh, max(0, st.Size()-firstWindow), firstWindow)
		e.Cwd = claudeStart(io.MultiReader(head(), strings.NewReader("\n"), tail), path.Dir(f.name))
	}
	if !filepath.IsAbs(e.Cwd) || q.Keep != nil && !q.Keep(e) {
		return e, false
	}

	log := &logFile{ReaderAt: fh, Closer: fh, size: st.Size(), info: st}
	title := ""
	if f.format == FormatCodex {
		title = codexName(f.id)
	} else {
		var last []byte
		title, _ = lastClaudeTitle(func(fn func([]byte)) error {
			return scanTailOf(fh, st.Size(), firstWindow, func(line []byte) {
				if bytes.Contains(line, []byte(`"entrypoint"`)) {
					last = line
				}
				fn(line)
			})
		})
		// The end tells: a headless run can go on from a person's session, and a
		// person from a headless one.
		if headless(last) {
			return e, false
		}
	}
	if title = oneLine(q.Mask(title)); title == "" {
		c := &chatFile{logFile: log, r: r, res: Resolved{Format: f.format}, mask: q.Mask}
		c.finished = f.format == FormatCodex && codexFinished(head())
		words, _ := c.firstWords()
		if title = oneLine(words); title == "" {
			if st.Size() < firstWindow {
				return e, false // nothing was said in it
			}
			title = "No title"
		}
	}
	if e.Title = clipRunes(title, earlierTitle); len(e.Title) < len(title) {
		e.Title += "…"
	}
	return e, true
}

// claudeStart is the folder a Claude Code session was started in, from the
// first line that has one; "" for a sub-agent's, and when the record is not where Claude Code would look for it
// (it finds a session only below the folder's own name).
func claudeStart(rd io.Reader, dir string) (cwd string) {
	_, _ = scanLines(rd, false, func(_ int64, b []byte) bool {
		if !bytes.Contains(b, []byte(`"cwd"`)) {
			return true
		}
		var l struct {
			Cwd         string `json:"cwd"`
			IsSidechain bool   `json:"isSidechain"`
		}
		if json.Unmarshal(b, &l) != nil || l.Cwd == "" {
			return true
		}
		if !l.IsSidechain && plainSlug(l.Cwd) == plainSlug(dir) {
			cwd = l.Cwd
		}
		return false
	})
	return cwd
}

// headless reports whether another program ran Claude Code when it wrote line:
// its entrypoint is sdk-cli then (claude -p), or sdk-ts or sdk-py (the Agent SDK).
func headless(line []byte) bool {
	var l struct {
		Entrypoint string `json:"entrypoint"`
	}
	return json.Unmarshal(line, &l) == nil && strings.HasPrefix(l.Entrypoint, "sdk-")
}

// plainSlug is a folder's name below Claude Code's projects with every mark as
// "-": more marks become one there than ClaudeSlug knows.
func plainSlug(s string) string {
	return strings.Map(func(c rune) rune {
		if c < 0x80 && isWordByte(byte(c)) && c != '_' {
			return c
		}
		return '-'
	}, s)
}

// codexNames are the names of Codex's sessions, by id.
func (r *Reader) codexNames() map[string]string {
	names := map[string]string{}
	_ = scanTail(r.opts.CodexIndex, maxIndexBytes, func(line []byte) {
		var l struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if json.Unmarshal(line, &l) == nil && strings.TrimSpace(l.ThreadName) != "" {
			names[l.ID] = strings.TrimSpace(l.ThreadName)
		}
	})
	return names
}
