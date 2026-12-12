package panelsync

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// herdr-app 0.1.21's window, cut down: work-body ends in a right margin.
const main21 = `{"id":"root","type":"row","children":[{"id":"sidebar","type":"block","content":{"mod":"sheet-side"}},{"id":"work","type":"column","children":[{"id":"work-body","type":"row","children":[{"id":"sheet","type":"row"},{"id":"sheet-right-margin","type":"row","size":{"px":8}}]}]}]}`

// The same window after an herdr-app update.
const main22 = `{"id":"root","type":"row","children":[{"id":"sidebar","type":"block","content":{"mod":"sheet-side"}},{"id":"work","type":"column","children":[{"id":"tabs","type":"block","content":{"mod":"sheet-tabs"}},{"id":"work-body","type":"row","children":[{"id":"sheet","type":"row"},{"id":"sheet-right-margin","type":"row"}]}]}]}`

func ids(t *testing.T, layout []byte, parent string) string {
	t.Helper()
	root, err := decodeLayout(layout)
	if err != nil {
		t.Fatal(err)
	}
	n := find(root, func(n map[string]any) bool { return n["id"] == parent })
	var out []string
	for _, c := range children(n) {
		out = append(out, c.(map[string]any)["id"].(string))
	}
	return strings.Join(out, ",")
}

func TestAddBlock(t *testing.T) {
	for _, tc := range []struct{ name, in, parent, want string }{
		{"before work-body's right margin", main21, "work-body", "sheet,sheepdog,sheet-right-margin"},
		{"at the end of a work-body without a margin", `{"id":"root","type":"row","children":[{"id":"work-body","type":"row","children":[{"id":"main","type":"block"},{"id":"panel","type":"column"}]}]}`, "work-body", "main,panel,sheepdog"},
		{"no work-body: at the end of the top row", `{"id":"root","type":"row","children":[{"id":"main","type":"block"}]}`, "root", "main,sheepdog"},
		{"once: a docked sheepdog block is kept, not doubled", `{"id":"root","type":"row","children":[{"id":"mine","type":"block","content":{"mod":"sheepdog"}},{"id":"work-body","type":"row","children":[]}]}`, "root", "mine,work-body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AddBlock([]byte(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if g := ids(t, got, tc.parent); g != tc.want {
				t.Fatalf("%s children = %s, want %s", tc.parent, g, tc.want)
			}
			if n := strings.Count(string(got), `"mod": "sheepdog"`); n != 1 {
				t.Fatalf("%d sheepdog blocks:\n%s", n, got)
			}
		})
	}
	if _, err := AddBlock([]byte(`{"id":"root","type":"column","children":[]}`)); !errors.Is(err, ErrNoPlace) {
		t.Fatalf("a window with no row: %v, want ErrNoPlace", err)
	}
}

// The layout files a person can have, what the daemon does when herdr-app's
// window changes, and what uninstall leaves (docs/dev/design/herdr-app.md, PR 7).
func TestLayoutFiles(t *testing.T) {
	legacy := `{"id":"root","type":"row","children":[{"id":"sheepdog","type":"block","content":{"mod":"sheepdog"}}]}`
	other := func(t *testing.T, s string) string { // herdr-app docks another mod into the file
		return strings.Replace(s, `"children": [`, `"children": [{"id":"notes","type":"block","content":{"mod":"notes"}},`, 1)
	}
	resize := func(t *testing.T, s string) string { return strings.Replace(s, `"px": 340`, `"px": 420`, 1) }
	for _, tc := range []struct {
		name      string
		legacy    bool                                    // the file is our old shipped copy
		change    func(t *testing.T, built string) string // what happened to the file after we wrote it
		rerun     bool                                    // sheepdog setup ran again (Record) after the change
		update    bool                                    // herdr-app's window changed
		wantBuilt bool                                    // the daemon rebuilt it from the new window
		wantState string
		wantGone  bool // uninstall removed the file
	}{
		{name: "ours, unedited: follows the new window", update: true, wantBuilt: true, wantGone: true},
		{name: "ours, only resized: follows the new window", change: resize, update: true, wantBuilt: true, wantGone: true},
		{name: "ours, window unchanged: not rewritten", wantGone: true},
		{name: "our old shipped copy, unedited: rebuilt", legacy: true, update: true, wantBuilt: true, wantGone: true},
		{name: "edited: untouched, the panel says once", change: other, update: true, wantState: "newer"},
		{name: "edited, setup run again: still untouched and said", change: other, rerun: true, update: true, wantState: "newer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			src := Source{Panel: panelFS("main", ""), Layout: []byte(legacy), Version: "v1"}
			if err := InstallPanel(home, src.Panel); err != nil {
				t.Fatal(err)
			}
			put(t, mainPath(home), main21)
			if err := Record(home, src); err != nil {
				t.Fatal(err)
			}
			if tc.legacy {
				put(t, layoutPath(home), legacy)
				if err := Record(home, src); err != nil {
					t.Fatal(err)
				}
			} else if err := WriteLayout(home, nil); err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				put(t, layoutPath(home), tc.change(t, read(t, layoutPath(home))))
			}
			if tc.rerun {
				if err := Record(home, src); err != nil {
					t.Fatal(err)
				}
			}
			before := read(t, layoutPath(home))
			if tc.update {
				put(t, mainPath(home), main22)
			}
			res, err := Sync(home, src)
			if err != nil {
				t.Fatal(err)
			}
			after := read(t, layoutPath(home))
			if want, _ := AddBlock([]byte(main22)); tc.wantBuilt != (after == string(want)) || res.LayoutUpdated != tc.wantBuilt {
				t.Fatalf("rebuilt = %v (%v), want %v:\n%s", after == string(want), res.LayoutUpdated, tc.wantBuilt, after)
			}
			if !tc.wantBuilt && after != before {
				t.Fatalf("file changed:\n%s", after)
			}
			if s := Evaluate(home, src); s.Layout != tc.wantState {
				t.Fatalf("state layout = %q, want %q", s.Layout, tc.wantState)
			}
			if _, err := Uninstall(home, src, false); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(layoutPath(home))
			if tc.wantGone != os.IsNotExist(err) {
				t.Fatalf("after uninstall: %q, %v; want gone %v", got, err, tc.wantGone)
			}
			if !tc.wantGone && (strings.Contains(string(got), `"sheepdog"`) || !strings.Contains(string(got), `"notes"`)) {
				t.Fatalf("uninstall kept the edited file but not as it should:\n%s", got)
			}
			// Setup again puts the panel back into the edited file and keeps it theirs.
			if tc.wantGone {
				return
			}
			if err := InstallPanel(home, src.Panel); err != nil {
				t.Fatal(err)
			}
			if err := Record(home, src); err != nil {
				t.Fatal(err)
			}
			if added, err := RestoreBlock(home); err != nil || !added {
				t.Fatalf("restore: added %v, %v", added, err)
			}
			restored := read(t, layoutPath(home))
			put(t, mainPath(home), main21) // herdr-app's window changes again
			if _, err := Sync(home, src); err != nil {
				t.Fatal(err)
			}
			if read(t, layoutPath(home)) != restored || Evaluate(home, src).Layout != "newer" {
				t.Fatalf("the restored edited file was rebuilt or not said (%q)", Evaluate(home, src).Layout)
			}
			if got := read(t, layoutPath(home)); !strings.Contains(got, `"mod": "sheepdog"`) || !strings.Contains(got, `"notes"`) || LayoutOwner(home, src) != "edited" {
				t.Fatalf("after setup again (%s):\n%s", LayoutOwner(home, src), got)
			}
		})
	}
}

func TestRebuildLayoutKeepsAnEditedOne(t *testing.T) {
	home := t.TempDir()
	put(t, mainPath(home), main21)
	put(t, layoutPath(home), `{"id":"root","type":"row","children":[{"id":"mine","type":"block"}]}`)
	backup, err := RebuildLayout(home, Source{}, time.Unix(1700000000, 0))
	if err != nil || backup != layoutPath(home)+".old-1700000000" {
		t.Fatalf("backup %q, %v", backup, err)
	}
	if got := read(t, backup); !strings.Contains(got, "mine") {
		t.Fatalf("backup = %s", got)
	}
	if want, _ := AddBlock([]byte(main21)); read(t, layoutPath(home)) != string(want) {
		t.Fatalf("not built from main.json")
	}
}
