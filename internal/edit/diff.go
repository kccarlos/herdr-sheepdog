package edit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/redact"
)

const (
	// around is how many lines stand around a change.
	around = 1
	// diffMax caps one file's diff, as in Changes.
	diffMax = 512 << 10
	// headRows and headMax cap the start that goes with the question.
	headRows = 24
	headMax  = 4 << 10
	// stepsMax is how many lines may differ before the whole part is shown as
	// gone and come: the search for the shortest way takes its square.
	stepsMax = 1500
	// dots stand for what is hidden.
	dots = "••••••••"
	// noNewline is what git writes under a last line that has no end.
	noNewline = `\ No newline at end of file`
)

// line is one line of a diff; the zero value is a gap between two parts.
type line struct {
	sign     byte
	text     string // with its "\n", if it has one
	above    string // the line before it in its file: a key may stand under its name
	old, new int
}

type drawn struct {
	text              string
	added, deleted    int
	masked, truncated bool
	odd               bool // a changed line has a character that is not seen
}

// split is text in lines, each with its "\n".
func split(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// common is how many lines a and b share at their start and at their end.
func common(a, b []string) (start, end int) {
	for start < min(len(a), len(b)) && a[start] == b[start] {
		start++
	}
	for end < min(len(a), len(b))-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	return start, end
}

// draw is the diff from a to b, in which Mask hid what looks like a key.
func (r Reader) draw(a, b []string) drawn {
	start, end := common(a, b)
	ops := shortest(a[start:len(a)-end], b[start:len(b)-end])
	hideA, hideB := keyBlocks(a, false), keyBlocks(b, false)
	var lines []line
	added, deleted := 0, 0
	i, j := start, start
	show := func(sign byte) {
		l := line{sign: sign, old: i + 1, new: j + 1}
		of, hidden, at := a, hideA, i
		if sign == '+' {
			of, hidden, at = b, hideB, j
		}
		if l.text = of[at]; hidden[at] {
			l.text = redact.Mask + "\n"
		}
		if at > 0 {
			l.above = of[at-1]
		}
		lines = append(lines, l)
	}
	// Lines that stay are shown next to a change only.
	stay := func(n int, first, last bool) {
		for k := range n {
			near := !first && k < around || !last && k >= n-around
			if near {
				show(' ')
			} else if len(lines) > 0 && lines[len(lines)-1].sign != 0 {
				lines = append(lines, line{})
			}
			i, j = i+1, j+1
		}
	}
	i, j = 0, 0
	run, first := start, true
	for _, op := range ops {
		if op == ' ' {
			run++
			continue
		}
		stay(run, first, false)
		run, first = 0, false
		show(op)
		if op == '+' {
			j++
			added++
		} else {
			i++
			deleted++
		}
	}
	if !first {
		stay(run+end, false, true)
	}
	d := r.write(lines)
	d.added, d.deleted = added, deleted
	return d
}

// write is lines as a unified diff, masked, at most diffMax long.
func (r Reader) write(lines []line) drawn {
	var out strings.Builder
	var d drawn
	for k := 0; k < len(lines); {
		if lines[k].sign == 0 {
			k++
			continue
		}
		end, olds, news := k, 0, 0
		for ; end < len(lines) && lines[end].sign != 0; end++ {
			if lines[end].sign != '+' {
				olds++
			}
			if lines[end].sign != '-' {
				news++
			}
		}
		from := func(at, n int) int {
			if n == 0 {
				return at - 1 // as git counts a side without lines
			}
			return at
		}
		rows := []string{fmt.Sprintf("@@ -%d,%d +%d,%d @@", from(lines[k].old, olds), olds, from(lines[k].new, news), news)}
		for n := -1; n < end-k; n++ {
			if n >= 0 {
				l := lines[k+n]
				text, has := strings.CutSuffix(l.text, "\n")
				shown, hid := r.hide(l.above, text)
				shown, odd := visible(shown)
				d.masked, d.odd = d.masked || hid, d.odd || odd && l.sign != ' '
				rows = append(rows[:0], string(l.sign)+shown)
				if !has {
					rows = append(rows, noNewline)
				}
			}
			for _, row := range rows {
				if out.Len()+len(row)+1 > diffMax {
					d.text, d.truncated = out.String(), true
					return d
				}
				out.WriteString(row + "\n")
			}
		}
		k = end
	}
	d.text = out.String()
	return d
}

// hide is text, a line under above, without what looks like a key.
func (r Reader) hide(above, text string) (shown string, masked bool) {
	if text == redact.Mask {
		return dots, true
	}
	if r.Mask == nil {
		return text, false
	}
	if shown = r.Mask(text); shown != text {
		return strings.ReplaceAll(shown, redact.Mask, dots), true
	}
	above = strings.TrimRight(above, "\r\n")
	if above != "" && r.Mask(above+"\n"+text) != r.Mask(above)+"\n"+text {
		return dots, true
	}
	return text, false
}

// keyBlocks says which of lines are inside a private key. cut: they are only a part
// of their file, so one that ends in them without a start began before them.
func keyBlocks(lines []string, cut bool) []bool {
	out := make([]bool, len(lines))
	in, from := false, 0
	for i, l := range lines {
		if strings.Contains(l, "-----BEGIN ") && strings.Contains(l, "PRIVATE KEY") {
			in = true
			continue // it says what it is, and holds nothing
		}
		if (in || cut && strings.Contains(l, "PRIVATE KEY")) && strings.Contains(l, "-----END ") {
			for k := from; !in && k < i; k++ {
				out[k] = true
			}
			in, from = false, i+1
			continue
		}
		out[i] = in
	}
	return out
}

// shortest is a shortest way from a to b, a sign for each line, those that go
// before those that come (Myers' algorithm).
func shortest(a, b []string) []byte {
	n, m := len(a), len(b)
	whole := []byte(strings.Repeat("-", n) + strings.Repeat("+", m))
	if n == 0 || m == 0 {
		return whole
	}
	most := min(n+m, stepsMax)
	mid := most + 1
	far := make([]int, 2*most+3) // how far into a each diagonal got
	var steps [][]int            // far as it was before each step, from diagonal -d-1 on
	found := false
	for d := 0; d <= most && !found; d++ {
		steps = append(steps, slices.Clone(far[mid-d-1:mid+d+2]))
		for k := -d; k <= d && !found; k += 2 {
			x := 0
			if k == -d || k != d && far[mid+k-1] < far[mid+k+1] {
				x = far[mid+k+1]
			} else {
				x = far[mid+k-1] + 1
			}
			for x < n && x-k < m && a[x] == b[x-k] {
				x++
			}
			far[mid+k] = x
			found = x >= n && x-k >= m
		}
	}
	if !found {
		return whole
	}
	var ops []byte
	x, y := n, m
	for d := len(steps) - 1; d >= 0; d-- {
		was := func(k int) int { return steps[d][k+d+1] }
		k := x - y
		from, op := k-1, byte('-')
		if k == -d || k != d && was(k-1) < was(k+1) {
			from, op = k+1, '+'
		}
		px := was(from)
		for x > px && y > px-from {
			ops = append(ops, ' ')
			x, y = x-1, y-1
		}
		if d > 0 {
			ops = append(ops, op)
		}
		x, y = px, px-from
	}
	slices.Reverse(ops)
	for i := 0; i < len(ops); i++ { // what goes, then what comes
		end, gone := i, 0
		for ; end < len(ops) && ops[end] != ' '; end++ {
			if ops[end] == '-' {
				gone++
			}
		}
		for j := i; j < end; j++ {
			if ops[j] = '+'; j-i < gone {
				ops[j] = '-'
			}
		}
		i = max(i, end-1)
	}
	return ops
}

// head is the start of diff that goes with the question: whole lines, and how
// many of them are changed lines. whole: it is all of it.
func head(diff string) (text string, changed int, whole bool) {
	end := 0
	for n := 0; end < len(diff); n++ {
		next := end + strings.IndexByte(diff[end:], '\n') + 1
		if n == headRows || next > headMax {
			break
		}
		if c := diff[end]; c == '+' || c == '-' {
			changed++
		}
		end = next
	}
	if changed == 0 {
		return "", 0, false
	}
	return diff[:end], changed, end == len(diff)
}
