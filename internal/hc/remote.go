package hc

import (
	"encoding/json"
	"strings"
)

// Terminals on machines added with `hc machine add` have addresses such as
// "devbox/t4". Sheepdog's pane ids travel in URL paths
// (/api/agents/{pane_id}/…), the iPhone app and herdr-app mods, where a "/"
// breaks routing. The client therefore hands the rest of sheepdog a
// slash-free pane id ("devbox~t4") and turns it back into the hc
// address on every request. Local addresses ("t7", names) pass unchanged.

// RemoteSep replaces the "/" between a machine name and its terminal.
const RemoteSep = "~"

// PaneID turns an hc address into sheepdog's pane id.
func PaneID(address string) string { return strings.Replace(address, "/", RemoteSep, 1) }

// Address turns a pane id (or an address) back into the hc address.
func Address(pane string) string { return strings.Replace(pane, RemoteSep, "/", 1) }

// IsRemote reports whether a pane id or address names a terminal on an added
// machine. Its processes and files live on that machine, not this one.
func IsRemote(id string) bool { return strings.ContainsAny(id, "/"+RemoteSep) }

// Computer returns the name of the added machine a pane id or address is on,
// or "" for a terminal on this computer.
func Computer(id string) string {
	if i := strings.IndexAny(id, "/"+RemoteSep); i > 0 {
		return id[:i]
	}
	return ""
}

// LocalCwd returns cwd when id is a local terminal, or "" when id is on an
// added machine (whose paths belong to that machine, not this one).
func LocalCwd(id, cwd string) string {
	if IsRemote(id) {
		return ""
	}
	return cwd
}

// UnmarshalJSON decodes a terminal record and maps its address and parent
// to pane ids.
func (t *Terminal) UnmarshalJSON(b []byte) error {
	type plain Terminal
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*t = Terminal(p)
	t.Address = PaneID(t.Address)
	if t.Parent != nil {
		parent := PaneID(*t.Parent)
		t.Parent = &parent
	}
	return nil
}
