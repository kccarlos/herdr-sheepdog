package edit

import (
	"fmt"
	"strings"
	"unicode"
)

// blanks are letters and marks that are drawn as nothing.
var blanks = map[rune]bool{'\u034f': true, '\u115f': true, '\u1160': true, '\u17b4': true, '\u17b5': true, '\u180b': true, '\u180c': true, '\u180d': true, '\u180f': true, '\u2800': true, '\u3164': true, '\uffa0': true}

// joined are the scripts whose words have joiners in them.
var joined = []*unicode.RangeTable{unicode.Arabic, unicode.Syriac, unicode.Mongolian, unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati,
	unicode.Oriya, unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala, unicode.Khmer, unicode.Myanmar}

const (
	nonJoiner = '\u200c'
	joiner    = '\u200d'
)

// visible is text with the characters that hide something, or turn round what is
// beside them, drawn by their number: <U+202E>. odd: there was one. The joiners of
// an emoji and of scripts that need them stay as they are.
func visible(text string) (shown string, odd bool) {
	if !strings.ContainsFunc(text, unseen) {
		return text, false
	}
	var out strings.Builder
	rs := []rune(text)
	for i, r := range rs {
		var before, after rune
		if i > 0 {
			before = rs[i-1]
		}
		if i+1 < len(rs) {
			after = rs[i+1]
		}
		if !unseen(r) || belongs(r, before, after) {
			out.WriteRune(r)
			continue
		}
		fmt.Fprintf(&out, "<U+%04X>", r)
		odd = true
	}
	return out.String(), odd
}

// unseen reports whether r is not seen where it stands.
func unseen(r rune) bool {
	if r == '\t' || unicode.Is(unicode.Prepended_Concatenation_Mark, r) {
		return false
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Variation_Selector) || blanks[r]
}

// belongs reports whether r is where its writing needs it.
func belongs(r, before, after rune) bool {
	switch {
	case r == joiner && picture(before) && unicode.Is(unicode.So, after):
		return true
	case r == joiner || r == nonJoiner:
		return unicode.In(before, joined...) && unicode.In(after, joined...)
	case r == '\ufe0e' || r == '\ufe0f': // as text, or as a picture
		return unicode.In(before, unicode.So, unicode.Sm, unicode.Po) && before > unicode.MaxASCII || after == '\u20e3'
	}
	return r >= 0xe0100 && unicode.Is(unicode.Variation_Selector, r) && unicode.Is(unicode.Han, before)
}

// picture reports whether r can end a part of an emoji: a picture, or its skin or
// its look.
func picture(r rune) bool {
	return unicode.Is(unicode.So, r) || r >= 0x1f3fb && r <= 0x1f3ff || r == '\ufe0f'
}
