package herdr

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var inputMarker = regexp.MustCompile(`^\s*[❯›](?:[\s\p{Zs}]|$)`)
var inputRule = regexp.MustCompile(`^\s*[─━]{8,}`)

type screenCell struct {
	r   rune
	dim bool
}

type inputRegion struct {
	lines  [][]screenCell
	styled []bool
	row    int
	end    int
	prefix int
	boxed  bool
}

// TypedInput reports whether the bottom-most input row contains non-dim text,
// and whether its styling was available to make that decision.
func TypedInput(screen string) (bool, bool) {
	reg, ok := findInputRegion(screen)
	if !ok || !reg.styled[reg.row] {
		return false, false
	}
	return reg.holdsText(), true
}

// UnsentInput is TypedInput for words that nobody waits beside. A row without
// any styling counts as typed when it has text: a suggestion would be dim. line
// is false when the screen shows no input row.
func UnsentInput(screen string) (typed, line bool) {
	reg, ok := findInputRegion(screen)
	return ok && reg.holdsText(), ok
}

// agyMarker is the input line of agy, always in a box; reAgyHint the words agy
// itself puts there.
var (
	agyMarker = regexp.MustCompile(`^>(?:[\s\p{Zs}]|$)`)
	reAgyHint = regexp.MustCompile(`^> .*\(shift\+tab to cycle\)\s*$`)
)

// UnsentInput is the function UnsentInput for one kind of agent. agy's input line
// is only known to this one: its mark is also that of a quote.
func (k Screens) UnsentInput(screen string) (typed, line bool) {
	if k != "agy" {
		return UnsentInput(screen)
	}
	reg, ok := inputRegionOf(screen, agyMarker)
	if !ok || !reg.boxed {
		return false, false
	}
	return reg.holdsText() && !reAgyHint.MatchString(plainCells(reg.lines[reg.row])), true
}

func (reg inputRegion) holdsText() bool {
	for j := reg.row; j < reg.end; j++ {
		l := reg.lines[j]
		if j > reg.row && !reg.boxed && strings.TrimSpace(plainCells(l)) == "" {
			break
		}
		if j == reg.row {
			l = l[reg.prefix:]
		}
		for _, c := range l {
			if !c.dim && !unicode.IsSpace(c.r) {
				return true
			}
		}
	}
	return false
}

func plainCells(l []screenCell) string {
	var b strings.Builder
	for _, c := range l {
		b.WriteRune(c.r)
	}
	return b.String()
}

func findInputRegion(screen string) (inputRegion, bool) { return inputRegionOf(screen, inputMarker) }

func inputRegionOf(screen string, marker *regexp.Regexp) (inputRegion, bool) {
	var lines [][]screenCell
	var line []screenCell
	var styledLines []bool
	styled := false
	dim := false
	rs := []rune(screen)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\x1b' && i+1 < len(rs) && rs[i+1] == '[' {
			j := i + 2
			for j < len(rs) && (rs[j] < '@' || rs[j] > '~') {
				j++
			}
			if j == len(rs) {
				break
			}
			if rs[j] == 'm' && (i+2 == j || rs[i+2] < '<' || rs[i+2] > '?') {
				styled = true
				parts := strings.Split(string(rs[i+2:j]), ";")
				for k := 0; k < len(parts); k++ {
					part := strings.SplitN(parts[k], ":", 2)[0]
					n, err := strconv.Atoi(part)
					if err != nil && part != "" {
						continue
					}
					switch n {
					case 0, 22:
						dim = false
					case 2:
						dim = true
					case 38, 48, 58:
						if k+1 < len(parts) {
							switch parts[k+1] {
							case "2":
								k += 4
							case "5":
								k += 2
							}
						}
					}
				}
			}
			i = j
			continue
		}
		if rs[i] == '\n' {
			lines = append(lines, line)
			styledLines = append(styledLines, styled)
			styled = false
			line = nil
		} else if rs[i] >= ' ' {
			line = append(line, screenCell{rs[i], dim})
		}
	}
	lines = append(lines, line)
	styledLines = append(styledLines, styled)

	// Claude encloses its input in horizontal rules. Codex uses an
	// unboxed prompt immediately above its footer. Never search scrollback.
	end := len(lines)
	for end > 0 && strings.TrimSpace(plainCells(lines[end-1])) == "" {
		end--
	}
	bottomRule := -1
	for i := end - 1; i >= 0 && i >= end-3; i-- {
		if inputRule.MatchString(plainCells(lines[i])) {
			bottomRule = i
			break
		}
	}
	start := 0
	boxed := false
	if bottomRule >= 0 {
		end = bottomRule
		for i := end - 1; i >= 0; i-- {
			if inputRule.MatchString(plainCells(lines[i])) {
				start, boxed = i+1, true
				break
			}
		}
	}
	for i := end - 1; i >= start; i-- {
		s := plainCells(lines[i])
		loc := marker.FindStringIndex(s)
		if loc == nil {
			continue
		}
		footer := false
		if !boxed {
			// An unboxed Codex input can have indented continuation rows,
			// then a blank line and a single indented status footer.
			for j := i + 1; j < end; j++ {
				next := plainCells(lines[j])
				if strings.TrimSpace(next) == "" {
					footer = true
					continue
				}
				if (next[0] != ' ' && next[0] != '\t') || (footer && j != end-1) {
					return inputRegion{}, false
				}
			}
		}
		if boxed {
			for j := i + 1; j < end; j++ {
				next := plainCells(lines[j])
				if strings.TrimSpace(next) != "" && next[0] != ' ' && next[0] != '\t' {
					return inputRegion{}, false
				}
			}
		}
		return inputRegion{
			lines:  lines,
			styled: styledLines,
			row:    i,
			end:    end,
			prefix: len([]rune(s[:loc[1]])),
			boxed:  boxed,
		}, true
	}
	return inputRegion{}, false
}
