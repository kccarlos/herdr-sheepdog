// Package edit is the change that a question of an agent is about: which of the
// agent's waiting calls it is, its name (a keyed hash), and how it looks
// (dev/reference/ws-contract.md "The edit", feature pending-edit).
//
// What is approved has to be what was shown. So nothing here guesses: a call
// counts only when it alone fits what the agent's screen shows of it, and a
// change that cannot be read whole is unknown.
package edit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/files"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
)

// States of a View.
const (
	Reading = "reading" // it is being read: nothing can be answered yet
	Shown   = "shown"
	Partly  = "partly"  // a file is not shown, or something in it is masked, or cannot be seen and is drawn by its number
	Unknown = "unknown" // Sheepdog cannot see it
)

// States of a File; Shown is the third.
const (
	Sensitive = "sensitive" // the file may hold secrets: no lines
	Binary    = "binary"
)

// Sources of a View.
const (
	FromTranscript = "transcript"
	FromScreen     = "screen"
)

// View is the edit of a question in /api/state.
type View struct {
	State string `json:"state"`
	// Hash names the change, keyed with a secret of this daemon; absent for
	// reading and unknown.
	Hash    string `json:"hash,omitempty"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Files   []File `json:"files,omitempty"`
	// Head is the start of the one file's change as a unified diff, in whole
	// lines; HeadLines counts the changed lines in it, and Whole says that it is
	// all of the change.
	Head      string `json:"head,omitempty"`
	HeadLines int    `json:"head_lines,omitempty"`
	Whole     bool   `json:"whole"`
	// Source is transcript or screen, for the log.
	Source string `json:"source,omitempty"`
}

// File is one file of a change. Diff and Truncated are only in GET
// /api/pending/{id}/edit.
type File struct {
	Path    string `json:"path"`
	Status  string `json:"status"` // added or modified, as in Changes
	State   string `json:"state"`
	Masked  bool   `json:"masked"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Diff    string `json:"diff,omitempty"`
	// Truncated: the change is longer than Diff.
	Truncated bool `json:"truncated,omitempty"`
}

// Full is the body of GET /api/pending/{id}/edit.
type Full struct {
	Hash  string `json:"hash,omitempty"`
	Files []File `json:"files"`
}

// Change is what is known of the change a question is about. It is never
// changed in place.
type Change struct {
	View View
	// Key tells this change from any other, also where it is not shown; "" when
	// it is not known which one it is.
	Key string
	// At is when the agent wrote the call, zero when that is not known.
	At time.Time
	// Files have their diffs.
	Files []File
	// Waits are the keys of all calls for the file that wait, when none of them
	// could be told to be the one on the screen.
	Waits []string
	// Retry: the call may come into the agent's record in a moment.
	Retry bool
	// Missed: the record could not be read to its end just now, so nothing is
	// known, also not that the change is another one.
	Missed bool
}

// None is a change of which nothing can be shown.
func None() *Change { return &Change{View: View{State: Unknown}} }

// Missed is None when the record could not be read.
func Missed() *Change { return &Change{View: View{State: Unknown}, Retry: true, Missed: true} }

// Same reports whether c and o are one change, shown in the same way.
func (c *Change) Same(o *Change) bool {
	return c.Key == o.Key && reflect.DeepEqual(c.View, o.View) && slices.Equal(c.Files, o.Files)
}

// Full is the whole change, as far as it is shown.
func (c *Change) Full() Full { return Full{Hash: c.View.Hash, Files: c.Files} }

// Unseen: something of it is known to be hidden from the user, or it is still being
// read, so only a tap on the card, which says so, approves it. One that Sheepdog
// cannot see (Unknown) hides nothing that it knows of: it is answered as any question
// of the agent, by a button or by words too.
func (c *Change) Unseen() bool {
	return c != nil && c.View.State != Shown && c.View.State != Unknown
}

// Ask is what an agent's screen shows of a change it asks to make.
type Ask struct {
	// File is the name of the file in the question; "" when it has none.
	File string
	// Path is the file as the box over the question names it, "" when that is
	// not on the screen.
	Path string
	// New: the box shows a whole new file.
	New bool
	// Rows are the rows of the box that are on the screen.
	Rows []Row
	// Whole: the box is on the screen from rule to rule, and every row was read.
	Whole bool
}

// Row is one line in the box.
type Row struct {
	N    int
	Sign byte // '+', '-' or ' '
	Text string
}

// Call is a call that an agent waits with.
type Call struct {
	ID, Tool string
	Input    json.RawMessage
	At       time.Time
}

// input is what Claude Code's Edit and Write take.
type input struct {
	Path       string  `json:"file_path"`
	Notebook   string  `json:"notebook_path"`
	Old        *string `json:"old_string"`
	New        *string `json:"new_string"`
	ReplaceAll bool    `json:"replace_all"`
	Content    *string `json:"content"`
}

// Reader reads the changes of one agent.
type Reader struct {
	// Dir is the agent's folder; Private are folders nobody may see.
	Dir     string
	Private []string
	// Mask hides what looks like a key in a text.
	Mask func(string) string
	// Secret keys the names of the changes.
	Secret []byte
}

// Find is the one of calls that ask shows. None or several: unknown.
func (r Reader) Find(ask Ask, calls []Call) *Change {
	var found *Change
	var waits []string
	n, strange := 0, false
	for _, c := range calls {
		var in input
		if json.Unmarshal(c.Input, &in) != nil || !ask.names(in.Path) && !ask.names(in.Notebook) {
			continue
		}
		waits = append(waits, r.key("call", c.ID, c.Tool, string(c.Input)))
		if c.Tool != "Edit" && c.Tool != "Write" {
			strange = true // its shape is not recorded: it may be the one
			continue
		}
		if got := r.read(ask, c, in); got != nil {
			found = got
			n++
		}
	}
	if n != 1 || strange {
		out := None()
		out.Waits, out.Retry = waits, n == 0 && !strange
		return out
	}
	return found
}

// names reports whether the screen's file can be the one at path.
func (a Ask) names(path string) bool {
	if path == "" || a.File == "" || filepath.Base(path) != a.File {
		return false
	}
	shown := strings.TrimPrefix(filepath.ToSlash(a.Path), "~/")
	for {
		rest, up := strings.CutPrefix(shown, "../")
		if !up {
			break
		}
		shown = rest
	}
	shown = strings.TrimPrefix(shown, "./")
	return shown == "" || strings.HasSuffix("/"+strings.TrimPrefix(filepath.ToSlash(path), "/"), "/"+strings.TrimPrefix(shown, "/"))
}

// read is what c does, nil when the screen shows something else.
func (r Reader) read(ask Ask, c Call, in input) *Change {
	out := &Change{View: View{State: Unknown, Source: FromTranscript}, At: c.At,
		Key: r.key("call", c.ID, c.Tool, string(c.Input))}
	t, err := files.ForEdit(r.Dir, in.Path, r.Private...)
	if err != nil {
		return out // not to be seen here, but to be told from any other
	}
	f := File{Path: t.Rel, Status: "modified", State: Binary}
	if !t.Exists {
		f.Status = "added"
	}
	if t.Binary {
		if in.Content != nil {
			f.Added = len(split(*in.Content))
		}
		out.set(f, drawn{})
		return out
	}
	before := strings.ReplaceAll(t.Text, "\r\n", "\n")
	after, ok := in.apply(before, t.Exists)
	if !ok {
		return nil
	}
	a, b := split(before), split(after)
	if !ask.fits(a, b) {
		return nil
	}
	d := r.draw(a, b)
	f.Added, f.Deleted = d.added, d.deleted
	if t.Sensitive {
		f.State = Sensitive
		out.set(f, drawn{})
		return out
	}
	f.State, f.Masked, f.Truncated = Shown, d.masked, d.truncated
	out.set(f, d)
	return out
}

// apply is the text after the change, as Claude Code 2.1.358 makes it.
func (in input) apply(before string, exists bool) (after string, ok bool) {
	if in.Content != nil {
		return strings.ReplaceAll(*in.Content, "\r\n", "\n"), true
	}
	if in.Old == nil || in.New == nil || *in.Old == *in.New {
		return "", false
	}
	old, with := strings.ReplaceAll(*in.Old, "\r\n", "\n"), strings.ReplaceAll(*in.New, "\r\n", "\n")
	if old == "" {
		return with, !exists
	}
	n := strings.Count(before, old)
	if n == 0 || n > 1 && !in.ReplaceAll {
		return "", false
	}
	if with == "" && !strings.HasSuffix(old, "\n") && strings.Contains(before, old+"\n") {
		old += "\n" // the line goes, not only what is on it
	}
	if in.ReplaceAll {
		return strings.ReplaceAll(before, old, with), true
	}
	return strings.Replace(before, old, with, 1), true
}

// fits reports whether the rows on the screen can be the change from a to b: all
// of them are lines that go or come, in their order, and there is one at least. A
// row may also be one of the lines behind the change: where a line comes again ("}"),
// the agent may count another one as new. But a whole box has every line that
// differs. It compares no spaces: a terminal draws them, and wraps, in its own way.
func (ask Ask) fits(a, b []string) bool {
	start, end := common(a, b)
	gone, come := a[start:], b[start:]
	seen, rows := false, 0
	for _, row := range ask.Rows {
		if row.Sign != ' ' {
			rows++
		}
		text := bare(row.Text)
		if text == "" || row.Sign == ' ' {
			continue
		}
		in := &come
		if row.Sign == '-' {
			in = &gone
		}
		i := slices.IndexFunc(*in, func(line string) bool { return bare(line) == text })
		if i < 0 {
			return false
		}
		seen = seen || len(*in)-i > end
		*in = (*in)[i+1:]
	}
	return seen && (!ask.Whole || differ(a[start:], b[start:]) <= rows)
}

// differ is how many lines go or come from a to b, at least.
func differ(a, b []string) int {
	plain := func(lines []string) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.TrimSuffix(l, "\n") // the last one may have none
		}
		return out
	}
	a, b = plain(a), plain(b)
	start, end := common(a, b)
	n := 0
	for _, op := range shortest(a[start:len(a)-end], b[start:len(b)-end]) {
		if op != ' ' {
			n++
		}
	}
	return n
}

func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || !unicode.IsGraphic(r) {
			return -1
		}
		return r
	}, s)
}

// OnScreen is the change as the screen alone shows it, for an agent whose record
// cannot be read: unknown unless the box is whole.
func (r Reader) OnScreen(ask Ask) *Change {
	if !ask.Whole || ask.Path == "" || len(ask.Rows) == 0 {
		return None()
	}
	parts := []string{"screen", ask.Path}
	var a, b []string
	var lines []line
	at, above := ask.Rows[0].N, ""
	for _, row := range ask.Rows {
		parts = append(parts, string(row.Sign)+row.Text)
		switch row.Sign {
		case '-':
			a = append(a, row.Text)
		case '+':
			b = append(b, row.Text)
		}
		if row.N > at+1 {
			lines = append(lines, line{})
		}
		at = row.N
		lines = append(lines, line{sign: row.Sign, text: row.Text + "\n", above: above, old: row.N, new: row.N})
		above = row.Text
	}
	if len(a)+len(b) == 0 {
		return None()
	}
	out := &Change{View: View{State: Unknown, Source: FromScreen}, Key: r.key(parts...)}
	f := File{Path: path.Clean(ask.Path), Status: "modified", State: Shown, Added: len(b), Deleted: len(a)}
	if ask.New {
		f.Status = "added"
	}
	if files.SensitivePath(f.Path) {
		f.State = Sensitive
		out.set(f, drawn{})
		return out
	}
	hideKeys(lines)
	d := r.write(lines)
	f.Masked, f.Truncated = d.masked, d.truncated
	out.set(f, d)
	return out
}

// hideKeys hides the lines of a box that are inside a private key, before the change
// or after it.
func hideKeys(lines []line) {
	for _, other := range []byte{'-', '+'} {
		var side []string
		var at []int
		for i, l := range lines {
			if l.sign != 0 && l.sign != other {
				side, at = append(side, l.text), append(at, i)
			}
		}
		for k, hidden := range keyBlocks(side, true) {
			if hidden {
				lines[at[k]].text = redact.Mask + "\n"
			}
		}
	}
}

// set makes f, drawn as d, the one file of c.
func (c *Change) set(f File, d drawn) {
	v := &c.View
	path, odd := visible(f.Path)
	f.Path = path
	v.State, v.Hash, v.Added, v.Deleted = Partly, c.Key, f.Added, f.Deleted
	if f.State == Shown && !f.Masked && !d.odd && !odd {
		v.State = Shown
	}
	v.Files = []File{f}
	v.Files[0].Truncated = false
	if f.State == Shown {
		v.Head, v.HeadLines, v.Whole = head(d.text)
		v.Whole = v.Whole && !f.Truncated
		f.Diff = d.text
	}
	c.Files = []File{f}
}

// key is a name for parts that nobody can find out by trying: one line of a .env
// could be guessed from a plain hash.
func (r Reader) key(parts ...string) string {
	m := hmac.New(sha256.New, r.Secret)
	for _, p := range parts {
		b, _ := json.Marshal(p) // with its ends, so that no two lists are alike
		_, _ = m.Write(b)
	}
	return hex.EncodeToString(m.Sum(nil)[:16])
}
