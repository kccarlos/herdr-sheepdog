package docscheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// The user-facing docs: the README, the community files, everything in
// docs/ except dev, and the iPhone app's README (ios/README.md). Developer docs describe commands that change with
// the code and are not held to this check.
func userDocs(t testing.TB, root string) []string {
	t.Helper()
	files := []string{"README.md", "CONTRIBUTING.md", "SECURITY.md", "ios/README.md"}
	entries, err := os.ReadDir(filepath.Join(root, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			files = append(files, filepath.Join("docs", e.Name()))
		}
	}
	return files
}

var (
	fenceLineRe = regexp.MustCompile("^\\s*(```|~~~)\\s*([A-Za-z]*)")
	codeSpanRe  = regexp.MustCompile("`([^`\n]+)`")
	envAssignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=\S*$`)
	wordRe      = regexp.MustCompile(`^[a-z][a-z-]*$`)
	cmdLineRe   = regexp.MustCompile(`^\s*(?:[$>] )?(.*)$`)
)

type docCommand struct {
	file   string
	text   string
	inline bool // from an inline code span, not a fenced block
}

// commandsIn returns every `sheepdog …` command a doc shows: lines of its
// shell code blocks, and inline code spans that start with "sheepdog ".
func commandsIn(file, md string) []docCommand {
	md = strings.ReplaceAll(md, "~/.local/bin/sheepdog ", "sheepdog ")
	var out []docCommand
	var inline []string
	add := func(line string, isInline bool) {
		// cut a trailing comment and split pipelines and lists
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		for _, seg := range regexp.MustCompile(`\s*(?:\|\||&&|\||;)\s*`).Split(line, -1) {
			f := strings.Fields(seg)
			for len(f) > 0 && envAssignRe.MatchString(f[0]) {
				f = f[1:]
			}
			if len(f) > 0 && f[0] == "sheepdog" {
				out = append(out, docCommand{file, strings.Join(f, " "), isInline})
			}
		}
	}
	var prose strings.Builder
	fence, shell := "", false
	for _, line := range strings.Split(md, "\n") {
		if m := fenceLineRe.FindStringSubmatch(line); m != nil {
			if fence == "" {
				fence = m[1]
				switch m[2] {
				case "sh", "bash", "shell", "zsh", "console", "":
					shell = true
				default:
					shell = false
				}
			} else if m[1] == fence {
				fence = ""
			}
			continue
		}
		switch {
		case fence == "":
			prose.WriteString(line + "\n")
		case shell:
			add(cmdLineRe.FindStringSubmatch(line)[1], false)
		}
	}
	for _, m := range codeSpanRe.FindAllStringSubmatch(prose.String(), -1) {
		if strings.HasPrefix(m[1], "sheepdog ") {
			inline = append(inline, strings.ReplaceAll(m[1], `\|`, "|"))
		}
	}
	for _, l := range inline {
		add(l, true)
	}
	return out
}

// siteCommands returns the commands the website's own pages show: a cmd_
// string is a copy box, any other string prose. Unlike a doc, a string is
// judged in full, so a typo in a code span counts. Templates hold no commands.
func siteCommands(t testing.TB, root string) []docCommand {
	t.Helper()
	var out []docCommand
	files, _ := filepath.Glob(filepath.Join(root, "site/lang/*/*.json"))
	templates, _ := filepath.Glob(filepath.Join(root, "site/templates/*.html"))
	for _, path := range append(files, templates...) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, _ := filepath.Rel(root, path)
		if strings.HasSuffix(path, ".html") {
			if strings.Contains(string(raw), "<code") {
				t.Errorf("%s: <code> in a template; put the command in site/lang, where it is checked", file)
			}
			continue
		}
		texts := map[string]string{}
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for key, text := range texts {
			if strings.HasPrefix(key, "cmd_") {
				text = "```sh\n" + text + "\n```"
			}
			for _, c := range commandsIn(file+" "+key, text) {
				c.inline = false
				out = append(out, c)
			}
		}
	}
	return out
}

var (
	binOnce sync.Once
	binDir  string
	binPath string
	binErr  error
)

// TestMain removes the binary sheepdogBinary built, which outlives any
// one test (t.TempDir would go with the first test that asked for it).
func TestMain(m *testing.M) {
	code := m.Run()
	if binDir != "" {
		_ = os.RemoveAll(binDir)
	}
	os.Exit(code)
}

// sheepdogBinary builds the CLI once per test run.
func sheepdogBinary(t testing.TB, root string) string {
	t.Helper()
	binOnce.Do(func() {
		dir, err := os.MkdirTemp("", "docscheck")
		if err != nil {
			binErr = err
			return
		}
		binDir = dir
		binPath = filepath.Join(dir, "sheepdog")
		cmd := exec.Command("go", "build", "-o", binPath, "./cmd/sheepdog")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			binErr = &buildError{string(out), err}
		}
	})
	if binErr != nil {
		t.Fatalf("building sheepdog: %v", binErr)
	}
	return binPath
}

type buildError struct {
	out string
	err error
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// help runs `sheepdog args... --help` in a throwaway HOME and returns its output.
func help(t testing.TB, bin string, args ...string) string {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command(bin, append(args, "--help")...)
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home + "/.config", "XDG_DATA_HOME=" + home + "/.local/share", "PATH=/usr/bin:/bin"}
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	_ = cmd.Run() // some commands exit non-zero on --help; only the text matters
	return buf.String()
}

var topLevelRe = regexp.MustCompile(`(?m)^  ([a-z][a-z-]*) {2,}\S`)

// TestDocCommandsExist checks that every `sheepdog …` command in the user
// docs and on the website names a real subcommand and only flags (and action words such as
// `clear` or `install`) that the subcommand's own --help prints.
//
// slow: builds and links the real CLI (over 2 s of its time); each --help then runs once, about 15 ms each.
func TestDocCommandsExist(t *testing.T) {
	root := repoRoot(t)
	bin := sheepdogBinary(t, root)
	top := help(t, bin)
	commands := map[string]bool{"help": true}
	for _, m := range topLevelRe.FindAllStringSubmatch(top, -1) {
		commands[m[1]] = true
	}
	if len(commands) < 15 {
		t.Fatalf("parsed only %d commands from `sheepdog --help`:\n%s", len(commands), top)
	}
	if strings.Contains(top, "sheepdog dev") {
		commands["dev"] = true
	}
	helps := map[string]string{"": top}
	helpOf := func(sub string) string {
		if _, ok := helps[sub]; !ok {
			helps[sub] = help(t, bin, sub)
		}
		return helps[sub]
	}
	checked := 0
	for _, file := range userDocs(t, root) {
		raw, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range commandsIn(file, string(raw)) {
			if len(strings.Fields(c.text)) < 2 {
				continue
			}
			checked++
			for _, p := range problemsIn(c, commands, helpOf) {
				t.Error(p)
			}
		}
	}
	site := siteCommands(t, root)
	for _, c := range site {
		for _, p := range problemsIn(c, commands, helpOf) {
			t.Error(p)
		}
	}
	if len(site) < 8 {
		t.Errorf("only %d sheepdog commands found on the website; is the extraction broken?", len(site))
	}
	if checked < 20 {
		t.Errorf("only %d sheepdog commands found in the user docs; is the extraction broken?", checked)
	}
	t.Logf("checked %d commands in the user docs against %d subcommands' --help", checked, len(helps)-1)
}

// problemsIn says what is wrong with one command of a doc: helpOf gives a
// subcommand's --help, or the top-level one for "".
func problemsIn(c docCommand, commands map[string]bool, helpOf func(sub string) string) []string {
	f := strings.Fields(c.text)
	sub := f[1]
	if strings.HasPrefix(sub, "-") {
		sub = ""
	}
	if sub != "" && !commands[sub] {
		// Prose quotes program output in code spans ("sheepdog is not
		// running"), so a span is judged only when it reads as a command:
		// its second word is a command or a flag. docs/commands.md, the
		// reference, is judged in full, as is every fenced block.
		if c.inline && c.file != "docs/commands.md" {
			return nil
		}
		return []string{fmt.Sprintf("%s: `%s`: %q is not a sheepdog command (see `sheepdog --help`)", c.file, c.text, sub)}
	}
	text := helpOf(sub)
	var out []string
	for i, tok := range f[2:] {
		if strings.HasPrefix(tok, "-") {
			flag, _, _ := strings.Cut(tok, "=")
			if flag == "--help" || flag == "-h" || flag == "--" {
				continue
			}
			if !regexp.MustCompile(`(^|[\s\[|(,])` + regexp.QuoteMeta(flag) + `($|[\s\]|),=<])`).MatchString(text) {
				out = append(out, fmt.Sprintf("%s: `%s`: flag %s is not in `sheepdog %s --help`", c.file, c.text, flag, sub))
			}
		} else if i == 0 && wordRe.MatchString(tok) && sub != "" {
			if !regexp.MustCompile(`\b` + tok + `\b`).MatchString(text) {
				out = append(out, fmt.Sprintf("%s: `%s`: %q is not mentioned in `sheepdog %s --help`", c.file, c.text, tok, sub))
			}
		}
	}
	return out
}

// A flag that only the top-level help mentions, for another subcommand, is
// not a flag of this one.
func TestFlagMustBeInItsOwnHelp(t *testing.T) {
	helps := map[string]string{
		"":     "  logs   print the log (-f to follow)\n  stop   stop the daemon\n",
		"stop": "usage: sheepdog stop [--config PATH]\n",
	}
	for text, want := range map[string]int{"sheepdog stop --config x": 0, "sheepdog stop -f": 1} {
		got := problemsIn(docCommand{file: "README.md", text: text}, map[string]bool{"stop": true}, func(sub string) string { return helps[sub] })
		if len(got) != want {
			t.Errorf("%s: problems %q, want %d", text, got, want)
		}
	}
}

// TestCommandExtraction pins how commands are pulled out of Markdown.
func TestCommandExtraction(t *testing.T) {
	md := "Run `sheepdog status --json` or `sheepdog logs -f` here.\n\n```sh\n$ GEMINI_API_KEY=k sheepdog demo --no-open  # note\nherdr plugin install x | tee y\nsheepdog doctor --report | pbcopy\n```\n\n```toml\nsheepdog nope\n```\n\nOutput: `sheepdog is not running`.\n"
	var got []string
	for _, c := range commandsIn("x.md", md) {
		got = append(got, c.text)
	}
	want := []string{"sheepdog demo --no-open", "sheepdog doctor --report", "sheepdog status --json", "sheepdog logs -f", "sheepdog is not running"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
