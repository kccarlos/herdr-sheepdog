package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

// `sheepdog project` is what the lead and the threads of a project say to the
// daemon (dev/design/0026-projects.md, section 6). The daemon keeps every rule;
// here the words are only taken apart and sent. Nothing printed repeats an
// argument, because one of them is the key.

const projectReportPath = "/api/projects/report"

// projectTimeout is above the daemon's own 90 s for one command, and below the
// 2 minutes an agent's shell waits.
const projectTimeout = 100 * time.Second

// noAnswer is the sentence of design 8.5.
const noAnswer = "Sheepdog did not answer. Is it running?"

func printProjectUsage(w io.Writer) {
	fprintln(w, `usage: sheepdog project --run <key> <verb> [thread] ["text"] [--flag "value"]...

For an agent that Sheepdog started in a project. Your key is in the messages
you got from Sheepdog. Keep the command on one line, each text in quotes.

Lead:
  status                          every thread, its result, what waits
  start "title" --brief "task"    a new thread; [--point "detail"] [--write --file "path"] [--agent claude|codex] [--model "name"]
  suggest "title" --line "what the user gets" --brief "task" [--begin]
                                  a thread the user may start; the other flags of start too
  start s4                        a suggestion the user said yes to
  tell t2 "text"                  answer a thread or give its next step
  accept t2 "what you checked"    after you looked at its result yourself
  stop t2, close t2               interrupt a thread, end a finished one
  decide "question" --option "A" --option "B" [--reason "why"]     ask the user
  state "where it stands"         for a lead that takes over
  note "fact" [--pin]             for every thread

Thread:
  status                          your task again, and the pinned notes
  steps --step "first" --step "second"            your checklist
  step 1                          that step is done
  ask "question"                  then end your turn; the answer comes to you
  blocked "what stops you"        then end your turn
  result "what you did" [--point "..."] [--path "file"] [--link "url"] [--not-done "..."] [--question "..."]
  note "fact"                     for everybody

Refused? Do what the answer says, and do not work around it. Only the user
approves permissions, spending, publishing, releasing and deleting data.`)
}

// projectFlags are the flags of every verb; true for one that takes no value.
// Which verb takes which is the daemon's to say.
var projectFlags = map[string]bool{
	"brief": false, "point": false, "file": false, "agent": false, "model": false,
	"option": false, "reason": false, "step": false, "path": false, "link": false, "not-done": false, "question": false,
	"line": false, "write": true, "pin": true, "begin": true,
}

// projectTargets are the verbs whose first word is a thread.
var projectTargets = []string{projects.VerbTell, projects.VerbAccept, projects.VerbStop, projects.VerbClose}

func runProject(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "help" || len(args) > 0 && asksHelp(args[:1]) {
		printProjectUsage(stdout)
		return 0
	}
	c, bad := parseProject(args)
	if bad != nil {
		return printProjectReply(*bad, stdout, stderr)
	}
	if c.Key == "" || c.Verb == "" {
		printProjectUsage(stderr)
		if o := style.For(stderr); len(args) == 0 && o.Styled {
			showProjectsHint(o)
		}
		return 2
	}
	cfg, err := config.Load("")
	if err != nil {
		fprintf(stderr, "sheepdog project: %v\n", err)
		return 1
	}
	return printProjectReply(sendProject(ctx, daemon.LocalURL(cfg.Web.Bind, cfg.Web.Port), cfg.DataDir, c), stdout, stderr)
}

// showProjectsHint is for the person who typed the agents' command by mistake.
func showProjectsHint(o style.Out) {
	o.Gap()
	o.Say("Looking for your projects?")
	o.Next("sheepdog projects")
}

func printProjectReply(r projects.Reply, stdout, stderr io.Writer) int {
	if r.OK {
		fprintln(stdout, r.Say)
		return 0
	}
	fprintln(stderr, r.Why)
	if r.Fix != "" {
		fprintln(stderr, r.Fix)
	}
	return 1
}

// parseProject takes the words apart. bad is a refusal made here: a word that
// would otherwise be lost or be taken for another one.
func parseProject(args []string) (c projects.Command, bad *projects.Reply) {
	refuse := func(why, fix string) (projects.Command, *projects.Reply) {
		return projects.Command{}, &projects.Reply{Code: projects.CodeBadInput, Why: why, Fix: fix}
	}
	known := func(a string) (name, value string, isFlag, hasValue bool) {
		if !strings.HasPrefix(a, "--") {
			return "", "", false, false
		}
		name, value, hasValue = strings.Cut(a[2:], "=")
		_, ok := projectFlags[name]
		return name, value, ok || name == "run", hasValue
	}
	c.Flags = map[string][]string{}
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
			continue
		}
		name, value, ok, given := known(a)
		if !ok {
			return refuse("A flag is not known.", "See the flags with: sheepdog project --help. Put a text that begins with -- after other words.")
		}
		if projectFlags[name] {
			if given {
				return refuse("--"+name+" takes no value.", "Leave the value out.")
			}
			c.Flags[name] = []string{"true"}
			continue
		}
		if !given {
			if i++; i < len(args) {
				value = args[i]
			}
			if _, _, next, _ := known(value); next || i == len(args) {
				return refuse("--"+name+" has no value.", "Put its value after it, in quotes.")
			}
		}
		if name == "run" {
			c.Key = value
		} else {
			c.Flags[name] = append(c.Flags[name], value)
		}
	}
	if len(words) > 0 {
		c.Verb, words = words[0], words[1:]
	}
	if len(words) > 0 && slices.Contains(projectTargets, c.Verb) {
		c.Target, words = words[0], words[1:]
	}
	if len(words) > 1 {
		return refuse("There is more than one text.", "Put the whole text in one pair of quotes.")
	}
	if len(words) == 1 {
		c.Text = words[0]
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id) // never fails (crypto/rand)
	c.ID = "c-" + hex.EncodeToString(id)
	return c, nil
}

// sendProject sends by HTTP. Where a sandbox stops that before anything was
// sent, and the run has a mailbox, it uses the mailbox.
func sendProject(ctx context.Context, base, dataDir string, c projects.Command) projects.Reply {
	body, err := json.Marshal(c)
	if err != nil {
		return projects.Reply{Why: "The command could not be written.", Fix: "Send plain text."}
	}
	if len(body) > projects.MailMaxBytes {
		return projects.Reply{Code: projects.CodeBadInput, Why: "The command is longer than 64 KiB.", Fix: "Send less text, and name files instead."}
	}
	var reply projects.Reply
	if box := projectMailbox(dataDir, c.Key); box == "" {
		err = postJSONInto(ctx, base, projectReportPath, json.RawMessage(body), &reply, projectTimeout)
	} else if err = postOnce(ctx, base, projectReportPath, body, &reply, projectTimeout); errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, fs.ErrPermission) {
		return mailProject(ctx, box, c.ID, body)
	}
	switch {
	case err == nil:
		return reply
	case strings.HasPrefix(err.Error(), fmt.Sprintf("%s: %d", projectReportPath, http.StatusNotFound)),
		strings.HasPrefix(err.Error(), fmt.Sprintf("%s: %d", projectReportPath, http.StatusMethodNotAllowed)):
		return projects.Reply{Why: "The running Sheepdog does not know projects.", Fix: "Stop and tell the user to update Sheepdog and restart it."}
	}
	return projects.Reply{Why: "Sheepdog did not take the command: " + err.Error(), Fix: "Run status before you send it again. If that fails too, tell the user."}
}

// projectKeyRe is a key, <project>.<run>.<random>: its parts name a folder, so
// nothing else may stand in them.
var projectKeyRe = regexp.MustCompile(`^(p[a-z0-9]+)\.([lt][0-9]+)\.[a-z0-9]+$`)

// projectMailbox is the folder of the run's mail, "" when there is none.
func projectMailbox(dataDir, key string) string {
	m := projectKeyRe.FindStringSubmatch(key)
	if m == nil {
		return ""
	}
	box := filepath.Join(dataDir, "projects", m[1], "mail", m[2])
	if fi, err := os.Stat(box); err != nil || !fi.IsDir() {
		return ""
	}
	return box
}

// mailEvery is how often the command looks for its answer.
const mailEvery = 200 * time.Millisecond

// mailPause waits between two looks (tests answer in it instead).
var mailPause = func(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// mailProject leaves the command in the mailbox and waits for the answer
// (design 8.5). The request has its name only once it is whole.
func mailProject(ctx context.Context, box, id string, body []byte) projects.Reply {
	in, out := filepath.Join(box, "in", id+".json"), filepath.Join(box, "out", id+".json")
	err := os.MkdirAll(filepath.Dir(in), 0o700)
	if err == nil {
		err = os.WriteFile(in+".tmp", body, 0o600)
	}
	if err == nil {
		err = os.Rename(in+".tmp", in)
	}
	if err != nil {
		_ = os.Remove(in + ".tmp")
		return projects.Reply{Why: "The command could not be left for Sheepdog: " + err.Error(), Fix: "Tell the user."}
	}
	answer := func() (r projects.Reply, ok bool) {
		raw, err := os.ReadFile(out)
		// Half an answer is none yet.
		if err != nil || json.Unmarshal(raw, &r) != nil {
			return r, false
		}
		_ = os.Remove(out)
		return r, true
	}
	for waited := time.Duration(0); waited < projects.MailWait && ctx.Err() == nil; waited += mailEvery {
		if r, ok := answer(); ok {
			return r
		}
		mailPause(ctx, mailEvery)
	}
	// Taken back, so that it is not done later, when the agent has been told
	// that nobody answered. Then once more: it may have been answered just now.
	_ = os.Remove(in)
	if r, ok := answer(); ok {
		return r
	}
	return projects.Reply{Why: noAnswer, Fix: "It may still be done. Run status before you send it again."}
}
