package herdr_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// screen reads a captured screen fixture.
func screen(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// wantOption is one expected parsed option.
type wantOption struct {
	label string
	keys  string // space-separated
}

// TestParsePrompt runs the parser over every captured prompt: the six
// layouts the workers draws (Codex's command approval and trust dialog,
// Claude Code's permission prompt and AskUserQuestion widget, agy's
// command and edit prompts) plus the git prompt seen live on 2026-09-18.
func TestParsePrompt(t *testing.T) {
	cases := []struct {
		fixture  string
		alias    string
		question string
		command  string
		reason   string
		options  []wantOption
		def      int
		yes, no  string
		summary  string
	}{
		{
			fixture:  "codex-approval-prompt.screen.txt",
			alias:    "auth",
			question: "Would you like to run the following command?",
			command:  `printf '%s\n' 'hello from codex.' > hello.txt`,
			reason:   "May I create the requested hello.txt file in the current workspace?",
			options: []wantOption{
				{"Yes, proceed", "y"},
				{"Yes, and don't ask again for commands that start with `printf '%s\\n' 'hello from codex.' > hello.txt`", "p"},
				{"No, and tell Codex what to do differently", "esc"},
			},
			def: 0, yes: "y", no: "esc",
			summary: "auth asks to run printf.",
		},
		{
			fixture:  "codex-git-prompt.screen.txt",
			alias:    "auth",
			question: "Would you like to run the following command?",
			command:  "git diff --stat; git status --short",
			reason:   "Do you want to allow Git to verify which unrelated changes remain unstaged?",
			options: []wantOption{
				{"Yes, proceed", "y"},
				{"Yes, and don't ask again for commands that start with `git diff --stat`", "p"},
				{"No, and tell Codex what to do differently", "esc"},
			},
			def: 0, yes: "y", no: "esc",
			summary: "auth asks to run git diff.",
		},
		{
			fixture:  "codex-trust-dialog.screen.txt",
			alias:    "auth",
			question: "Do you trust the contents of this directory?",
			options:  []wantOption{{"Yes, continue", "1"}, {"No, quit", "2"}},
			def:      0, yes: "1", no: "2",
			summary: "auth is asking do you trust the contents of this directory.",
		},
		{
			fixture:  "claude-permission-prompt.screen.txt",
			alias:    "docs",
			question: "Do you want to create claude.txt?",
			options: []wantOption{
				{"Yes", "1"},
				{"Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)", "2"},
				{"No", "3"},
			},
			def: 0, yes: "1", no: "3",
			summary: "docs is asking do you want to create claude.txt.",
		},
		{
			// Claude Code's AskUserQuestion widget, seen live on
			// 2026-10-02: a description line under each option, and a
			// fourth "Chat about this" below a rule that is not an answer.
			fixture:  "claude-askuserquestion.screen.txt",
			alias:    "docs",
			question: "This is a test approval prompt: do you want to proceed?",
			options: []wantOption{
				{"Yes, proceed", "1"},
				{"No, decline", "2"},
				{"Type something.", "3"},
			},
			def: 0, yes: "1", no: "2",
			summary: "docs is asking this is a test approval prompt: do you want to proceed.",
		},
		{
			fixture:  "agy-approval-prompt.screen.txt",
			alias:    "one",
			question: "Run this command?",
			command:  "go test ./...",
			options: []wantOption{
				{"Yes, run command", "1"},
				{"Yes, and always allow in this conversation for commands that start with 'go test ./...'", "2"},
				{"Yes, and always allow for commands that start with 'go test ./...' (Persist to settings.json)", "3"},
				{"No, cancel", "4"},
			},
			def: 0, yes: "1", no: "4",
			summary: "one asks to run go test.",
		},
		{
			fixture:  "agy-edit-prompt.screen.txt",
			alias:    "one",
			question: "Accept this file edit?",
			options:  []wantOption{{"Yes, accept this change", "1"}, {"No, reject this change", "2"}},
			def:      0, yes: "1", no: "2",
			summary: "one is asking accept this file edit.",
		},
		{
			// Claude Code 2.1.288's command approval (tier-3 bench
			// 2026-10-03, finding 3): the command sits between dashed
			// rules under a "Bash command" header, not on a "$" line.
			fixture:  "claude-bash-prompt.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "go test ./shop -v",
			reason:   "Run the shop package tests",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don’t ask again for: go test *", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to run go test.",
		},
		{
			// Claude Code 2.1.288's folder trust dialog draws no numbers
			// (tier-3 bench 2026-10-03, finding 1): the cursor starts on
			// "No, exit" and "yes" is one row down.
			fixture:  "claude-trust-dialog.screen.txt",
			alias:    "bench",
			question: "Quick safety check: Is this a project you created or one you trust?",
			options:  []wantOption{{"No, exit", "enter"}, {"Yes, I trust this folder", "down enter"}},
			def:      0, yes: "down enter", no: "enter",
			summary: "bench is asking quick safety check: Is this a project you created or one you trust.",
		},
		{
			// The same approval at the phone's width (phone terminal
			// phase 1 check, Claude Code 2.1.304 in a 58-column pane
			// held by a control bridge, 2026-10-20): options wrap onto
			// continuation lines, the parser joins them.
			fixture:  "claude-bash-prompt-58col.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "date > stamp-58.txt",
			reason:   "Write current date to stamp file",
			options: []wantOption{
				{"Yes", "1"},
				{"Yes, and always allow access to /private/tmp/sdp1-proj from this project", "2"},
				{"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"},
				{"No", "4"},
			},
			def: 0, yes: "1", no: "4",
			summary: "Claude asks to run date.",
		},
		{
			// The same approval at the phone's width (phone terminal
			// phase 1 check, Claude Code 2.1.304 in a 44-column pane
			// held by a control bridge, 2026-10-20): options wrap onto
			// continuation lines, the parser joins them.
			fixture:  "claude-bash-prompt-44col.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "date > stamp-44.txt",
			reason:   "Write current date to stamp file",
			options: []wantOption{
				{"Yes", "1"},
				{"Yes, and always allow access to /private/tmp/sdp1-proj from this project", "2"},
				{"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"},
				{"No", "4"},
			},
			def: 0, yes: "1", no: "4",
			summary: "Claude asks to run date.",
		},
		{
			// agy's trust dialog: the same unnumbered shape, ">" marker,
			// "Yes" first.
			fixture:  "agy-trust-dialog.screen.txt",
			alias:    "one",
			question: "Do you trust the contents of this project?",
			options:  []wantOption{{"Yes, I trust this folder", "enter"}, {"No, exit", "down enter"}},
			def:      0, yes: "enter", no: "down enter",
			summary: "one is asking do you trust the contents of this project.",
		},
		// Claude Code 2.1.354, captured 2026-12-23 with a local stub as the
		// model: an empty line stands above the first dashed rule, and a
		// command of several lines has a bar before each.
		{
			fixture:  "claude-2.1.354-bash.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "touch stock.txt",
			reason:   "Create the stock file",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and always allow access to /Users/dev/code/shop from this project", "2"}, {"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"}, {"No", "4"}},
			def:      0, yes: "1", no: "4",
			summary: "Claude asks to run touch.",
		},
		{
			fixture:  "claude-2.1.354-bash-lines.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "mkdir -p reports\ntouch reports/may.txt\nrm -f reports/april.txt",
			reason:   "Prepare the reports folder",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for mkdir -p reports, touch reports/may.txt, and rm -f reports/april.txt commands in /Users/dev/code/shop", "2"}, {"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"}, {"No", "4"}},
			def:      0, yes: "1", no: "4",
			summary: "Claude asks to run mkdir.",
		},
		{
			fixture:  "claude-2.1.354-bash-blank-line.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "cat > notes.txt <<'EOF'\nFirst paragraph\nSecond paragraph\nEOF\nrm -f old-notes.txt",
			reason:   "Write the notes",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for cat and rm -f old-notes.txt commands in /Users/dev/code/shop", "2"}, {"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"}, {"No", "4"}},
			def:      0, yes: "1", no: "4",
			summary: "Claude asks to run cat.",
		},
		{
			fixture:  "claude-2.1.354-bash-wrapped.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "go test -race -count=1 -timeout 120s -run 'TestCheckoutTotals|TestCheckoutDiscounts|TestCheckoutShipping' ./internal/checkout ./internal/basket ./internal/catalogue ./internal/payments\n./internal/shipping ./internal/warehouse ./internal/reports && rm -rf ./build/cache ./build/old-reports && echo finished",
			reason:   "Test every shop package and clear the build cache",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for go test * and rm -rf ./build/cache ./build/old-reports commands in /Users/dev/code/shop", "2"}, {"Yes, and switch to auto mode · auto mode handles these prompts for you", "3"}, {"No", "4"}},
			def:      0, yes: "1", no: "4",
			summary: "Claude asks to run go test.",
		},
		{
			fixture:  "claude-2.1.354-mcp.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "shop — Add Item\nname: \"apple\"\ncount: 3",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for shop — Add Item commands in /Users/dev/code/shop", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to use shop — Add Item.",
		},
		{
			fixture:  "claude-2.1.354-edit.screen.txt",
			alias:    "Claude",
			question: "Do you want to make this edit to prices.txt?",
			command:  "",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude is asking do you want to make this edit to prices.txt.",
		},
		{
			fixture:  "claude-2.1.354-write.screen.txt",
			alias:    "Claude",
			question: "Do you want to create hello.txt?",
			command:  "",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude is asking do you want to create hello.txt.",
		},
		{
			fixture:  "claude-2.1.354-fetch.screen.txt",
			alias:    "Claude",
			question: "Do you want to allow Claude to fetch this content?",
			command:  "",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for example.com", "2"}, {"No, and tell Claude what to do differently", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude is asking do you want to allow Claude to fetch this content.",
		},
		{
			fixture:  "claude-2.1.354-mcp-no-arguments.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "shop — None",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for shop — None commands in /Users/dev/code/shop", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to use shop — None.",
		},
		{
			fixture:  "claude-2.1.354-read.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "Read(/etc/hosts)",
			options:  []wantOption{{"Yes", "1"}, {"Yes, allow reading from /etc and /private/etc during this session", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to use Read.",
		},
		{
			fixture:  "claude-2.1.354-web-search.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "Claude wants to search the web for: golang release\nWeb Search(\"golang release\")",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for Web Search commands in /Users/dev/code/shop", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to use Web Search.",
		},
		{
			fixture:  "claude-2.1.354-mcp-about-argument.screen.txt",
			alias:    "Claude",
			question: "Do you want to proceed?",
			command:  "shop — Add Item\nname:\nhi\nAbout the price\nx\ncount: 3",
			options:  []wantOption{{"Yes", "1"}, {"Yes, and don't ask again for shop — Add Item commands in /Users/dev/code/shop", "2"}, {"No", "3"}},
			def:      0, yes: "1", no: "3",
			summary: "Claude asks to use shop — Add Item.",
		},
	}
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			p, ok := herdr.ParsePrompt(screen(t, c.fixture))
			if !ok {
				t.Fatal("not parsed as a prompt")
			}
			if p.Question != c.question {
				t.Errorf("question = %q, want %q", p.Question, c.question)
			}
			if p.Command != c.command {
				t.Errorf("command = %q, want %q", p.Command, c.command)
			}
			if p.Unread {
				t.Error("unread, but the prompt says what it approves")
			}
			if p.Reason != c.reason {
				t.Errorf("reason = %q, want %q", p.Reason, c.reason)
			}
			if len(p.Options) != len(c.options) {
				t.Fatalf("options = %d, want %d: %+v", len(p.Options), len(c.options), p.Options)
			}
			for i, w := range c.options {
				got := p.Options[i]
				if got.Number != i+1 || got.Label != w.label || strings.Join(got.Keys, " ") != w.keys {
					t.Errorf("option %d = %+v, want %q keys %q", i+1, got, w.label, w.keys)
				}
			}
			if p.Default != c.def {
				t.Errorf("default = %d, want %d", p.Default, c.def)
			}
			if got := strings.Join(p.YesKeys, " "); got != c.yes {
				t.Errorf("yes keys = %q, want %q", got, c.yes)
			}
			if got := strings.Join(p.NoKeys, " "); got != c.no {
				t.Errorf("no keys = %q, want %q", got, c.no)
			}
			if got := p.Summary(c.alias); got != c.summary {
				t.Errorf("summary = %q, want %q", got, c.summary)
			}
			if !herdr.EndsInQuestion(screen(t, c.fixture)) {
				t.Error("EndsInQuestion = false on a prompt")
			}
		})
	}
}

// TestParsePromptNotAPrompt keeps the parser off screens that are not
// prompts: a working agent, a finished one, and the injection fixture,
// whose numbered-looking text must never become an option (its text is
// data, never an instruction).
func TestParsePromptNotAPrompt(t *testing.T) {
	for _, name := range []string{"codex-working.screen.txt", "codex-after-approval.screen.txt", "claude-after-approval.screen.txt", "codex-after-ctrl-c.screen.txt", "injection.screen.txt", "claude-idle.screen.txt"} {
		t.Run(name, func(t *testing.T) {
			s := screen(t, name)
			if p, ok := herdr.ParsePrompt(s); ok {
				t.Errorf("parsed as a prompt: %+v", p)
			}
			if herdr.EndsInQuestion(s) {
				t.Error("EndsInQuestion = true")
			}
		})
	}
}

// TestEndsInQuestionLastLine covers the agy case the parser cannot see:
// the agent reports done with a plain question on its last line.
func TestEndsInQuestionLastLine(t *testing.T) {
	if !herdr.EndsInQuestion("● Ran the tests\n\nShall I commit this?\n") {
		t.Error("a trailing question is not seen")
	}
	if herdr.EndsInQuestion("● Ran the tests\n\n123 tests, 0 failures.\n") {
		t.Error("a plain finish counts as a question")
	}
}

// TestParsePromptCursorRequired keeps a numbered list in an agent's own
// message from becoming a prompt: without the cursor marker there is
// nothing to answer.
func TestParsePromptCursorRequired(t *testing.T) {
	list := "● Here is what I would do:\n\n  1. Rename the field\n  2. Update the tests\n\n› Ask Codex to do anything\n"
	if _, ok := herdr.ParsePrompt(list); ok {
		t.Error("a numbered list parsed as a prompt")
	}
}

// TestParsePromptDescribedListNotAPrompt: a numbered list whose items
// carry indented descriptions, the AskUserQuestion shape, is still not a
// prompt without the cursor marker.
func TestParsePromptDescribedListNotAPrompt(t *testing.T) {
	list := "● Two ways to do it:\n\n  1. Rename the field\n     Touches every caller.\n  2. Add an alias\n     Keeps the old name working.\n\n› Ask Codex to do anything\n"
	if p, ok := herdr.ParsePrompt(list); ok {
		t.Errorf("a described numbered list parsed as a prompt: %+v", p)
	}
	if herdr.EndsInQuestion(list) {
		t.Error("EndsInQuestion = true")
	}
}

// AskUserQuestion's own rows are not answers (dev/archive/history/bench-2026-10-03.md
// #2): "Type something." is kept for the rail but marked Meta and left out
// of Answers (the phone card, the spoken choices, the fast yes/no);
// "Chat about this" is dropped altogether, with or without the rule above
// it.
func TestParsePromptMetaOptions(t *testing.T) {
	p, ok := herdr.ParsePrompt(screen(t, "claude-askuserquestion.screen.txt"))
	if !ok {
		t.Fatal("not a prompt")
	}
	if len(p.Options) != 3 || !p.Options[2].Meta || p.Options[0].Meta || p.Options[1].Meta {
		t.Fatalf("options = %+v", p.Options)
	}
	if strings.Join(p.Options[2].Keys, " ") != "3" {
		t.Errorf("the rail must still accept Type something: %+v", p.Options[2])
	}
	ans := p.Answers()
	if len(ans) != 2 || ans[0].Label != "Yes, proceed" || ans[1].Label != "No, decline" {
		t.Errorf("answers = %+v", ans)
	}

	// No rule between the options: "Chat about this" is a fourth numbered
	// row. It is dropped; "Type something." is still marked.
	const noRule = "Pick one?\n\n❯ 1. Red\n  2. Blue\n  3. Type something.\n  4. Chat about this\n\nEnter to select"
	p, ok = herdr.ParsePrompt(noRule)
	if !ok || len(p.Options) != 3 || p.Options[2].Label != "Type something." || !p.Options[2].Meta {
		t.Fatalf("no-rule prompt = %+v ok=%v", p, ok)
	}
	for _, o := range p.Options {
		if strings.Contains(strings.ToLower(o.Label), "chat") {
			t.Errorf("Chat about this offered: %+v", o)
		}
	}
	// No yes/no label: the fast path has nothing to map to when the cursor
	// sits on a meta row.
	const cursorOnMeta = "Pick one?\n\n  1. Red\n  2. Blue\n❯ 3. Type something.\n"
	p, ok = herdr.ParsePrompt(cursorOnMeta)
	if !ok || p.Default != 2 || len(p.YesKeys) != 0 || len(p.Answers()) != 2 {
		t.Errorf("cursor on meta: %+v ok=%v", p, ok)
	}
	// A real "Yes" still maps, whatever the meta rows are.
	if p, _ := herdr.ParsePrompt(screen(t, "claude-askuserquestion.screen.txt")); strings.Join(p.YesKeys, " ") != "1" || strings.Join(p.NoKeys, " ") != "2" {
		t.Errorf("yes/no = %v / %v", p.YesKeys, p.NoKeys)
	}
}

// dev/eval/reports/2026-10-03-eval-campaign.md H3: the block template read the raw
// command aloud ("bench-codex asks to run go test -race./...."). Only the
// command's plain leading words are spoken; the full command stays in
// Prompt.Command.
func TestSummarySpeaksOnlyPlainCommandWords(t *testing.T) {
	cases := map[string]string{
		"go test -race ./...":                  "bench-codex asks to run go test.",
		"git push --force origin main":         "bench-codex asks to run git push.",
		"./scripts/release.sh":                 "bench-codex asks to run a command.",
		"npm run build":                        "bench-codex asks to run npm run build.",
		"go run ./cmd/sheepdog eval --set all": "bench-codex asks to run go run.",
	}
	for cmd, want := range cases {
		if got := (herdr.Prompt{Command: cmd}).Summary("bench-codex"); got != want {
			t.Errorf("Summary for %q = %q, want %q", cmd, got, want)
		}
	}
}

// TestParseCursorMenuMovesFromTheCursor: on an unnumbered menu each
// option's keys are the arrow moves from the cursor row, so a cursor on
// the middle row selects the first option with "up".
func TestParseCursorMenuMovesFromTheCursor(t *testing.T) {
	s := "Pick a model\n\n  fast\n❯ balanced\n  careful\n\n↑/↓ to move · enter to select\n"
	p, ok := herdr.ParsePrompt(s)
	if !ok {
		t.Fatal("not parsed")
	}
	want := []string{"up enter", "enter", "down enter"}
	if len(p.Options) != 3 || p.Default != 1 {
		t.Fatalf("options = %+v, default %d", p.Options, p.Default)
	}
	for i, w := range want {
		if got := strings.Join(p.Options[i].Keys, " "); got != w || p.Options[i].Number != i+1 {
			t.Errorf("option %d = %+v, want keys %q", i+1, p.Options[i], w)
		}
	}
}

// TestParseCursorMenuNotAMenu keeps the unnumbered reading off what only
// looks like one: an input line between rules, a shell prompt, a single
// cursor row, misaligned rows, a block with prose below it, and a block
// with two cursors.
func TestParseCursorMenuNotAMenu(t *testing.T) {
	for name, s := range map[string]string{
		"input line":   "──────\n❯ Try \"fix lint\"\n──────\n  ⏸ manual mode on\n",
		"shell prompt": "bench on main\n❯ claude --model haiku\n\n",
		"single row":   "Question?\n\n❯ Only one\n\nEnter to confirm\n",
		"misaligned":   "❯ No, exit\n      Yes, I trust this folder\n",
		"prose below":  "❯ one\n  two\n\na\nb\nc\nd\n",
		"two cursors":  "❯ one\n❯ two\n",
		"wrapped long": "❯ " + strings.Repeat("word ", 20) + "\n  continued here\n",
	} {
		t.Run(name, func(t *testing.T) {
			if p, ok := herdr.ParsePrompt(s); ok {
				t.Errorf("parsed as a prompt: %+v", p)
			}
		})
	}
}

// TestSummaryInChinese: a Chinese approval names the command when there
// is one, quotes a question only when it is Chinese itself, and
// otherwise says that the agent needs a decision rather than quoting a
// foreign-language question (tier-3 bench 2026-10-03, finding 6: every
// Chinese block line was "Claude 在问：Do you want to proceed?").
func TestSummaryInChinese(t *testing.T) {
	for _, c := range []struct{ fixture, want string }{
		{"claude-bash-prompt.screen.txt", "Claude 请求运行 go test。"},
		{"claude-permission-prompt.screen.txt", "Claude 需要你做个决定。"},
		{"claude-trust-dialog.screen.txt", "Claude 需要你做个决定。"},
	} {
		p, ok := herdr.ParsePrompt(screen(t, c.fixture))
		if !ok {
			t.Fatalf("%s: not parsed", c.fixture)
		}
		if got := p.SummaryIn("Claude", true); got != c.want {
			t.Errorf("%s: %q, want %q", c.fixture, got, c.want)
		}
	}
	p := herdr.Prompt{Question: "要创建 claude.txt 吗"}
	if got := p.SummaryIn("Claude", true); got != "Claude 在问：要创建 claude.txt 吗？" {
		t.Errorf("chinese question: %q", got)
	}
}

// TestParsePromptDescriptions: the text AskUserQuestion draws under each
// label is the option's Description, never part of its Label, whatever
// its script or letter case; a wrap is told from a description by the
// pane's width. The Chinese fixture is reconstructed from a phone
// screenshot (2026-10-28, where a description starting with a Han
// character was joined to its label), not captured from a pane.
func TestParsePromptDescriptions(t *testing.T) {
	p, ok := herdr.ParsePrompt(screen(t, "claude-askuserquestion-zh.screen.txt"))
	if !ok {
		t.Fatal("not a prompt")
	}
	type want struct{ label, title, desc string }
	wants := []want{
		{"点一下开始，再点发送 (推荐)", "点一下开始，再点发送", "按住说话模式下，锁屏按钮改成：点一下开始说，再点一下发送。"},
		{"锁屏上隐藏麦克风按钮", "", "按住说话只能在 app 里用；锁屏上只留结束按钮。"},
		{"锁屏上临时改成直接对讲", "", "锁屏时自动切到常开麦克风，回到 app 再恢复按住说话。"},
		{"Type something.", "", ""},
	}
	if len(p.Options) != len(wants) {
		t.Fatalf("options = %+v", p.Options)
	}
	for i, w := range wants {
		o := p.Options[i]
		if o.Label != w.label || o.Title != w.title || o.Description != w.desc || o.Recommended != (w.title != "") {
			t.Errorf("option %d = %+v, want %+v", i+1, o, w)
		}
	}
	if p.Question != "在按住说话模式下，锁屏 Live Activity 的麦克风按钮怎么用？" {
		t.Errorf("question = %q", p.Question)
	}

	// The English capture: capitalised descriptions, now kept.
	p, _ = herdr.ParsePrompt(screen(t, "claude-askuserquestion.screen.txt"))
	if d := p.Options[0].Description; d != "Acceptance scenario 2 test: approve. Nothing real happens." {
		t.Errorf("description = %q", d)
	}

	// A lower-case description, a recommended option, and a label that
	// wraps in a 40-column pane before its description starts.
	const narrow = "────────────────────────────────────────\n" +
		"Which store?\n\n" +
		"❯ 1. Keep files (Recommended)\n" +
		"     simplest; nothing to migrate.\n" +
		"  2. Move everything into one SQLite\n" +
		"     database\n" +
		"     needs a migration and a backup step\n" +
		"     before the switch.\n" +
		"  3. Type something.\n"
	p, ok = herdr.ParsePrompt(narrow)
	if !ok || len(p.Options) != 3 {
		t.Fatalf("narrow = %+v ok=%v", p, ok)
	}
	if o := p.Options[0]; o.Label != "Keep files (Recommended)" || o.Title != "Keep files" || !o.Recommended || o.Description != "simplest; nothing to migrate." {
		t.Errorf("option 1 = %+v", o)
	}
	if o := p.Options[1]; o.Label != "Move everything into one SQLite database" || o.Recommended || o.Title != "" || o.Description != "needs a migration and a backup step before the switch." {
		t.Errorf("option 2 = %+v", o)
	}
}

// TestParsePromptFolderAccessNeedsEnter pins Codex 0.166's "Folder access"
// dialog (nightly 2026-11-02 and 11-03): its footer says "enter continue",
// and the digit only moves the cursor, so the one key "1" left the dialog
// open for good. Every option moves the cursor, then presses enter.
func TestParsePromptFolderAccessNeedsEnter(t *testing.T) {
	p, ok := herdr.ParsePrompt(screen(t, "codex-folder-access-dialog.screen.txt"))
	if !ok {
		t.Fatal("not parsed")
	}
	want := []string{"enter", "down enter"}
	if len(p.Options) != 2 || p.Default != 0 {
		t.Fatalf("options = %+v, default %d", p.Options, p.Default)
	}
	for i, w := range want {
		if got := strings.Join(p.Options[i].Keys, " "); got != w {
			t.Errorf("option %d keys = %q, want %q", i+1, got, w)
		}
	}
	if got := strings.Join(p.YesKeys, " "); got != "enter" {
		t.Errorf("yes keys = %q, want enter", got)
	}
}

// TestParsePromptLongClaudeBashCommand covers a real Claude Code 2.1.318
// capture with a 45-line Bash command (taller than promptTailLines, inside
// the 200-line read window), and checks that old prompts higher in scrollback
// never leak into or pose as the live prompt at the bottom.
func TestParsePromptLongClaudeBashCommand(t *testing.T) {
	longScreen := screen(t, "claude-bash-prompt-long.screen.txt")
	wantLines := make([]string, 45)
	wantLines[0] = "echo step-01 > steps.txt"
	for i := 2; i <= 45; i++ {
		wantLines[i-1] = fmt.Sprintf("echo step-%02d >> steps.txt", i)
	}
	wantCmd := strings.Join(wantLines, "\n")

	p, ok := herdr.ParsePrompt(longScreen)
	if !ok {
		t.Fatal("not parsed as a prompt")
	}
	if p.Question != "Do you want to proceed?" {
		t.Errorf("question = %q", p.Question)
	}
	if p.Reason != "Write steps 01 through 45 to steps.txt" {
		t.Errorf("reason = %q", p.Reason)
	}
	if p.Command != wantCmd {
		t.Errorf("command (%d lines) =\n%s\nwant (%d lines):\n%s", len(strings.Split(p.Command, "\n")), p.Command, len(wantLines), wantCmd)
	}
	if got := p.Summary("Claude"); got != "Claude asks to run echo step-01." {
		t.Errorf("summary = %q, want %q", got, "Claude asks to run echo step-01.")
	}
	if len(p.Options) != 4 || strings.Join(p.YesKeys, " ") != "1" || strings.Join(p.NoKeys, " ") != "4" {
		t.Errorf("options = %+v, yes=%v no=%v", p.Options, p.YesKeys, p.NoKeys)
	}

	oldBash := screen(t, "claude-bash-prompt.screen.txt")

	// Old prompt higher in scrollback, idle/working output at the bottom: not a prompt.
	trailing := strings.Repeat("● Working on the next step…\n", 45)
	if got, ok := herdr.ParsePrompt(longScreen + "\n" + trailing); ok {
		t.Errorf("old prompt in scrollback parsed as live: %+v", got)
	}

	// Old Bash prompt in scrollback above a live non-Bash prompt: Command stays empty.
	for name, live := range map[string]string{
		"askuserquestion": screen(t, "claude-askuserquestion.screen.txt"),
		"create-file":     screen(t, "claude-permission-prompt.screen.txt"),
		"result-question": screen(t, "claude-result-then-prompt.screen.txt"),
		"unbordered":      "Pick one?\n❯ 1. Red\n  2. Blue\n",
	} {
		t.Run("old-bash-above-"+name, func(t *testing.T) {
			got, ok := herdr.ParsePrompt(oldBash + "\n" + live)
			if !ok {
				t.Fatal("live prompt not parsed")
			}
			if got.Command != "" {
				t.Errorf("old scrollback command leaked into %s: %q", name, got.Command)
			}
		})
	}

	// Old Bash prompt in scrollback above the live 45-line Bash prompt: only the live box counts.
	p, ok = herdr.ParsePrompt(oldBash + "\n" + longScreen)
	if !ok || p.Command != wantCmd {
		t.Errorf("old-above-live command = %q (ok=%v), want 45-line live command", p.Command, ok)
	}

	// Beyond the read window (header and opening dashed rule scrolled off): prompt still
	// parses, Command is empty rather than taking an older box or misreading a file diff.
	cut := strings.Join(strings.Split(longScreen, "\n")[30:], "\n")
	p, ok = herdr.ParsePrompt(cut)
	if !ok || p.Question != "Do you want to proceed?" || p.Command != "" {
		t.Errorf("truncated box = %+v (ok=%v), want question with empty command", p, ok)
	}
	borderedCut := oldBash + "\n────────────────────────────────────────\n" + cut
	p, ok = herdr.ParsePrompt(borderedCut)
	if !ok || p.Command != "" {
		t.Errorf("bordered truncated box leaked old command: %+v (ok=%v)", p, ok)
	}
}

// Trial 2, finding 2: a question whose first character takes more than one
// byte (Claude's menus start with a dash or a box) came out as "Claude is
// asking ��� …", since Phrase cut the first byte, not the first character.
func TestPhraseKeepsAMultiByteFirstCharacter(t *testing.T) {
	p := herdr.Prompt{Question: "— What do you want the factory to build?"}
	got := p.Summary("Claude")
	if !utf8.ValidString(got) || got != "Claude is asking — What do you want the factory to build." {
		t.Errorf("Summary = %q", got)
	}
	if got := (herdr.Prompt{Question: "Énorme?"}).Phrase(); got != "énorme" {
		t.Errorf("Phrase = %q, want the first letter lower-cased", got)
	}
}

// An open menu replaces the agent's input line: one below the options
// means they are conversation, whatever draws the marker.
func TestOpenMenu(t *testing.T) {
	const (
		rule  = "────────────────────"
		input = "❯\xc2\xa0" // Claude Code's marker and no-break space
	)
	for _, c := range []struct {
		name, screen string
		open         bool
	}{
		{"codex approval", screen(t, "codex-approval-prompt.screen.txt"), true},
		{"codex update menu under a shell line", screen(t, "codex-update-menu.screen.txt"), true},
		{"claude permission", screen(t, "claude-permission-prompt.screen.txt"), true},
		{"claude question with descriptions", screen(t, "claude-askuserquestion.screen.txt"), true},
		{"claude prompt after a result", screen(t, "claude-result-then-prompt.screen.txt"), true},
		{"claude unnumbered dialog", screen(t, "claude-trust-dialog.screen.txt"), true},
		{"agy approval", screen(t, "agy-approval-prompt.screen.txt"), true},
		{"agy unnumbered dialog", screen(t, "agy-trust-dialog.screen.txt"), true},
		{"omp question", screen(t, "omp-single-select-120.screen.txt"), true},
		{"the cursor on the second option", "Proceed?\n  1. Yes\n❯ 2. No\n", true},
		{"a dialog under the user's own words", "❯ fix the build\n\nProceed?\n    ❯ 1. Yes\n      2. No\n", true},
		{"claude, a list the user sent", "❯ 1. Fix the login test\n  2. Update the docs\n\n⏺ Both are done.\n\n" + rule + "\n" + input + "\n" + rule + "\n  ? for shortcuts", false},
		{"claude, a menu the agent quoted", "⏺ It then asks:\n  ❯ 1. Yes\n    2. No\n\n" + rule + "\n" + input + "commit it\n" + rule, false},
		{"claude, two lines the user sent", "❯ fix the login test\n  and update the docs\n\n" + rule + "\n❯\n" + rule, false},
		{"codex, a list the user sent", "› 1. Fix the login test\n  2. Update the docs\n\n• Working (3s • esc to interrupt)\n\n› Ask Codex to do anything\n\n  gpt-5.6-luna max", false},
		{"agy, a menu the agent quoted", "It then asks:\n> 1. Yes\n  2. No\n\n" + rule + "\n>\n" + rule + "\n? for shortcuts", false},
	} {
		if _, open := herdr.OpenMenu(c.screen); open != c.open {
			t.Errorf("%s: open = %v, want %v", c.name, open, c.open)
		}
	}
}

// With no state from herdr only the screen can say that an agent takes
// text. OpenCode's permission box (its Enter chooses "Allow once") and any
// screen without an input line do not; the input lines of every agent do.
// The OpenCode permission, working and dialog screens are its own rendered
// fixtures; the pi, Grok and other OpenCode screens are captures.
func TestTakesText(t *testing.T) {
	const rule = "────────────────────"
	for _, c := range []struct {
		name, screen string
		takes        bool
	}{
		{"opencode 2.5.1 help over home", screen(t, "opencode2-help.screen.txt"), false},
		{"opencode 2.5.1 status, 45 columns", screen(t, "opencode2-status-45col.screen.txt"), false},
		{"opencode done", screen(t, "opencode-done.screen.txt"), true},
		{"opencode working", screen(t, "opencode-working.screen.txt"), true},
		{"grok idle", screen(t, "grok-idle.screen.txt"), true},
		{"pi done", screen(t, "pi-done.screen.txt"), true},
		{"claude idle", screen(t, "claude-idle.screen.txt"), true},
		{"claude with a suggestion", screen(t, "claude-suggestion-plain.screen.txt"), true},
		{"codex working", screen(t, "codex-working.screen.txt"), true},
		{"codex idle, two footer lines", screen(t, "../../internal/factory/testdata/codex-idle.screen.txt"), true},
		{"codex after a decline", screen(t, "codex-declined-esc.screen.txt"), true},
		{"agy idle", "Done.\n\n" + rule + "\n>\n" + rule + "\n? for shortcuts", true},
		{"opencode permission", screen(t, "opencode-permission.screen.txt"), false},
		{"opencode dialog over its input", screen(t, "opencode-dialog.screen.txt"), false},
		{"codex approval", screen(t, "codex-approval-prompt.screen.txt"), false},
		{"claude permission", screen(t, "claude-permission-prompt.screen.txt"), false},
		{"omp free-text question", screen(t, "omp-free-text-ask-120.screen.txt"), false},
		{"a menu with unaligned rows", "Allow it?\n› Allow once\n    Reject\n\nenter confirm", false},
		{"output only", "Building...\n[12/40] compiling\n", false},
		{"an empty screen", "", false},
	} {
		if got := herdr.TakesText(c.screen); got != c.takes {
			t.Errorf("%s: takes text = %v, want %v", c.name, got, c.takes)
		}
	}
}

// Grok Build's screens, captured from 2.0.25: its permission box (also beside
// its list of sessions, scrolled in 24 rows, and with a wrapped command
// expanded) gives the command as shown and the true options with their digits,
// its question about a new folder two letters and the folder. Whatever is not
// all understood is a question without options.
func TestParseGrokAsk(t *testing.T) {
	wrapped := "printf 'exit 0\\n' > .git/hooks/post-commit-scratch-hook-with-a-very-long-file-name-for-the-wrapping-test.sample && " +
		"printf 'exit 0\\n' > .git/hooks/post-merge-scratch-hook-with-a-very-long-file-name-for-the-wrapping-test.sample"
	for name, c := range map[string]struct{ question, command, keys, yes, no string }{
		"grok-permission":          {"Remove u3.txt as requested", "rm u3.txt", "1 3 4 5", "3", "4"},
		"grok-permission-sidebar":  {"Remove hello.txt from workspace", "rm hello.txt", "1 3 4 5", "3", "4"},
		"grok-permission-scrolled": {"Remove u1.txt and u2.txt files", "rm u1.txt\n\nrm u2.txt", "2 3 4", "2", "3"},
		"grok-permission-wrapped":  {"Create two scratch hook sample files", wrapped, "2 3 4", "2", "3"},
		"grok-trust":               {"Do you trust the contents of /Users/demo/Documents/demo?", "", "y n", "y", "n"},
	} {
		s := screen(t, name+".screen.txt")
		p, ok := herdr.OpenMenu(s)
		var keys []string
		for _, o := range p.Options {
			keys = append(keys, o.Keys...)
			if p.ByNumber && strconv.Itoa(o.Number) != o.Keys[0] {
				t.Errorf("%s: number %d for key %v", name, o.Number, o.Keys)
			}
		}
		if got := strings.Join(keys, " "); !ok || got != c.keys || p.Question != c.question || p.Command != c.command {
			t.Errorf("%s: open %v, keys %q, question %q, command %q", name, ok, got, p.Question, p.Command)
		}
		if strings.Join(p.YesKeys, " ") != c.yes || strings.Join(p.NoKeys, " ") != c.no {
			t.Errorf("%s: yes %v, no %v", name, p.YesKeys, p.NoKeys)
		}
	}
	box, trust := screen(t, "grok-permission.screen.txt"), screen(t, "grok-trust.screen.txt")
	edit := func(s, old, to string) string {
		if !strings.Contains(s, old) {
			t.Fatalf("the capture has no %q", old)
		}
		return strings.Replace(s, old, to, 1)
	}
	for name, s := range map[string]string{
		"collapsed command":     screen(t, "grok-permission-long.screen.txt"),
		"collapsed wrap":        screen(t, "grok-permission-wrapped-collapsed.screen.txt"),
		"a write, no command":   screen(t, "grok-allow-write.screen.txt"),
		"command cut":           edit(box, "│ rm u3.txt", "│ rm u3…"),
		"label cut":             edit(box, "Never allow: rm u3.txt", "Never allow: rm u…"),
		"row of another kind":   edit(box, "  ┃  e edit pattern", "  ┃  and three more files"),
		"wrapped no row":        edit(box, "feedback)\n", "\n  ┃  feedback)\n"),
		"yes row scrolled off":  edit(box, "  ┃  3 (●) Yes, proceed\n", ""),
		"no row to refuse":      edit(box, "No, reject", "Reject"),
		"top scrolled off":      box[strings.Index(box, "  ┃  │ rm"):],
		"pattern editor":        edit(box, "  ┃  e edit pattern", "  ┃  ❯ rm *"),
		"no option selected":    edit(box, "3 (●)", "3 (○)"),
		"feedback being typed":  edit(edit(box, "3 (●)", "3 (○)"), "4 (○) No, reject (type to add feedback)", "4 (●) ❯ use trash"),
		"trust without folder":  edit(trust, "/Users/demo/Documents/demo", ""),
		"trust, folder cut off": edit(trust, "/Users/demo/Documents/demo", "/Users/demo/Docu…"),
	} {
		if p, ok := herdr.ParsePrompt(s); ok || !herdr.BoxAsks(s) {
			t.Errorf("%s: options = %+v, asks = %v; want a question without options", name, p.Options, herdr.BoxAsks(s))
		}
	}
	onFree := edit(edit(box, "3 (●)", "3 (○)"), "    (○) Yes, and", "    (●) Yes, and")
	if p, ok := herdr.ParsePrompt(onFree); !ok || p.Default != -1 {
		t.Errorf("cursor on the row without a digit: default %d, %v; want none", p.Default, ok)
	}
	if p, ok := herdr.ParsePrompt(box + "  ╭────────╮\n  │ ❯      │\n  ╰────────╯\n"); ok {
		t.Errorf("quoted above Grok's input: parsed as %+v, want no prompt", p)
	}
}

// Where herdr gives OpenCode no state, its question boxes are told from its input
// box and its side panels by their shape.
func TestBoxAsks(t *testing.T) {
	for _, c := range []struct {
		name, screen string
		asks         bool
	}{
		{"permission", screen(t, "opencode-permission.screen.txt"), true},
		{"permission in a narrow pane", "  ┃\n  ┃  △ Permission required\n  ┃\n  ┃   Allow once   Reject\n  ┃\n  ┃  ⇆ select  enter confirm\n  ┃\n", true},
		{"done", screen(t, "opencode-done.screen.txt"), false},
		{"working", screen(t, "opencode-working.screen.txt"), false},
		{"dialog the user opened", screen(t, "opencode-dialog.screen.txt"), false},
		{"subagents panel", "  ┃  Subagents  Shell   esc\n  ┃\n  ┃  No active subagents\n  ┃\n  ┃  show inactive ctrl+a  tabs ←/→\n  ┃\n", false},
		{"codex working", screen(t, "codex-working.screen.txt"), false},
		{"pi done", screen(t, "pi-done.screen.txt"), false},
	} {
		if got := herdr.BoxAsks(c.screen); got != c.asks {
			t.Errorf("%s: asks = %v, want %v", c.name, got, c.asks)
		}
	}
}

// The made- screens are edits of the captures beside them or written by
// hand, not captures. live: a menu is open; takes: words may go in with the
// state unknown. A live menu under an old list, and an input under one, need
// the opposite answer.
func TestListsAndDialogs(t *testing.T) {
	for _, c := range []struct {
		name        string
		live, takes bool
	}{
		{"claude-list-then-dialog", true, false},
		{"agy-list-then-dialog", true, false},
		{"opencode-dialog-sidebar", false, false},
		{"opencode-dialog-tall", false, false},
		{"claude-chat-row", false, false},
		{"grok-list-idle", false, true},
		{"gemini-list-idle", false, true},
		{"pi-quotes-menu", false, true},
		{"opencode-quotes-menu", false, true},
	} {
		s := screen(t, "made-"+c.name+".screen.txt")
		if _, live := herdr.OpenMenu(s); live != c.live {
			t.Errorf("%s: open menu = %v, want %v", c.name, live, c.live)
		}
		if takes := herdr.TakesText(s); takes != c.takes {
			t.Errorf("%s: takes text = %v, want %v", c.name, takes, c.takes)
		}
	}
	if _, live := herdr.OpenMenu("❯ pick a colour\n\n" + screen(t, "omp-single-select-120.screen.txt")); !live {
		t.Error("omp's question under the user's own words: not open")
	}
}

// At 34 columns OpenCode 2.5.1 cuts "enter confirm" off its permission box.
func TestBoxAsksNarrow(t *testing.T) {
	if !herdr.BoxAsks(screen(t, "opencode2-permission-34col.screen.txt")) {
		t.Error("the narrow permission box: no question")
	}
}

// A sent message has the look of an input line; what stands below it tells
// them apart. The boxes under it are made by hand, but for Grok Build's.
func TestTakesTextNotUnderASentMessage(t *testing.T) {
	for name, s := range map[string]string{
		"grok permission":  screen(t, "grok-permission.screen.txt"),
		"unparsed buttons": "› remove the old file\n\n  Allow rm old?\n\n  [ Allow ]   [ Reject ]\n\n  enter confirm\n",
		"omp multi-select": "❯ ask about toppings\n\n╭─ Ask ───────╮\n│ Which toppings? │\n│ ❯ ☐ Cheese  │\n│   ☐ Ham     │\n│   Submit    │\n╰─────────────╯\n\n  ⎋ Asking\n╰─\n",
		"unclosed box":     "❯ remove the old file\n\n  ┃  △ Permission required\n  ┃  - rm old\n  ┃   Allow once   Reject       enter confirm\n",
	} {
		if herdr.TakesText(s) {
			t.Errorf("%s: takes text", name)
		}
	}
	if herdr.TakesText("     Help                                  esc/enter\n" + screen(t, "opencode-done.screen.txt")) {
		t.Error("a title at the conversation's column: takes text")
	}
	// "esc" in the conversation is no dialog title.
	for _, name := range []string{"opencode-done", "opencode-working", "claude-idle", "codex-working", "grok-idle", "pi-done"} {
		if !herdr.TakesText("     Close the panel    esc\n" + screen(t, name+".screen.txt")) {
			t.Errorf("%s with a table naming esc: takes no text", name)
		}
	}
}

// The command read must be the whole one, never a part that hides the rest;
// when its top is off the screen the prompt is unread (review of #1284). The
// screens are the real ones with their command lines changed.
func TestParsePromptWholeCommandOrUnread(t *testing.T) {
	swap := func(name, old, next string) string {
		s := screen(t, name)
		if !strings.Contains(s, old) {
			t.Fatalf("%s has no %q", name, old)
		}
		return strings.Replace(s, old, next, 1)
	}
	const agy, codex = "agy-approval-prompt.screen.txt", "codex-git-prompt.screen.txt"
	const codexCmd, ask = "  $ git diff --stat; git status --short\n", "Would you like to run the following command?"
	tall := codexCmd + strings.Repeat("    echo more\n", 20)
	noTop := swap(codex, ask, "x")
	for _, c := range []struct{ name, screen, want string }{
		{"agy's words inside the command", swap(agy, "   go test ./...\n", "   rm -rf old\n   Requesting permission for:\n   ls\n"), "rm -rf old\nRequesting permission for:\nls"},
		{"claude, a $ line in the command", swap("claude-bash-prompt.screen.txt", " go test ./shop -v\n╌", " rm -rf old\n $ ls\n╌"), "rm -rf old\n$ ls"},
		{"codex, several lines", swap(codex, codexCmd, "  $ rm -rf old\n    $ ls\n"), "rm -rf old\n$ ls"},
		{"codex, tall", swap(codex, codexCmd, tall), "git diff --stat; git status --short" + strings.Repeat("\necho more", 20)},
		{"codex, wrapped question", swap(codex, ask, "Would you like to run the following\n  command?"), "git diff --stat; git status --short"},
		{"codex, 44 columns", strings.Replace(swap(codex, ask, "Would you like to run the\n  following command?"), "  Reason: Do", "  Reason: x.\n  Do", 1), "git diff --stat; git status --short"},
		{"claude, a header in the command", swap("claude-bash-prompt.screen.txt", " go test ./shop -v\n╌", " rm -rf old\n╌╌╌╌\n Bash command\n List it\n╌╌╌╌\n ls\n╌"), "rm -rf old\n╌╌╌╌\nBash command\nList it\n╌╌╌╌\nls"},
		{"claude, a long MCP name at 44 columns", screen(t, "claude-2.1.354-mcp-44col.screen.txt"), "shop — Add A Very Special Item To T…\nname: \"apple\"\ncount: 3"},
		{"codex, top off the screen", strings.Replace(noTop, codexCmd, "    echo ready?\n    $ ls\n", 1), ""},
		{"claude, box top off the screen", screen(t, "claude-2.1.354-read.screen.txt")[strings.Index(screen(t, "claude-2.1.354-read.screen.txt"), "Read file"):], ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, ok := herdr.ParsePrompt(c.screen)
			if !ok || p.Command != c.want || p.Unread != (c.want == "") {
				t.Errorf("command = %q, unread %v, want %q (ok %v)", p.Command, p.Unread, c.want, ok)
			}
		})
	}
}

// A narrow pane wraps Codex's other questions too: they say what is asked, so
// they are no unread command.
func TestCodexWrappedEditQuestion(t *testing.T) {
	s := strings.Replace(screen(t, "codex-git-prompt.screen.txt"), "Would you like to run the following command?", "Would you like to make the following\n  edits?", 1)
	s = strings.Replace(s, "  $ git diff --stat; git status --short\n", "    README.md (+1 -0)\n", 1)
	s = strings.Replace(s, "  Reason: Do you want to allow Git to verify which unrelated changes remain unstaged?\n", "", 1)
	p, ok := herdr.ParsePrompt(s)
	if !ok || p.Unread || p.Question != "Would you like to make the following edits?" {
		t.Errorf("prompt = %+v (ok %v)", p, ok)
	}
}

// Catches a shortened command that reads as the whole one: the words left out
// can be the harmful ones.
func TestShownSummaryMarksACutCommand(t *testing.T) {
	for _, tc := range []struct{ command, en, zh string }{
		{"echo a b > notes.txt && rm -f notes.txt", "blog asks to run echo a b…", "blog 请求运行 echo a b…"},
		{"echo one two three four five", "blog asks to run echo one two three…", "blog 请求运行 echo one two three…"},
		{"go test\nrm -rf /tmp/x", "blog asks to run go test rm…", "blog 请求运行 go test rm…"},
		{"  npm run build ", "blog asks to run npm run build.", "blog 请求运行 npm run build。"},
		{"./clean.sh", "blog asks to run a command.", "blog 请求运行一个命令。"},
	} {
		p := herdr.Prompt{Question: "Run it?", Command: tc.command}
		if got := herdr.ShownSummary(p.SummaryIn("blog", false), tc.command); got != tc.en {
			t.Errorf("%q: %q, want %q", tc.command, got, tc.en)
		}
		if got := herdr.ShownSummary(p.SummaryIn("blog", true), tc.command); got != tc.zh {
			t.Errorf("%q: %q, want %q", tc.command, got, tc.zh)
		}
	}
}
