package panelsync

// The Sheepdog layout is built on this computer from herdr-app's own window,
// layouts/main.json, plus one block for the panel (docs/dev/design/herdr-app.md,
// section 2). A copy we shipped would never get herdr-app's updates.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrNoPlace: herdr-app's window has neither the row work-body nor a top row
// for our block, so nothing is built.
var ErrNoPlace = errors.New("herdr-app's window has no row for the Sheepdog panel")

func ourBlock() map[string]any {
	return map[string]any{"id": "sheepdog", "type": "block", "size": map[string]any{"px": 340}, "min": 44, "max": 720,
		"content": map[string]any{"mod": "sheepdog"}}
}

func decodeLayout(raw []byte) (map[string]any, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return nil, fmt.Errorf("not a layout: %v", err)
	}
	return root, nil
}

func encodeLayout(root map[string]any) []byte {
	out, _ := json.MarshalIndent(root, "", "  ")
	return append(out, '\n')
}

func idOf(node any) string { n, _ := node.(map[string]any); s, _ := n["id"].(string); return s }

func children(n map[string]any) []any { c, _ := n["children"].([]any); return c }

func isOurs(node any) bool {
	n, _ := node.(map[string]any)
	c, _ := n["content"].(map[string]any)
	return c != nil && c["mod"] == "sheepdog"
}

// find returns the first node (depth first) that ok accepts.
func find(n map[string]any, ok func(map[string]any) bool) map[string]any {
	if ok(n) {
		return n
	}
	for _, c := range children(n) {
		if m, _ := c.(map[string]any); m != nil {
			if hit := find(m, ok); hit != nil {
				return hit
			}
		}
	}
	return nil
}

// AddBlock adds our block to a layout once: into the row work-body before its
// right margin, else at the end of a top row; else ErrNoPlace.
func AddBlock(layout []byte) ([]byte, error) {
	root, err := decodeLayout(layout)
	if err != nil {
		return nil, err
	}
	if find(root, func(n map[string]any) bool { return isOurs(n) }) != nil {
		return encodeLayout(root), nil
	}
	row := find(root, func(n map[string]any) bool { return n["id"] == "work-body" && n["type"] == "row" })
	if row == nil && root["type"] == "row" {
		row = root
	}
	if row == nil {
		return nil, ErrNoPlace
	}
	kids := children(row)
	at := len(kids)
	if row["id"] == "work-body" && at > 0 && strings.HasSuffix(idOf(kids[at-1]), "margin") {
		at--
	}
	row["children"] = append(kids[:at:at], append([]any{ourBlock()}, kids[at:]...)...)
	return encodeLayout(root), nil
}

// RemoveBlock takes our block out of a layout; false when there was none.
func RemoveBlock(layout []byte) ([]byte, bool) {
	root, err := decodeLayout(layout)
	if err != nil {
		return nil, false
	}
	parent := find(root, func(n map[string]any) bool { return slices.ContainsFunc(children(n), isOurs) })
	if parent == nil {
		return nil, false
	}
	parent["children"] = slices.DeleteFunc(children(parent), isOurs)
	return encodeLayout(root), true
}

func layoutPath(home string) string { return filepath.Join(home, "layouts", layoutFile) }
func mainPath(home string) string   { return filepath.Join(home, "layouts", "main.json") }

// WriteLayout builds layouts/sheepdog.json from from (herdr-app's clone of
// main), or from layouts/main.json when from is nil, and records it in the
// panel marker when there is one, so the daemon may rebuild it later.
func WriteLayout(home string, from []byte) error {
	base, err := os.ReadFile(mainPath(home))
	if err != nil {
		return fmt.Errorf("herdr-app's window (layouts/main.json) was not found; open herdr-app once: %w", err)
	}
	if from == nil {
		from = base
	}
	var owned *Marker
	if mk, err := ReadMarker(modDir(home)); err == nil {
		owned = &mk
	}
	return writeBuilt(home, from, base, owned)
}

func writeBuilt(home string, from, base []byte, mk *Marker) error {
	built, err := AddBlock(from)
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(home, "layouts"), layoutFile, built); err != nil {
		return err
	}
	if mk == nil {
		return nil
	}
	mk.Layout, mk.LayoutBase = LayoutHash(built), sum(base) // main.json's sizes are herdr-app's, not clicks
	return writeMarker(modDir(home), *mk)
}

// RestoreBlock puts our block back into an edited layout that uninstall took it
// out of, and says whether it did. The file stays the person's: it is never
// rebuilt over their changes.
func RestoreBlock(home string) (bool, error) {
	disk, err := os.ReadFile(layoutPath(home))
	if err != nil {
		return false, err
	}
	if root, err := decodeLayout(disk); err != nil || find(root, func(n map[string]any) bool { return isOurs(n) }) != nil {
		return false, nil // not a layout we can read, or the panel is there
	}
	if err := writeBuilt(home, disk, nil, nil); err != nil {
		return true, err
	}
	// Mark the layout as the person had it, which never matches the file again,
	// so it stays theirs and the panel still says when herdr-app's window changes.
	mk, err := ReadMarker(modDir(home))
	if err != nil {
		return true, nil
	}
	base, _ := os.ReadFile(mainPath(home))
	mk.Layout, mk.LayoutBase = LayoutHash(disk), sum(base)
	return true, writeMarker(modDir(home), mk)
}

// LayoutOwner says whose layouts/sheepdog.json is: "" (there is none),
// "ours" (what we wrote, sizes ignored, or our old shipped copy) or "edited".
func LayoutOwner(home string, src Source) string {
	disk, err := os.ReadFile(layoutPath(home))
	if err != nil {
		return ""
	}
	mk, _ := ReadMarker(modDir(home))
	if layoutMatchesMarker(disk, mk.Layout, src.Layout) || (len(src.Layout) > 0 && LayoutsEqual(disk, src.Layout)) {
		return "ours"
	}
	return "edited"
}

// RebuildLayout builds the layout again from herdr-app's window. An edited one
// is kept beside it as sheepdog.json.old-<time>, which it returns.
func RebuildLayout(home string, src Source, now time.Time) (string, error) {
	base, err := os.ReadFile(mainPath(home))
	if err != nil {
		return "", WriteLayout(home, nil) // says that main.json is missing
	}
	if _, err := AddBlock(base); err != nil {
		return "", err
	}
	backup := ""
	if LayoutOwner(home, src) == "edited" {
		backup = fmt.Sprintf("%s.old-%d", layoutPath(home), now.Unix())
		if err := os.Rename(layoutPath(home), backup); err != nil {
			return "", err
		}
	}
	return backup, WriteLayout(home, nil)
}
