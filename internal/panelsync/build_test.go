package panelsync

import (
	"errors"
	"os"
	"path/filepath"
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
	root, err := parseLayout(layout)
	if err != nil {
		t.Fatal(err)
	}
	n := root
	if root.id != parent {
		n, _ = root.find(func(n *node) bool { return n.id == parent })
	}
	var out []string
	for _, c := range n.kids {
		out = append(out, c.id)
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
			if n := strings.Count(string(got), `"sheepdog"}`); n != 1 {
				t.Fatalf("%d sheepdog blocks:\n%s", n, got)
			}
		})
	}
	if _, err := AddBlock([]byte(`{"id":"root","type":"column","children":[]}`)); !errors.Is(err, ErrNoPlace) {
		t.Fatalf("a window with no row: %v, want ErrNoPlace", err)
	}
}

// A person's layout file keeps its text: key order, escapes, big numbers and
// spacing, when our block goes in and out again.
func TestBlockEditsKeepTheText(t *testing.T) {
	mine := "{\n  \"type\": \"row\",\n  \"id\": \"root\",\n  \"title\": \"R&D <x>\",\n  \"seed\": 12345678901234567890,\n  \"children\": [\n    {\"id\": \"notes\", \"type\": \"block\"}\n  ]\n}\n"
	added, err := AddBlock([]byte(mine))
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"id\": \"notes\", \"type\": \"block\"},\n    " + ourBlock + "\n  ]"; !strings.Contains(string(added), want) || !strings.HasPrefix(string(added), mine[:90]) {
		t.Fatalf("added:\n%s", added)
	}
	back, ok := RemoveBlock(added)
	if !ok || string(back) != mine {
		t.Fatalf("removed:\n%s", back)
	}
	// Before work-body's margin, with a blank line the person left there.
	margin := "{\"id\": \"root\", \"type\": \"row\", \"children\": [\n  {\"id\": \"work-body\", \"type\": \"row\", \"children\": [\n    {\"id\": \"sheet\"},\n\n    {\"id\": \"sheet-right-margin\"}\n  ]}\n]}\n"
	if added, err := AddBlock([]byte(margin)); err != nil || ids(t, added, "work-body") != "sheet,sheepdog,sheet-right-margin" {
		t.Fatalf("added before the margin: %v\n%s", err, added)
	} else if back, _ := RemoveBlock(added); string(back) != margin {
		t.Fatalf("removed before the margin:\n%s", back)
	}
}

// The layout files a person can have, what the daemon does when herdr-app's
// window changes, and what uninstall leaves (docs/dev/design/herdr-app.md, PR 7).
func TestLayoutFiles(t *testing.T) {
	legacy := `{"id":"root","type":"row","children":[{"id":"sheepdog","type":"block","content":{"mod":"sheepdog"}}]}`
	other := func(t *testing.T, s string) string { // herdr-app docks another mod into the file
		return strings.Replace(s, `"children":[`, `"children":[{"id":"notes","type":"block","content":{"mod":"notes"}},`, 1)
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
			pre := read(t, layoutPath(home))
			if _, err := Uninstall(home, src, false); err != nil {
				t.Fatal(err)
			}
			if olds, _ := filepath.Glob(layoutPath(home) + ".old-*"); !tc.wantGone && (len(olds) != 1 || read(t, olds[0]) != pre) {
				t.Fatalf("uninstall changed the edited file without a backup of it: %v", olds)
			}
			got, err := os.ReadFile(layoutPath(home))
			if tc.wantGone != os.IsNotExist(err) {
				t.Fatalf("after uninstall: %q, %v; want gone %v", got, err, tc.wantGone)
			}
			if !tc.wantGone && (strings.Contains(string(got), `"sheepdog"`) || !strings.Contains(string(got), `"notes"`)) {
				t.Fatalf("uninstall kept the edited file but not as it should:\n%s", got)
			}
			// Setup again after uninstall: the marker that said we wrote it is
			// gone, so the file is not ours to change.
			if tc.wantGone {
				return
			}
			if err := InstallPanel(home, src.Panel); err != nil {
				t.Fatal(err)
			}
			if err := Record(home, src); err != nil {
				t.Fatal(err)
			}
			kept := read(t, layoutPath(home))
			if backup, err := RestoreBlock(home, time.Unix(1700000000, 0)); err != nil || backup != "" || read(t, layoutPath(home)) != kept {
				t.Fatalf("a layout we no longer own was changed (%q, %v)", backup, err)
			}
		})
	}
}

// Our block came out of a layout we wrote and the person edited (by hand, or an
// uninstall that kept the panel's marker): setup puts it back with a backup,
// and from then on the file is the person's for Sync, Uninstall and Use it,
// also once the block is out again.
func TestRestoredLayoutStaysThePersons(t *testing.T) {
	home := t.TempDir()
	src := Source{Panel: panelFS("main", ""), Version: "v1"}
	if err := InstallPanel(home, src.Panel); err != nil {
		t.Fatal(err)
	}
	put(t, mainPath(home), main21)
	if err := Record(home, src); err != nil {
		t.Fatal(err)
	}
	if err := WriteLayout(home, nil); err != nil {
		t.Fatal(err)
	}
	built := read(t, layoutPath(home))
	edited, _ := RemoveBlock([]byte(strings.Replace(built, `"children":[`, `"children":[{"id":"notes","type":"block","content":{"mod":"notes"}},`, 1)))
	put(t, layoutPath(home), string(edited))
	backup, err := RestoreBlock(home, time.Unix(1700000000, 0))
	if err != nil || read(t, backup) != string(edited) || !strings.Contains(read(t, layoutPath(home)), ourBlock) {
		t.Fatalf("restore: %q, %v:\n%s", backup, err, read(t, layoutPath(home)))
	}
	restored := read(t, layoutPath(home))
	put(t, mainPath(home), main22) // the window changes with our block still in
	if _, err := Sync(home, src); err != nil || read(t, layoutPath(home)) != restored || Evaluate(home, src).Layout != "newer" {
		t.Fatalf("Sync over the restored layout: %v, state %q:\n%s", err, Evaluate(home, src).Layout, read(t, layoutPath(home)))
	}
	put(t, layoutPath(home), string(edited)) // the block is out again
	put(t, mainPath(home), main22)
	if _, err := Sync(home, src); err != nil || read(t, layoutPath(home)) != string(edited) || Evaluate(home, src).Layout != "newer" {
		t.Fatalf("Sync: %v, state %q:\n%s", err, Evaluate(home, src).Layout, read(t, layoutPath(home)))
	}
	if _, err := Uninstall(home, src, false); err != nil || read(t, layoutPath(home)) != string(edited) {
		t.Fatalf("Uninstall: %v", err)
	}
	if backup, err := RebuildLayout(home, src, time.Unix(1700000000, 0)); err != nil || read(t, backup) != string(edited) {
		t.Fatalf("Use it: %q, %v", backup, err)
	}
}

// What herdr-app's window can do under our unedited layout.
func TestLayoutWindowChanges(t *testing.T) {
	for _, tc := range []struct{ name, main, wantState string }{
		{"only sizes changed: not built again", strings.Replace(main21, `"px":8`, `"px":12`, 1), ""},
		{"no row for the panel: said, file kept, the panel still updates", `{"id":"root","type":"column","children":[]}`, "no_place"},
		{"read while herdr-app writes it: nothing until it is whole", main21[:60], ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			src := Source{Panel: panelFS("main", ""), Version: "v1"}
			if err := InstallPanel(home, src.Panel); err != nil {
				t.Fatal(err)
			}
			put(t, mainPath(home), main21)
			if err := Record(home, src); err != nil {
				t.Fatal(err)
			}
			if err := WriteLayout(home, nil); err != nil {
				t.Fatal(err)
			}
			before := read(t, layoutPath(home))
			put(t, mainPath(home), tc.main)
			newer := Source{Panel: panelFS("main v2", ""), Version: "v2"}
			res, err := Sync(home, newer)
			if err != nil || !res.Updated || res.LayoutUpdated || read(t, layoutPath(home)) != before {
				t.Fatalf("Sync: %+v, %v:\n%s", res, err, read(t, layoutPath(home)))
			}
			if s := Evaluate(home, newer); s.Layout != tc.wantState {
				t.Fatalf("state %q, want %q", s.Layout, tc.wantState)
			}
		})
	}
}

func TestRebuildLayoutKeepsAnEditedOne(t *testing.T) {
	// Our old frozen copy, with no panel marker at all, is ours: no backup.
	old := t.TempDir()
	put(t, mainPath(old), main21)
	put(t, layoutPath(old), `{"id":"old"}`)
	if backup, err := RebuildLayout(old, Source{Layout: []byte(`{"id": "old"}`)}, time.Unix(1700000000, 0)); err != nil || backup != "" {
		t.Fatalf("old copy: %q, %v", backup, err)
	}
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
	put(t, layoutPath(home), `{"id":"root","type":"row","children":[{"id":"again","type":"block"}]}`)
	if second, err := RebuildLayout(home, Source{}, time.Unix(1700000000, 0)); err != nil || second == backup || !strings.Contains(read(t, second), "again") || !strings.Contains(read(t, backup), "mine") {
		t.Fatalf("a second backup in the same second: %q, %v", second, err)
	}
}
