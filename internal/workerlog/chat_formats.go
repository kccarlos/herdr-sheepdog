package workerlog

import (
	"cmp"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// How each program's lines become chat items. What a line may hold is
// described where the Digest is read (parse.go, agy.go, grok.go); here
// everything is read loosely, because a chat that lacks one odd item is
// better than none.

type object = map[string]any

func decode(b []byte) object {
	var o object
	_ = json.Unmarshal(b, &o)
	return o
}

func sub(o object, key string) object { v, _ := o[key].(object); return v }
func str(o object, key string) string { v, _ := o[key].(string); return v }
func yes(o object, key string) bool   { v, _ := o[key].(bool); return v }
func list(v any) []any                { l, _ := v.([]any); return l }

// objects are the elements of a list that are objects.
func objects(v any) []object {
	var out []object
	for _, e := range list(v) {
		if o, ok := e.(object); ok {
			out = append(out, o)
		}
	}
	return out
}

// Claude Code.

func (p *chatParser) claude(b []byte) {
	o := decode(b)
	if yes(o, "isSidechain") {
		return
	}
	p.at = chatTime(o["timestamp"])
	kind := str(o, "type")
	switch {
	case kind == "attachment":
		// What the user sent while it worked.
		a := sub(o, "attachment")
		origin := sub(a, "origin")
		if str(a, "type") != "queued_command" || origin != nil && str(origin, "kind") != "human" || a["commandMode"] != nil && str(a, "commandMode") != "prompt" {
			return
		}
		p.claudeUser(claudeParts(a["prompt"], p))
		return
	case kind == "system" && !yes(o, "isMeta"):
		switch str(o, "subtype") {
		case "local_command":
			p.claudeUser(str(o, "content"), nil)
		case "api_error":
			if raw, err := json.Marshal(o["error"]); err == nil {
				status, _ := o["apiErrorStatus"].(float64)
				if te := parseClaudeErrorField(int(status), raw, ""); te != nil {
					p.say(ChatNotice, te.Message, nil)
				}
			}
		}
		return
	case yes(o, "isMeta"), kind != "user" && kind != "assistant":
		return
	case yes(o, "isCompactSummary"):
		p.say(ChatNotice, "Conversation compacted", nil)
		return
	case yes(o, "isVisibleInTranscriptOnly"):
		return
	}
	content := sub(o, "message")["content"]
	if kind == "user" {
		for _, bl := range objects(content) {
			if str(bl, "type") == "tool_result" {
				text, pics := claudeParts(bl["content"], p)
				p.result(str(bl, "tool_use_id"), text, yes(bl, "is_error"), pics)
			}
		}
		p.claudeUser(claudeParts(content, p))
		return
	}
	if yes(o, "isApiErrorMessage") {
		text, _ := claudeParts(content, p)
		p.say(ChatNotice, text, nil)
		return
	}
	if s, ok := content.(string); ok {
		p.say(ChatAssistant, s, nil)
		return
	}
	for _, bl := range objects(content) {
		switch str(bl, "type") {
		case "text":
			p.say(ChatAssistant, str(bl, "text"), nil)
		case "thinking":
			p.say(ChatThinking, str(bl, "thinking"), nil)
		case "tool_use":
			p.call(str(bl, "id"), str(bl, "name"), bl["input"])
		}
	}
}

// claudeParts are the texts and the pictures of a content field.
func claudeParts(content any, p *chatParser) (string, []ChatPicture) {
	if s, ok := content.(string); ok {
		return s, nil
	}
	var texts []string
	var pics []ChatPicture
	for _, bl := range objects(content) {
		switch str(bl, "type") {
		case "text":
			texts = append(texts, str(bl, "text"))
		case "image":
			if src := sub(bl, "source"); str(src, "type") == "base64" {
				pics = append(pics, p.base64(str(src, "media_type"), str(src, "data"))...)
			}
		}
	}
	return strings.Join(texts, "\n"), pics
}

var (
	claudeCommand = regexp.MustCompile(`(?s)<command-name>(.*?)</command-name>`)
	claudeArgs    = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
	claudeShell   = regexp.MustCompile(`(?s)^\s*<bash-input>(.*?)</bash-input>`)
	claudeOutput  = regexp.MustCompile(`(?s)^\s*<(?:local-command-stdout|local-command-stderr|bash-stdout|bash-stderr)>(.*?)</`)
	// harnessTag opens a message that Claude Code wrote, not the user.
	harnessTag = regexp.MustCompile(`^\s*<(?:task-notification|teammate-message|local-command-caveat|system-reminder|user-memory-input|cross-session-message|agent-message)[\s>]`)
	reminder   = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
)

// pasteTag is a line that Claude Code (2.1.358) puts around pasted text in its
// record. Herdr pastes each text of more than one line.
var pasteTag = regexp.MustCompile(`(?m)^</?pasted_content id="[0-9A-Za-z]+">$\n?`)

// withoutPaste is the text as the user sent it.
func withoutPaste(text string) string { return strings.TrimSpace(pasteTag.ReplaceAllString(text, "")) }

func (p *chatParser) claudeUser(text string, pics []ChatPicture) {
	text = withoutPaste(reminder.ReplaceAllString(text, ""))
	switch m := claudeCommand.FindStringSubmatch(text); {
	case m != nil:
		args := ""
		if a := claudeArgs.FindStringSubmatch(text); a != nil {
			args = a[1]
		}
		text = strings.TrimSpace(m[1] + " " + args)
	case harnessTag.MatchString(text):
		return
	case strings.HasPrefix(text, "[Request interrupted"):
		p.say(ChatNotice, "Interrupted", nil)
		return
	default:
		if m := claudeShell.FindStringSubmatch(text); m != nil {
			text = "! " + m[1]
		} else if m := claudeOutput.FindStringSubmatch(text); m != nil {
			p.say(ChatNotice, plain(m[1]), nil)
			return
		}
	}
	p.say(ChatUser, text, pics)
}

// Codex. Its older history has the messages as event_msg lines and the tools
// as the model's own calls (response_item); the newer one has every finished
// message and tool as an item_completed, and the calls only say what runs now
// (openai/codex, codex-rs/rollout/src/policy.rs).

func (p *chatParser) codex(b []byte) {
	o := decode(b)
	p.at = chatTime(o["timestamp"])
	pl := sub(o, "payload")
	switch str(o, "type") {
	case "compacted":
		p.say(ChatNotice, "Conversation compacted", nil)
	case "event_msg":
		p.codexEvent(pl)
	case "response_item":
		p.codexCall(pl)
	}
}

func (p *chatParser) codexEvent(pl object) {
	switch str(pl, "type") {
	case "user_message":
		var pics []ChatPicture
		for _, u := range list(pl["images"]) {
			url, _ := u.(string)
			pics = append(pics, p.data(url)...)
		}
		for _, f := range list(pl["local_images"]) {
			path, _ := f.(string)
			pics = append(pics, p.file(path)...)
		}
		p.codexUser(str(pl, "message"), pics)
	case "agent_message":
		p.say(ChatAssistant, str(pl, "message"), nil)
	case "agent_reasoning":
		p.say(ChatThinking, str(pl, "text"), nil)
	case "image_generation_end":
		p.codexPainted(pl)
	case "turn_aborted":
		p.say(ChatNotice, "Interrupted", nil)
	case "error", "stream_error":
		p.say(ChatNotice, str(pl, "message"), nil)
	case "thread_rolled_back":
		n, _ := pl["num_turns"].(float64)
		p.goBack(int(n))
	case "token_count":
		if used := codexContext(sub(pl, "info")); used != nil {
			p.context = used
		}
	case "item_completed":
		p.codexItem(sub(pl, "item"))
	}
}

// codexContext is how full the context is, in percent, as Codex shows it itself
// ("Context 62% used"): without the 12,000 tokens that are always in it
// (openai/codex, codex-rs/protocol/src/protocol.rs: TokenUsageInfo,
// BASELINE_TOKENS, percent_of_context_window_remaining). Claude Code's record
// has the tokens but not the size of the window, so its chat does not say it.
func codexContext(info object) *int {
	const baseline = 12000
	window, _ := info["model_context_window"].(float64)
	tokens, _ := sub(info, "last_token_usage")["total_tokens"].(float64)
	if tokens <= 0 || window <= baseline {
		return nil
	}
	left := (window - max(tokens, baseline)) / (window - baseline)
	used := 100 - int(math.Round(100*max(0, left)))
	return &used
}

// goBack takes back the last n turns.
func (p *chatParser) goBack(n int) {
	if n <= 0 || p.closed {
		return
	}
	for i := len(p.items) - 1; i >= 0; i-- {
		if p.items[i].Kind == ChatUser {
			if n--; n == 0 {
				p.drop(i)
				return
			}
		}
	}
	p.drop(0)
	p.cutAt = p.line
}

func (p *chatParser) codexUser(text string, pics []ChatPicture) {
	if _, asked, ok := strings.Cut(text, "## My request for Codex:"); ok {
		text = asked
	}
	if t := strings.TrimSpace(text); strings.HasPrefix(t, "<environment_context>") || strings.HasPrefix(t, "<user_instructions>") || strings.HasPrefix(t, "# AGENTS.md instructions") {
		return
	}
	p.say(ChatUser, text, pics)
}

func (p *chatParser) codexPainted(o object) {
	path := str(o, "saved_path")
	if path == "" {
		return
	}
	if pics := p.file(path); pics != nil && !p.closed {
		p.add(ChatItem{Kind: ChatStep, Images: pics, Tool: &ChatTool{Name: "image_generation", What: "other", Title: oneLine(p.f.mask(str(o, "revised_prompt"))), State: ToolDone}})
	}
}

func (p *chatParser) codexItem(it object) {
	texts := func(key string) string {
		var out []string
		for _, c := range objects(it[key]) {
			if s := str(c, "text"); s != "" {
				out = append(out, s)
			}
		}
		return strings.Join(out, "\n")
	}
	id, status := str(it, "id"), str(it, "status")
	if !p.f.finished && str(it, "type") != "Plan" {
		return // the calls are there
	}
	// step takes the place of the call that ran until now.
	step := func(name string, input any, output string, failed bool, pics []ChatPicture) {
		p.result(id, "", false, nil)
		if item := p.call("", name, input); item != nil {
			p.finish(item, output, failed || status == "failed" || status == "declined", pics)
		}
	}
	switch str(it, "type") {
	case "UserMessage":
		var pics []ChatPicture
		for _, c := range objects(it["content"]) {
			pics = append(pics, p.data(str(c, "image_url"))...)
			if str(c, "type") == "local_image" {
				pics = append(pics, p.file(str(c, "path"))...)
			}
		}
		p.codexUser(texts("content"), pics)
	case "AgentMessage":
		p.say(ChatAssistant, texts("content"), nil)
	case "Plan":
		p.say(ChatAssistant, str(it, "text"), nil)
	case "Reasoning":
		var out []string
		for _, s := range list(it["summary_text"]) {
			line, _ := s.(string)
			out = append(out, line)
		}
		p.say(ChatThinking, strings.Join(out, "\n\n"), nil)
	case "CommandExecution":
		code, _ := it["exit_code"].(float64)
		out := str(it, "aggregated_output")
		if status == "declined" {
			out = "Declined"
		}
		step("shell", object{"command": it["command"]}, out, code != 0, nil)
	case "FileChange":
		step("apply_patch", object{"changes": it["changes"]}, str(it, "stderr"), false, nil)
	case "McpToolCall":
		out, pics := p.codexOutput(sub(it, "result")["content"])
		if e := sub(it, "error"); e != nil {
			out, status = str(e, "message"), "failed"
		}
		step(strings.Trim(str(it, "server")+"."+str(it, "tool"), "."), it["arguments"], out, false, pics)
	case "DynamicToolCall":
		out, pics := p.codexOutput(it["content_items"])
		step(str(it, "tool"), it["arguments"], out, false, pics)
	case "CollabAgentToolCall":
		step("spawn_agent", object{"description": str(it, "tool"), "prompt": str(it, "prompt")}, "", false, nil)
	case "WebSearch":
		step("web_search", object{"query": str(it, "query"), "action": it["action"]}, "", false, nil)
	case "ImageView":
		path := str(it, "path")
		step("view_image", object{"path": path}, "", false, p.file(path))
	case "ContextCompaction":
		// The compacted line says it.
	default:
		if it["saved_path"] != nil {
			p.codexPainted(it)
		}
	}
}

var (
	codexExit = regexp.MustCompile(`(?i)(?:exited with code|exit code:?|"exit_code":)\s*(-?\d+)`)
	// codexStillRuns is the output of a command that goes on in the background.
	codexStillRuns = regexp.MustCompile(`(?i)^(?:.*\n){0,8}.*(?:process running with session id|script running with cell id)`)
	codexCode      = regexp.MustCompile(`"?\bcmd"?\s*:\s*("(?:[^"\\]|\\.)*")`)
)

// codexCall reads the model's own calls and their outputs.
func (p *chatParser) codexCall(pl object) {
	id, name := str(pl, "call_id"), str(pl, "name")
	call := func(name string, input any) {
		if id == "" {
			id = str(pl, "id")
		}
		if item := p.call(id, name, input); item != nil {
			p.brief[item] = true
		}
	}
	switch str(pl, "type") {
	case "function_call":
		if name == "wait" || name == "write_stdin" {
			return // looks at a call that is there already
		}
		var input any
		if json.Unmarshal([]byte(str(pl, "arguments")), &input) != nil {
			input = str(pl, "arguments")
		}
		call(name, input)
	case "custom_tool_call":
		input := str(pl, "input")
		if name == "exec" {
			// Code that runs tools: its first command says what it is about.
			var cmd string
			if m := codexCode.FindStringSubmatch(input); m != nil && json.Unmarshal([]byte(m[1]), &cmd) == nil {
				call("shell", object{"command": cmd})
				return
			}
		}
		call(name, input)
	case "local_shell_call":
		call("shell", object{"command": sub(pl, "action")["command"]})
		if str(pl, "status") == "completed" {
			p.result(id, "", false, nil)
		}
	case "web_search_call":
		id = str(pl, "id")
		call("web_search", object{"action": pl["action"]})
		p.result(id, "", str(pl, "status") == "failed", nil)
	case "function_call_output", "custom_tool_call_output":
		out, pics := p.codexOutput(pl["output"])
		if o := sub(pl, "output"); o != nil {
			out = str(o, "content")
		}
		if p.f.finished && codexStillRuns.MatchString(out) {
			return // its item comes when it ends
		}
		var old struct {
			Output   string `json:"output"`
			Metadata struct {
				ExitCode int `json:"exit_code"`
			} `json:"metadata"`
		}
		failed := false
		if strings.HasPrefix(out, "{") && json.Unmarshal([]byte(out), &old) == nil && old.Output != "" {
			out, failed = old.Output, old.Metadata.ExitCode != 0
		} else {
			head, body, ok := strings.Cut(out, "Output:\n")
			if m := codexExit.FindStringSubmatch(head); m != nil && (ok || len(head) < 200) {
				failed = m[1] != "0"
			}
			if ok && len(head) < 400 {
				out = body
			}
		}
		p.result(id, out, failed, pics)
	}
}

// codexFinished reads the start of a record for which of the two histories it
// is: session_meta says so, or else the first item does. In the older one some
// items are recorded too, beside the calls.
func codexFinished(rd io.Reader) (finished bool) {
	_, _ = scanLines(rd, false, func(_ int64, b []byte) bool {
		o := decode(b)
		pl := sub(o, "payload")
		switch str(o, "type") + " " + str(pl, "type") {
		case "session_meta ":
			finished = str(pl, "history_mode") == "paginated"
			return !finished && str(pl, "history_mode") == ""
		case "event_msg user_message", "event_msg agent_message":
			return false
		case "event_msg item_completed":
			finished = slices.Contains([]string{"UserMessage", "AgentMessage", "Reasoning", "CommandExecution"}, str(sub(pl, "item"), "type"))
			return !finished
		}
		return true
	})
	return finished
}

// codexOutput is a tool's output: a string, or parts with text and pictures.
func (p *chatParser) codexOutput(v any) (string, []ChatPicture) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	var texts []string
	var pics []ChatPicture
	for _, c := range objects(v) {
		if s := str(c, "text"); s != "" {
			texts = append(texts, s)
		}
		pics = append(pics, p.data(str(c, "image_url"))...)
		if str(c, "type") == "image" { // MCP
			pics = append(pics, p.base64(str(c, "mimeType"), str(c, "data"))...)
		}
	}
	return strings.Join(texts, "\n"), pics
}

// agy.

type agyChatStep struct {
	line  int64
	index int
	doc   object
}

// agy keeps the steps for foldAgy. One at or before a step already read takes
// its place and drops what came after it (agy.go).
func (p *chatParser) agy(b []byte) {
	o := decode(b)
	f, ok := o["step_index"].(float64)
	if !ok {
		return
	}
	i := int(f)
	if !p.closed {
		if i >= p.floor {
			return
		}
		n := len(p.steps)
		for n > 0 && p.steps[n-1].index >= i {
			n--
		}
		if n == 0 && p.hasStep && p.steps[0].index > i {
			p.cutAt = p.line
		}
		p.steps = p.steps[:n]
	}
	p.hasStep = true
	p.steps = append(p.steps, agyChatStep{p.line, i, o})
}

// agyFloor finds the first step that a line from end on took back.
func (f *chatFile) agyFloor(p *chatParser, end int64) error {
	err := f.r.agySteps(f.res.Path, end, func(_ *os.File, steps map[agyKey]int64) {
		for k, at := range steps {
			if at >= end {
				p.floor = min(p.floor, k.index)
			}
		}
	})
	if err != nil {
		return missing(ReasonUnreadable, err)
	}
	return nil
}

// agyKey tells a step from every other: one that the user went back over is
// written again under its old index, at another time.
type agyKey struct {
	index    int
	kind, at string
}

func agyKeyOf(line []byte) (agyKey, bool) {
	var s struct {
		Index     *int   `json:"step_index"`
		Type      string `json:"type"`
		CreatedAt string `json:"created_at"`
	}
	if json.Unmarshal(line, &s) != nil || s.Index == nil {
		return agyKey{}, false
	}
	return agyKey{*s.Index, s.Type, s.CreatedAt}, true
}

// agyFile is where the steps stand in one of agy's files, from byte from up to
// byte read: so that a chat asked for every second or two reads only what is
// new of a file that has many megabytes.
type agyFile struct {
	info       os.FileInfo
	from, read int64
	// steps has the last line of each.
	steps map[agyKey]int64
	used  time.Time
}

// agySteps calls use with the file at path and where its steps from a byte on
// stand; steps before it may be among them.
func (r *Reader) agySteps(path string, from int64, use func(fh *os.File, steps map[agyKey]int64)) error {
	r.agyMu.Lock()
	defer r.agyMu.Unlock()
	fh, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { _ = fh.Close() }()
	info, err := fh.Stat()
	if err != nil {
		return err
	}
	now, size := time.Now(), info.Size()
	for p, f := range r.agyFiles {
		if now.Sub(f.used) > grokStoreKept {
			delete(r.agyFiles, p)
		}
	}
	from = lineAfter(fh, min(from, size), size)
	f := r.agyFiles[path]
	if f == nil || !os.SameFile(f.info, info) || size < f.read {
		if from == size {
			use(fh, nil)
			return nil
		}
		f = &agyFile{from: from, read: from, steps: map[agyKey]int64{}}
	}
	f.info, f.used = info, now
	if from < f.from {
		_, err = scanLines(io.NewSectionReader(fh, from, f.from-from), false, func(at int64, b []byte) bool {
			if k, ok := agyKeyOf(b); ok {
				if _, later := f.steps[k]; !later {
					f.steps[k] = from + at
				}
			}
			return true
		})
		if err != nil {
			return err
		}
		f.from = from
	}
	start := f.read
	n, err := scanLines(io.NewSectionReader(fh, start, size-start), false, func(at int64, b []byte) bool {
		if k, ok := agyKeyOf(b); ok {
			f.steps[k] = start + at
		}
		return true
	})
	if err != nil {
		return err
	}
	f.read += n
	r.agyFiles[path] = f
	use(fh, f.steps)
	return nil
}

var agyResultHead = regexp.MustCompile(`^(?:(?:Created|Completed) At: [^\n]*\n)+\n?`)

// foldAgy turns the kept steps into items. A result names no call: it is the
// oldest of the latest message's that has none.
func (p *chatParser) foldAgy() {
	for _, s := range p.steps {
		p.line, p.n, p.pictures = s.line, 0, 0
		p.at = chatTime(s.doc["created_at"])
		doc, cut := p.agyWhole(s)
		text := str(doc, "content")
		mark := func(it *ChatItem) {
			if it != nil {
				it.Cut = it.Cut || cut
			}
		}
		switch str(doc, "type") {
		case "USER_INPUT":
			mark(p.say(ChatUser, agyUserText(text), nil))
		case "PLANNER_RESPONSE":
			p.waiting = nil
			p.say(ChatThinking, str(doc, "thinking"), nil)
			mark(p.say(ChatAssistant, text, nil))
			for _, c := range objects(doc["tool_calls"]) {
				args := object{}
				for k, v := range sub(c, "args") {
					if s, ok := v.(string); ok {
						var inner any
						if json.Unmarshal([]byte(s), &inner) == nil {
							v = inner
						}
					}
					args[k] = v
				}
				if it := p.call("", str(c, "name"), args); it != nil {
					p.waiting = append(p.waiting, it)
				}
			}
		case "GENERIC":
			if len(p.waiting) == 0 || str(doc, "status") == "RUNNING" {
				continue
			}
			if text == "" {
				text = str(doc, "error")
			}
			status := str(doc, "status")
			p.finish(p.waiting[0], agyResultHead.ReplaceAllString(text, ""), status == "ERROR" || status == "CANCELED", nil)
			p.waiting = p.waiting[1:]
		case "ERROR_MESSAGE":
			p.say(ChatNotice, str(doc, "error"), nil)
		case "CHECKPOINT":
			p.say(ChatNotice, "Conversation compacted", nil)
		}
	}
	p.steps = nil
}

// agyWhole is step s with nothing cut short, from transcript_full.jsonl; cut
// says that it is not there.
func (p *chatParser) agyWhole(s agyChatStep) (doc object, cut bool) {
	short := len(list(s.doc["truncated_fields"])) > 0
	for _, k := range []string{"content", "thinking", "error"} {
		short = short || agyCutMark.MatchString(str(s.doc, k))
	}
	if !short {
		return s.doc, false
	}
	key := agyKey{s.index, str(s.doc, "type"), str(s.doc, "created_at")}
	path := filepath.Join(filepath.Dir(p.f.res.Path), "transcript_full.jsonl")
	from := int64(0)
	if st, err := os.Stat(path); err == nil {
		from = max(0, st.Size()-chatReach)
	}
	_ = p.f.r.agySteps(path, from, func(fh *os.File, steps map[agyKey]int64) {
		at, ok := steps[key]
		if !ok {
			return
		}
		_, _ = scanLines(io.NewSectionReader(fh, at, chatLine), false, func(_ int64, b []byte) bool {
			if k, ok := agyKeyOf(b); ok && k == key {
				doc = decode(b)
			}
			return false
		})
		if doc == nil { // not the file that was read
			delete(p.f.r.agyFiles, path)
		}
	})
	if doc != nil {
		return doc, false
	}
	if time.Since(p.f.info.ModTime()) < agyLate {
		p.late = true
	}
	return s.doc, true
}

// Grok Build.

func (p *chatParser) grok(b []byte) {
	o := decode(b)
	parts := func(v any) (string, []ChatPicture) {
		if s, ok := v.(string); ok {
			return s, nil
		}
		var texts []string
		var pics []ChatPicture
		for _, c := range objects(v) {
			switch str(c, "type") {
			case "text":
				texts = append(texts, str(c, "text"))
			case "image":
				if url := str(c, "url"); strings.HasPrefix(url, "data:") {
					pics = append(pics, p.data(url)...)
				} else if !strings.Contains(url, "://") || strings.HasPrefix(url, "file://") {
					pics = append(pics, p.file(url)...)
				}
			}
		}
		return strings.Join(texts, "\n"), pics
	}
	switch str(o, "type") {
	case "user":
		text, pics := parts(o["content"])
		switch str(o, "synthetic_reason") {
		case "", "human", "interjection":
			if text = strings.TrimSpace(grokUserText(text)); !grokOwn.MatchString(text) {
				p.say(ChatUser, text, pics)
			}
		case "compaction_meta":
			p.say(ChatNotice, "Conversation compacted", nil)
		}
	case "assistant":
		text, _ := parts(o["content"])
		p.say(ChatAssistant, text, nil)
		for _, c := range objects(o["tool_calls"]) {
			var input any
			if json.Unmarshal([]byte(str(c, "arguments")), &input) != nil {
				input = str(c, "arguments")
			}
			p.call(str(c, "id"), str(c, "name"), input)
		}
	case "tool_result":
		text, pics := parts(o["content"])
		_, more := parts(o["images"])
		// Only its database says whether a tool failed (grokstore.go).
		p.result(str(o, "tool_call_id"), text, yes(o, "failed"), append(pics, more...))
	case "reasoning":
		var out []string
		for _, s := range objects(o["summary"]) {
			out = append(out, str(s, "text"))
		}
		p.say(ChatThinking, strings.Join(out, "\n\n"), nil)
	}
}

// grokOwn opens the message with which Grok describes the computer.
var grokOwn = regexp.MustCompile(`^<(?:user_info|project_layout|git_status|fork-context|agent-memory|background_context|rules)>`)

// The tools.

// toolKinds says what the programs' tools do, by their names in lower case.
var toolKinds = map[string]string{
	"bash": "run", "shell": "run", "shell_command": "run", "exec_command": "run", "exec": "run", "run_command": "run", "run_terminal_command": "run",
	"read": "read", "read_file": "read", "readlints": "read", "view_file": "read", "view_image": "read", "list_dir": "read", "ls": "read", "notebookread": "read",
	"edit": "edit", "multiedit": "edit", "write": "edit", "notebookedit": "edit", "apply_patch": "edit", "search_replace": "edit",
	"strreplace": "edit", "delete": "edit", "editnotebook": "edit", "write_file": "edit", "write_to_file": "edit", "edit_file": "edit", "replace_file_content": "edit", "multi_replace_file_content": "edit",
	"grep": "search", "glob": "search", "grep_search": "search", "find_by_name": "search", "codebase_search": "search", "semanticsearch": "search", "toolsearch": "search", "tool_search": "search",
	"webfetch": "web", "websearch": "web", "web_fetch": "web", "web_search": "web", "search_web": "web", "read_url_content": "web",
	"agent": "agent", "task": "agent", "spawn_subagent": "agent", "spawn_agent": "agent",
	"askuserquestion": "ask", "ask_user_question": "ask", "ask_question": "ask", "askquestion": "ask", "request_user_input": "ask", "exitplanmode": "ask",
}

// toolTitles are the arguments that say in one line what a call is about, the
// best first.
var toolTitles = map[string][]string{
	"run":    {"command", "cmd", "CommandLine"},
	"read":   {"file_path", "path", "target_file", "AbsolutePath", "Path", "TargetFile", "target_directory", "DirectoryPath"},
	"edit":   {"file_path", "notebook_path", "path", "TargetFile", "Path", "target_file"},
	"search": {"pattern", "glob_pattern", "query", "Query", "Pattern"},
	"web":    {"query", "url", "Url", "Query"},
	"agent":  {"description", "prompt"},
	"other":  {"description", "title", "name", "query", "toolAction"},
}

// describe is the running call of a tool: its kind, a title and, for a
// command or an edit, what it was given in full.
func (f *chatFile) describe(name string, input any) *ChatTool {
	cwd := f.cwd
	t := &ChatTool{Name: name, What: toolKinds[strings.ToLower(name)], State: ToolRunning}
	if t.What == "" {
		t.What = "other"
	}
	args, _ := input.(object)
	for _, k := range toolTitles[t.What] {
		if s := words(args[k]); s != "" {
			t.Title = s
			break
		}
	}
	switch t.What {
	case "run":
		if t.Title == "" {
			t.Title, _ = input.(string)
		}
		t.Input = t.Title
	case "read", "edit":
		t.Title = shortPath(t.Title, cwd)
		if t.What == "edit" {
			title, diff := editDiff(args, input, cwd)
			if t.Title == "" {
				t.Title = title
			}
			t.Input = diff
		}
	case "ask":
		if t.Input = str(args, "plan"); t.Input == "" {
			t.Title, t.Input = questions(args)
		}
	case "web":
		if a := sub(args, "action"); t.Title == "" && a != nil {
			for _, k := range []string{"query", "url", "pattern"} {
				if t.Title == "" {
					t.Title = str(a, k)
				}
			}
		}
	case "agent":
		t.Input = str(args, "prompt")
	default:
		if s, ok := input.(string); ok {
			t.Input = s
		} else if len(args) > 1 || t.Title == "" && len(args) > 0 {
			if b, err := json.MarshalIndent(args, "", "  "); err == nil {
				t.Input = string(b)
			}
		}
	}
	t.Title = oneLine(f.mask(t.Title))
	t.Input = middle(f.mask(strings.TrimSpace(plain(t.Input))), chatDetail)
	if t.Input == t.Title {
		t.Input = ""
	}
	return t
}

// words is an argument as text. A command can be a list: a shell, its flag and
// the line, or the words of the command.
func words(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	var out []string
	for _, w := range list(v) {
		s, ok := w.(string)
		if !ok {
			return ""
		}
		out = append(out, s)
	}
	if len(out) == 3 && strings.HasPrefix(out[1], "-") && strings.HasSuffix(out[1], "c") && strings.HasSuffix(out[0], "sh") {
		return strings.TrimSpace(out[2])
	}
	return strings.Join(out, " ")
}

func oneLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(plain(s)), "\n")
	if short := clipRunes(s, chatTitle); len(short) < len(s) {
		return short + "…"
	}
	return s
}

// shortPath is a path as seen from the agent's folder.
func shortPath(path, cwd string) string {
	if cwd != "" {
		if rel, err := filepath.Rel(cwd, path); err == nil && filepath.IsAbs(path) && rel != "." && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return path
}

// editDiff is what an edit changes, as lines with - and +, and a title when
// the arguments hold no path of their own.
func editDiff(args object, input any, cwd string) (title, diff string) {
	var b strings.Builder
	lines := func(mark, text string) {
		if text != "" {
			b.WriteString(mark + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+mark) + "\n")
		}
	}
	first := func(o object, keys ...string) string {
		for _, k := range keys {
			if s := str(o, k); s != "" {
				return s
			}
		}
		return ""
	}
	pair := func(o object) {
		lines("-", first(o, "old_string", "TargetContent", "old_str"))
		lines("+", first(o, "new_string", "ReplacementContent", "new_str", "content", "contents", "CodeContent", "new_source"))
	}
	if patch, ok := input.(string); ok || str(args, "input") != "" {
		if !ok {
			patch = str(args, "input")
		}
		var names []string
		for _, l := range strings.Split(patch, "\n") {
			for _, head := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: "} {
				if name, ok := strings.CutPrefix(l, head); ok {
					names = append(names, shortPath(strings.TrimSpace(name), cwd))
				}
			}
		}
		return strings.Join(names, ", "), patch
	}
	if changes := sub(args, "changes"); changes != nil {
		var names []string
		for name := range changes {
			names = append(names, name)
		}
		slices.Sort(names)
		for i, name := range names {
			c := sub(changes, name)
			names[i] = shortPath(strings.TrimPrefix(name, "file://"), cwd)
			if len(names) > 1 {
				b.WriteString("@@ " + names[i] + "\n")
			}
			switch str(c, "type") {
			case "add":
				lines("+", str(c, "content"))
			case "delete":
				lines("-", str(c, "content"))
			default:
				b.WriteString(str(c, "unified_diff"))
			}
		}
		return strings.Join(names, ", "), b.String()
	}
	pair(args)
	for _, key := range []string{"edits", "ReplacementChunks"} {
		for _, e := range objects(args[key]) {
			pair(e)
		}
	}
	return "", b.String()
}

// questions are what the user is asked, with the choices.
func questions(args object) (title, text string) {
	all := objects(args["questions"])
	if len(all) == 0 && str(args, "question") != "" {
		all = []object{args}
	}
	var b strings.Builder
	for _, q := range all {
		if title == "" {
			title = str(q, "question")
		}
		b.WriteString(str(q, "question") + "\n")
		for _, o := range list(q["options"]) {
			label, _ := o.(string)
			if m, ok := o.(object); ok {
				label = str(m, "label")
			}
			if label != "" {
				b.WriteString("• " + label + "\n")
			}
		}
	}
	return title, b.String()
}

// openRegular opens a file, and nothing that a read would wait on. An agent can
// put a pipe where its record is expected, and opening that waits for a writer.
func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, cmp.Or(err, os.ErrNotExist)
	}
	return f, nil
}
