package docscheck

import (
	"io/fs"
	"os"
	"os/exec"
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

// maxSourceBytes is the limit of every source file. The files in largeSources
// have their own, with about 15 KB of room.
//
// displaced.go is the approval rail. Safety code stays where it reads best:
// nobody should move or split it to please this check. Raise its limit.
const maxSourceBytes = 70_000

var largeSources = map[string]int{
	"internal/factory/engine.go":                  159_000,
	"internal/factory/report.go":                  88_000,
	"internal/supervisor/displaced.go":            82_000,
	"ios/Sources/Sheepdog/SessionViewModel.swift": 141_000,
}

// TestSourceFilesStopGrowing: agents add to the file they are in, so the
// largest files grow fastest and every later reader pays for it. Only files
// git tracks count, and test files do not.
func TestSourceFilesStopGrowing(t *testing.T) {
	root := repoRoot(t)
	cmd := exec.Command("git", "ls-files", "-z", "--", "cmd", "internal", "web", "mods", "relay", "scripts", "ios/Sources")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	seen := map[string]bool{}
	for _, rel := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		switch filepath.Ext(rel) {
		case ".go", ".swift", ".js", ".mjs", ".ts", ".py":
		default:
			continue
		}
		if strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, "_test.py") || strings.HasPrefix(filepath.Base(rel), "test_") || strings.Contains(rel, ".test.") || strings.HasPrefix(rel, "web/static/xterm/") || strings.HasPrefix(rel, "web/static/qr/") { // vendored, nobody reads or edits it here
			continue
		}
		info, err := os.Stat(filepath.Join(root, rel))
		if os.IsNotExist(err) {
			continue // deleted, not committed yet
		}
		if err != nil {
			t.Fatal(err)
		}
		seen[rel] = true
		limit := maxSourceBytes
		if own, ok := largeSources[rel]; ok {
			limit = own
		}
		if size := int(info.Size()); size > limit {
			t.Errorf("%s is %d bytes, over its limit of %d: put the new code in a file of its own beside it (same Go package, or a Swift extension such as SessionViewModel+Attention.swift). Do not move safety code for this check: raise the limit in largeSources instead",
				rel, size, limit)
		}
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
