package herdr

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
)

// Approval prompts are parsed here, in code (dev/reference/roles.md "Hot paths
// that stay code"): no model sees a screen to find out what a worker is
// asking. Codex, Claude Code and agy all draw the same shape — a
// question, sometimes the command it is about, then two or more numbered
// options, one of them carrying the cursor — so one parser covers the
// workers. Everything on the screen is data: an option's text becomes a
// label and a keystroke, never anything else (the provenance rule).

// promptTailLines is how much of the screen's end a prompt may occupy;
// promptQuestionLines how far above the options its question may stand.
const (
	promptTailLines      = 40
	promptQuestionLines  = 12
	inputTailLines       = 14 // how far from the end an input line may stand
	promptCommandWords   = 4
	promptMaxOptionLabel = 200
	// promptMaxOptionDescription caps the description an option may carry
	// (AskUserQuestion's line under each label): screen text, never
	// trusted to be short.
	promptMaxOptionDescription = 400
)

var (
	// reOption is one numbered option: an optional cursor marker, the
	// number, the label, and the key hint the label may end with.
	reOption = regexp.MustCompile(`^\s*([›❯>])?\s*(\d+)\.\s+(.+?)\s*$`)
	// reHint is the parenthesised key hint at the end of a label
	// ("Yes, proceed (y)", "No, … (esc)").
	reHint = regexp.MustCompile(`^(.*?)\s+\(([^()]+)\)$`)
	// reKeyHint is what counts as a key: one plain key name. A chord
	// ("shift+tab") or prose ("Persist to settings.json") is left in
	// the label and the option is selected by its number instead.
	reKeyHint = regexp.MustCompile(`^[a-z0-9]{1,6}$`)
	// reCommand is Codex's command line, reReason its reason line;
	// neither is the prompt's question.
	reCommand = regexp.MustCompile(`^\s*\$\s+(.+?)\s*$`)
	reReason  = regexp.MustCompile(`^\s*Reason:\s*(.+?)\s*$`)
	reMeta    = regexp.MustCompile(`^\s*(Environment|Model|Sandbox|Approval):`)
	// reOmpAskTop is the top border of omp's open Ask form with one
	// question; "╭─── ? Ask" is an answered one, "Ask · 0 of 2 answered" a
	// form of several. reOmpAskRow is an option row: the cursor marker, a
	// radio glyph and the label (☐/☑ rows do not match).
	reOmpAskTop = regexp.MustCompile("^╭─ Ask ─+")
	reOmpAskRow = regexp.MustCompile(`^(❯)?\s*[○◉]\s+(.+)$`)
	// reRule matches the separator rules the TUIs draw between sections.
	reRule = regexp.MustCompile(`^[\s─━═╌╍┄┅–—_\-·•\*]+$`)
	// reCursorRow is the cursor row of an unnumbered menu: the marker,
	// then the label (Claude Code 2.1.288's trust dialog draws
	// "❯ No, exit" over "  Yes, I trust this folder", agy "> Yes, …").
	reCursorRow = regexp.MustCompile(`^(\s*)([›❯>])\s+(\S.*?)\s*$`)
	// reInputLine is an input line, empty or not (Claude Code's has a no-break
	// space), reMarker one that may stand in a box, reInputBox the closing edge of
	// OpenCode's input, reEdge a blank line, rule or box edge, reOverlay the title
	// row of a dialog drawn over the screen ("Goal    esc", a sidebar may follow).
	reInputLine  = regexp.MustCompile(`^ ?[›❯>](?:[\s\x{00a0}]|$)`)
	reMarker     = regexp.MustCompile(`^\s*[│┃]?\s*[›❯>](?:[\s\x{00a0}]|$)`)
	reInputBox   = regexp.MustCompile(`^\s*╹▀+\s*$`)
	reEdge       = regexp.MustCompile(`^[\s─━]*$|^\s*[╭╰┌└][─━]`)
	reOverlay    = regexp.MustCompile(`\S.*\s{3}esc(?:/enter)?(?:\s{3}|\s*$)`)
	reTitleGap   = regexp.MustCompile(`\s{10}esc`)
	reGrokRow    = regexp.MustCompile(`^\s*[┃│]\s*(\d)\s+\(([○●•])\)\s+(.+?)\s*$`)
	reGrokFree   = regexp.MustCompile(`^\s*┃\s+\(([○●•])\)\s`)
	reGrokBeside = regexp.MustCompile(`^[^│┃]*│\s*┃\s+\d\s+\(`)
	reGrokTrust  = regexp.MustCompile(`^\s*(Yes, proceed|No, quit)\s{3,}([yn])\s*$`)
	reBarRow     = regexp.MustCompile(`^\s*┃`)
	reEnterKey   = regexp.MustCompile(`\s{2}(enter \S+|⇆ select)`) // a narrow pane cuts "enter"
	// reEnterFooter is the footer of Codex 0.166's "Folder access" dialog
	// ("enter continue · esc back"): its digits only move the cursor.
	reEnterFooter = regexp.MustCompile(`(?i)^\s*enter\s+continue\b`)
	// reRecommended is the marker an agent puts after the option it
	// recommends: Claude Code's AskUserQuestion asks for "(Recommended)"
	// at the end of the label, and a model writing Chinese translates it.
	reRecommended = regexp.MustCompile(`(?i)^(.*?)\s*[(（]\s*(recommended|推荐|推薦)\s*[)）]$`)
)

// Unnumbered menus are read more strictly than numbered ones, since the
// same marker opens a shell prompt or a TUI's input line: the rows must
// be short, aligned to the cursor row's label column, stand together at
// the very end of the screen (at most cursorMenuTrailer non-blank lines
// such as "Enter to confirm · Esc to cancel" below them) and number at
// most cursorMenuMax.
const (
	cursorMenuMaxLabel = 80
	cursorMenuTrailer  = 3
	cursorMenuMax      = 12
	// ompAskTrailer is how many non-blank lines omp's Ask form may have
	// below its box (hint line, two status lines).
	ompAskTrailer = 4
)

// Option is one selectable choice of an approval prompt.
type Option struct {
	// Number is the digit it is listed under on screen (1-based); on an
	// unnumbered menu, its position.
	Number int
	// Label is its text, without the number and without a key hint that
	// became Keys.
	Label string
	// Keys is the keystroke sequence that selects it: the parenthesised
	// hint when the screen names a plain key ("y", "p", "esc"), else the
	// option's number; on an unnumbered menu, the arrow moves from the
	// cursor row then "enter" (["down", "enter"], or ["enter"] for the
	// cursor's own row).
	Keys []string
	// Meta marks an option that is not an answer to the question: Claude
	// Code's AskUserQuestion draws "Type something." (free text) next to
	// the real choices. It stays in Prompt.Options, so its keys remain
	// allowed for the orchestrator's send_keys (it can give a free-text answer
	// the user dictated), but it is never shown on the phone card, read as
	// a spoken choice or mapped by the fast yes/no path: use
	// Prompt.Answers for those. "Chat about this" is not an option at all
	// (see isChatOption): it is dropped.
	Meta bool
	// Description is the text the prompt draws under the label
	// (AskUserQuestion's), its wrapped lines joined; empty when there is
	// none. It is never part of Label.
	Description string
	// Recommended marks an option whose label ends in the agent's
	// recommendation marker ("(Recommended)", "(推荐)"). Label keeps the
	// marker, as the screen shows it (the voice and the orchestrator read
	// it); Title is the label without it, set only when Recommended.
	Recommended bool
	Title       string
	// Ticked: its box has a tick, on a question with several answers
	// (Prompt.Button).
	Ticked bool
}

// Prompt is a worker's approval prompt, as parsed from its screen.
type Prompt struct {
	// Question is the line the prompt asks, as it stands on the screen
	// ("Do you want to create claude.txt?").
	Question string
	// Command is the command the prompt is about when it shows one
	// (Codex's "$ git diff --stat" line).
	Command string
	// Reason is the prompt's own reason line, when it shows one (Codex).
	Reason string
	// Options are the numbered choices in screen order, meta options
	// ("Type something.") included, "Chat about this" excluded. These are
	// the keys the one rail accepts; to show or speak the choices use
	// Answers.
	Options []Option
	// Default is the index in Options of the option carrying the cursor
	// marker — the one "enter" also selects.
	Default int
	// YesKeys select the first option whose label starts with "Yes"
	// (else the default option: what enter would do); NoKeys the first
	// whose label starts with "No".
	YesKeys []string
	NoKeys  []string

	ByNumber bool // picked by the screen's digit, not by place (Grok Build)
	// Button is set on a question with several answers (prompt_ticks.go): the
	// word on the row that goes on, "Next" or "Submit". An option's keys then
	// tick or untick it and answer nothing, and no keys are a yes or a no.
	Button string
	// Typing: the cursor is on the row that takes text, which is open and empty.
	Typing bool
	// Tool is the tool the prompt is about, as the screen names it ("Read",
	// MCP's "shop — Add Item"); Command is then the call with its arguments.
	Tool string
	// Unread marks an approval that nothing readable says what it is for:
	// its question names nothing and no command was found on the screen. With a
	// Command, that one was completed from the transcript (Whole).
	Unread bool
	Folder string
	// File is the file agy asks to create, ending in "…" when the screen cuts it.
	File string
	// Edit is what the screen shows of the change to a file that it asks for
	// (prompt_edit.go), nil for any other question. Change is what is known of
	// that change; whoever holds the agent's record sets it.
	Edit   *edit.Ask
	Change *edit.Change

	cut     []string // the rows of a command whose top is off the screen (cutcommand.go)
	cutCols int
}

// Answers are the options that answer the question: Options without the
// meta ones. The phone card, the spoken choices and the fast yes/no
// mapping use this list; Options is for the rail.
func (p Prompt) Answers() []Option {
	var out []Option
	for _, o := range p.Options {
		if !o.Meta {
			out = append(out, o)
		}
	}
	return out
}

// metaLabel and chatLabel are the AskUserQuestion widget's own rows, as
// lower-cased labels without their trailing full stop.
func labelKey(label string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(label), ". "))
}

// Claude Code 2.1.358 says "Type something else".
func isMetaOption(label string) bool {
	return labelKey(label) == "type something" || labelKey(label) == "type something else"
}

func isChatOption(label string) bool { return labelKey(label) == "chat about this" }

// ParsePrompt reads the approval prompt at the end of a screen: the
// numbered options, the question above them and, for Codex, the command
// and reason it is about. ok is false when the screen's tail is not a
// prompt — no block of two or more options numbered from one (each may
// carry indented description lines) with the cursor on exactly one of
// them, nor an unnumbered cursor menu at the very end (findCursorMenu).
func (k Screens) ParsePrompt(screen string) (Prompt, bool) {
	all := strings.Split(screen, "\n")
	lines := all[max(len(all)-promptTailLines, 0):]
	agyLive := k.agyLive(lines)
	if !agyLive && k.reads("omp") { // a box over agy's keys is in the command
		if p, handled := parseOmpAsk(lines); handled {
			return p, p.Options != nil
		}
	}
	if !agyLive && k.reads("grok") {
		if p, live := parseGrokAsk(lines); live {
			return p, p.Options != nil
		}
		if p, live := parseGrokTrust(all); live {
			return p, p.Options != nil
		}
	}
	if !agyLive && k.reads("claude") {
		if p, live := parseTicks(lines); live && (p.Button != "" || k == "claude" || k == "") {
			return p, p.Button != "" // BoxAsks when not
		}
	}
	opts, first, cursor, numbered := []Option(nil), 0, 0, false
	if !agyLive {
		opts, first, cursor, numbered = findOptions(lines)
	} else if opts, first, cursor, numbered = agyOptions(all); numbered {
		if first -= len(all) - len(lines); opts == nil || first < 0 {
			return Prompt{}, false // BoxAsks
		}
	}
	ok := numbered
	if !ok {
		opts, first, cursor, ok = findCursorMenu(lines, k.reads("agy"))
	}
	if !ok || inputBox(lines) >= first {
		return Prompt{}, false // none, or conversation above an input box
	}
	if numbered && enterFooter(lines) {
		// The digit does not confirm here: move the cursor, then enter.
		for i := range opts {
			opts[i].Keys = navKeys(i - cursor)
		}
	}
	// "Chat about this" is dropped; "Type something." is kept but marked.
	kept, def := make([]Option, 0, len(opts)), -1
	for i, o := range opts {
		if isChatOption(o.Label) {
			continue
		}
		o.Meta = isMetaOption(o.Label)
		if i == cursor {
			def = len(kept)
		}
		kept = append(kept, o)
	}
	opts = kept
	p := Prompt{Options: opts, Default: def}
	if numbered && k.reads("claude") {
		p.readTextRow(lines)
	}
	from := 0
	if k.reads("agy") {
		from = agyTitle(lines[:first]) + 1
	}
	p.Question, p.Command, p.Reason = above(lines[from:first])
	if !k.reads("codex") {
		p.Command = "" // the "$ …" line is Codex's
	}
	above := all[:len(all)-len(lines)+first]
	if k.reads("claude") {
		if q := reviewQuestion(above, opts); q != "" {
			p.Question = q
		}
		if cmd, reason := claudeCommand(above); cmd != "" { // its own "$ …" line is not the whole
			p.Command, p.Reason = cmd, reason
		}
	}
	if agy := agyLive || k.reads("agy") && lastRow(above) == agyRun; numbered && agy {
		// Only agy's own reader: the command and the question are the agent's
		// text, and may look like any other prompt.
		if !p.readAgy(all, len(above)) {
			return Prompt{}, false // BoxAsks
		}
	} else if codex := k.reads("codex") && slices.ContainsFunc(opts, func(o Option) bool { return strings.Contains(o.Label, "tell Codex") }); codex {
		ask, cmd := codexAsks(above)
		if ask != "" {
			p.Question = ask // whole, also when a narrow pane wraps it
		}
		if cmd != "" {
			p.Command = cmd
		} else if ask == "" || ask == codexQuestion || p.Command != "" {
			// The top of the prompt is off the screen: the line read as its
			// question or command is part of a longer command.
			p.Command, p.Unread = "", true
		}
	} else if p.Command == "" && reNamesNothing.MatchString(p.Question) && !slices.ContainsFunc(opts, func(o Option) bool { return o.Meta }) {
		if k.reads("claude") {
			p.Command, p.Tool = claudeCall(above)
		}
		if p.Unread = p.Command == ""; p.Unread && k.reads("claude") {
			p.cut, p.cutCols = claudeCut(above)
		}
	}
	for _, o := range opts {
		if o.Meta {
			continue
		}
		label := strings.ToLower(o.Label)
		if len(p.YesKeys) == 0 && strings.HasPrefix(label, "yes") {
			p.YesKeys = o.Keys
		}
		if len(p.NoKeys) == 0 && strings.HasPrefix(label, "no") {
			p.NoKeys = o.Keys
		}
	}
	if len(p.YesKeys) == 0 && p.Default >= 0 && !opts[p.Default].Meta {
		p.YesKeys = opts[p.Default].Keys
	}
	p.Edit = k.editAsk(p, above)
	return p, true
}

// OpenMenu is ParsePrompt for a screen about to be typed into: only a menu
// that is live counts. From the end of the screen up, a menu's cursor (or a
// box's row) that comes before any input line is live; one above an input
// line is conversation (a list the user sent, a menu the agent quoted).
func (k Screens) OpenMenu(screen string) (Prompt, bool) {
	p, ok := k.ParsePrompt(screen)
	if !ok {
		return Prompt{}, false
	}
	lines := edged(screen)
	lines = lines[max(0, len(lines)-promptTailLines-2):]
	if k.agyLive(lines) {
		return p, true
	}
	_, _, _, dialog := findCursorMenu(lines, k.reads("agy"))
	for i := len(lines) - 2; i > 0; i-- {
		m := reOption.FindStringSubmatch(lines[i])
		switch {
		case isInput(lines, i):
			return Prompt{}, false
		case m != nil && m[1] != "", dialog && reCursorRow.MatchString(lines[i]), reOmpAskTop.MatchString(lines[i]), reGrokRow.MatchString(lines[i]):
			return p, true
		case reInputLine.MatchString(lines[i]):
			return Prompt{}, false
		}
	}
	return p, true
}

// TakesText reports whether the screen shows an agent's input line near its
// end and no dialog, for an agent whose state is not known. Below an input
// line stands only a short footer (Codex, with no box or rule around its line,
// has two): with more there it is a sent message.
func (k Screens) TakesText(screen string) bool {
	lines := edged(screen)
	if _, open := k.OpenMenu(screen); open {
		return false
	}
	for i := max(1, len(lines)-inputTailLines); i < len(lines)-1; i++ {
		if !isInput(lines, i) {
			continue
		}
		// text is where OpenCode's conversation starts, three columns in from
		// its box, so 2 or less is no OpenCode box. A dialog drawn over one
		// names esc on its title row, which a narrow pane puts left of that column.
		footer, text := 2, strings.Index(lines[i], "╹")+3
		if text > 2 || strings.ContainsAny(lines[i-1], "─━") {
			footer = 4
		}
		dialog := text > 2 && slices.ContainsFunc(lines, func(l string) bool {
			// At the conversation's column only a title's wide gap tells it from text.
			return reOverlay.MatchString(l) && (len(l)-len(strings.TrimLeft(l, " ")) != text || reTitleGap.MatchString(l))
		})
		if below := slices.DeleteFunc(slices.Clone(lines[i+1:]), reEdge.MatchString); len(below) <= footer && !dialog {
			return true
		}
	}
	return false
}

// edged is the screen's lines without the blank end, between two blank ones.
func edged(screen string) []string {
	return strings.Split("\n"+strings.TrimRight(screen, " \t\r\n")+"\n", "\n")
}

// isInput reports whether line i is an agent's input line by its structure:
// the closing edge of OpenCode's input, or a marked line (or pi's empty one)
// between two edges. A menu row has another row beside it or a number.
func isInput(lines []string, i int) bool {
	above, line, below := lines[i-1], lines[i], lines[i+1]
	empty := strings.TrimSpace(line) == "" && strings.Contains(above, "──") && strings.Contains(below, "──")
	return reInputBox.MatchString(line) || reEdge.MatchString(above) && reEdge.MatchString(below) &&
		(empty || reMarker.MatchString(line) && !reOption.MatchString(line))
}

// parseOmpAsk reads omp's (oh-my-pi) Ask form when it is the last box on the
// screen. handled is true for any open Ask form, so that a form that is
// not recognised does not fall through to the generic parsers; p has no
// Options then. Only one single-select question is recognised (captures
// from omp 19.8.1):
//
//	╭─ Ask ──────────────╮
//	│ Which color?       │
//	│ ❯ ○ Red            │
//	│   ○ Green          │
//	│   ○ Other: type your own
//	│                    │
//	│   Submit           │
//	╰────────────────────╯
//
// Enter on an option row selects it and submits, so the keys are the
// arrows from the cursor row, then enter, as in a cursor menu. The Other
// row is not an answer (enter on it, empty, closes the form with no
// answer). A multi-select (☐/☑), free text (no ○ rows), several questions
// ("Ask · 0 of 2 answered") or a cursor that is not on an option row (after
// Esc) is not recognised.
func parseOmpAsk(lines []string) (p Prompt, handled bool) {
	top := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "╭") {
			top = i
			break
		}
	}
	if top < 0 || !reOmpAskTop.MatchString(lines[top]) {
		return Prompt{}, false
	}
	// Only a box near the end of the screen is a live form: omp's own
	// status lines may follow it, but a prompt of another agent below an old
	// box (omp died with a form open) is not hidden by it.
	bottom, after := len(lines), 0
	for i := top + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "╰") {
			bottom = i
			break
		}
	}
	for _, line := range lines[min(bottom+1, len(lines)):] {
		if strings.TrimSpace(line) != "" {
			after++
		}
	}
	if after > ompAskTrailer {
		return Prompt{}, false
	}
	var question, rows []string
	cursor, submit, other := -1, false, false
	for _, line := range lines[top+1 : bottom] {
		body := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "│")), "│"))
		if m := reOmpAskRow.FindStringSubmatch(body); m != nil && !submit {
			if other {
				return Prompt{}, true
			}
			if m[1] != "" {
				if cursor >= 0 {
					return Prompt{}, true
				}
				cursor = len(rows)
			}
			if strings.HasPrefix(m[2], "Other:") {
				other = true
				continue
			}
			rows = append(rows, m[2])
			continue
		}
		switch {
		case body == "":
		case body == "Submit" && len(rows) > 0:
			submit = true
		case len(rows) == 0 && !strings.HasPrefix(body, "❯"):
			question = append(question, body)
		default:
			return Prompt{}, true
		}
	}
	if len(rows) < 2 || cursor < 0 || cursor >= len(rows) || !submit {
		return Prompt{}, true
	}
	q := strings.Join(question, " ")
	if i := strings.Index(q, "?"); i >= 0 {
		q = q[:i+1]
	}
	p = Prompt{Question: q, Default: cursor}
	for i, label := range rows {
		p.Options = append(p.Options, recommended(Option{Number: i + 1, Label: truncate(label, promptMaxOptionLabel), Keys: navKeys(i - cursor)}))
	}
	p.setYesNo()
	return p, true
}

// setYesNo is as in ParsePrompt: yes is the first "Yes…" option, else what enter does.
func (p *Prompt) setYesNo() {
	p.YesKeys = p.Options[p.Default].Keys
	for _, o := range slices.Backward(p.Options) {
		switch label := strings.ToLower(o.Label); {
		case strings.HasPrefix(label, "yes"):
			p.YesKeys = o.Keys
		case strings.HasPrefix(label, "no"):
			p.NoKeys = o.Keys
		}
	}
}

// parseGrokAsk reads Grok Build's permission box at the end of the screen
// (captured from 2.0.25):
//
//	┃  ›  Remove the old files
//	┃  │ rm approved.txt ·
//	┃  ┆ old.txt
//	┃  1 (○) Always allow: rm approved.txt
//	┃  3 (●) Yes, proceed
//	┃  4 (○) No, reject (type to add feedback)
//
// Digits skip; "┆" goes on with the line above, "·" for the space it wrapped at.
// p has Options only for a box read whole: nobody approves what they cannot see.
func parseGrokAsk(lines []string) (p Prompt, live bool) {
	// A wide terminal draws a list of sessions left of the box.
	if slices.ContainsFunc(lines, reGrokBeside.MatchString) {
		lines = slices.Clone(lines)
		for i, line := range lines {
			if _, right, ok := strings.Cut(line, "│"); ok {
				lines[i] = right
			}
		}
	}
	p.Default = -1 // none when the cursor is on the row without a digit
	end := len(lines)
	for end > 0 && !reGrokRow.MatchString(lines[end-1]) {
		end--
	}
	if end == 0 {
		return Prompt{}, false
	}
	top := end - 1
	for top > 0 && reBarRow.MatchString(lines[top-1]) {
		top--
	}
	for end < len(lines) && reBarRow.MatchString(lines[end]) {
		end++
	}
	below := 0
	for _, line := range lines[end:] {
		if strings.Trim(line, " │") != "" {
			below++
		}
		if below > ompAskTrailer || reMarker.MatchString(line) {
			return Prompt{}, false // quoted above the input line
		}
	}
	title, yes, no, cursors, last, known := "", []string(nil), []string(nil), 0, 0, true
	var command, reason []string
	for _, line := range lines[top:end] {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "┃"))
		cut := strings.HasSuffix(text, "…")
		if m := reGrokRow.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			known = known && !cut && n > last && !reMarker.MatchString(m[3])
			if m[2] != "○" {
				p.Default, cursors = len(p.Options), cursors+1
			}
			switch last = n; {
			case strings.HasPrefix(m[3], "Yes, proceed"):
				yes = []string{m[1]}
			case strings.HasPrefix(m[3], "No, reject"):
				no = []string{m[1]}
			}
			p.Options = append(p.Options, recommended(Option{Number: n, Label: truncate(m[3], promptMaxOptionLabel), Keys: []string{m[1]}}))
			continue
		}
		rest, isCommand := strings.CutPrefix(text, "│")
		wrapped, isWrap := strings.CutPrefix(text, "┆")
		switch m := reGrokFree.FindStringSubmatch(line); {
		case text == "":
		case cut:
			known = false
		case len(p.Options) > 0: // below the first row only the row without a digit
			known = known && m != nil
			if m != nil && m[1] != "○" {
				cursors++
			}
		case title == "":
			after, ok := strings.CutPrefix(text, "›")
			title, known = strings.TrimSpace(after), known && ok
		case isCommand:
			command = append(command, strings.TrimPrefix(rest, " "))
		case isWrap && len(command) > 0:
			head, spaced := strings.CutSuffix(command[len(command)-1], "·")
			if spaced {
				head += " "
			}
			command[len(command)-1] = head + strings.TrimPrefix(wrapped, " ")
		case text == "Auto-review can't approve this action on its own.":
			reason = append(reason, text)
		case strings.HasPrefix(text, "← "), strings.HasPrefix(text, "→ "), text == "e edit pattern":
		default:
			known = false
		}
	}
	p.Question, p.Command, p.Reason = title, strings.Join(command, "\n"), strings.Join(reason, "\n")
	p.YesKeys, p.NoKeys, p.ByNumber = yes, no, true
	if !known || cursors != 1 || strings.TrimSpace(p.Command) == "" || yes == nil || no == nil {
		return Prompt{}, true
	}
	return p, true
}

// parseGrokTrust reads the new-folder question; no Options unless it names one.
func parseGrokTrust(lines []string) (p Prompt, live bool) {
	var after []string // what stands below the question, blank lines left out
	below := 0
	for _, line := range lines {
		text := strings.TrimSpace(line)
		switch m := reGrokTrust.FindStringSubmatch(line); {
		case text == "Do you trust the contents of this directory?":
			p, after, below, live = Prompt{}, nil, 0, true
		case !live || text == "":
		case m != nil:
			p.Options, below = append(p.Options, Option{Number: len(p.Options) + 1, Label: m[1], Keys: []string{m[2]}}), 0
		default:
			after, below = append(after, text), below+1
		}
	}
	if !live || below > 1 {
		return Prompt{}, false
	}
	if len(p.Options) != 2 || p.Options[0].Label != "Yes, proceed" || p.Options[1].Label != "No, quit" ||
		len(after) < 2 || !strings.ContainsAny(after[0][:1], "/~") || strings.HasSuffix(after[0], "…") ||
		!strings.HasPrefix(after[1], "Grok Build may run") {
		return Prompt{}, true
	}
	p.Question, p.Folder = "Do you trust the contents of "+after[0]+"?", after[0]
	p.setYesNo()
	return p, true
}

// BoxAsks reports a question in a box this package cannot read the options
// of or cannot answer: Grok Build's when parseGrokAsk gives none, agy's
// (agyAsks), Claude Code's with several answers (parseTicks), and OpenCode's "Permission
// required", the last ┃ box on the screen, which says what enter does and has
// no closing edge, as OpenCode's input has. Which of its buttons is selected
// is colour only, so enter could mean any of them.
func (k Screens) BoxAsks(screen string) bool {
	lines := tailLines(strings.TrimRight(screen, " \t\r\n"), promptTailLines)
	if k.agyLive(lines) {
		_, read := k.ParsePrompt(screen)
		return !read
	}
	if k.reads("grok") {
		if _, live := parseGrokAsk(lines); live {
			return true
		}
		if p, live := parseGrokTrust(strings.Split(screen, "\n")); live && p.Options == nil {
			return true
		}
	}
	if k.reads("agy") && k.agyAsks(screen, lines) {
		return true
	}
	if k == "claude" || k == "" {
		if p, live := parseTicks(lines); live && p.Button == "" {
			return true
		}
	}
	if !k.reads("opencode") {
		return false
	}
	end := len(lines) - 1
	for end >= max(0, len(lines)-4) && !reBarRow.MatchString(lines[end]) {
		if reInputBox.MatchString(lines[end]) {
			return false
		}
		end--
	}
	for i := end; i >= max(0, end-4) && reBarRow.MatchString(lines[i]); i-- {
		if reEnterKey.MatchString(lines[i]) {
			return true
		}
	}
	return false
}

// EndsInQuestion reports whether the screen's tail is waiting for the
// operator: an approval prompt, or a last line that asks something. It is
// what makes a finish whose screen ends in a question a block instead
// (agy reports done around its prompts).
func (k Screens) EndsInQuestion(screen string) bool {
	if _, ok := k.ParsePrompt(screen); ok {
		return true
	}
	lines := tailLines(screen, promptTailLines)
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return strings.HasSuffix(line, "?")
		}
	}
	return false
}

// Phrase is Question as it fits after "<alias> is asking …": no trailing
// question mark, lower-cased first letter.
func (p Prompt) Phrase() string {
	if p.Unread && p.Command != "" {
		return LookLine
	}
	if p.Unread {
		return UnreadLine
	}
	q := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(p.Question), "?"))
	if q == "" {
		return ""
	}
	_, n := utf8.DecodeRuneInString(q) // the first character, not its first byte
	return strings.ToLower(q[:n]) + q[n:]
}

// Summary is the sentence the daemon speaks about the prompt when the
// orchestrator does not phrase one (dev/reference/roles.md "Pushes").
func (p Prompt) Summary(alias string) string { return p.SummaryIn(alias, false) }

// SummaryIn is Summary in Chinese when zh is set: the language of the
// user's last words (dev/eval/reports/2026-10-03-eval-campaign.md H4). A
// question that is itself Chinese is quoted as it is; any other question
// is not: the Chinese line only names the agent and that it needs a
// decision, since quoting "Do you want to proceed?" verbatim put an
// English sentence into every Chinese approval (tier-3 bench 2026-10-03,
// finding 6). The orchestrator's line, when it comes, phrases the question.
func (p Prompt) SummaryIn(alias string, zh bool) string {
	cmd := spokenCommand(p.Command)
	switch {
	case zh && p.Unread && p.Command != "":
		return alias + " 需要你批准。完整命令在卡片上，请看完再点卡片。"
	case p.Unread && p.Command != "":
		return alias + " needs your approval. " + LookLine
	case zh && p.Unread:
		return alias + " 需要你批准。读不到命令，请先看终端，再点卡片或说“option one”。"
	case p.Unread:
		return alias + " needs your approval. " + UnreadLine
	case zh && p.Tool != "":
		return alias + " 请求使用 " + p.Tool + "。"
	case p.Tool != "":
		return alias + " asks to use " + p.Tool + "."
	case zh && strings.HasPrefix(p.Question, reviewAsks+": "):
		return alias + " 请你确认提交这些答案：" + strings.TrimPrefix(p.Question, reviewAsks+": ") + "。"
	case zh && p.Folder != "":
		return alias + " 在问是否信任文件夹 " + path.Base(p.Folder) + "。"
	case p.Folder != "":
		return alias + " asks whether to trust the folder " + path.Base(p.Folder) + "."
	case p.File != "":
		return p.fileSummary(alias, zh)
	case zh && p.Command != "" && cmd != "":
		return alias + " 请求运行 " + cmd + "。"
	case zh && p.Command != "":
		return alias + " 请求运行一个命令。"
	case zh && hasHan(p.Question):
		q := strings.TrimSpace(p.Question)
		if !strings.HasSuffix(q, "?") && !strings.HasSuffix(q, "？") {
			q += "？"
		}
		return alias + " 在问：" + q
	case zh:
		return alias + " 需要你做个决定。"
	case p.Command != "" && cmd != "":
		return alias + " asks to run " + cmd + "."
	case p.Command != "":
		return alias + " asks to run a command."
	case p.Phrase() != "":
		return prose.FullStop(alias + " is asking " + p.Phrase())
	default:
		return alias + " is asking for a decision."
	}
}

// hasHan reports whether s contains a Han character.
func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// findOptions returns the last block of options at the end of lines: two
// or more numbered lines (parseOptions), numbered from one, with the cursor
// marker on exactly one of them (so a numbered list in an agent's own
// message is not mistaken for a prompt). first is the block's index in
// lines, cursor the index in opts of the marked option.
func findOptions(lines []string) (opts []Option, first, cursor int, ok bool) {
	for i := len(lines) - 1; i >= 0; i-- {
		m := reOption.FindStringSubmatch(lines[i])
		if m == nil || m[2] != "1" {
			continue
		}
		block, at, cursors, n := parseOptions(lines[i:], screenCols(lines))
		if len(block) >= 2 && cursors == 1 {
			if end := i + n; m[1] == ">" && end < len(lines) && !reRule.MatchString(lines[end]) && strings.TrimSpace(lines[end]) != "" {
				return nil, 0, 0, false // a row nobody can place: options may follow it
			}
			return block, i, at, true
		}
	}
	return nil, 0, 0, false
}

// parseOptions reads the numbered options starting at lines[0]
// (numbered 1, 2, 3, …, each number in the first one's column); cursor is the
// index of the marked option, cursors how many carry a marker and n how many
// lines were read. A non-numbered line indented at least
// as deep as the current option's label is that option's continuation:
// either the label wrapped (a narrow pane: the phone's live window resizes
// it to 44–58 columns), joined to the label, or a description (Claude
// Code's AskUserQuestion draws one under each label), kept in Description
// with the lines after it. A line is a wrap only when its first word could
// not have fitted on the line above in a pane cols wide (wrapped); its
// letter case says nothing, since Chinese has none. Any other line — a
// blank, a rule (AskUserQuestion's "Chat about this" sits below one),
// prose — ends the block.
func parseOptions(lines []string, cols int) (opts []Option, cursor, cursors, n int) {
	cursor = -1
	numberCol, labelCol := 0, 0
	label, desc, prev := "", "", ""
	inDesc := false
	for _, line := range lines {
		m := reOption.FindStringSubmatchIndex(line)
		if m != nil && len(opts) > 0 && utf8.RuneCountInString(line[:m[4]]) != numberCol {
			m = nil // a wrapped label can go on with a number
		}
		if m != nil && line[m[4]:m[5]] == strconv.Itoa(len(opts)+1) {
			n++
			numberCol = utf8.RuneCountInString(line[:m[4]])
			if m[2] >= 0 {
				cursor, cursors = len(opts), cursors+1
			}
			labelCol = utf8.RuneCountInString(line[:m[6]])
			label, desc, prev, inDesc = line[m[6]:m[7]], "", line, false
			opts = append(opts, option(len(opts)+1, label))
			continue
		}
		if len(opts) == 0 || strings.TrimSpace(line) == "" || reRule.MatchString(line) || m != nil {
			break
		}
		if indent := utf8.RuneCountInString(line) - utf8.RuneCountInString(strings.TrimLeft(line, " \t")); indent < labelCol {
			break
		}
		n++
		next := strings.TrimSpace(line)
		if !inDesc && !wrapped(prev, next, cols) {
			inDesc = true
		}
		prev = line
		if inDesc {
			desc = joinLines(desc, next)
			opts[len(opts)-1].Description = truncate(desc, promptMaxOptionDescription)
			continue
		}
		label = joinLines(strings.TrimSpace(label), next)
		opts[len(opts)-1] = option(len(opts), label)
	}
	return opts, cursor, cursors, n
}

// wrapped reports whether next, the line under prev, can be prev wrapped
// by a terminal cols wide: next's first word (its first character when
// that is a wide one, since a terminal breaks Chinese anywhere) would not
// have fitted after prev. A line that would have fitted was broken on
// purpose: a new paragraph, such as an option's description.
func wrapped(prev, next string, cols int) bool {
	word := next
	if r, _ := utf8.DecodeRuneInString(next); cellWidth(r) == 2 {
		word = string(r)
	} else if i := strings.IndexAny(next, " \t"); i >= 0 {
		word = next[:i]
	}
	return displayWidth(strings.TrimRight(prev, " \t"))+1+displayWidth(word) > cols
}

// joinLines joins a wrapped line to the text before it: with a space,
// except between two wide characters (Chinese and Japanese text has no
// spaces to break at).
func joinLines(text, next string) string {
	if text == "" {
		return next
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	first, _ := utf8.DecodeRuneInString(next)
	if cellWidth(last) == 2 && cellWidth(first) == 2 {
		return text + next
	}
	return text + " " + next
}

// screenCols is the pane's width as the screen shows it: its widest line
// (the TUIs draw rules across the whole pane). A screen without a
// full-width line gives a narrower guess, so more continuations read as
// wraps and a description is joined to its label, as it was before
// descriptions were read.
func screenCols(lines []string) int {
	cols := 0
	for _, l := range lines {
		cols = max(cols, displayWidth(strings.TrimRight(l, " \t")))
	}
	return cols
}

// displayWidth is s's width in terminal cells.
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		n += cellWidth(r)
	}
	return n
}

// cellWidth is two for East Asian wide and fullwidth characters, else one.
func cellWidth(r rune) int {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

// findCursorMenu reads an unnumbered menu: rows of choices with the
// cursor marker on one of them and no numbers (Claude Code 2.1.288's
// folder trust dialog, agy's). The keys are navigation from the cursor:
// the rail, the fast path and the phone card send them like any other
// option's keys. Only the last cursor row of the tail is considered; the
// other rows are the non-blank lines right above and below it indented
// exactly to its label column, and the block must be the end of the
// screen (cursorMenuTrailer). An input line ("❯ Try …" between rules) or
// a shell prompt has no aligned sibling rows, so it is not a menu.
func findCursorMenu(lines []string, agy bool) (opts []Option, first, cursor int, ok bool) {
	c := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if reCursorRow.MatchString(lines[i]) {
			c = i
			break
		}
	}
	if c < 0 {
		return nil, 0, 0, false
	}
	m := reCursorRow.FindStringSubmatchIndex(lines[c])
	label := lines[c][m[6]:m[7]]
	if reOption.MatchString(lines[c]) || utf8.RuneCountInString(label) > cursorMenuMaxLabel {
		return nil, 0, 0, false
	}
	col := utf8.RuneCountInString(lines[c][:m[6]])
	row := func(line string) (string, bool) {
		t := strings.TrimLeft(line, " \t")
		if t == "" || reRule.MatchString(line) || reCursorRow.MatchString(line) {
			return "", false
		}
		if utf8.RuneCountInString(line)-utf8.RuneCountInString(t) != col {
			return "", false
		}
		t = strings.TrimSpace(t)
		return t, utf8.RuneCountInString(t) <= cursorMenuMaxLabel
	}
	first, last := c, c
	for first > 0 {
		if _, ok := row(lines[first-1]); !ok {
			break
		}
		first--
	}
	for last < len(lines)-1 {
		if _, ok := row(lines[last+1]); !ok {
			break
		}
		last++
	}
	n := last - first + 1
	if n < 2 || n > cursorMenuMax || slices.ContainsFunc(lines[first:last+1], reOption.MatchString) {
		return nil, 0, 0, false // rows with numbers are not this menu's
	}
	trailer, step := 0, 1
	if agy && agyDialog(lines) {
		// agy's own dialog: every second row says what the one above does, and
		// the keys row follows. In any other shape a key could miss.
		below := slices.IndexFunc(lines[last+1:], func(l string) bool { return strings.TrimSpace(l) != "" })
		if step = 2; n%2 != 0 || (c-first)%2 != 0 || agyTitle(lines) < 0 || below < 0 || !reAgyKeyboard.MatchString(lines[last+1+below]) {
			return nil, 0, 0, false
		}
	}
	for _, line := range lines[last+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if trailer++; trailer > cursorMenuTrailer {
			return nil, 0, 0, false
		}
	}
	for i := first; i <= last; i += step {
		text, desc := label, ""
		if i != c {
			text, _ = row(lines[i])
		}
		if step == 2 {
			desc, _ = row(lines[i+1])
			// Only a sentence longer than its choice is a description: for
			// anything else the rows may all be choices, and a key would miss.
			if words := len(strings.Fields(desc)); words < 4 || words <= len(strings.Fields(text)) {
				return nil, 0, 0, false
			}
		}
		opts = append(opts, recommended(Option{Number: (i-first)/step + 1, Label: truncate(text, promptMaxOptionLabel), Description: desc, Keys: navKeys((i - c) / step)}))
	}
	return opts, first, (c - first) / step, true
}

// enterFooter reports whether the last non-blank line of lines is an
// "enter continue" footer.
func enterFooter(lines []string) bool {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return reEnterFooter.MatchString(lines[i])
		}
	}
	return false
}

// navKeys is the arrow sequence that moves the cursor by d rows (down
// when positive), then "enter".
func navKeys(d int) []string {
	key := "down"
	if d < 0 {
		key, d = "up", -d
	}
	keys := make([]string, 0, d+1)
	for range d {
		keys = append(keys, key)
	}
	return append(keys, "enter")
}

// option builds one option from its number and its raw label: a plain
// key name in trailing parentheses is the keystroke, anything else stays
// part of the label and the number selects it.
func option(number int, label string) Option {
	label = truncate(strings.TrimSpace(label), promptMaxOptionLabel)
	keys := []string{strconv.Itoa(number)}
	if m := reHint.FindStringSubmatch(label); m != nil && reKeyHint.MatchString(strings.ToLower(m[2])) {
		label, keys = strings.TrimSpace(m[1]), []string{strings.ToLower(m[2])}
	}
	return recommended(Option{Number: number, Label: label, Keys: keys})
}

// recommended sets Recommended and Title when o's label ends in the
// agent's recommendation marker.
func recommended(o Option) Option {
	if m := reRecommended.FindStringSubmatch(o.Label); m != nil && strings.TrimSpace(m[1]) != "" {
		o.Recommended, o.Title = true, strings.TrimSpace(m[1])
	}
	return o
}

// above reads what stands over the options: the question (the nearest
// line that asks one, cut after its question mark, since the TUIs wrap
// the paragraph it starts), and Codex's command and reason lines. When
// no line asks anything, the nearest line of prose is the question.
func above(lines []string) (question, command, reason string) {
	fallback := ""
	from := max(len(lines)-promptQuestionLines, 0)
	for i := len(lines) - 1; i >= from; i-- {
		line := strings.TrimSpace(lines[i])
		switch {
		case line == "" || reRule.MatchString(line) || reMeta.MatchString(line):
			continue
		case reCommand.MatchString(line):
			if command == "" {
				command = reCommand.FindStringSubmatch(line)[1]
			}
			continue
		case reReason.MatchString(line):
			if reason == "" {
				reason = reReason.FindStringSubmatch(line)[1]
			}
			continue
		}
		if q := strings.IndexAny(line, "?？"); q >= 0 && question == "" {
			_, n := utf8.DecodeRuneInString(line[q:])
			question = strings.TrimSpace(line[:q+n])
		}
		if fallback == "" {
			fallback = line
		}
	}
	if question == "" {
		question = fallback
	}
	return question, command, reason
}

// UnreadLine is what the card and the voice say about an Unread prompt.
const UnreadLine = `Can't read the command. Look at the terminal, then tap the card or say "option one".`

// LookLine is what they say when the command was completed from the transcript.
const LookLine = "The whole command is on the card. Read it there, then tap the card."

// reNamesNothing is an approval question that does not say what it is about.
var reNamesNothing = regexp.MustCompile(`(?i)^(do you want to proceed|run this command)\?$`)

// codexQuestion is Codex's command approval.
const codexQuestion = "Would you like to run the following command?"

// reCodexAsks is where a question of Codex's starts: it indents it by two, a
// command's own lines stand deeper.
var reCodexAsks = regexp.MustCompile(`^ {0,2}(Would you like|Do you want) to `)

// claudeBashHeader is the header line of Claude Code's command approval.
const claudeBashHeader = "bash command"

// claudeCommand reads Claude Code's command approval layout above its
// options (tier-3 bench 2026-10-03, finding 3):
//
//	 Bash command
//	 Run the shop package tests
//	╌╌╌╌╌╌╌╌
//	 go test ./shop -v
//	╌╌╌╌╌╌╌╌
//	 This command requires approval
//
//	 Do you want to proceed?
//
// The command is the block between the first and the last dashed rule, the
// reason the description between the header and the first rule. Only a
// "Bash command" header makes it a command: a file prompt draws the same
// rules around the file's contents ("Create file" … "1 hello from
// claude"). The header is the first line under the solid rule that opens the
// box, never one in the command; 2.1.354 draws an empty line above the first dashed rule. Both are ""
// when the layout is not there.
func claudeCommand(lines []string) (command, reason string) {
	r2 := closingRule(lines)
	solid := func(line string) bool { return strings.Contains(line, "─") && reRule.MatchString(line) }
	header := r2 // the first line of the box: one further down is the command's text
	for i := r2 - 1; i >= 0 && !solid(lines[i]); i-- {
		if strings.TrimSpace(lines[i]) != "" {
			header = i
		}
	}
	if header < 0 || !strings.EqualFold(strings.TrimSpace(lines[header]), claudeBashHeader) {
		return "", ""
	}
	r1 := header + 1
	for r1 < r2 && !dashed(lines[r1]) {
		r1++
	}
	if r1 == r2 {
		return "", ""
	}
	// Claude Code 2.1.30x adds a "Tip: …" paragraph under the header; it
	// is advice about auto mode, not the command's reason. Its wrapped
	// lines run until one starts with a capital letter.
	desc := lines[header+1 : r1]
	if len(desc) > 0 && strings.HasPrefix(strings.TrimSpace(desc[0]), "Tip:") {
		desc = desc[1:]
		for len(desc) > 0 {
			first, _ := utf8.DecodeRuneInString(strings.TrimSpace(desc[0]))
			if unicode.IsUpper(first) {
				break
			}
			desc = desc[1:]
		}
	}
	return joinBlock(lines[r1+1:r2], "\n"), joinBlock(desc, " ")
}

// dashed is a rule Claude Code draws around a command in its box.
func dashed(line string) bool { return strings.Contains(line, "╌") && reRule.MatchString(line) }

// closingRule is the index of the dashed rule under the command, or -1.
func closingRule(lines []string) int {
	for i := len(lines) - 1; i >= max(len(lines)-promptQuestionLines, 0); i-- {
		if dashed(lines[i]) {
			return i
		}
		if t := strings.TrimSpace(lines[i]); (t != "" && reRule.MatchString(t)) || reOption.MatchString(lines[i]) || reCursorRow.MatchString(lines[i]) {
			break
		}
	}
	return -1
}

// joinBlock joins the lines of a block that have text, without their gutter.
func joinBlock(lines []string, sep string) string {
	var out []string
	for _, l := range lines {
		if t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "│")); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, sep)
}

// reCall is a tool call as Claude Code draws it: "Read(/etc/hosts)".
var reCall = regexp.MustCompile(`^([^():]+)\(.*\)$`)

// claudeCall reads the box Claude Code draws for a tool with no question of
// its own, under "Tool use", "Read file" or "Search": an MCP tool with its arguments,
// or a call such as Web Search("golang"). The box must be on the screen up to
// its solid rule. Both are "" when no tool is named.
func claudeCall(lines []string) (call, tool string) {
	top := len(lines) - 1
	for top >= 0 && (!strings.Contains(lines[top], "─") || !reRule.MatchString(lines[top])) {
		if reOption.MatchString(lines[top]) {
			return "", ""
		}
		top--
	}
	end := len(lines) // the last line, below, is the question
	for i := end - 1; i > top; i-- {
		// Claude Code's own heading; an argument's line has the gutter.
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "About the ") {
			end = i + 1
		}
	}
	body := strings.Split(joinBlock(lines[max(top, 0):end], "\n"), "\n")
	if top < 0 || len(body) < 3 || !slices.Contains([]string{"tool use", "read file", "search"}, strings.ToLower(body[1])) {
		return "", ""
	}
	var out []string
	if name, isMCP := strings.CutSuffix(body[2], "(MCP)"); isMCP { // a long name is cut: "shop — Add A Ver… (MCP)"
		body[2] = strings.TrimSuffix(strings.TrimSpace(name), " Tool:")
		if tool = strings.TrimSuffix(body[2], "…"); reCall.MatchString(tool) {
			tool = reCall.FindStringSubmatch(tool)[1]
		}
	}
	for _, l := range body[2 : len(body)-1] { // without the question or the heading
		if reRule.MatchString(l) {
			continue
		}
		if m := reCall.FindStringSubmatch(l); m != nil && tool == "" {
			tool = strings.TrimSpace(m[1])
		}
		out = append(out, l)
	}
	if tool == "" {
		return "", ""
	}
	return strings.Join(out, "\n"), tool
}

// codexAsks reads the question of Codex's approval, its wrapped lines
// joined, and for a command the whole of it, from its "$" to the options.
// question is "" when it is off the screen.
func codexAsks(lines []string) (question, command string) {
	for i := len(lines) - 1; i >= 0 && !reOption.MatchString(lines[i]); i-- {
		if !reCodexAsks.MatchString(lines[i]) {
			continue
		}
		q, _, whole := strings.Cut(joinBlock(lines[i:min(i+4, len(lines))], " "), "?")
		if q += "?"; !whole || question != "" && q != codexQuestion {
			continue // the nearest question, but a command's above its reason
		}
		question = q
		if q != codexQuestion {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if m := reCommand.FindStringSubmatch(lines[j]); m != nil {
				return q, strings.TrimSpace(m[1] + "\n" + joinBlock(lines[j+1:], "\n"))
			}
		}
		return q, ""
	}
	return question, ""
}

// tailLines returns the last n lines of text.
func tailLines(text string, n int) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// spokenCommand is the part of a command a listener can take in: its
// leading plain words ("go test" of "go test -race ./..."), up to the
// first flag, path, quote, operator or assignment and at most
// promptCommandWords of them. The raw rest is screen syntax: spoken, it
// came out as "-race./...." (dev/eval/reports/2026-10-03-eval-campaign.md H3). The
// full command stays on the pending action for the orchestrator and the pages.
func spokenCommand(cmd string) string {
	var out []string
	for _, w := range strings.Fields(cmd) {
		if len(out) == promptCommandWords || !plainWord(w) {
			break
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// ShownSummary is a Summary as a screen has it. The voice names a command by its
// first words (spokenCommand); read, "Run echo note01." looks like all of it, so
// where the command goes on the sentence ends in "…".
func ShownSummary(summary, command string) string {
	said := spokenCommand(command)
	rest := strings.TrimRight(summary, ".。")
	if said == "" || said == strings.Join(strings.Fields(command), " ") || rest == summary || !strings.HasSuffix(rest, " "+said) {
		return summary
	}
	return rest + "…"
}

// plainWord is a command word that reads as a word: letters, digits,
// "-" and "_", not opening with "-" (a flag).
func plainWord(w string) bool {
	if w == "" || w[0] == '-' {
		return false
	}
	for _, r := range w {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// truncate cuts s to n runes (an option's label is screen text: it is
// never trusted to be short).
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
