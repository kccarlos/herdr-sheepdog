package docscheck

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const codeMap = "dev/reference/architecture.md"

// mapPackageRe is a package named in the map, as in "internal/voice/gemini"
// or "internal/factory.Engine" between backticks.
var mapPackageRe = regexp.MustCompile("`(internal/[a-z0-9]+(?:/[a-z0-9]+)*)")

// TestPackageMapNamesEveryPackage: the map is the first page an agent reads,
// and a package it leaves out is one the agent has to find by search. A
// package directly under internal/ has its own row; a nested one is named in
// some row, usually its parent's.
func TestPackageMapNamesEveryPackage(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(codeMap)))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "\n## Package map\n")
	if !ok {
		t.Fatalf("%s has no \"## Package map\" section", codeMap)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows, named := map[string]bool{}, map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cell, _, _ := strings.Cut(line[2:], " |")
		for _, m := range mapPackageRe.FindAllStringSubmatch(cell, -1) {
			rows[m[1]] = true
		}
		for _, m := range mapPackageRe.FindAllStringSubmatch(line, -1) {
			named[m[1]] = true
		}
	}

	packages := map[string]bool{}
	walkFiles(t, root, "internal", func(rel string) {
		if strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") {
			packages[rel[:strings.LastIndex(rel, "/")]] = true
		}
	})
	if len(packages) == 0 {
		t.Fatal("found no packages under internal/")
	}
	for _, p := range sortedKeys(packages) {
		if strings.Count(p, "/") == 1 && !rows[p] {
			t.Errorf("%s has no row in the package map of %s: add \"| `%s` | what it owns, in one sentence |\"", p, codeMap, p)
		} else if !named[p] {
			t.Errorf("%s is not in the package map of %s: name it, with its full path, in the row of the package it belongs to", p, codeMap)
		}
	}
	for _, p := range sortedKeys(rows) {
		if !packages[p] {
			t.Errorf("the package map of %s has a row for %s, which has no Go code: remove or rename the row", codeMap, p)
		}
	}
}

const (
	appTheme         = "ios/Sources/Sheepdog/Theme.swift"
	rawStyleBaseline = "internal/docscheck/testdata/ios-raw-style.txt"
)

// rawStyleRe is the start of the arguments of a colour made from numbers
// (group 1) or of a font of a fixed point size (group 2). It begins with a
// literal, which keeps the scan of the whole app fast; rawStyles checks the
// name before it.
var rawStyleRe = regexp.MustCompile(`\(\s*(?:(red:|white:|gray:|hue:|\.sRGB|\.displayP3)|(size:|ofSize:))`)

// rawStyles returns the lines of src with a raw colour (Color, UIColor,
// NSColor, CGColor) or a fixed font size, comment lines aside.
func rawStyles(src string) (lines []int) {
	for _, m := range rawStyleRe.FindAllStringSubmatchIndex(src, -1) {
		before := src[:m[0]]
		colour := m[2] >= 0 && strings.HasSuffix(before, "Color")
		font := m[4] >= 0 && (strings.HasSuffix(before, ".system") || strings.HasSuffix(before, "ystemFont"))
		line := strings.TrimSpace(before[strings.LastIndex(before, "\n")+1:])
		if (colour || font) && !strings.HasPrefix(line, "//") {
			lines = append(lines, 1+strings.Count(before, "\n"))
		}
	}
	return lines
}

// TestAppColoursAndFontsComeFromTheTheme: a colour made from numbers has no
// dark variant and a fixed font size ignores Dynamic Type. The ones that were
// there are counted per file in the baseline, whose total may only go down;
// moving one to another file is fine.
func TestAppColoursAndFontsComeFromTheTheme(t *testing.T) {
	root := repoRoot(t)
	got, lines, total := map[string]int{}, map[string][]int{}, 0
	walkFiles(t, root, "ios/Sources", func(rel string) {
		if !strings.HasSuffix(rel, ".swift") || rel == appTheme {
			return
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if found := rawStyles(string(b)); len(found) > 0 {
			got[rel], lines[rel] = len(found), found
			total += len(found)
		}
	})

	baselinePath := filepath.Join(root, filepath.FromSlash(rawStyleBaseline))
	b, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	allowed, allowedTotal := map[string]int{}, 0
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var n int
		var file string
		if _, err := fmt.Sscanf(line, "%d %s", &n, &file); err != nil {
			t.Fatalf("%s: %q: want \"count path\"", rawStyleBaseline, line)
		}
		allowed[file] = n
		allowedTotal += n
	}

	switch {
	case total > allowedTotal:
		for _, f := range sortedKeys(got) {
			if got[f] > allowed[f] {
				t.Errorf("%s has %d raw colours or fixed font sizes, %d allowed (lines %v): use a Theme colour (%s; a new one goes there, with a light and a dark value) and a text style such as .font(.body)",
					f, got[f], allowed[f], lines[f], appTheme)
			}
		}
	case total < allowedTotal && os.Getenv("RAW_STYLE_UPDATE") != "":
		var out strings.Builder
		for _, f := range sortedKeys(got) {
			fmt.Fprintf(&out, "%d %s\n", got[f], f)
		}
		if err := os.WriteFile(baselinePath, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	case total < allowedTotal:
		t.Errorf("%d raw colours or fixed font sizes are left, %s still allows %d: lock that in with RAW_STYLE_UPDATE=1 go test ./internal/docscheck -run TestAppColours and commit the file",
			total, rawStyleBaseline, allowedTotal)
	}
}

// A source file may have maxSourceBytes. The few that were already larger
// have their own limit, which leaves room for fixes (sizeRoom is about 100
// lines) but not for the next feature, and which may only go down.
const (
	maxSourceBytes = 70_000
	sizeRoom       = 4_000
)

var largeSources = map[string]int{
	"internal/factory/engine.go":                  148_000,
	"internal/factory/report.go":                  77_000,
	"ios/Sources/Sheepdog/SessionViewModel.swift": 130_000,
}

// TestSourceFilesStopGrowing: agents add to the file they are in, so the
// largest files grow fastest and every later reader pays for it.
func TestSourceFilesStopGrowing(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	for _, dir := range []string{"cmd", "internal", "web", "mods", "relay", "scripts", "ios/Sources"} {
		walkFiles(t, root, dir, func(rel string) {
			switch filepath.Ext(rel) {
			case ".go", ".swift", ".js", ".mjs", ".ts", ".py":
			default:
				return
			}
			if strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, "_test.py") || strings.Contains(rel, ".test.") {
				return
			}
			info, err := os.Stat(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			size, limit := int(info.Size()), maxSourceBytes
			own, large := largeSources[rel]
			if large {
				seen[rel] = true
				limit = own
			}
			switch {
			case size > limit:
				t.Errorf("%s is %d bytes, over its limit of %d: put the new code in a file of its own beside it (same Go package, or a Swift extension such as SessionViewModel+Attention.swift). For a small fix, move one function out; do not raise the limit",
					rel, size, limit)
			case large && size <= maxSourceBytes-sizeRoom:
				t.Errorf("%s is down to %d bytes: delete its line from largeSources", rel, size)
			case large && size < limit-2*sizeRoom:
				t.Errorf("%s is down to %d bytes: lower its limit in largeSources to %d", rel, size, size+sizeRoom)
			}
		})
	}
	for f := range largeSources {
		if !seen[f] {
			t.Errorf("%s is gone: delete its line from largeSources", f)
		}
	}
}

// walkFiles calls f with every file under dir, as a slash path from root.
func walkFiles(t *testing.T, root, dir string, f func(rel string)) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDir(rel) || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		f(rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
