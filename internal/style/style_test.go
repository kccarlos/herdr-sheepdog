package style

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A script's output must never hold an escape code, whatever colour settings
// its environment has.
func TestForIsPlainOffATerminal(t *testing.T) {
	for k, v := range map[string]string{"FORCE_COLOR": "1", "CLICOLOR_FORCE": "1", "COLORTERM": "truecolor", "TERM": "xterm-256color", "LANG": "en_US.UTF-8"} {
		t.Setenv(k, v)
	}
	for _, k := range plainVars {
		t.Setenv(k, "")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = r.Close(), w.Close() }()
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	if o := For(&bytes.Buffer{}); o != (Out{}) {
		t.Errorf("a buffer: %+v", o)
	}
	for name, f := range map[string]*os.File{"a pipe": w, "a file": file, "/dev/null": null} {
		if o := For(f); o != (Out{}) {
			t.Errorf("%s: %+v", name, o)
		}
	}
}

// Who gets the styled form at a terminal, and which signs and codes.
func TestDecide(t *testing.T) {
	full := Out{Styled: true, Color: true, UTF8: true}
	for _, tc := range []struct {
		env  string // added to a person's terminal; "X=" unsets
		want Out
	}{
		{"", full},
		{"SHEEPDOG_PLAIN=1", Out{}},
		{"SHEEPDOG_RUN_TOKEN=x", Out{}},
		{"CI=true", Out{}},
		{"AI_AGENT=some-agent", Out{}},
		{"CLAUDECODE=1", Out{}},
		{"CODEX_CI=1", Out{}},
		{"TERM=", Out{}},
		{"TERM=dumb", Out{}},
		{"NO_COLOR=1", Out{Styled: true, UTF8: true}},
		{"TERM=xterm", Out{Styled: true, UTF8: true}},
		{"TERM=xterm COLORTERM=truecolor", full},
		{"LANG=C", Out{Styled: true, Color: true}},
		{"LANG=", Out{Styled: true, Color: true}},
		{"LC_ALL=C", Out{Styled: true, Color: true}},
		{"LANG=C LC_CTYPE=C.utf8", full},
		{"TERM=linux COLORTERM=1", Out{Styled: true, Color: true}},
	} {
		env := map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8"}
		for _, kv := range strings.Fields(tc.env) {
			k, v, _ := strings.Cut(kv, "=")
			env[k] = v
		}
		if got := decide(func(k string) string { return env[k] }); got != tc.want {
			t.Errorf("%q: %+v, want %+v", tc.env, got, tc.want)
		}
	}
}

// A phone, a project or a provider's error must not write on the screen: its
// words stay in their row, and the only codes are this package's.
func TestValuesCannotMoveTheCursor(t *testing.T) {
	const evil = "a\x1b[2J\x1b]0;x\x07b\nc\u202ed\r"
	var b bytes.Buffer
	o := On(&b, 80, false, true)
	o.Rows([]Row{{Sign: Warn, Name: evil, Text: evil, Fix: evil + "x", Command: evil}})
	if got := b.String(); strings.ContainsAny(got, "\x1b\x07\r\u202e") || strings.Count(got, "\n") != 3 {
		t.Errorf("rows: %q", got)
	}
	b.Reset()
	o.Title(evil)
	o.Say(evil)
	o.Line(OK, evil)
	o.Next(evil)
	o.Section(evil)
	o.Pairs([][2]string{{evil, evil}})
	if got := b.String(); strings.ContainsAny(got, "\x1b\x07\r\u202e") || strings.Count(got, "\n") != 7 {
		t.Errorf("the rest: %q", got)
	}
}

var codes = regexp.MustCompile("\x1b\\[[0-9;]*m")

// The second column starts at one cell for a Chinese name, which takes two
// cells a letter, and a Latin one; nothing is cut, and no line is too wide.
func TestRowsLineUp(t *testing.T) {
	rows := []Row{{Name: "家庭相册整理", Text: "@ two of the threads work and one has come back with a result to look at"}, {Name: "links", Text: "@ checked"}}
	// 80: the sign, six letters of two cells, two spaces. 44: below the name.
	for width, want := range map[int]int{80: 5 + 12 + 2, 44: 5} {
		var b bytes.Buffer
		On(&b, width, true, true).Rows(rows)
		out := codes.ReplaceAllString(b.String(), "")
		var at []int
		for _, l := range strings.Split(out, "\n") {
			if Cells(l) > width {
				t.Errorf("%d: a line of %d cells: %q", width, Cells(l), l)
			}
			if before, _, ok := strings.Cut(l, "@"); ok {
				at = append(at, Cells(before))
			}
		}
		if len(at) != 2 || at[0] != want || at[1] != want {
			t.Errorf("%d: the texts start at %v, want %d:\n%s", width, at, want, out)
		}
		for _, r := range rows {
			if flat := strings.Join(strings.Fields(out), " "); !strings.Contains(flat, r.Name) || !strings.Contains(flat, r.Text) {
				t.Errorf("%d: %q or its text is cut:\n%s", width, r.Name, out)
			}
		}
	}
}

// The dog greets people: a broken picture is worse than none. Where it is
// drawn, no line is wider than the window.
func TestDogOnlyWhereItCanBeDrawn(t *testing.T) {
	const words = "Manage your Herdr agent swarm by voice."
	for _, tc := range []struct {
		name string
		o    func(*bytes.Buffer) Out
	}{
		{"43 columns", func(b *bytes.Buffer) Out { return On(b, 43, true, true) }},
		{"no colour", func(b *bytes.Buffer) Out { return On(b, 80, false, true) }},
		{"no UTF-8", func(b *bytes.Buffer) Out { return On(b, 80, true, false) }},
		{"plain", func(*bytes.Buffer) Out { return Out{} }},
	} {
		var b bytes.Buffer
		if tc.o(&b).Dog("sheepdog v1.2.3", words, "sheepdog status", "sheepdog help") || b.Len() > 0 {
			t.Errorf("%s: drew\n%s", tc.name, b.String())
		}
	}
	for _, width := range []int{44, 80} {
		var b bytes.Buffer
		if !On(&b, width, true, true).Dog("sheepdog v1.2.3", words, "sheepdog status", "sheepdog help") {
			t.Errorf("%d: no dog", width)
		}
		var said []string
		lines := strings.Split(strings.TrimRight(codes.ReplaceAllString(b.String(), ""), "\n"), "\n")
		for _, l := range lines {
			if Cells(l) > width {
				t.Errorf("%d: a line of %d cells", width, Cells(l))
			}
			said = append(said, strings.Fields(strings.Map(func(r rune) rune {
				if r == '▀' || r == '▄' {
					return ' '
				}
				return r
			}, l))...)
		}
		if got := strings.Join(said, " "); len(lines) != 8 || got != "sheepdog v1.2.3 "+words+" → sheepdog status → sheepdog help" {
			t.Errorf("%d: %d lines, beside the dog %q", width, len(lines), got)
		}
	}
}

// What a restart prints inside an update keeps its columns, also where a
// line is too long for the window.
func TestInsetKeepsTheColumns(t *testing.T) {
	var b bytes.Buffer
	w := On(&b, 60, false, true).Inset()
	if _, err := w.Write([]byte("stopped (pid 1)\n  setup       no voice key yet, so the voice is off: run sheepdog setup\n")); err != nil {
		t.Fatal(err)
	}
	want := "    stopped (pid 1)\n      setup       no voice key yet, so the voice is off: run\n                  sheepdog setup\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
