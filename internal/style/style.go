// Package style draws the sheepdog command's output for a person at a
// terminal: a title that is the answer, rows with a sign, one fix under each
// problem. Anywhere else For gives an Out that is not Styled, and the command
// prints its plain text (dev/design/0028-cli-look.md).
package style

import (
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"golang.org/x/text/width"
)

// Out is a person's terminal. The zero value is plain.
type Out struct {
	// Styled: a person reads this. Without it nothing here may be used.
	Styled bool
	// Color: escape codes may be sent. Without it none is.
	Color bool
	// UTF8: signs such as ✓ can be shown.
	UTF8 bool
	// Width is the window's width in cells, read once.
	Width int
	// Column is the least cell the second column of Rows and Pairs starts at,
	// so that groups on one screen line up.
	Column int
	w      io.Writer
}

// maxText is the widest a line of text gets: longer ones are hard to read.
const maxText = 100

// narrow is the width under which a row's text goes below its name.
const narrow = 60

// For says how to print to w: styled only for a person at a terminal.
func For(w io.Writer) Out {
	f, ok := w.(*os.File)
	if !ok || !IsTerminal(f) {
		return Out{}
	}
	o := decide(os.Getenv)
	if !o.Styled {
		return Out{}
	}
	o.w, o.Width = w, 80
	if ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ); err == nil && ws.Col > 0 {
		o.Width = int(ws.Col)
	}
	return o
}

// On is For without its questions, for a test of what a command draws.
func On(w io.Writer, width int, color, utf8 bool) Out {
	return Out{Styled: true, Color: color, UTF8: utf8, Width: width, w: w}
}

// plainVars ask for plain text when they are set: a person who wants it, a
// script runner, and the agents that say what they are. SHEEPDOG_RUN_TOKEN
// is in the factory's runs.
var plainVars = []string{"SHEEPDOG_PLAIN", "SHEEPDOG_RUN_TOKEN", "CI", "AI_AGENT", "CLAUDECODE", "CODEX_CI"}

// decide answers the three questions about a terminal from its environment.
func decide(env func(string) string) Out {
	term := env("TERM")
	if term == "" || term == "dumb" {
		return Out{}
	}
	for _, k := range plainVars {
		if env(k) != "" {
			return Out{}
		}
	}
	locale := ""
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale = strings.ToLower(env(k)); locale != "" {
			break
		}
	}
	return Out{
		Styled: true,
		Color:  env("NO_COLOR") == "" && (strings.Contains(term, "256color") || env("COLORTERM") != ""),
		UTF8:   term != "linux" && (strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")),
	}
}

// IsTerminal reports whether f is a terminal. /dev/null is a character
// device too, and a run with no input must not count as one that can answer.
func IsTerminal(f *os.File) bool {
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(st, null)
}

// The codes. Words keep the terminal's own colour. Green and red are the
// person's theme; orange and grey are fixed, because no theme colour is
// readable everywhere (bright black is invisible in Solarized dark).
const (
	bold   = "1"
	link   = "4"
	red    = "31"
	green  = "32"
	accent = "38;5;166" // 3 to 1 or better on white, black and both Solarized
	muted  = "38;5;244" // the same: for labels, never for a fact
)

func (o Out) paint(code, s string) string {
	if !o.Color || code == "" || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Sign stands at the start of a line, always beside a word that says the same.
type Sign int

// The signs: fine, broken, needs you, does not apply, at work, waits for you
// without a question.
const (
	OK Sign = iota
	Bad
	Warn
	Skip
	Busy
	Pause
)

func (o Out) sign(s Sign) string {
	type look struct{ utf8, ascii, code string }
	l := [...]look{OK: {"✓", "ok", green}, Bad: {"✗", "x", red}, Warn: {"!", "!", accent}, Skip: {"-", "-", muted}, Busy: {"●", "*", ""}, Pause: {"‖", "||", ""}}[s]
	if o.UTF8 {
		return o.paint(l.code, l.utf8)
	}
	return o.paint(l.code, pad(l.ascii, 2))
}

// signCells is the width of every sign: "ok" needs two.
func (o Out) signCells() int {
	if o.UTF8 {
		return 1
	}
	return 2
}

func (o Out) arrow() string {
	if o.UTF8 {
		return o.paint(accent, "→")
	}
	return o.paint(accent, "->")
}

// To is "from → to".
func (o Out) To(from, to string) string {
	if o.UTF8 {
		return from + " → " + to
	}
	return from + " -> " + to
}

// ascii is for the signs inside our own sentences; each takes one cell.
var ascii = strings.NewReplacer("·", "-", "“", "\"", "”", "\"", "’", "'")

func (o Out) put(s string) {
	if !o.UTF8 {
		s = ascii.Replace(s)
	}
	_, _ = io.WriteString(o.w, s)
}

// Gap is an empty line.
func (o Out) Gap() { o.put("\n") }

// Title is the small dog and the answer, then an empty line.
func (o Out) Title(s string) {
	side := "▐"
	face, end := "•▾•", "▌"
	if !o.UTF8 {
		side, face, end = "[", "o.o", "]"
	}
	o.put(o.paint(accent, side) + o.paint(bold, face) + o.paint(accent, end) + " " + o.block(clean(s), 6, 6, bold) + "\n\n")
}

// Say is a paragraph.
func (o Out) Say(s string) { o.put("  " + o.block(clean(s), 2, 2, "") + "\n") }

// Section is the label over a group.
func (o Out) Section(s string) { o.put("  " + o.paint(muted, clean(s)) + "\n") }

// Line is one sentence with a sign.
func (o Out) Line(sign Sign, s string) {
	at := 3 + o.signCells()
	o.put("  " + o.sign(sign) + " " + o.block(clean(s), at, at, "") + "\n")
}

// Next is a command to type. It is never broken, so it can be copied.
func (o Out) Next(command string) {
	o.put("  " + o.arrow() + " " + o.paint(bold, clean(command)) + "\n")
}

// Inset is a writer for whole lines another command prints, moved in to
// stand under this one's text. It is no terminal, so they stay plain.
func (o Out) Inset() io.Writer { return inset{o} }

type inset struct{ o Out }

func (i inset) Write(b []byte) (int, error) {
	for _, line := range strings.SplitAfter(string(b), "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			i.o.put(line)
			continue
		}
		at := 4 + len(line) - len(strings.TrimLeft(line, " "))
		if text = clean(text); at+Cells(text) > i.o.Width {
			label := "" // and its spaces: the text wraps beside it
			if j := strings.Index(text, "  "); j >= 0 && i.o.Width >= narrow {
				rest := strings.TrimLeft(text[j:], " ")
				label, text = text[:len(text)-len(rest)], rest
			}
			to := at + Cells(label)
			text = label + i.o.block(text, to, to, "")
		}
		i.o.put(strings.Repeat(" ", at) + text + "\n")
	}
	return len(b), nil
}

// Row is one thing with a sign, and for a problem its way out.
type Row struct {
	Sign Sign
	Name string
	Text string
	// More is a second text, always below the name.
	More string
	// Strong: a bold name, also for what is no problem.
	Strong bool
	// Fix is what to do, in words; Command is what to type. A row with
	// either, or with More, has an empty line after it.
	Fix     string
	Command string
}

// maxName bounds the first column; a longer name has its text below.
const maxName = 24

// Rows prints the rows with their texts in one column, or each text below
// its name in a narrow window. Problems have bold names; in a narrow window
// all have, for nothing else tells a name from its text there.
func (o Out) Rows(rows []Row) {
	col := 0
	for _, r := range rows {
		if n := Cells(clean(r.Name)); n <= maxName {
			col = max(col, n)
		}
	}
	at := 4 + o.signCells()
	col = max(col, o.Column-at-2)
	for i, r := range rows {
		name, code := clean(r.Name), ""
		if r.Strong || r.Sign == Bad || r.Sign == Warn || o.Width < narrow {
			code = bold
		}
		o.put("  " + o.sign(r.Sign) + "  ")
		text := clean(r.Text)
		switch {
		case text == "":
			o.put(o.block(name, at, at, code))
		case o.Width < narrow || Cells(name) > col:
			o.put(o.block(name, at, at, code) + "\n" + strings.Repeat(" ", at) + o.block(text, at, at, ""))
		default:
			o.put(o.paint(code, name) + strings.Repeat(" ", col-Cells(name)+2) + o.block(text, at+col+2, at+col+2, ""))
		}
		o.put("\n")
		if more := clean(r.More); more != "" {
			o.put(strings.Repeat(" ", at) + o.block(more, at, at, "") + "\n")
		}
		o.fix(r, at)
		if (r.More != "" || r.Fix != "" || r.Command != "") && i < len(rows)-1 {
			o.Gap()
		}
	}
}

// fix prints a row's way out: the words, then the command. Words without a
// command have the arrow, for they are then the thing to do.
func (o Out) fix(r Row, at int) {
	in := strings.Repeat(" ", at)
	fix, command := clean(r.Fix), clean(r.Command)
	switch {
	case command != "":
		if fix != "" && fix != command {
			first, n := utf8.DecodeRuneInString(fix)
			fix = string(unicode.ToUpper(first)) + fix[n:] // a sentence of its own
			o.put(in + o.block(fix, at, at, "") + "\n")
		}
		o.put(in + o.arrow() + " " + o.paint(bold, command) + "\n")
	case fix != "":
		to := at + 2
		if !o.UTF8 {
			to++ // "->"
		}
		o.put(in + o.arrow() + " " + o.block(fix, to, to, "") + "\n")
	}
}

// List prints names and what they stand for, the names in bold. In a narrow
// window every text goes below its name.
func (o Out) List(items [][2]string) { o.pairs(items, bold) }

// Pairs prints labels and their facts in one column. In a narrow window a
// fact that does not fit beside its label goes below it. One without a label
// belongs to the one above.
func (o Out) Pairs(kv [][2]string) { o.pairs(kv, muted) }

func (o Out) pairs(kv [][2]string, code string) {
	col := 0
	for _, p := range kv {
		col = max(col, Cells(clean(p[0])))
	}
	if o.Width >= narrow {
		col = max(col, o.Column-4)
	}
	for _, p := range kv {
		k, v := clean(p[0]), clean(p[1])
		at := 2 + col + 2
		o.put("  " + o.paint(code, k))
		if k != "" && o.Width < narrow && (code == bold || at+Cells(v) > o.Width) {
			at = 4
			o.put("\n    ")
		} else {
			o.put(strings.Repeat(" ", at-2-Cells(k)))
		}
		o.put(o.block(v, at, at, "") + "\n")
	}
}

// block wraps s at spaces: the first line starts at cell from, the others at
// cell at. A word longer than a line, such as a link, stays whole, so the
// terminal wraps it and it can still be copied. Addresses are underlined.
func (o Out) block(s string, from, at int, code string) string {
	limit := min(o.Width, maxText)
	var out, line strings.Builder
	x := from
	flush := func() {
		out.WriteString(o.paint(code, line.String()))
		line.Reset()
	}
	for i, word := range strings.Fields(s) {
		n := Cells(word)
		if i > 0 && x+1+n > limit {
			flush()
			out.WriteString("\n" + strings.Repeat(" ", at))
			x = at
		} else if i > 0 {
			line.WriteByte(' ')
			x++
		}
		x += n
		if u := strings.TrimRight(word, ".,;:)"); code == "" && isURL(u) {
			word = o.paint(link, u) + word[len(u):]
		}
		line.WriteString(word)
	}
	flush()
	return out.String()
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// Clean is a value from outside as a plain line may have it.
func Clean(s string) string { return clean(s) }

// clean is s on one line without what could move the cursor, colour or hide
// text: names and errors come from phones, providers and other programs.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsPrint(r):
			return r
		case unicode.IsSpace(r):
			return ' '
		}
		return -1
	}, s)
}

// Cells is s's width in terminal cells: two for an East Asian wide character,
// none for a mark that stands on the letter before it.
func Cells(s string) int {
	n := 0
	for _, r := range s {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n += 2
		default:
			if !unicode.Is(unicode.Mn, r) {
				n++
			}
		}
	}
	return n
}

func pad(s string, n int) string { return s + strings.Repeat(" ", max(0, n-Cells(s))) }
