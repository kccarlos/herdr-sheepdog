package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/files"
	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// The slash commands the user's own screens offer while "/" is typed to an
// agent (GET /api/agents/{pane_id}/commands). A help to type, not a rail: what
// is not listed can be typed as before, so the list need not follow every
// release of the agents' programs.

// AgentCommand is one of them.
type AgentCommand struct {
	Name  string `json:"name"` // with its "/"
	About string `json:"about,omitempty"`
	// Args are words offered after the name.
	Args []string `json:"args,omitempty"`
	// Menu is the title under which the open agent's menu offers Args; set
	// only where the program takes the word on the command itself, without a
	// picker. A pick is typed as "<name> <word>".
	Menu string `json:"menu,omitempty"`
}

// builtinCommands are the few useful commands of each program. One that ends or
// wipes the conversation (/clear, /exit, /logout) does not belong here.
var builtinCommands = map[string][]AgentCommand{
	// code.claude.com/docs/en/commands, read 2026-12-31; "/model <name>" and
	// "/effort <level>" switch without a picker (the same page and
	// code.claude.com/docs/en/model-config, read 2027-01-01).
	brain.SpawnClaude: {
		{Name: "/model", About: "Switch the model, for new sessions too", Args: modelChoices[brain.SpawnClaude], Menu: "Model"},
		// "auto" goes back to the model's own level.
		{Name: "/effort", About: "Set how hard the model thinks, for new sessions too", Args: append(slices.Clone(effortChoices[brain.SpawnClaude]), "auto"), Menu: "Effort"},
		{Name: "/compact", About: "Free up context with a summary"},
		{Name: "/context", About: "Show what fills the context"},
		{Name: "/usage", About: "Show the cost and your plan's limits"},
		{Name: "/plan", About: "Plan before the work starts"},
		{Name: "/code-review", About: "Look for bugs in the current changes"},
		{Name: "/diff", About: "Show the changes not committed"},
	},
	// developers.openai.com/codex/cli/slash-commands, read 2026-12-31.
	brain.SpawnCodex: {
		{Name: "/model", About: "Switch the model", Args: modelChoices[brain.SpawnCodex]},
		{Name: "/permissions", About: "Set what it may do without asking"},
		{Name: "/compact", About: "Free up context with a summary"},
		{Name: "/status", About: "Show the settings and token use"},
		{Name: "/usage", About: "Show your account's token use"},
		{Name: "/plan", About: "Plan before the work starts"},
		{Name: "/review", About: "Review the changes in the folder"},
		{Name: "/diff", About: "Show the changes not committed"},
	},
}

const (
	ownCommandsMax  = 100     // offered
	ownEntriesMax   = 500     // looked at, in all folders together
	ownHeadMax      = 4 << 10 // bytes read of a file
	commandAboutMax = 120     // characters
)

// commandWord is a name that can be typed after the "/".
var commandWord = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._:-]{0,63}$`)

// AgentCommands lists the commands of the agent in paneID. own adds the user's
// own of Claude Code, from the agent's folder and Claude Code's home.
func (s *Supervisor) AgentCommands(_ context.Context, paneID string, own bool) ([]AgentCommand, error) {
	row, _, ok := s.windowAgent(paneID, true)
	if !ok {
		return nil, noMessage(reasonNoAgent)
	}
	out := append([]AgentCommand{}, builtinCommands[row.Kind]...)
	if !own || row.Kind != brain.SpawnClaude || hc.IsRemote(paneID) {
		return out, nil
	}
	o := ownCommands{left: ownEntriesMax, access: fsaccess.NewSet(), mask: s.cfg.Redactor.String}
	// Of one name Claude Code runs the user's own before the project's, and
	// either before its own (code.claude.com/docs/en/skills).
	o.read(s.cfg.WorkerLog.ClaudeHome(), "")
	// The rule of the file browser: not a private folder, nor the home folder,
	// whose .claude was the one above.
	if row.Cwd != "" && files.CheckRoot(row.Cwd) == nil {
		o.read(row.Cwd, ".claude")
	}
	out = slices.DeleteFunc(out, func(c AgentCommand) bool { return o.has(c.Name) })
	return append(out, o.found...), nil
}

// ownCommands collects the user's own commands. It goes through os.Root and
// follows no link below the folder it starts in.
type ownCommands struct {
	left   int
	access *fsaccess.Set
	mask   func(string) string
	found  []AgentCommand
}

func (o *ownCommands) has(name string) bool {
	return slices.ContainsFunc(o.found, func(c AgentCommand) bool { return c.Name == name })
}

// read takes the skills and commands of base/sub.
func (o *ownCommands) read(base, sub string) {
	if !o.access.OK(base) {
		return
	}
	if info, err := os.Stat(base); err != nil || !info.IsDir() { // OpenRoot would wait on a FIFO
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	if sub != "" && !realDir(root, sub) {
		return
	}
	for _, e := range o.list(root, path.Join(sub, "skills")) {
		if e.IsDir() {
			o.add(root, path.Join(sub, "skills", e.Name(), "SKILL.md"), e.Name())
		}
	}
	o.commands(root, path.Join(sub, "commands"), "")
}

// commands takes the .md files of dir, and of the folders in it: a/b.md is /a:b.
func (o *ownCommands) commands(root *os.Root, dir, prefix string) {
	for _, e := range o.list(root, dir) {
		if name, md := strings.CutSuffix(e.Name(), ".md"); md {
			o.add(root, path.Join(dir, e.Name()), prefix+name)
		} else if e.IsDir() {
			o.commands(root, path.Join(dir, e.Name()), prefix+e.Name()+":")
		}
	}
}

func realDir(root *os.Root, dir string) bool {
	info, err := root.Lstat(dir)
	return err == nil && info.IsDir()
}

// list is what dir holds under names that are not secret, by name.
func (o *ownCommands) list(root *os.Root, dir string) []fs.DirEntry {
	if o.left <= 0 || !realDir(root, dir) {
		return nil
	}
	f, err := root.Open(dir)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	entries, _ := f.ReadDir(o.left)
	o.left -= len(entries)
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return files.Sensitive(e.Name()) })
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries
}

// add offers the command name that file is, with its description.
func (o *ownCommands) add(root *os.Root, file, name string) {
	if len(o.found) >= ownCommandsMax || !commandWord.MatchString(name) || o.has("/"+name) {
		return
	}
	if info, err := root.Lstat(file); err != nil || !info.Mode().IsRegular() {
		return
	}
	f, err := root.OpenFile(file, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return
	}
	head, _ := io.ReadAll(io.LimitReader(f, ownHeadMax))
	about, offered := commandHead(head)
	if offered {
		o.found = append(o.found, AgentCommand{Name: "/" + name, About: clipRunes(o.mask(about), commandAboutMax)})
	}
}

// commandHead reads the description between the two "---" lines a file starts
// with; offered is false for a skill that is not for the user to type.
func commandHead(head []byte) (about string, offered bool) {
	lines := bufio.NewScanner(bytes.NewReader(head))
	if !lines.Scan() || strings.TrimSpace(lines.Text()) != "---" {
		return "", true
	}
	offered = true
	in := false // the description goes on in the indented lines below it
	for lines.Scan() {
		line := lines.Text()
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if in {
				about += " " + strings.TrimSpace(line)
			}
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		in = key == "description"
		switch key {
		case "description":
			about = strings.TrimLeft(value, "|>+-")
		case "user-invocable":
			offered = value != "false"
		}
	}
	return strings.Trim(strings.Join(strings.Fields(about), " "), `"'`), offered
}
