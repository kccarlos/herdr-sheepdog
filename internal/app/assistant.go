package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// assistantView is what an assistant may know (dev/design/0019-connect-assistants.md
// "What status may say"). It holds only functions that read, and copies single fields out
// of what they return: titles, questions, commands, screens, paths, goals and reasons stay behind.
type assistantView struct {
	computer  identity.Computer
	home      string
	redact    func(string) string
	agents    func() []state.Agent
	questions func() []state.PendingAction
	spaces    func(context.Context) (supervisor.SpacesView, error)
	projects  func() []factory.ProjectHead
	asks      func(open bool) []flow.Ask
}

func (v *assistantView) Status(ctx context.Context, _ mcp.Caller) (mcp.Status, error) {
	out := mcp.Status{Computer: v.text(v.computer.Name), Agents: []mcp.Agent{}, Places: []mcp.Place{}, Waiting: []mcp.Waiting{}}
	at := map[string]int{} // folder to its index in out.Places
	place := func(path string) mcp.Place {
		if path == "" {
			return mcp.Place{}
		}
		if _, ok := at[path]; !ok {
			at[path] = len(out.Places)
			out.Places = append(out.Places, mcp.Place{ID: v.placeID(path), Name: v.folderName(path)})
		}
		return out.Places[at[path]]
	}
	projects, panes := map[string]string{}, map[string]string{} // project and pane to folder
	for _, h := range v.projects() {
		projects[h.ID] = h.Folder
		if place(h.Folder).ID != "" && h.State == "running" {
			out.Places[at[h.Folder]].ProjectRunning = true
		}
	}
	// Without herdr's spaces (the mock, herdr down) an agent's own folder does.
	if sv, err := v.spaces(ctx); err == nil {
		for _, sp := range sv.Spaces {
			place(sp.Path)
			for _, a := range sp.Agents {
				panes[a.PaneID] = sp.Path
			}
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
		p := place(cmp.Or(projects[a.Labels["sheepdog.project"]], panes[a.PaneID], a.Cwd))
		if !a.State.Valid() {
			a.State = herdr.StateUnknown
		}
		out.Agents = append(out.Agents, mcp.Agent{Name: v.agentName(a, p.Name, count), Place: p.ID, State: string(a.State), Since: a.StateSince})
		if (a.State == herdr.StateBlocked || asked[a.PaneID]) && !herdr.IsFactoryQuiet(a.Labels, herdr.StateBlocked) {
			out.Waiting = append(out.Waiting, mcp.Waiting{Kind: "an agent's question or approval", Place: p.ID, Answer: "In Sheepdog, by voice or on the phone, or in the agent's own terminal."})
		}
	}
	for _, k := range v.asks(true) {
		kind := "a factory decision"
		if k.Gated {
			kind = "a factory approval"
		}
		out.Waiting = append(out.Waiting, mcp.Waiting{Kind: kind, Place: place(projects[k.Project]).ID, Answer: "In Sheepdog, on the phone or on the factory page of this computer."})
	}
	return out, nil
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
	if path == v.home {
		return "home folder"
	}
	return cmp.Or(v.text(filepath.Base(path)), "a folder")
}

// placeID is the same on every call. This computer's id is mixed in, so that nobody can
// guess the path from it.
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
