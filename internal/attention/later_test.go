package attention

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A moved row outlives a restart, also before herdr said which terminal the
// pane has; and a terminal that took over a pane id does not inherit it.
func TestRowsAreKeptByTerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", RowsFileName)
	r, err := OpenRows(path)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Date(2026, 10, 22, 8, 0, 0, 0, time.UTC)
	if err := r.Update("term_1", "w1:p1", func(row *Row) { row.Later = &RowLater{PendingID: "q1", Until: until} }); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", fi, err)
	}
	if r, err = OpenRows(path); err != nil {
		t.Fatal(err)
	}
	for _, terminal := range []string{"term_1", ""} {
		if l := r.Get(terminal, "w1:p1").Later; l == nil || l.PendingID != "q1" || !l.Until.Equal(until) {
			t.Fatalf("after a restart, terminal %q: %+v", terminal, l)
		}
	}
	if row := r.Get("term_2", "w1:p1"); row.Later != nil {
		t.Fatalf("another terminal inherited the row: %+v", row)
	}
	if err := r.Update("term_1", "w1:p1", func(row *Row) { row.Later = nil }); err != nil {
		t.Fatal(err)
	}
	if got := r.Panes(); len(got) != 0 {
		t.Fatalf("an empty row was kept: %v", got)
	}
}

// Herdr gives a pane another terminal. Regression: the old terminal's entry stayed
// beside the new one, and could come back under the same pane.
func TestRowsKeepOneEntryForAPane(t *testing.T) {
	r, err := OpenRows("")
	if err != nil {
		t.Fatal(err)
	}
	away := func(row *Row) { row.Away = &RowAway{Turn: 1} }
	for _, change := range []func(*Row){away, func(*Row) {}} { // a write, and the tick's look
		if err := r.Update("term_1", "w1:p1", away); err != nil {
			t.Fatal(err)
		}
		if err := r.Update("term_2", "w1:p1", change); err != nil {
			t.Fatal(err)
		}
		if old := r.Get("term_1", "w1:p1"); old.Away != nil {
			t.Errorf("the old terminal kept its entry: %+v", old)
		}
		if err := r.Update("term_2", "w1:p1", func(row *Row) { row.Away = nil }); err != nil {
			t.Fatal(err)
		}
	}
}

// A change that cannot be saved did not happen: the client is told so and
// shows the row where it was.
func TestRowsFailedSaveChangesNothing(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Rows{path: filepath.Join(file, RowsFileName), rows: map[string]Row{}}
	if err := r.Update("t", "p", func(row *Row) { row.Away = &RowAway{Turn: 1} }); err == nil {
		t.Fatal("no error")
	}
	if row := r.Get("t", "p"); row.Away != nil {
		t.Fatalf("kept although not saved: %+v", row)
	}
}

// An unreadable file hides no agent.
func TestRowsUnreadableFileIsSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), RowsFileName)
	if err := os.WriteFile(path, []byte("{nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRows(path)
	if err != nil || len(r.Panes()) != 0 {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Fatal(err)
	}
}
