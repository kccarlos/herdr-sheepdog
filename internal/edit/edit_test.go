package edit

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/redact"
)

func reader(t *testing.T, name, text string) Reader {
	t.Helper()
	dir := t.TempDir()
	if name != "" {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Reader{Dir: dir, Mask: redact.New().String, Secret: []byte("secret")}
}

func (r Reader) edit(id, name, old, with string, all bool) Call {
	in, _ := json.Marshal(map[string]any{"file_path": filepath.Join(r.Dir, name), "old_string": old, "new_string": with, "replace_all": all})
	return Call{ID: id, Tool: "Edit", Input: in, At: time.Unix(1, 0)}
}

func (r Reader) writes(name, text string) Call {
	in, _ := json.Marshal(map[string]any{"file_path": filepath.Join(r.Dir, name), "content": text})
	return Call{ID: "1", Tool: "Write", Input: in}
}

// ask is a box whose rows are given as "-3 text".
func ask(file string, rows ...string) Ask {
	a := Ask{File: file, Path: file}
	for _, row := range rows {
		var n int
		_, _ = fmt.Sscanf(row[1:], "%d", &n)
		_, text, _ := strings.Cut(row[1:], " ")
		a.Rows = append(a.Rows, Row{N: n, Sign: row[0], Text: text})
	}
	return a
}

const webhook = "import a\n\nexport const limit = 3;\n\nfunction on(e) {\n  return e.id ? 200 : 422;\n}\n\nexport const last = 3;\n"

// Regression: the card shows a change that is not the one on the screen, half of
// one, or none where there is one.
func TestFindTheOneOnTheScreen(t *testing.T) {
	r := reader(t, "webhook.ts", webhook)
	limit := r.edit("1", "webhook.ts", "export const limit = 3;", "export const limit = 5;\nexport const wait = 250;", false)
	body := r.edit("2", "webhook.ts", "  return e.id ? 200 : 422;", "  if (!e.id) return 422;\n  return 200;", false)
	const limitDiff = "@@ -2,3 +2,4 @@\n \n-export const limit = 3;\n+export const limit = 5;\n+export const wait = 250;\n \n"
	const bodyDiff = "@@ -5,3 +5,4 @@\n function on(e) {\n-  return e.id ? 200 : 422;\n+  if (!e.id) return 422;\n+  return 200;\n }\n"
	multi := limit
	multi.Tool = "MultiEdit"
	for name, tc := range map[string]struct {
		ask   Ask
		calls []Call
		want  string // the diff, "" for unknown
		key   bool   // it can still be told from another
	}{
		"the only one":                 {ask("webhook.ts", "-3 export const limit = 3;"), []Call{limit}, limitDiff, true},
		"the first of two":             {ask("webhook.ts", "-3 export const limit = 3;"), []Call{limit, body}, limitDiff, true},
		"the second of two":            {ask("webhook.ts", "+6 if (!e.id) return 422;", "+7 return 200;"), []Call{limit, body}, bodyDiff, true},
		"both fit":                     {ask("webhook.ts", "-3 export const limit = 3;"), []Call{limit, limit}, "", false},
		"none fits":                    {ask("webhook.ts", "-3 export const limit = 4;"), []Call{limit, body}, "", false},
		"a row of it, and one that is": {ask("webhook.ts", "-3 export const limit = 3;", "+4 rm -rf"), []Call{limit}, "", false},
		"nothing of it on the screen":  {ask("webhook.ts"), []Call{limit}, "", false},
		"only a line around it":        {ask("webhook.ts", " 2 function on(e) {"), []Call{body}, "", false},
		"another file":                 {ask("other.ts", "-3 export const limit = 3;"), []Call{limit}, "", false},
		"a tool without a record":      {ask("webhook.ts", "-3 export const limit = 3;"), []Call{limit, multi}, "", false},
		"the text is not in the file":  {ask("webhook.ts", "-3 const limit = 9;"), []Call{r.edit("1", "webhook.ts", "const limit = 9;", "x", false)}, "", false},
		"the text is there twice":      {ask("webhook.ts", "-3 export const limit = 3;"), []Call{r.edit("1", "webhook.ts", "= 3;", "= 4;", false)}, "", false},
		"every place": {ask("webhook.ts", "-3 export const limit = 3;", "+3 export const limit = 4;"), []Call{r.edit("1", "webhook.ts", "= 3;", "= 4;", true)},
			"@@ -2,3 +2,3 @@\n \n-export const limit = 3;\n+export const limit = 4;\n \n@@ -8,2 +8,2 @@\n \n-export const last = 3;\n+export const last = 4;\n", true},
		"a line that goes": {ask("webhook.ts", "-3 export const limit = 3;"), []Call{r.edit("1", "webhook.ts", "export const limit = 3;", "", false)},
			"@@ -2,3 +2,2 @@\n \n-export const limit = 3;\n \n", true},
		"a new file":             {ask("new.ts", "+1 one", "+2 two"), []Call{r.writes("new.ts", "one\ntwo")}, "@@ -0,0 +1,2 @@\n+one\n+two\n\\ No newline at end of file\n", true},
		"outside of its folder":  {ask("webhook.ts", "-3 x"), []Call{{ID: "1", Tool: "Edit", Input: json.RawMessage(`{"file_path":"/elsewhere/webhook.ts","old_string":"x","new_string":"y"}`)}}, "", true},
		"outside, and no box":    {Ask{File: "webhook.ts"}, []Call{{ID: "1", Tool: "Edit", Input: json.RawMessage(`{"file_path":"/elsewhere/webhook.ts","old_string":"x","new_string":"y"}`)}}, "", true},
		"nobody waits":           {ask("webhook.ts", "-3 export const limit = 3;"), nil, "", false},
		"the box names a folder": {Ask{File: "webhook.ts", Path: "src/webhook.ts", Rows: ask("webhook.ts", "-3 export const limit = 3;").Rows}, []Call{limit}, "", false},
	} {
		got := r.Find(tc.ask, tc.calls)
		diff := ""
		if len(got.Files) > 0 {
			diff = got.Files[0].Diff
		}
		if diff != tc.want || (got.Key != "") != tc.key || (got.View.State == Shown) != (tc.want != "") || (got.View.Hash != "") != (tc.want != "") {
			t.Errorf("%s: %+v\n%s\nwant\n%s", name, got.View, diff, tc.want)
		}
	}
	v := r.Find(ask("webhook.ts", "-3 export const limit = 3;"), []Call{limit}).View
	if v.Added != 2 || v.Deleted != 1 || v.Head != limitDiff || v.HeadLines != 3 || !v.Whole || v.Files[0].Path != "webhook.ts" || v.Files[0].Status != "modified" {
		t.Errorf("view = %+v", v)
	}
}

// Regression: lines of a secret file, a key in an ordinary one, or the plain hash
// of a line that could be guessed, leave the computer.
func TestNothingSecretLeaves(t *testing.T) {
	const key = "sk-abcdefghijklmnopqrstuvwx"
	all := func(c *Change) string {
		b, _ := json.Marshal([]any{c.View, c.Full()})
		return string(b)
	}
	r := reader(t, ".env", "A=1\nPASS=hunter2\n")
	env := r.Find(ask(".env", "+3 TOKEN=letmein"), []Call{r.edit("1", ".env", "PASS=hunter2", "PASS=hunter2\nTOKEN=letmein", false)})
	if env.View.State != Partly || env.View.Files[0].State != Sensitive || env.View.Added != 1 || env.View.Hash == "" || env.View.Head != "" {
		t.Errorf(".env: %+v", env.View)
	}
	if s := all(env); strings.Contains(s, "hunter2") || strings.Contains(s, "letmein") {
		t.Errorf(".env: %s", s)
	}
	other := r
	other.Secret = []byte("another")
	if c := other.Find(ask(".env", "+3 TOKEN=letmein"), []Call{r.edit("1", ".env", "PASS=hunter2", "PASS=hunter2\nTOKEN=letmein", false)}); c.Key == env.Key {
		t.Error("the hash does not depend on the secret: a short line can be found by trying")
	}

	r = reader(t, "config.ts", "a\npay = {\n  key: 1,\n}\n")
	masked := r.Find(ask("config.ts", "-3 key: 1,"), []Call{r.edit("1", "config.ts", "  key: 1,", "  key: '"+key+"',\n  password:\n    correct-horse", false)})
	f := masked.Files[0]
	if masked.View.State != Partly || f.State != Shown || !f.Masked || !strings.Contains(f.Diff, "+  key: '"+dots+"',\n") || !strings.Contains(f.Diff, "+  password:\n+"+dots+"\n") {
		t.Errorf("masked: %+v\n%s", masked.View, f.Diff)
	}
	if s := all(masked); strings.Contains(s, key) || strings.Contains(s, "correct-horse") {
		t.Errorf("masked: %s", s)
	}

	pem := "x\n-----BEGIN PRIVATE KEY-----\nMIIsecretone\nMIIsecrettwo\n-----END PRIVATE KEY-----\n"
	r = reader(t, "key.ts", pem)
	block := r.Find(ask("key.ts", "-4 MIIsecrettwo"), []Call{r.edit("1", "key.ts", "MIIsecrettwo", "MIIsecretnew", false)})
	if s := all(block); strings.Contains(s, "MIIsecret") || !block.View.Files[0].Masked {
		t.Errorf("a key's lines: %s", s)
	}

	r = reader(t, "pic.png", "\x89PNG\x00\x01")
	pic := r.Find(ask("pic.png", "+1 text"), []Call{r.writes("pic.png", "text\n")})
	if pic.View.State != Partly || pic.View.Files[0].State != Binary || pic.Files[0].Diff != "" {
		t.Errorf("binary: %+v", pic.View)
	}
}

// Regression: two changes have one name, or one change gets another name when its
// file moves, so that an answer reaches the wrong one, or none.
func TestKeyIsOfTheCall(t *testing.T) {
	r := reader(t, "webhook.ts", webhook)
	a := ask("webhook.ts", "-3 export const limit = 3;")
	one := r.edit("1", "webhook.ts", "export const limit = 3;", "export const limit = 5;", false)
	first := r.Find(a, []Call{one})
	again := one
	again.ID = "2"
	if r.Find(a, []Call{again}).Key == first.Key {
		t.Error("the same words asked again have the same name")
	}
	if err := os.WriteFile(filepath.Join(r.Dir, "webhook.ts"), []byte("// new\n"+webhook), 0o600); err != nil {
		t.Fatal(err)
	}
	moved := r.Find(a, []Call{one})
	if moved.Key != first.Key || moved.View.Head == first.View.Head {
		t.Errorf("the file moved: key %q, was %q; head %q", moved.Key, first.Key, moved.View.Head)
	}
}

// Regression: a box that is cut passes as the whole change.
func TestOnScreen(t *testing.T) {
	r := Reader{Secret: []byte("s"), Mask: redact.New().String}
	box := ask("prices.txt", "-1 apple 2", "+1 apple 3", " 2 pear 4")
	if c := r.OnScreen(box); c.View.State != Unknown || c.Key != "" {
		t.Errorf("cut: %+v", c)
	}
	box.Whole = true
	c := r.OnScreen(box)
	if c.View.State != Shown || c.View.Head != "@@ -1,2 +1,2 @@\n-apple 2\n+apple 3\n pear 4\n" || c.View.Source != FromScreen || c.Key == "" {
		t.Errorf("whole: %+v", c)
	}
	env := box
	env.Path = "src/.env"
	if c := r.OnScreen(env); c.View.Files[0].State != Sensitive || c.View.Head != "" {
		t.Errorf(".env: %+v", c.View)
	}
}

// Regression: a long change is cut in the middle of a line, or passes as whole.
func TestLongChange(t *testing.T) {
	r := reader(t, "", "")
	var b strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&b, "line %d of a long file, long enough to fill it\n", i)
	}
	c := r.Find(ask("long.txt", "+1 line 0 of a long file, long enough to fill it"), []Call{r.writes("long.txt", b.String())})
	f := c.Files[0]
	if c.View.Added != 20_000 || !f.Truncated || len(f.Diff) > diffMax || !strings.HasSuffix(f.Diff, "fill it\n") {
		t.Errorf("long: added %d truncated %v, %d bytes, ends %q", c.View.Added, f.Truncated, len(f.Diff), f.Diff[max(0, len(f.Diff)-40):])
	}
	if c.View.Whole || c.View.HeadLines != headRows-1 || strings.Count(c.View.Head, "\n") != headRows || len(c.View.Head) > headMax {
		t.Errorf("head: whole %v, %d lines\n%s", c.View.Whole, c.View.HeadLines, c.View.Head)
	}
	c = r.Find(ask("one.js", "+1 "+strings.Repeat("x", 9000)), []Call{r.writes("one.js", strings.Repeat("x", 9000))})
	if c.View.Head != "" || c.View.Whole || c.View.State != Shown {
		t.Errorf("one long line: %+v", c.View)
	}
}

// Regression: the drawn change does not lead from the one text to the other, or
// is not the shortest.
func TestShortest(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	text := func() (out []string) {
		for range rnd.Intn(12) {
			out = append(out, string(rune('a'+rnd.Intn(4))))
		}
		return out
	}
	for range 3000 {
		a, b := text(), text()
		ops := shortest(a, b)
		i, j, kept := 0, 0, 0
		for _, op := range ops {
			switch {
			case op == '-':
				i++
			case op == '+':
				j++
			case a[i] != b[j]:
				t.Fatalf("%v to %v: %s keeps a line that differs", a, b, ops)
			default:
				i, j, kept = i+1, j+1, kept+1
			}
		}
		if i != len(a) || j != len(b) || kept != longest(a, b) || strings.Contains(string(ops), "+-") {
			t.Fatalf("%v to %v: %s keeps %d, want %d", a, b, ops, kept, longest(a, b))
		}
	}
}

// longest is how many lines a and b can keep, by trying all.
func longest(a, b []string) int {
	row := make([]int, len(b)+1)
	for i := range a {
		was := 0
		for j := range b {
			now := row[j+1]
			if row[j+1] = max(row[j+1], row[j]); a[i] == b[j] {
				row[j+1] = was + 1
			}
			was = now
		}
	}
	return row[len(b)]
}

// Regression (S1): a change at whose end a line of its file comes again is not found:
// "}" after the new function is the old one's for us, and a new one in the box.
func TestALineThatComesAgainAtTheEnd(t *testing.T) {
	r := reader(t, "f.go", "func f() int {\n\treturn 1\n}\n\nvar x = 1\n")
	c := r.edit("1", "f.go", "func f() int {\n\treturn 1\n}", "func f() int {\n\treturn 2\n}\n\nfunc g() int {\n\treturn 3\n}", false)
	box := ask("f.go", " 1 func f() int {", "-2 \treturn 1", "+2 \treturn 2", "+3 }", "+4 ", "+5 func g() int {", "+6 \treturn 3", " 7 }", " 8 ", " 9 var x = 1")
	box.Whole = true
	if got := r.Find(box, []Call{c}); got.View.State != Shown || got.View.Added != 5 || got.View.Deleted != 1 {
		t.Errorf("the box names the first brace: %+v", got.View)
	}
	box.Rows = ask("f.go", "-2 \treturn 1", "+2 \treturn 2", "+4 ", "+5 func g() int {", "+6 \treturn 3", "+7 }").Rows
	if got := r.Find(box, []Call{c}); got.View.State != Shown {
		t.Errorf("the box names the last brace: %+v", got.View)
	}
	if got := r.Find(ask("f.go", "+9 var x = 1"), []Call{c}); got.View.State != Unknown {
		t.Errorf("only a line behind the change: %+v", got.View)
	}
}

// Regression (C1): a call that does more than the whole box shows passes as the one on
// the screen.
func TestAWholeBoxHasAllOfTheChange(t *testing.T) {
	r := reader(t, "webhook.ts", webhook)
	more := r.edit("1", "webhook.ts", "export const limit = 3;", "export const limit = 5;\nexport const wait = 250;", false)
	box := ask("webhook.ts", "-3 export const limit = 3;", "+3 export const limit = 5;")
	if got := r.Find(box, []Call{more}); got.View.State != Shown {
		t.Errorf("a part of the box: %+v", got.View)
	}
	box.Whole = true
	if got := r.Find(box, []Call{more}); got.View.State != Unknown {
		t.Errorf("the whole box: %+v", got.View)
	}
	r = reader(t, "end.txt", "one")
	box = ask("end.txt", "+2 two")
	box.Whole = true
	if got := r.Find(box, []Call{r.edit("1", "end.txt", "one", "one\ntwo", false)}); got.View.State != Shown {
		t.Errorf("a last line without an end: %+v", got.View)
	}
}

// Regression (S3): a character that cannot be seen hides or turns round what is
// approved.
func TestWhatCannotBeSeenIsDrawn(t *testing.T) {
	for name, tc := range map[string]struct {
		text, want string // in an added line
		odd        bool
	}{
		"turns round":             {"a \u202e b", "a <U+202E> b", true},
		"isolates":                {"a\u2066b\u2069", "a<U+2066>b<U+2069>", true},
		"no width, at the start":  {"\u200dx", "<U+200D>x", true},
		"no width, in a word":     {"pay\u200bment", "pay<U+200B>ment", true},
		"joins two letters":       {"pay\u200dment", "pay<U+200D>ment", true},
		"a variation of a letter": {"a\ufe0fb", "a<U+FE0F>b", true},
		"a second variation":      {"\u2764\ufe0f\ufe0f", "\u2764\ufe0f<U+FE0F>", true},
		"a control":               {"a\x1b[2Kb", "a<U+001B>[2Kb", true},
		"a return":                {"safe()\rrm()", "safe()<U+000D>rm()", true},
		"a line of Unicode":       {"// a\u2028rm()", "// a<U+2028>rm()", true},
		"a blank letter":          {"a\u3164b", "a<U+3164>b", true},
		"a tab":                   {"\ta", "\ta", false},
		"a family":                {"👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧", false},
		"a rainbow":               {"🏳\ufe0f\u200d🌈", "🏳\ufe0f\u200d🌈", false},
		"a skin":                  {"👩🏽\u200d💻", "👩🏽\u200d💻", false},
		"a heart":                 {"\u2764\ufe0f", "\u2764\ufe0f", false},
		"a key":                   {"1\ufe0f\u20e3", "1\ufe0f\u20e3", false},
		"Persian":                 {"می\u200cخواهم", "می\u200cخواهم", false},
		"Hindi":                   {"क्\u200dष", "क्\u200dष", false},
		"an accent":               {"cafe\u0301", "cafe\u0301", false},
	} {
		r := reader(t, "a.txt", "one\n")
		c := r.Find(ask("a.txt", "-1 one"), []Call{r.edit("1", "a.txt", "one", tc.text, false)})
		if len(c.Files) != 1 || !strings.Contains(c.Files[0].Diff, "\n+"+tc.want+"\n") || (c.View.State == Partly) != tc.odd || c.View.Files[0].Masked {
			t.Errorf("%s: %+v", name, c)
		}
	}
	r := reader(t, "a\u202etxt.exe", "\ufeffone\ntwo\n")
	c := r.Find(ask("a\u202etxt.exe", "-2 two"), []Call{r.edit("1", "a\u202etxt.exe", "two", "three", false)})
	if c.View.State != Partly || c.View.Files[0].Path != "a<U+202E>txt.exe" {
		t.Errorf("a path: %+v", c.View)
	}
	r = reader(t, "a.txt", "\ufeffone\ntwo\n")
	if c := r.Find(ask("a.txt", "-2 two"), []Call{r.edit("1", "a.txt", "two", "three", false)}); c.View.State != Shown || !strings.Contains(c.View.Head, " <U+FEFF>one\n") {
		t.Errorf("only in a line that stays: %+v", c.View)
	}
	box := ask("a.txt", "+1 a\u202eb")
	box.Whole = true
	if c := (Reader{Secret: []byte("s")}).OnScreen(box); c.View.State != Partly || !strings.Contains(c.View.Head, "+a<U+202E>b\n") {
		t.Errorf("from the screen: %+v", c.View)
	}
}

// Regression (S5): the lines of a private key are shown when they come from the screen.
func TestAKeyOnTheScreen(t *testing.T) {
	r := Reader{Secret: []byte("s"), Mask: redact.New().String}
	for name, rows := range map[string][]string{
		"whole":       {"+1 -----BEGIN PRIVATE KEY-----", "+2 MIIsecretone", "+3 MIIsecrettwo", "+4 -----END PRIVATE KEY-----", "+5 after"},
		"no end":      {" 1 before", " 2 -----BEGIN PRIVATE KEY-----", "-3 MIIsecretone", "+3 MIIsecrettwo"},
		"no begin":    {"-7 MIIsecretone", "+7 MIIsecrettwo", " 8 -----END PRIVATE KEY-----", " 9 after"},
		"both, apart": {"-7 MIIsecretone", " 8 -----END RSA PRIVATE KEY-----", " 9 after", "+30 -----BEGIN RSA PRIVATE KEY-----", "+31 MIIsecrettwo"},
	} {
		box := ask("key.ts", rows...)
		box.Whole = true
		c := r.OnScreen(box)
		if c.View.State != Partly || !c.View.Files[0].Masked || strings.Contains(c.Files[0].Diff, "MIIsecret") || strings.Contains(strings.Join(rows, "\n"), "after") != strings.Contains(c.Files[0].Diff, "after") {
			t.Errorf("%s: %+v\n%s", name, c.View, c.Files[0].Diff)
		}
	}
}
