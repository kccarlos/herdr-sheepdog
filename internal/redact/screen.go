package redact

import (
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Report is the redaction of a text that a person is about to show others
// (sheepdog doctor --report): every secret is masked and the home folder is ~.
func (r *Redactor) Report(s, home string) string {
	s = r.String(s)
	if len(home) > 1 {
		s = strings.ReplaceAll(s, home, "~")
	}
	return s
}

// Me is what names the person and the computer on a screen.
type Me struct {
	Home  string
	Names []string // the account, its owner, the computer
}

// Here is Me for this process; names are more names of the computer.
func Here(names ...string) Me {
	var me Me
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		me = Me{Home: home, Names: []string{filepath.Base(home)}}
	}
	if u, err := user.Current(); err == nil {
		me.Names = append(append(me.Names, u.Username, u.Name), strings.Fields(u.Name)...)
	}
	if h, err := os.Hostname(); err == nil {
		first, _, _ := strings.Cut(h, ".")
		me.Names = append(me.Names, h, first)
	}
	me.Names = append(me.Names, names...)
	return me
}

// screenShapes are what Screen masks beyond shapes, in the same form: group 1
// stays. A screen is shown to strangers and can cut a secret short, so they are
// broader than what a log needs.
var screenShapes = []*regexp.Regexp{
	// A link keeps its scheme and host: a secret can stand anywhere after them.
	regexp.MustCompile(`(?i)((?:^|[^0-9A-Za-z])[a-z][0-9a-z+.\-]*://[^\s/?#"'<>]*[/?#])[^\s"'<>│┃]+`),
	regexp.MustCompile(`(://)[^\s"'<>]*@`),
	// NAME_KEY=…, "token": "…", apiSecret: …
	regexp.MustCompile(`(?i)((?:^|[^0-9A-Za-z])(?:[0-9a-z_\-]*[_\-]|api|access|auth|client|private|secret|refresh|bearer)?(?:key|token|secret|password|passwd|passphrase|credentials?)(?:s|_\d+)?["']?\s*[=:]\s*)(?:"[^"\n]+"?|'[^'\n]+'?|[^\s"'&,;}]{4,})`),
	// --token …, --api-key=…
	regexp.MustCompile(`(?i)(--?[0-9a-z\-]*(?:key|token|secret|password|passwd|passphrase)[ =]+)(?:"[^"\n]+"?|'[^'\n]+'?|[^\s"']{4,})`),
	regexp.MustCompile(`(?i)(authorization["']?\s*[=:]\s*["']?)[^\s"']+(?:\s+[^\s"']+)?`),
	regexp.MustCompile(`((?:^|\s)(?:-u|--user)[ =]?["']?)[^\s"':]+:[^\s"']+`),
	// The start of a key is enough: the rest can be cut off.
	regexp.MustCompile(`()\b(?:[spr]k[_\-][0-9A-Za-z_\-]{6,}|gh[pousr]_[0-9A-Za-z]{4,}|github_pat_[0-9A-Za-z_]{4,}|glpat-[0-9A-Za-z_\-]{4,}|npm_[0-9A-Za-z]{6,}|hf_[0-9A-Za-z]{6,}|xox[a-z]-[0-9A-Za-z\-]{4,}|AIza[0-9A-Za-z_\-]{4,}|A[KS]IA[0-9A-Z]{4,}|eyJ[0-9A-Za-z_\-]{6,}(?:\.[0-9A-Za-z_\-]*)*)`),
	// E-mail addresses.
	regexp.MustCompile(`()[\p{L}\p{N}._%+\-]+@[\p{L}\p{N}\-]+(?:\.[\p{L}\p{N}\-]+)*\.\p{L}{2,}`),
}

// joinedRules are shapes and screenShapes for rows put together, where the end
// of one row stands against the start of the next: no word boundary there, and
// maybe no space, as a terminal does not say that a row ended in one.
var joinedRules = func() []*regexp.Regexp {
	loose := strings.NewReplacer(`\b`, "", `(?:^|[^0-9A-Za-z])`, "", `(?:^|\s)`, "", `\s+`, `\s*`, `[ =]+`, `[ =]*`)
	var out []*regexp.Regexp
	for _, sh := range shapes {
		out = append(out, regexp.MustCompile(loose.Replace(sh.re.String())))
	}
	for _, re := range screenShapes {
		out = append(out, regexp.MustCompile(loose.Replace(re.String())))
	}
	return out
}()

var (
	// reHome is a home folder, whoever's: another machine has another name.
	reHome = regexp.MustCompile(`(?:/Users|/home|\\Users)[/\\][^/\\\s"'<>:]+`)
	// reRun is a long run that may be a token of a kind with no rule (isToken).
	reRun      = regexp.MustCompile(`[0-9A-Za-z_+\-]{24,}`)
	rePEMBegin = regexp.MustCompile(`-----BEGIN [0-9A-Z ]*PRIVATE KEY(?: BLOCK)?-----`)
	rePEMEnd   = regexp.MustCompile(`-----END [0-9A-Z ]*PRIVATE KEY(?: BLOCK)?-----`)
	// reRowStart is what a row has before its text: a box's border, a diff's sign.
	reRowStart = regexp.MustCompile(`^[\s│┃║|▌▎]*(?:[+\-]\s+)?`)
	// reNewRow is a row that does not go on with the one above: an option, or
	// anything that no secret has in it.
	reNewRow = regexp.MustCompile(`^(?:\d{1,2}[.)]\s|[^\p{L}\p{N}_\-+/=.~%?&#@:*"'])`)
)

// isToken tells a random run from a name: capitals, small letters and digits,
// or 32 letters and digits in one piece.
func isToken(s string) bool {
	digit := strings.ContainsAny(s, "0123456789")
	upper, lower := strings.ToLower(s) != s, strings.ToUpper(s) != s
	return digit && (upper && lower || (upper || lower) && len(s) >= 32 && !strings.ContainsAny(s, "_+-"))
}

type span struct {
	from, to int
	with     string
}

// Screen is Report for a terminal's screen, and stricter: it also masks names
// (me), e-mail addresses, what follows the host of a link, and each part of a
// secret that the screen wraps over several rows. It returns the masked parts
// too: give them (known) with every text that was read from the same screen,
// where a part can stand without the rest.
func (r *Redactor) Screen(text string, me Me, known ...string) (string, []string) {
	text = strings.Map(func(c rune) rune {
		if c != '\n' && c != '\t' && (unicode.IsControl(c) || unicode.Is(unicode.Cf, c)) {
			return -1 // could stand inside a secret, unseen
		}
		return c
	}, text)
	spans := r.find(text, me, known, nil)
	rows, at := joinRows(text)
	for _, sp := range r.find(rows, me, known, at) {
		for i := sp.from; i < sp.to; {
			end := i + 1
			for end < sp.to && at[end] == at[end-1]+1 {
				end++
			}
			if rows[i] != '\n' {
				spans = append(spans, span{at[i], at[end-1] + 1, sp.with})
			}
			if sp.with != Mask {
				sp.with = ""
			}
			i = end
		}
	}
	slices.SortFunc(spans, func(a, b span) int {
		if a.from != b.from {
			return a.from - b.from
		}
		return b.to - a.to
	})
	var out strings.Builder
	var parts []string
	last := 0
	for i := 0; i < len(spans); {
		sp := spans[i]
		for i++; i < len(spans) && spans[i].from < sp.to; i++ {
			if spans[i].to > sp.to {
				sp.to, sp.with = spans[i].to, Mask
			}
		}
		out.WriteString(text[last:sp.from] + sp.with)
		last = sp.to
		if sp.with != Mask {
			continue
		}
		for _, row := range strings.Split(text[sp.from:sp.to], "\n") {
			if row = strings.TrimSpace(row); len(row) >= 4 {
				parts = append(parts, row)
			}
		}
	}
	return out.String() + text[last:], parts
}

// joinRows is text with every row that may go on in the next one put together
// with it, and for each byte its place in text.
func joinRows(text string) (string, []int) {
	var out strings.Builder
	var at []int
	from := 0
	open := false // the row above has text
	for _, row := range strings.SplitAfter(text, "\n") {
		a := len(reRowStart.FindString(row))
		b := max(a, len(strings.TrimRight(row, " \t\n│┃║|")))
		if open && (a == b || reNewRow.MatchString(row[a:])) {
			out.WriteByte('\n')
			at = append(at, from-1)
		}
		open = a < b
		for i := a; i < b; i++ {
			out.WriteByte(row[i])
			at = append(at, from+i)
		}
		from += len(row)
	}
	return out.String(), at
}

// find returns what to replace in s. With at, s is joinRows' and only what
// goes over the end of a row counts: the rest is found in the text itself.
func (r *Redactor) find(s string, me Me, known []string, at []int) []span {
	var out []span
	breaks := func(i int) bool { return at != nil && i > 0 && i < len(s) && at[i] != at[i-1]+1 }
	wraps := func(from, to int) bool { return at == nil || at[to-1]-at[from] != to-1-from }
	add := func(from, to int, with string) {
		if from < to && wraps(from, to) {
			out = append(out, span{from, to, with})
		}
	}
	all := func(v string, fold bool, with string) {
		in := s
		if fold {
			in, v = foldASCII(s), foldASCII(v)
		}
		for from := 0; ; {
			i := strings.Index(in[from:], v)
			if i < 0 {
				return
			}
			from += i
			end := from + len(v)
			before, _ := utf8.DecodeLastRuneInString(s[:from])
			after, _ := utf8.DecodeRuneInString(s[end:])
			if !fold || (breaks(from) || !isWord(before)) && (breaks(end) || !isWord(after)) {
				add(from, end, with)
			}
			from = end
		}
	}
	if r != nil {
		for _, v := range r.values {
			all(v, false, Mask)
		}
	}
	for _, v := range known {
		all(v, false, Mask)
	}
	for _, name := range me.Names {
		if name = strings.TrimSpace(name); len(name) > 1 {
			all(name, true, Mask)
		}
	}
	if len(me.Home) > 1 {
		all(me.Home, true, "~")
	}
	rules := joinedRules
	if at == nil {
		rules = nil
		for _, sh := range shapes {
			rules = append(rules, sh.re)
		}
		rules = append(rules, screenShapes...)
	}
	for _, re := range rules {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			// The label may stand on the row above its secret.
			if m[3] < m[1] && wraps(m[0], m[1]) {
				out = append(out, span{m[3], m[1], Mask})
			}
		}
	}
	for _, m := range reHome.FindAllStringIndex(s, -1) {
		if n := m[0] + len(me.Home); at != nil && strings.HasPrefix(s[m[0]:m[1]], me.Home) && breaks(n) {
			continue // the whole name ends the row: the next row is something else
		}
		add(m[0], m[1], "~")
	}
	for _, m := range reRun.FindAllStringIndex(s, -1) {
		if isToken(s[m[0]:m[1]]) {
			add(m[0], m[1], Mask)
		}
	}
	// A private key whose other end is off the screen goes to that edge.
	begins, ends := rePEMBegin.FindAllStringIndex(s, -1), rePEMEnd.FindAllStringIndex(s, -1)
	if len(ends) > 0 && (len(begins) == 0 || ends[0][0] < begins[0][0]) {
		add(0, ends[0][1], Mask)
	}
	for _, b := range begins {
		to := len(s)
		for _, e := range ends {
			if e[0] >= b[1] {
				to = e[1]
				break
			}
		}
		add(b[0], to, Mask)
	}
	return out
}

func isWord(c rune) bool { return c != utf8.RuneError && (unicode.IsLetter(c) || unicode.IsDigit(c)) }

// foldASCII lowers A to Z only, so that every byte keeps its place.
func foldASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
