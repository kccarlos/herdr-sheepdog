package workerlog

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The Antigravity CLI (agy). A conversation is a folder named by its id:
//
//	<root>/brain/<id>/.system_generated/logs/transcript.jsonl
//
// one step per line, long fields cut short ("truncated_fields", or a
// "<truncated N bytes>" in the text), with the same steps whole in
// transcript_full.jsonl beside it. A running agy holds
// <root>/presence/<id>.lock open for the conversation it shows. Neither is
// documented by Google: the shapes here are those of agy 1.5.0 to 1.6
// (testdata/README.md says where from).

// agyLog is the transcript of the conversation id under root.
func agyLog(root, id string) string {
	return filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl")
}

func (r *Reader) locateAgyID(id string) string {
	for _, root := range r.opts.AgyRoots {
		if p := agyLog(root, id); fileExists(p) {
			return p
		}
	}
	return ""
}

// agyIDFromPath is the conversation of a transcript's path, or "".
func agyIDFromPath(p string) string {
	id := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p))))
	if isUUIDLike(id) {
		return id
	}
	return ""
}

// agyFromOpenFiles finds the conversation whose presence lock is among
// paths; of several, the one written last. path is "" when it has no
// transcript yet.
func agyFromOpenFiles(paths []string) (id, path string) {
	var last time.Time
	for _, lock := range paths {
		dir, name := filepath.Split(lock)
		cand, ok := strings.CutSuffix(name, ".lock")
		if filepath.Base(dir) != "presence" || !ok || !isUUIDLike(cand) {
			continue
		}
		p := agyLog(filepath.Dir(filepath.Clean(dir)), cand)
		st, err := os.Stat(p)
		if err != nil {
			p = ""
			if st, err = os.Stat(lock); err != nil {
				continue
			}
		}
		if id == "" || st.ModTime().After(last) {
			id, path, last = cand, p, st.ModTime()
		}
	}
	return id, path
}

// agyStep is the part of a transcript line read here.
type agyStep struct {
	Index     *int            `json:"step_index"`
	Type      string          `json:"type"`
	CreatedAt string          `json:"created_at"`
	Content   string          `json:"content"`
	Error     string          `json:"error"`
	Truncated json.RawMessage `json:"truncated_fields"`
	ToolCalls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"tool_calls"`
}

// agyEdits are the tools whose Path or TargetFile is a file the worker changed.
var agyEdits = map[string]bool{
	"write_to_file": true, "write_file": true, "edit_file": true,
	"replace_file_content": true, "multi_replace_file_content": true,
}

var agyCutMark = regexp.MustCompile(`<truncated \d+ bytes>`)

// agy keeps one line for foldAgy. A step at or before one already kept
// takes its place and drops what came after: the user went back to an
// earlier message, or agy wrote a step again.
func (a *accumulator) agy(b []byte) {
	var s agyStep
	if json.Unmarshal(b, &s) != nil || s.Index == nil {
		return
	}
	n := len(a.agySteps)
	for n > 0 && *a.agySteps[n-1].Index >= *s.Index {
		n--
	}
	a.agySteps = append(a.agySteps[:n], s)
}

// foldAgy folds the kept steps: USER_INPUT is an instruction, and
// PLANNER_RESPONSE the worker's words and tool calls. A GENERIC step (a
// tool's result), the system's own messages and the thinking are not the
// worker speaking.
func (a *accumulator) foldAgy() {
	var short *agyStep // the last message, when agy cut it short
	for _, s := range a.agySteps {
		switch s.Type {
		case "USER_INPUT":
			a.instruction(agyUserText(s.Content))
		case "PLANNER_RESPONSE":
			a.stopErr = nil
			a.assistant(s.Content, false)
			if strings.TrimSpace(s.Content) != "" {
				if short = nil; s.cut() {
					short, a.cut = &s, true
				}
			}
			for _, c := range s.ToolCalls {
				a.tool(c.Name)
				var args struct{ Path, TargetFile string }
				if agyEdits[c.Name] && json.Unmarshal(c.Args, &args) == nil {
					a.file(agyArg(args.Path))
					a.file(agyArg(args.TargetFile))
				}
			}
		case "ERROR_MESSAGE":
			a.stopErr = ClassifyError(0, "", s.Error, 0)
		}
	}
	a.agySteps = nil
	if short == nil {
		return
	}
	if whole, ok := agyWhole(a.path, *short); ok && a.lastAssistant != "" {
		a.assistant(whole, false)
	} else if ok { // the user has written since
		a.prevAssistant = clipRunes(strings.TrimSpace(whole), a.max)
		a.prevCut = len(a.prevAssistant) < len(strings.TrimSpace(whole))
	}
}

// cut reports whether the step's text is not whole in this file.
func (s agyStep) cut() bool {
	var names []string
	if json.Unmarshal(s.Truncated, &names) == nil {
		for _, n := range names {
			if n == "content" {
				return true
			}
		}
	}
	return agyCutMark.MatchString(s.Content)
}

// agyWhole is the text of step s in transcript_full.jsonl beside path. The
// step is the same one when its index, type and time are: a step the user
// went back over is written again under its old index.
func agyWhole(path string, s agyStep) (string, bool) {
	var text string
	found := false
	_ = scanTail(filepath.Join(filepath.Dir(path), "transcript_full.jsonl"), MaxBacklog, func(line []byte) {
		if s.CreatedAt != "" && !bytes.Contains(line, []byte(s.CreatedAt)) {
			return
		}
		var f agyStep
		if json.Unmarshal(line, &f) == nil && f.Index != nil && *f.Index == *s.Index && f.Type == s.Type && f.CreatedAt == s.CreatedAt && !f.cut() {
			text, found = f.Content, true
		}
	})
	return text, found
}

// agyUserText is what the user typed, without the metadata agy adds.
func agyUserText(content string) string {
	if _, rest, ok := strings.Cut(content, "<USER_REQUEST>"); ok {
		content, _, _ = strings.Cut(rest, "</USER_REQUEST>")
	}
	for _, tag := range []string{"<ADDITIONAL_METADATA>", "<USER_SETTINGS_CHANGE>"} {
		content, _, _ = strings.Cut(content, tag)
	}
	return content
}

// agyArg decodes a tool argument, which agy writes as JSON inside a string.
func agyArg(v string) string {
	var s string
	if json.Unmarshal([]byte(v), &s) == nil {
		return s
	}
	return v
}

// AgyFullDuplex reports whether agy's own settings let it be interrupted while it
// speaks (`/voice duplex on`). It is off in agy unless they say so.
func (r *Reader) AgyFullDuplex() bool {
	for _, root := range r.opts.AgyRoots {
		b, err := os.ReadFile(filepath.Join(root, "settings.json"))
		if err != nil {
			continue
		}
		var set struct {
			Flat  bool `json:"voice.fullDuplex"`
			Voice struct {
				FullDuplex bool `json:"fullDuplex"`
			} `json:"voice"`
		}
		return json.Unmarshal(b, &set) == nil && (set.Flat || set.Voice.FullDuplex)
	}
	return false
}
