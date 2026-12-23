package herdrcore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// ListAgents returns the live agent terminals.
func (b *Backend) ListAgents(ctx context.Context) ([]herdr.AgentInfo, error) {
	snap, err := b.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return snap.Agents, nil
}

// TerminalLabels reads one terminal's labels, including shells still starting an agent.
func (b *Backend) TerminalLabels(ctx context.Context, address string) (map[string]string, error) {
	t, err := b.client.Get(ctx, address)
	if errors.Is(err, hc.ErrNotFound) {
		return nil, nil
	}
	return t.Labels, translate(address, err)
}

// GetAgent returns one agent by address or name. The error matches
// herdr.ErrAgentNotFound when there is no such terminal or it is not a
// live agent.
func (b *Backend) GetAgent(ctx context.Context, target string) (herdr.AgentInfo, error) {
	t, err := b.client.Get(ctx, target)
	if err != nil {
		if errors.Is(err, hc.ErrNotFound) {
			return herdr.AgentInfo{}, fmt.Errorf("%w: %w", herdr.ErrAgentNotFound, err)
		}
		return herdr.AgentInfo{}, translate(target, err)
	}
	if isPane(t) && !isAgent(t) {
		if kind, ok := b.launching(t.Address); ok {
			// Typed into the shell, not running yet (hc samples the
			// foreground program about twice a second).
			return herdr.AgentInfo{PaneID: t.Address, TerminalID: t.Address, Agent: kind, Cwd: hc.LocalCwd(t.Address, cwdOf(t)), LaunchPending: true}, nil
		}
	}
	b.endLaunch(t.Address)
	if !isPane(t) || !isAgent(t) {
		return herdr.AgentInfo{}, fmt.Errorf("%w: terminal %s is not a live agent", herdr.ErrAgentNotFound, target)
	}
	return agentInfo(t, b.stateOf(ctx, t)), nil
}

// launch is one StartAgent launch: the kind typed, and when it is given
// up on if the program never shows (herdr's agent.start drops it then).
type launch struct {
	kind  string
	until time.Time
}

// DefaultLaunchWait is how long a launch stays pending when StartAgent is
// given no timeout.
const DefaultLaunchWait = 30 * time.Second

func (b *Backend) startLaunch(address, kind string, wait time.Duration) {
	if wait <= 0 {
		wait = DefaultLaunchWait
	}
	b.mu.Lock()
	b.launches[address] = launch{kind: kind, until: time.Now().Add(wait)}
	b.mu.Unlock()
}

// launching is the kind of a launch still pending in address.
func (b *Backend) launching(address string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, ok := b.launches[address]
	if ok && time.Now().After(l.until) {
		delete(b.launches, address)
		return "", false
	}
	return l.kind, ok
}

func (b *Backend) endLaunch(address string) {
	b.mu.Lock()
	delete(b.launches, address)
	b.mu.Unlock()
}

// listAll lists the live terminals and the computers that cannot be reached.
// hc leaves out one that does not answer in 3 s but still calls it connected
// (a laptop gone to sleep), so one without terminals is asked itself
// first, for a second only: the agents here wait for it.
func (b *Backend) listAll(ctx context.Context) (hc.ListResult, []string, error) {
	answers := map[string]bool{}
	for {
		list, err := b.client.List(ctx, false)
		for _, t := range list.Terminals {
			answers[hc.Computer(t.Address)] = true
		}
		var unreachable []string
		again := false
		for _, m := range list.Machines {
			if m.State == hc.MachineConnected && !answers[m.Name] {
				probe, cancel := context.WithTimeout(ctx, time.Second)
				_, perr := b.client.Get(probe, m.Name+"/t0") // there is never a t0
				cancel()
				answers[m.Name] = errors.Is(perr, hc.ErrNotFound)
				again = again || answers[m.Name] // it may only have been late
			}
			if m.State != hc.MachineConnected || !answers[m.Name] {
				unreachable = append(unreachable, m.Name)
			}
		}
		if !again {
			return list, unreachable, err
		}
	}
}

// Snapshot lists the live terminals as panes, and the agents among
// them. Workspaces are the herdr-app spaces the terminals' labels name
// (spaces.go).
func (b *Backend) Snapshot(ctx context.Context) (herdr.Snapshot, error) {
	list, unreachable, err := b.listAll(ctx)
	if err != nil {
		return herdr.Snapshot{}, err
	}
	pong, err := b.hello(ctx)
	if err != nil {
		return herdr.Snapshot{}, err
	}
	snap := herdr.Snapshot{
		Version:    pong.Version,
		Protocol:   pong.Protocol,
		Workspaces: []herdr.WorkspaceInfo{},
		Panes:      []herdr.PaneInfo{},
		Agents:     []herdr.AgentInfo{},

		Unreachable: unreachable,
	}
	spaces := newSpaceSet()
	for _, t := range list.Terminals {
		if !isPane(t) {
			continue
		}
		state := b.stateOf(ctx, t)
		snap.Panes = append(snap.Panes, paneInfo(t, state))
		if isAgent(t) {
			snap.Agents = append(snap.Agents, agentInfo(t, state))
		}
		spaces.add(t, state)
	}
	snap.Workspaces = spaces.workspaces()
	return snap, nil
}

// hello is the core's version and protocol, asking once and then
// remembering.
func (b *Backend) hello(ctx context.Context) (herdr.Pong, error) {
	b.mu.Lock()
	pong := b.pong
	b.mu.Unlock()
	if pong.Version != "" {
		return pong, nil
	}
	return b.Ping(ctx)
}
