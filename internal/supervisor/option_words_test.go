package supervisor

import "testing"

// Naming an option is the one spoken way past an approval that cannot be
// read, so the usual ways to name one must count when they are the whole
// answer, and nothing else may.
func TestOptionNumberInAnAnswer(t *testing.T) {
	for words, want := range map[string]int{
		"option one": 1, "the first one": 1, "yes, option one": 1, "Option one, please.": 1, "option one for auth": 1, "option 2 please": 2,
		"第一个": 1, "第一个！": 1, "第二个。": 2, "选项一": 1, "选项一。": 1, "选项二，": 2,
		"yes": 0, "好的": 0, "可以": 0, "go for it": 0, "一个就行": 0, "第一个问题是什么": 0,
		"option one or option two": 0, "the best option": 0, "option for auth": 0,
		"not option one": 0, "what is option one?": 0, "option one or two?": 0, "option one, no wait, two": 0,
		"选项一不行": 0, "不要选项一": 0, "option one for docs": 0, "do it first": 0, "no, option one": 0,
	} {
		if got := optionNumber(normalizeAnswer(words), "auth"); got != want {
			t.Errorf("%q = %d, want %d", words, got, want)
		}
	}
}
