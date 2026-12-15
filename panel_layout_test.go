package herdrsheepdog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// Every gallery copy is exactly what scripts/gallery writes from mods/sheepdog.
func TestGalleryCopiesStayInSync(t *testing.T) {
	const syncFix = "run `make sync-layout`"
	for _, g := range Gallery {
		want, err := g.Files()
		if err != nil {
			t.Fatal(err)
		}
		if want[".gitignore"], err = os.ReadFile("mods/sheepdog/.gitignore"); err != nil {
			t.Fatal(err)
		}
		root := g.ModDir()
		seen := map[string]bool{}
		if err := fs.WalkDir(os.DirFS(root), ".", func(rel string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			// herdr-app writes these into any mod folder it loads or checks;
			// .gitignore (the same as mods/sheepdog's) keeps them out of git.
			switch path.Base(rel) {
			case "gpui-kit.d.ts", "jsconfig.json":
				return nil
			}
			seen[rel] = true
			w, ok := want[rel]
			if !ok {
				t.Errorf("%s/%s is not generated from mods/sheepdog; %s", root, rel, syncFix)
			} else if got, err := os.ReadFile(root + "/" + rel); err != nil || !bytes.Equal(got, w) {
				t.Errorf("%s/%s differs from what mods/sheepdog generates; %s", root, rel, syncFix)
			}
			return nil
		}); err != nil {
			t.Fatalf("walk %s: %v; %s", root, err, syncFix)
		}
		for rel := range want {
			if !seen[rel] {
				t.Errorf("%s/%s is missing; %s", root, rel, syncFix)
			}
		}
	}
}

// A copy under another folder name opens its own windows and logo only when
// the panel names its mod through mod.js's MOD, never as a literal.
func TestPanelNamesItsModThroughModJS(t *testing.T) {
	literal := regexp.MustCompile(`mod: "sheepdog"|mods/sheepdog/|"sheepdog\.focus"`)
	if err := fs.WalkDir(Panel, "mods/sheepdog", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".js") {
			return err
		}
		b, err := fs.ReadFile(Panel, name)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(b), "\n") {
			if l := strings.TrimSpace(line); !strings.HasPrefix(l, "//") && literal.MatchString(l) {
				t.Errorf("%s names the mod as a literal (use MOD from mod.js): %s", name, l)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

type layoutNode struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Size     layoutSize   `json:"size"`
	Min      int          `json:"min"`
	Max      int          `json:"max"`
	Content  layoutMod    `json:"content"`
	Children []layoutNode `json:"children"`
}

type layoutSize struct {
	Px int `json:"px"`
}

type layoutMod struct {
	Mod string `json:"mod"`
}

func TestSheepdogLayoutShape(t *testing.T) {
	var root layoutNode
	if err := json.Unmarshal(Layout, &root); err != nil {
		t.Fatalf("embedded sheepdog layout does not parse: %v", err)
	}
	if root.Type != "row" {
		t.Fatalf("layout root type = %q, want row", root.Type)
	}
	if len(root.Children) == 0 {
		t.Fatal("layout root has no children")
	}
	last := root.Children[len(root.Children)-1]
	if last.ID != "sheepdog" || last.Type != "block" || last.Size.Px != 340 ||
		last.Min != 44 || last.Max != 720 || last.Content.Mod != "sheepdog" {
		t.Fatalf("last root child = %+v, want the sheepdog block", last)
	}

	// These are the mods used by herdr-app 0.1.10's shipped main layout.
	shipped := map[string]bool{
		"workspace-chrome": true,
		"spaces":           true,
		"agents":           true,
		"tabs":             true,
		"pane":             true,
		"files":            true,
		"changes":          true,
		"workspace-status": true,
	}
	var checkMods func(layoutNode) error
	checkMods = func(node layoutNode) error {
		if mod := node.Content.Mod; mod != "" && mod != "sheepdog" && !shipped[mod] {
			return fmt.Errorf("layout node %q references unknown mod %q", node.ID, mod)
		}
		for _, child := range node.Children {
			if err := checkMods(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := checkMods(root); err != nil {
		t.Fatal(err)
	}
}
