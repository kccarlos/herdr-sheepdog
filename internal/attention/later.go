package attention

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"sync"
	"time"
)

// Later and Put away: the rows the user moved out of the way
// (dev/reference/ws-contract.md "Later and Put away"). This store only
// remembers what was asked for; whether it still holds depends on the agent's
// state, its turn and its question, which the supervisor knows
// (internal/supervisor/later.go).

// RowsFileName is the store's file inside the data directory.
const RowsFileName = "agent_rows.json"

const rowsVersion = 1

// LaterMax is the longest a question can be put off.
const LaterMax = 7 * 24 * time.Hour

// Row is what the user moved of one agent. The zero Row is a row nobody moved.
type Row struct {
	PaneID string    `json:"pane_id"`
	Away   *RowAway  `json:"put_away,omitempty"`
	Later  *RowLater `json:"later,omitempty"`
}

// RowAway is an agent put away from Done at Turn. Unread is what it was before.
type RowAway struct {
	Turn   uint64 `json:"turn"`
	Unread bool   `json:"unread,omitempty"`
}

// RowLater is a question put off until Until. Back is set when that time
// came; the entry then stays until the question is over.
type RowLater struct {
	PendingID string    `json:"pending_id"`
	Until     time.Time `json:"until"`
	Back      bool      `json:"back,omitempty"`
	// Before, WasBack and Slot are for Undo: until when it was put off before
	// this, that it had come back from an earlier Later, and that it was the one
	// the voice was on.
	Before  *time.Time `json:"before,omitempty"`
	WasBack bool       `json:"was_back,omitempty"`
	Slot    bool       `json:"slot,omitempty"`
	// Old are the ids the question had: a client may still show one of them.
	Old []string `json:"old,omitempty"`
}

type rowsFile struct {
	Version   int            `json:"version"`
	Terminals map[string]Row `json:"terminals"`
}

// Rows is the set of moved rows, kept in <data_dir>/agent_rows.json (mode
// 0600, written atomically) by terminal, as the marks of Local are.
type Rows struct {
	path string
	mu   sync.Mutex
	rows map[string]Row
}

// OpenRows loads the store at path ("" keeps it in memory). A missing file
// starts empty; an unreadable one is moved aside to path+".corrupt": every row
// is then in its usual place, which hides nothing.
func OpenRows(path string) (*Rows, error) {
	r := &Rows{path: path, rows: map[string]Row{}}
	if path == "" {
		return r, nil
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return r, nil
	case err != nil:
		return nil, fmt.Errorf("attention: read %s: %w", path, err)
	}
	var f rowsFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != rowsVersion {
		_ = os.Rename(path, path+".corrupt")
		return r, nil
	}
	for key, row := range f.Terminals {
		r.rows[key] = row
	}
	return r, nil
}

// keyLocked is the key of a pane's row. Before the first look at herdr after a
// start a pane's terminal is not known (terminal is ""), and its row is found
// by the pane id it had.
func (r *Rows) keyLocked(terminal, paneID string) string {
	if terminal != "" {
		return terminal
	}
	for key, row := range r.rows {
		if row.PaneID == paneID {
			return key
		}
	}
	return terminalKey("", paneID)
}

// Get is what was moved of the agent in the pane.
func (r *Rows) Get(terminal, paneID string) Row {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rows[r.keyLocked(terminal, paneID)]
}

// Update changes a pane's row and saves it, without what another terminal left
// under the same pane id. When saving fails nothing has changed. change gets a
// copy; Away and Later are replaced, never written into.
func (r *Rows) Update(terminal, paneID string, change func(*Row)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.keyLocked(terminal, paneID)
	prev, had := r.rows[key]
	row := prev
	change(&row)
	row.PaneID = paneID
	empty := row.Away == nil && row.Later == nil
	next := maps.Clone(r.rows)
	maps.DeleteFunc(next, func(k string, other Row) bool { return k == key && empty || k != key && other.PaneID == paneID })
	if !empty {
		next[key] = row
	}
	if len(next) == len(r.rows) && (row == prev || empty && !had) {
		return nil
	}
	if err := saveJSON(r.path, rowsFile{Version: rowsVersion, Terminals: next}); err != nil {
		return err
	}
	r.rows = next
	return nil
}

// Panes are the panes with a moved row.
func (r *Rows) Panes() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.rows))
	for _, row := range r.rows {
		out = append(out, row.PaneID)
	}
	return out
}
