package redact

import (
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

// label is a word that says that a secret follows, inside whatever name.
const label = `(?:pass|pwd|secret|token|key|auth|cookie|credential|session|jwt|密码|密碼|口令|密钥|密鑰|令牌|凭证|凭据|憑證)`

// labelWords are the words of label, to look for them fast.
var labelWords = strings.Split(strings.Trim(label, "(?:)"), "|")

// maxName is how much to read around a label, in bytes. Without an end, a text
// full of labels would be read from each of them to its end.
const maxName = 200

var (
	// reLabel is what stands between a name with label in it and its value:
	// NAME_KEY=…, "dbPassword": "…", token => …, <add key="ApiKey" value="…, 密码：…
	reLabel = regexp.MustCompile(`(?i)^[\\"'` + "`" + `\])]*[ \t]*(?:,?[ \t]*["']?value["']?[ \t]*)?(?:->|[:=：＝][:=>]*)[ \t]*`)
	// reTag is <password> up to its value.
	reTag = regexp.MustCompile(`(?i)<[\p{L}\p{N}_.:\-]*` + label + `[^<>\n]*>[ \t]*`)
)

// screenShapes are what Screen masks beyond shapes and labels, in the same
// form as shapes: group 1 stays. A screen is shown to strangers and can cut a
// secret short, so they are broader than what a log needs.
// The word is one that s must have, in small letters, to be worth a search.
var screenShapes = []struct {
	word string
	re   *regexp.Regexp
}{
	// A link keeps its scheme and host: a secret can stand anywhere after them.
	{"://", regexp.MustCompile(`(?i)((?:^|[^0-9A-Za-z])[a-z][0-9a-z+.\-]*://[^\s/?#"'<>]*[/?#])[^\s"'<>│┃]+`)},
	{"?", regexp.MustCompile(`(\?)[\p{L}\p{N}_.%\-\[\]]+=[^\s"'<>│┃]+`)},
	{"://", regexp.MustCompile(`(://)[^\s"'<>]*@`)},
	// Secrets that no label stands before: Basic …, curl -u and -b, netrc, docker login -p ….
	{"basic", regexp.MustCompile(`(?i)(\bbasic\s+)[0-9A-Za-z+/]*[0-9+/=][0-9A-Za-z+/=]*`)},
	{"-u", regexp.MustCompile(`((?:^|\s)(?:-u|--(?:proxy-)?user)[ =]?["']?)[^\s"':]+:[^\s"']+`)},
	{"-b", regexp.MustCompile(`((?:^|\s)-b[ =]?)(?:"[^"\n]*"?|'[^'\n]*'?|[^\s"'=]+=[^\s│┃]+)`)},
	{"password", regexp.MustCompile(`(?i)(\blogin\s+\S+\s+password\s+)[^\s│┃]+`)},
	{"-p", regexp.MustCompile(`(?i)(\b(?:mysql[a-z]*|login|sshpass)\s+(?:[^\n]*?(?:^|\s))?-p[ =]?)(?:"[^"\n]*"?|'[^'\n]*'?|[^\s"'│┃]+)`)},
	// The start of a key is enough: the rest can be cut off.
	{"k-", regexp.MustCompile(`()\b[spr]k-[0-9A-Za-z_\-]{6,}`)},
	{"k_", regexp.MustCompile(`()\b[spr]k_[0-9A-Za-z_\-]{6,}`)},
	{"gh", regexp.MustCompile(`()\bgh[pousr]_[0-9A-Za-z]{4,}`)},
	{"github_pat_", regexp.MustCompile(`()\bgithub_pat_[0-9A-Za-z_]{4,}`)},
	{"glpat-", regexp.MustCompile(`()\bglpat-[0-9A-Za-z_\-]{4,}`)},
	{"npm_", regexp.MustCompile(`()\bnpm_[0-9A-Za-z]{6,}`)},
	{"hf_", regexp.MustCompile(`()\bhf_[0-9A-Za-z]{6,}`)},
	{"xox", regexp.MustCompile(`()\bxox[a-z]-[0-9A-Za-z\-]{4,}`)},
	{"aiza", regexp.MustCompile(`()\bAIza[0-9A-Za-z_\-]{4,}`)},
	{"kia", regexp.MustCompile(`()\bAKIA[0-9A-Z]{4,}`)},
	{"sia", regexp.MustCompile(`()\bASIA[0-9A-Z]{4,}`)},
	{"eyj", regexp.MustCompile(`()\beyJ[0-9A-Za-z_\-]{6,}(?:\.[0-9A-Za-z_\-]*)*`)},
	// name@host: an e-mail address, a login, a repository. Not package@1.2.3.
	{"@", regexp.MustCompile(`()[\p{L}\p{N}._%+\-]+@(?:\p{L}[\p{L}\p{N}.\-]*|\d+(?:\.\d+){3})(?::[^\s"'<>│┃]+)?`)},
}

// screenRules are shapes and screenShapes.
var screenRules = func() []shapeRule {
	out := slices.Clone(shapes)
	for i, sh := range out {
		if sh.re.MatchString("password=wobblyfence") {
			// reLabel does nearly all of this. The rest is mostly a value below an
			// empty row, or one with a box's line or an arrow against it.
			rest := regexp.MustCompile(`[=:]\s*\n|\n\s*[=:]|[=:]\S*[│┃║↑↓←→]`)
			out[i].mayMatch = func(s, lower string) bool { return sh.mayMatch(s, lower) && rest.MatchString(s) }
		}
	}
	for _, sh := range screenShapes {
		out = append(out, shapeRule{sh.re, func(_, lower string) bool { return strings.Contains(lower, sh.word) }})
	}
	return out
}()

// joinedRules are screenRules for rows put together, where the end
// of one row stands against the start of the next: no word boundary there, and
// maybe no space, as a terminal does not say that a row ended in one.
var joinedRules = func() []shapeRule {
	loose := strings.NewReplacer(`\b`, "", `(?:^|[^0-9A-Za-z])`, "", `(?:^|\s)`, "", `\s+`, `\s*`)
	out := slices.Clone(screenRules)
	for i := range out {
		out[i].re = regexp.MustCompile(loose.Replace(out[i].re.String()))
	}
	return out
}()

var (
	// reHome is a home folder, whoever's: another machine has another name.
	reHome = regexp.MustCompile(`(?:/Users|/home|\\Users)[/\\][^/\\\s"'<>:]+`)
	// reHost may be the name of a computer on a private network (isPrivateHost),
	// rePhone a telephone number (isPhone).
	reHost     = regexp.MustCompile(`[\p{L}\p{N}_\-]+(?:\.[\p{L}\p{N}_\-]+)+`)
	rePhone    = regexp.MustCompile(`\+?\(?\d{1,4}\)?(?:[ .\-]{0,2}\(?\d{2,4}\)?){2,5}`)
	rePEMBegin = regexp.MustCompile(`-----BEGIN [0-9A-Z ]*PRIVATE KEY(?: BLOCK)?-----`)
	rePEMEnd   = regexp.MustCompile(`-----END [0-9A-Z ]*PRIVATE KEY(?: BLOCK)?-----`)
	// reRowStart is what a row has before its text: a box's border, a diff's sign.
	reRowStart = regexp.MustCompile(`^[\s│┃║|▌▎]*(?:[+\-]\s+)?`)
	// reRowMark is a mark that can stand before every row: a quote's, a
	// comment's, the row's number.
	reRowMark = regexp.MustCompile(`^(?:[>#*;]+|//+|\d+[:|│]?)\s+`)
	// reNewRow is a row that does not go on with the one above: an option, or
	// one that starts with a sign nobody types, or with a > (a cursor).
	reNewRow = regexp.MustCompile(`^(?:\d{1,2}[.)]\s|[^!-=?-~\p{L}\p{N}])`)
)

const tokenSigns = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_+/=.-"

// runs are the places in s of n or more signs of set in a row.
func runs(s string, n int, set string) (out [][]int) {
	for i := 0; i < len(s); i++ {
		from := i
		for i < len(s) && strings.IndexByte(set, s[i]) >= 0 {
			i++
		}
		if i-from >= n {
			out = append(out, []int{from, i})
		}
	}
	return out
}

// flagStart is where the flag begins (--db-, -) that a label at the end of
// before is part of, or -1.
func flagStart(before string) int {
	cut := max(0, len(before)-maxName)
	before = before[cut:]
	name := strings.TrimRightFunc(before, func(c rune) bool { return isWord(c) || c == '-' || c == '_' })
	if part := before[len(name):]; !strings.HasPrefix(part, "-") && !strings.Contains(part, "--") {
		return -1
	}
	return cut + len(name)
}

// isVariable tells whether before ends in a name in capitals with an _ and word.
func isVariable(before, word string) bool {
	rest := strings.TrimRight(before, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_")
	name := before[len(rest):]
	return strings.Contains(name, "_") && strings.Contains(name, word)
}

// isRandom tells a run that may be a token: letters and digits. One with a /
// and no capitals, or no small letters, is a path: only its parts count.
func isRandom(s string) bool {
	upper, lower := strings.ToLower(s) != s, strings.ToUpper(s) != s
	if strings.Contains(s, "/") && (!upper || !lower) {
		return slices.ContainsFunc(strings.Split(s, "/"), func(part string) bool { return len(part) >= 20 && isRandom(part) })
	}
	return strings.ContainsAny(s, "0123456789") && (upper || lower)
}

func isAddress(s string) bool {
	if host, port, ok := strings.Cut(s, ":"); ok && strings.Contains(host, ".") && !strings.Contains(port, ":") {
		s = host
	}
	_, err := netip.ParseAddr(strings.TrimRight(s, "."))
	return err == nil && strings.ContainsAny(s, "0123456789abcdefABCDEF")
}

func isPrivateHost(s string) bool {
	s = strings.ToLower(s)
	return strings.HasSuffix(s, ".ts.net") || strings.HasSuffix(s, ".local")
}

func isPhone(s string) bool { return digits(s) >= 9 && digits(s) <= 15 }

func digits(s string) (n int) {
	for i := range len(s) {
		if s[i] >= '0' && s[i] <= '9' {
			n++
		}
	}
	return n
}

// rowEnd is where the row at from ends, and where its text does (of all the
// rows it goes over, in joinRows' text).
func rowEnd(s string, from int) (row, text int) {
	v := s[from:]
	if i := strings.IndexAny(v, "\n│┃║"); i >= 0 {
		v = v[:i]
	}
	row = from + len(v)
	v = strings.TrimRight(v, " \t")
	if t := strings.TrimSuffix(v, "|"); t != strings.TrimRight(t, " \t") {
		v = strings.TrimRight(t, " \t") // a box's border
	}
	return row, from + len(v)
}

// valueEnd is where the value at from ends: at its closing quote, else at end,
// that of the row. Inside a tag it is the next tag.
func valueEnd(s string, from, end int, tag bool) int {
	v := s[from:end]
	if arrow := strings.TrimLeft(v, "↑↓←→"); arrow != v {
		return from // "Keyboard: ↑/↓ Navigate": which keys to press
	}
	if tag {
		if i := strings.IndexByte(v, '<'); i >= 0 {
			v = v[:i]
		}
		return from + len(v)
	}
	slashes := 0 // \"…\" in JSON inside JSON
	for slashes < len(v) && v[slashes] == '\\' {
		slashes++
	}
	if slashes == len(v) || strings.IndexByte("\"'`", v[slashes]) < 0 {
		return from + len(v)
	}
	run := 0
	for i := slashes + 1; i < len(v); i++ {
		if v[i] == '\\' {
			run++
			continue
		}
		if v[i] == v[slashes] && run <= slashes && (run == slashes || run%2 == 0) {
			// What stands against the quote belongs to the value: 'it'\''s'.
			if j := strings.IndexAny(v[i+1:min(len(v), i+1+maxName)], " \t,;)}]>"); j >= 0 {
				return from + i + 1 + j
			}
			return from + len(v)
		}
		run = 0
	}
	return from + len(v)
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
	mark := ""    // what stood before it
	for _, row := range strings.SplitAfter(text, "\n") {
		a := len(reRowStart.FindString(row))
		above := mark
		mark = reRowMark.FindString(row[a:])
		if open && goesOn(above, mark) {
			a += len(mark)
		}
		b := max(a, len(strings.TrimRight(row, " \t\n│┃║|\\…")))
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

// goesOn tells whether two rows have the same mark, or numbers that count up.
func goesOn(above, mark string) bool {
	number := func(s string) (int, bool) {
		n, err := strconv.Atoi(strings.TrimRight(s, ":|│ \t"))
		return n, err == nil
	}
	if a, ok := number(above); ok {
		n, ok := number(mark)
		return ok && n == a+1
	}
	return mark != "" && strings.TrimSpace(above) == strings.TrimSpace(mark)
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
	rules, lower, ascii := joinedRules, strings.ToLower(s), foldASCII(s)
	if at == nil {
		rules = screenRules
	}
	for _, rule := range rules {
		if !rule.mayMatch(s, lower) {
			continue
		}
		for _, m := range rule.re.FindAllStringSubmatchIndex(s, -1) {
			// The label may stand on the row above its secret.
			if m[3] < m[1] && wraps(m[0], m[1]) {
				out = append(out, span{m[3], m[1], Mask})
			}
		}
	}
	homes := [][]int(nil)
	if strings.Contains(lower, "users") || strings.Contains(lower, "home") {
		homes = reHome.FindAllStringIndex(s, -1)
	}
	for _, m := range homes {
		if n := m[0] + len(me.Home); at != nil && strings.HasPrefix(s[m[0]:m[1]], me.Home) && breaks(n) {
			continue // the whole name ends the row: the next row is something else
		}
		add(m[0], m[1], "~")
	}
	row, rowTo, text := 0, -1, 0 // the row looked at last, from row to rowTo
	done, doneTo := 0, 0         // a value that goes to the end of its row: all in it is seen
	value := func(label, from int, tag bool) {
		if done <= from && from < doneTo {
			return
		}
		if from < row || from > rowTo {
			row = from
			rowTo, text = rowEnd(s, from)
		}
		end := max(from, text)
		to := valueEnd(s, from, end, tag)
		if from < to && wraps(label, to) {
			out = append(out, span{from, to, Mask})
		}
		if from < to && to == end {
			done, doneTo = from, to
		}
	}
	for _, word := range labelWords {
		for from := 0; ; {
			i := strings.Index(ascii[from:], word)
			if i < 0 {
				break
			}
			from += i
			name := len(s) - len(strings.TrimLeftFunc(s[from:], func(c rune) bool { return isWord(c) || strings.ContainsRune("_.-*", c) }))
			between, _, _ := strings.Cut(s[name:min(len(s), name+maxName)], "\n")
			if m := reLabel.FindStringIndex(between); m != nil {
				value(from, name+m[1], false)
			}
			// API_TOKEN and a space: set -gx API_TOKEN ….
			if v := len(between) - len(strings.TrimLeft(between, " \t")); v > 0 && isVariable(s[max(0, from-maxName):name], strings.ToUpper(word)) {
				value(from, name+v, false)
			}
			if flag := flagStart(s[:from]); flag >= 0 {
				i := from + len(word)
				for i < len(s) && !breaks(i) && (isWord(rune(s[i])) || s[i] == '-' || s[i] == '_') {
					i++
				}
				if to := i + len(s[i:]) - len(strings.TrimLeft(s[i:], " \t")); to > i || breaks(i) {
					value(flag, to, false)
				}
			}
			from = name // one label in a name is enough
		}
	}
	for _, m := range reTag.FindAllStringIndex(s, -1) {
		value(m[0], m[1], true)
	}
	// alone: only where no longer word goes on around it.
	mask := func(found [][]int, is func(string) bool, alone bool) {
		for _, m := range found {
			before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
			after, _ := utf8.DecodeRuneInString(s[m[1]:])
			if is(s[m[0]:m[1]]) && (!alone || (breaks(m[0]) || !isWord(before)) && (breaks(m[1]) || !isWord(after))) {
				add(m[0], m[1], Mask)
			}
		}
	}
	mask(runs(s, 20, tokenSigns), isRandom, false) // a token of any kind, a hash
	mask(runs(s, 2, "0123456789abcdefABCDEF.:"), isAddress, true)
	for _, m := range runs(s, 9, "0123456789+() .-") {
		if part := s[m[0]:m[1]]; digits(part) >= 9 {
			for _, p := range rePhone.FindAllStringIndex(part, -1) {
				mask([][]int{{m[0] + p[0], m[0] + p[1]}}, isPhone, true)
			}
		}
	}
	if strings.Contains(lower, ".ts.net") || strings.Contains(lower, ".local") {
		mask(reHost.FindAllStringIndex(s, -1), isPrivateHost, false)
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
