package workerlog

import (
	"context"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	// searchReach is how much of the end of a record a search reads.
	searchReach = 8 << 20
	// searchBefore and searchAfter are how many characters of the message
	// stand around the words found. Few before: the line a list shows is
	// short, and the words must be in it.
	searchBefore = 20
	searchAfter  = 100
)

// SearchWords is what somebody typed as Search takes it: in lower case, with
// single spaces.
func SearchWords(typed string) string { return strings.ToLower(oneSpace(typed)) }

func oneSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// Search looks for words (SearchWords) in what the user and the agent wrote in
// sess's chat, and gives a line of the newest message that has them, or "". It
// finds only what Chat shows, so nothing that mask hides. whole is false when
// the record is longer than what was read. Nothing of it is kept.
func (r *Reader) Search(ctx context.Context, sess Session, words string, mask func(string) string) (line string, whole bool, err error) {
	// Masking costs more than all the rest: only texts with the words need it.
	// The others stay as items, since a record can take back the last few.
	f, err := r.openChat(sess, func(s string) string {
		if s == "" || strings.Contains(SearchWords(s), words) {
			return mask(s)
		}
		return "-"
	})
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }()
	start := max(0, f.size-searchReach)
	p := f.parser()
	_, err = scanLines(io.NewSectionReader(f, start, f.size-start), start > 0, func(at int64, b []byte) bool {
		p.read(start+at, b)
		return ctx.Err() == nil
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", false, err
	}
	items := p.done()
	for i := len(items) - 1; i >= 0; i-- {
		if it := items[i]; it.Kind == ChatUser || it.Kind == ChatAssistant {
			if line := around(oneSpace(it.Text), words); line != "" {
				return line, start == 0, nil
			}
		}
	}
	return "", start == 0, nil
}

// around is the part of text where words first stand, or "".
func around(text, words string) string {
	// ToLower changes how many bytes a character has, not how many there are.
	before, _, ok := strings.Cut(strings.ToLower(text), words)
	if !ok {
		return ""
	}
	at, all := utf8.RuneCountInString(before), []rune(text)
	from, to := max(0, at-searchBefore), min(len(all), at+utf8.RuneCountInString(words)+searchAfter)
	line := string(all[from:to])
	if from > 0 {
		line = "…" + line
	}
	if to < len(all) {
		line += "…"
	}
	return line
}
