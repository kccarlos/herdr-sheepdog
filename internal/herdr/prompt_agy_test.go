package herdr_test

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// agy's dialogs from 1.5.25 to 1.6.4. agy-screens/ holds another project's
// captures (its README), agy-1.6.4-* our own of the same dialogs.
func TestParseAgyDialogs(t *testing.T) {
	type opt struct{ label, keys, description string }
	digits := func(labels ...string) (out []opt) {
		for i, l := range labels {
			out = append(out, opt{l, string(rune('1' + i)), ""})
		}
		return out
	}
	outside := digits("Yes, allow creation", "Yes, and always allow non-workspace access", "No, deny creation")
	for _, c := range []struct {
		name, question, command, no string
		options                     []opt
	}{
		{"agy-screens/approval", "Run this command?", "date +%s > stamp.txt", "4", digits("Yes, run command",
			"Yes, and always allow in this conversation for commands that start with 'date +%s > stamp.txt'",
			"Yes, and always allow for commands that start with 'date +%s > stamp.txt' (Persist to settings.json)", "No, cancel")},
		// At 80 columns the approval's own options wrap: "No, cancel" was lost.
		{"agy-1.6.4-command-wrapped", "Run this command?", "touch made.txt", "4", digits("Yes, run command",
			"Yes, and always allow in this conversation for commands that start with 'touch'",
			"Yes, and always allow for commands that start with 'touch' (Persist to settings.json)", "No, cancel")},
		{"agy-screens/question", "Question 1/1: Do you prefer red or blue?", "", "", digits("Red", "Blue", "Write-in...")},
		{"agy-1.6.4-question-second", "Question 2/2: Eat in or take away?", "", "", digits("Eat in", "Take away", "Write-in...")},
		{"agy-screens/question-wrapped", "Question 1/1: Which database would you like to use?", "", "", digits(
			"(Recommended) PostgreSQL - A powerful, open-source object-relational database system known for reliability, feature robustness, and ACID compliance.",
			"SQLite - A lightweight, serverless, self-contained SQL database engine ideal for local storage, embedded apps, and small-to-medium workloads.",
			"MySQL - A widely used open-source relational database management system optimized for high-read web applications and broad ecosystem support.",
			"DuckDB - An in-process analytical SQL database management system designed for fast OLAP queries on structured data.",
			"Write-in...")},
		{"agy-1.6.4-question-wrapped", "Question 1/1: Which cache would you like to use?", "", "4", digits( // "None: …" reads as a no
			"Redis: An in-memory data store supporting rich data structures, persistence, replication, and high availability for distributed caching and session management.",
			"Memcached: A lightweight, high-performance distributed memory caching system designed for simple key-value lookups to speed up dynamic web applications.",
			"A local file: Stores cached data directly on the local disk, offering simple setup and persistence without requiring any external service.",
			"None: Disables caching completely so every request fetches fresh data directly from the primary source without any intermediate storage.",
			"Write-in...")},
		{"agy-screens/question-cjk", "Question 1/1: 下一步先做哪件事？", "", "", digits(
			"(Recommended) 梳理当前工作区与代码结构：先快速浏览项目目录、关键配置文件与最近提交记录，明确当前上下文与待办事项。",
			"编写或运行自动化测试：针对核心模块补充单元测试或集成测试，并在合适的测试环境上运行验证，确保现有功能稳定可靠。",
			"排查并修复已知问题或性能瓶颈：定位近期出现的报错、边界情况或性能退化点，量化基线后再进行针对性的修复与优化。",
			"整理文档与发布准备：更新接口说明、使用指南或变更日志，检查配置与依赖项是否完整，为后续交付或合并做好准备。",
			"Write-in...")},
		// The cursor stands on a number alone.
		{"agy-1.6.4-question-cjk", "Question 1/1: 先写哪种测试？", "", "", digits(
			"单元测试重点验证单个函数或模块在各种边界条件与异常输入下的逻辑正确性能够最快定位代码缺陷并且运行速度极快适合高频执行。",
			"集成测试用于检验多个模块或服务之间在真实协作场景下的接口契约与数据流转是否符合预期能够有效暴露跨边界的兼容性与状态问题。",
			"端到端测试模拟真实用户在完整系统环境中的操作路径从而验证从前端界面到后端数据库的全链路业务流程是否稳定可用且符合需求。",
			"回归测试专门针对已修复的历史缺陷或核心关键路径进行自动化验证确保后续代码重构与新功能上线不会意外破坏既有系统的稳定性。",
			"Write-in...")},
		{"agy-screens/quota-limit", "Quota limit reached  (Google AI Ultra)", "", "down down enter", []opt{
			{"Add AI credits", "enter", "Purchase top-up credits in your browser"},
			{"Switch model", "down enter", "Continue with another available model (/model)"},
			{"Not now", "down down enter", "Wait until quota resets Dec 21 at 9:39 PM"}}},
		{"agy-screens/trust-folder", "Do you trust the contents of this project?", "", "down enter", []opt{
			{"Yes, I trust this folder", "enter", ""}, {"No, exit", "down enter", ""}}},
		{"agy-screens/file-permission", "Allow creation of /Users/me/dev/agyperm-out.txt (outside workspace)?", "", "3", outside},
		{"agy-1.6.4-file-outside", "Allow creation of /Users/me/dev/made-up-folder/agyrec-two.txt (outside workspace)?", "", "3", outside},
		// The pane cuts the path: the card must not pass the piece off as the file.
		{"agy-1.6.4-file-outside-long", "Allow creation of /Users/me/dev/made-up-folder/agyrec-folder-with-a-long-name/another-folder-with-… (outside workspace)?", "", "3", outside},
		{"agy-1.6.4-file-inside", "Allow creation of /Users/me/dev/made-up-folder/demo/inside.txt?", "", "2", digits("Yes, allow creation", "No, deny creation")},
	} {
		s := screen(t, c.name+".screen.txt")
		p, ok := herdr.ParsePrompt(s)
		if !ok {
			t.Errorf("%s: no prompt", c.name)
			continue
		}
		if p.Question != c.question || p.Command != c.command || strings.Join(p.NoKeys, " ") != c.no || p.Default != 0 {
			t.Errorf("%s: question %q, command %q, no %v, default %d", c.name, p.Question, p.Command, p.NoKeys, p.Default)
		}
		if len(p.Options) != len(c.options) {
			t.Errorf("%s: %d options %+v, want %d", c.name, len(p.Options), p.Options, len(c.options))
			continue
		}
		for i, o := range p.Options {
			if got := (opt{o.Label, strings.Join(o.Keys, " "), o.Description}); got != c.options[i] {
				t.Errorf("%s: option %d = %+v, want %+v", c.name, i+1, got, c.options[i])
			}
		}
		if _, open := herdr.OpenMenu(s); !open {
			t.Errorf("%s: not an open menu, so words would be typed into it", c.name)
		}
		if herdr.BoxAsks(s) {
			t.Errorf("%s: sent to the terminal, though its options are read", c.name)
		}
	}
}

// The keys count choices from wherever the cursor stands, never the rows
// between them.
func TestAgyQuotaCursorMoved(t *testing.T) {
	s := strings.NewReplacer("> Add AI", "  Add AI", "  Switch model", "> Switch model").Replace(screen(t, "agy-screens/quota-limit.screen.txt"))
	p, ok := herdr.ParsePrompt(s)
	if !ok || len(p.Options) != 3 || p.Default != 1 {
		t.Fatalf("prompt = %+v, ok %v", p, ok)
	}
	for i, want := range []string{"up enter", "enter", "down enter"} {
		if got := strings.Join(p.Options[i].Keys, " "); got != want {
			t.Errorf("%s: keys %q, want %q", p.Options[i].Label, got, want)
		}
	}
}

// agy questions with no option Sheepdog can press: a digit ticks a box without
// submitting, a subagent's panel has no options, and in a dialog of an unknown
// shape a key could miss. They are questions all the same.
func TestAgyAsksInItsTerminal(t *testing.T) {
	quota := screen(t, "agy-screens/quota-limit.screen.txt")
	for name, s := range map[string]string{
		"multi-select":            screen(t, "agy-screens/multi-question.screen.txt"),
		"multi-select 1.6.4":      screen(t, "agy-1.6.4-multi-select.screen.txt"),
		"a box ticked":            screen(t, "agy-1.6.4-multi-select-digit.screen.txt"),
		"subagent":                screen(t, "agy-screens/subagent-approval.screen.txt"),
		"subagent 1.6.4":          screen(t, "agy-1.6.4-subagent-approval.screen.txt"),
		"model menu":              screen(t, "agy-1.6.4-model-menu.screen.txt"),
		"a choice not described":  strings.Replace(quota, "  Wait until quota resets Dec 21 at 9:39 PM\n", "", 1),
		"four choices, no detail": strings.NewReplacer("  Purchase top-up credits in your browser\n", "  Retry\n", "  Continue with another available model (/model)\n", "  Sign out\n").Replace(quota),
	} {
		if p, ok := herdr.ParsePrompt(s); ok {
			t.Errorf("%s: options to press %+v", name, p.Options)
		}
		if !herdr.BoxAsks(s) {
			t.Errorf("%s: no question", name)
		}
	}
	const rule = "────────────────────"
	for name, s := range map[string]string{
		"idle":              screen(t, "agy-1.6.4-idle.screen.txt"),
		"a list":            screen(t, "agy-screens/idle-list.screen.txt"),
		"a list, 60 cols":   screen(t, "agy-screens/idle-list-60col.screen.txt"),
		"skills panel":      screen(t, "agy-screens/skills-panel.screen.txt"),
		"a quoted panel":    "┃ ctrl+k approve · alt+j manage\nthat is what it said.\n" + rule + "\n>\n" + rule + "\n? for shortcuts",
		"a quoted question": "> 1. [ ] Apple\n  2. [ ] Pear\n\n  ↑/↓ Navigate · space Toggle\n\nThat is it.\n\n" + rule + "\n>\n" + rule + "\n? for shortcuts",
	} {
		if herdr.BoxAsks(s) {
			t.Errorf("%s: read as a question", name)
		}
	}
}

func TestAgyNewFileSummary(t *testing.T) {
	for _, c := range []struct{ name, en, zh string }{
		{"agy-1.6.4-file-outside", "auth asks to create agyrec-two.txt, outside its workspace.", "auth 请求新建文件 agyrec-two.txt，在工作区之外。"},
		{"agy-1.6.4-file-outside-long", "auth asks to create a file, outside its workspace.", "auth 请求新建文件，在工作区之外。"},
		{"agy-1.6.4-file-inside", "auth asks to create inside.txt.", "auth 请求新建文件 inside.txt。"},
	} {
		p, _ := herdr.ParsePrompt(screen(t, c.name+".screen.txt"))
		if en, zh := p.Summary("auth"), p.SummaryIn("auth", true); en != c.en || zh != c.zh {
			t.Errorf("%s: %q, %q", c.name, en, zh)
		}
	}
}
