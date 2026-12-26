package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// assistantView is what an assistant may know (dev/design/0019-connect-assistants.md
// "What status may say"). Besides the inbox, where a plan waits for the person, it holds
// only functions that read, and copies single fields out
// of what they return: titles, questions, commands, screens, paths, goals and reasons stay behind.
type assistantView struct {
	computer  identity.Computer
	homes     []string // the home folder, as homeFolders lists it
	redact    func(string) string
	agents    func() []state.Agent
	questions func() []state.PendingAction
	snapshot  func(context.Context) (herdr.Snapshot, error)
	projects  func() []factory.ProjectHead
	asks      func(open bool) []flow.Ask
	inbox     plans.Inbox // nil when plans.json cannot be read
	progress  func(project, plan string) (string, []factory.PlanTask, error)
	repoAt    func(repo string) (folder string, err error)
}

var errNoPlans = errors.New("plans are not available")

// ProposePlan leaves the plan in the inbox and does nothing else.
func (v *assistantView) ProposePlan(ctx context.Context, by mcp.Caller, p mcp.Proposal) (mcp.Proposed, error) {
	if v.inbox == nil {
		return mcp.Proposed{}, errNoPlans
	}
	folder := ""
	switch {
	case (p.Place == "") == (p.Repo == ""):
		return mcp.Proposed{}, mcp.Refusal("Give either place, the id of one that status lists, or repo, not both.")
	case p.Repo != "":
		var err error
		if folder, err = v.repoAt(p.Repo); err != nil {
			return mcp.Proposed{}, v.refusal(err, "")
		}
	default:
		_, folders := v.look(ctx)
		if folder = folders[p.Place]; folder == "" {
			return mcp.Proposed{}, mcp.Refusal("There is no such place. Take the id of one that status lists.")
		}
	}
	var files []plans.Listed
	for _, f := range p.Files {
		files = append(files, plans.Listed(f))
	}
	got, err := v.inbox.Propose(plans.Draft{Connection: by.Connection, Source: by.Site, Folder: folder, Repo: p.Repo, Title: p.Title, Text: p.Plan, DoneWhen: p.DoneWhen, Files: files})
	if err != nil {
		return mcp.Proposed{}, v.refusal(err, folder)
	}
	return mcp.Proposed{ID: got.ID, State: "waiting for you in Sheepdog"}, nil
}

// refusal passes on why a plan was refused. The one that names a project names the place
// instead, as status does: a project's own name can be the account name.
func (v *assistantView) refusal(err error, folder string) error {
	var ref *factory.Refusal
	if !errors.As(err, &ref) {
		return err
	}
	const busy = " already has a project"
	if _, rest, ok := strings.Cut(ref.Why, busy); ok {
		return mcp.Refusal(v.folderName(folder) + busy + rest)
	}
	return mcp.Refusal(ref.Why)
}

// steps are our words for a task's stage; why it waits can hold a question.
var steps = map[string]string{
	"ci": "CI checks", "waiting_on_dep": "waiting for another task", "blocked_or_failed": "stuck, its coordinator decides",
	"owner_gate": "waiting for the person's approval", "owner_answer": "waiting for the person's answer",
}

func (v *assistantView) ReadPlan(_ context.Context, by mcp.Caller, id string) (mcp.Progress, error) {
	if v.inbox == nil {
		return mcp.Progress{}, errNoPlans
	}
	p, err := v.inbox.Read(by.Connection, id)
	if err != nil {
		return mcp.Progress{}, v.refusal(err, "")
	}
	switch p.State {
	case plans.Declined:
		return mcp.Progress{State: "declined"}, nil
	case plans.Expired:
		return mcp.Progress{State: "ended"}, nil
	case plans.Started:
	default: // a start that is not over still waits, perhaps for a second press
		return mcp.Progress{State: "waiting"}, nil
	}
	if p.Project == "" {
		for _, a := range v.agents() { // one first seen a minute after Start is another, in a pane id used again
			if a.PaneID == p.PaneID && a.Kind != "" && a.State.Valid() && a.FirstSeen.Before(p.ChangedAt.Add(time.Minute)) {
				return mcp.Progress{State: "started", AgentState: string(a.State)}, nil
			}
		}
		return mcp.Progress{State: "ended"}, nil
	}
	state, tasks, err := v.progress(p.Project, p.ID)
	out := mcp.Progress{State: "started", Counts: map[string]int{}}
	switch state {
	case "finished":
		out.State = "done"
	case "stopped", "ended":
		out.State = "ended"
	}
	for _, t := range tasks {
		step := cmp.Or(steps[t.Stage], t.Stage)
		out.Counts[step]++
		out.Tasks = append(out.Tasks, mcp.Task{Title: v.text(t.Title), Step: step, PR: t.PR})
	}
	return out, err
}

func (v *assistantView) Status(ctx context.Context, _ mcp.Caller) (mcp.Status, error) {
	out, _ := v.look(ctx)
	return out, nil
}

// look is what status says, and the folder behind each place's id, which stays here.
func (v *assistantView) look(ctx context.Context) (mcp.Status, map[string]string) {
	out := mcp.Status{Computer: v.text(v.computer.Name), Agents: []mcp.Agent{}, Places: []mcp.Place{}, Waiting: []mcp.Waiting{}}
	at := map[string]int{} // folder to its index in out.Places
	place := func(path string) mcp.Place {
		if path == "" {
			return mcp.Place{}
		}
		path = filepath.Clean(path)
		if _, ok := at[path]; !ok {
			at[path] = len(out.Places)
			out.Places = append(out.Places, mcp.Place{ID: v.placeID(path), Name: v.folderName(path)})
		}
		return out.Places[at[path]]
	}
	projects, spaces := map[string]string{}, map[string]string{} // id to folder; a space's is its checkout, else its first pane's
	for _, h := range v.projects() {
		projects[h.ID] = h.Folder
		if place(h.Folder).ID != "" && h.State == "running" {
			out.Places[at[filepath.Clean(h.Folder)]].ProjectRunning = true
		}
	}
	// Only herdr's snapshot: this code opens no folder. herdr-core's own snapshot does look for
	// .git and read HEAD in each space's folder, to name the space.
	// Without herdr's answer (the mock, herdr down) an agent's own folder does.
	if snap, err := v.snapshot(ctx); err == nil {
		for _, w := range snap.Workspaces {
			if w.Worktree != nil {
				spaces[w.WorkspaceID] = w.Worktree.CheckoutPath
			}
		}
		for _, p := range snap.Panes {
			spaces[p.WorkspaceID] = cmp.Or(spaces[p.WorkspaceID], hc.LocalCwd(p.PaneID, p.Cwd))
		}
		for _, w := range snap.Workspaces {
			place(spaces[w.WorkspaceID])
		}
	}
	asked, count := map[string]bool{}, map[string]int{}
	for _, q := range v.questions() {
		asked[q.PaneID] = true
	}
	for _, a := range v.agents() {
		if a.Kind == "" {
			continue // a terminal with no agent in it
		}
		p := place(cmp.Or(projects[a.Labels["sheepdog.project"]], a.Cwd, hc.LocalCwd(a.PaneID, spaces[a.Workspace])))
		if !a.State.Valid() {
			a.State = herdr.StateUnknown
		}
		out.Agents = append(out.Agents, mcp.Agent{Name: v.agentName(a, p.Name, count), Place: p.ID, State: string(a.State), Since: a.StateSince})
		if (a.State == herdr.StateBlocked || asked[a.PaneID]) && !herdr.IsFactoryQuiet(a.Labels, herdr.StateBlocked) {
			out.Waiting = append(out.Waiting, mcp.Waiting{Kind: "an agent's question or approval", Place: p.ID, Answer: "In Sheepdog, by voice or on the phone, or in the agent's own terminal. Sheepdog shows the person the question there."})
		}
	}
	for _, k := range v.asks(true) {
		kind := "a factory decision"
		if k.Gated {
			kind = "a factory approval"
		}
		out.Waiting = append(out.Waiting, mcp.Waiting{Kind: kind, Place: place(projects[k.Project]).ID, Answer: "In Sheepdog, on the phone or on the factory page of this computer. Sheepdog shows the person the question there."})
	}
	folders := map[string]string{}
	for path, i := range at {
		folders[out.Places[i].ID] = path
	}
	return out, folders
}

// agentName is the alias a person pinned, else folder, kind and a number. The spoken name
// can hold words of the session title, and a herdr name can come from a program.
func (v *assistantView) agentName(a state.Agent, place string, count map[string]int) string {
	if alias := v.text(a.Alias); alias != "" && !a.AliasAuto && a.ProjectName == "" && a.Labels["sheepdog.project"] == "" {
		return alias
	}
	name := v.text(state.KindWord(a.Kind))
	if a.Kind == "claude" {
		name = "Claude Code"
	}
	if place != "" {
		name = place + ", " + name
	}
	count[name]++
	return fmt.Sprintf("%s, %d", name, count[name])
}

// folderName is the folder's own name, but not the home folder's: that is the account name.
func (v *assistantView) folderName(path string) string {
	if slices.Contains(v.homes, path) {
		return "home folder"
	}
	return cmp.Or(v.text(filepath.Base(path)), "a folder")
}

// assistantConnected tells the open apps and the paired phones of a new connection, in our own
// words: if a stranger's sign-in got through, this is how the person learns of it (0019, section 4).
func (a *App) assistantConnected(computer, assistant, name string) {
	a.log.Log("web", "web.assistants", "", map[string]any{"action": "connected", "assistant": assistant}) // the open apps read the list again on it
	a.push.Notify(push.Notification{
		Kind: push.KindAssistantConnected, NeedsYou: true,
		Text: name + " is now connected to " + cmp.Or(computer, "your computer") + ". If you did not just do this in " + name + ", disconnect it on the computer's setup page.",
	})
}

// planArrived tells the open apps and the paired phones that a plan waits. Only where it came
// from and the folder's name leave here, never the plan's words. It runs under the plan store's
// lock, so it must not call into the store.
func (a *App) planArrived(v *assistantView, p plans.Plan) {
	a.log.Log("web", "web.plan", "", map[string]any{"action": "propose", "plan": p.ID}) // the open apps read the list again on it
	from := p.Source
	if p.Connection == mcp.Local.Connection {
		from = "A program on this computer" // it opens the sentence; a site's name stays as written
	}
	folder := v.folderName(p.Folder)
	switch {
	case p.Repo != "": // its name, which is the folder's too, is the assistant's word
		folder = "a GitHub repository"
	case slices.Contains(v.homes, p.Folder):
		folder = "your " + folder
	}
	a.push.Notify(push.Notification{
		EventID: "plan:" + p.ID, PlanID: p.ID, Kind: push.KindPlan,
		Text: from + " sent a plan for " + folder + ". Nothing runs until you press Start.",
	})
}

// homeFolders is the home folder as named and with symlinks resolved: herdr may report either.
func homeFolders() []string {
	home, _ := os.UserHomeDir()
	real, _ := filepath.EvalSymlinks(home)
	return []string{filepath.Clean(home), real}
}

// placeID is the same on every call and does not show the path. It is no secret: this
// computer's id is public, so whoever guesses a path can check the guess.
func (v *assistantView) placeID(path string) string {
	sum := sha256.Sum256([]byte(v.computer.ID + "\x00" + path))
	return "place-" + hex.EncodeToString(sum[:6])
}

// text cleans a name. Hidden characters go first: they could split a secret the redactor knows.
func (v *assistantView) text(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	return prose.TruncateRunes(prose.Spoken(v.redact(s), 0), 80)
}
