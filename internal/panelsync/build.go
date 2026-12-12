package panelsync

// The Sheepdog layout is built on this computer from herdr-app's own window,
// layouts/main.json, plus one block for the panel (docs/dev/design/herdr-app.md,
// section 2). A copy we shipped would never get herdr-app's updates.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrNoPlace: herdr-app's window has neither the row work-body nor a top row.
var ErrNoPlace = errors.New("herdr-app's window has no row for the Sheepdog panel")

// ourBlock is the panel's block, written into a layout's text as it is.
const ourBlock = `{"id": "sheepdog", "type": "block", "size": {"px": 340}, "min": 44, "max": 720, "content": {"mod": "sheepdog"}}`

// node is one node of a layout and where it is in the file's text, so a change
// edits that text and keeps the rest of the file as the person wrote it.
type node struct {
	id, typ    string
	ours       bool // a block of the mod sheepdog
	start, end int
	open       int // offset of the children array's "[", or -1
	kids       []*node
}

func parseLayout(raw []byte) (*node, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	n, err := parseNode(dec, raw)
	if err != nil {
		return nil, fmt.Errorf("not a layout: %w", err)
	}
	return n, nil
}

// next is the offset of the next token: past spaces, commas and colons.
func next(raw []byte, dec *json.Decoder) int {
	i := int(dec.InputOffset())
	for i < len(raw) && strings.IndexByte(" \t\r\n,:", raw[i]) >= 0 {
		i++
	}
	return i
}

func parseNode(dec *json.Decoder, raw []byte) (*node, error) {
	n := &node{start: next(raw, dec), open: -1}
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("a node is not an object (%v)", err)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if key == "children" {
			n.open = next(raw, dec)
			if t, err := dec.Token(); err != nil || t != json.Delim('[') {
				return nil, fmt.Errorf("children is not a list (%v)", err)
			}
			for dec.More() {
				kid, err := parseNode(dec, raw)
				if err != nil {
					return nil, err
				}
				n.kids = append(n.kids, kid)
			}
		} else {
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			switch key {
			case "id":
				n.id, _ = v.(string)
			case "type":
				n.typ, _ = v.(string)
			case "content":
				c, _ := v.(map[string]any)
				n.ours = c != nil && c["mod"] == "sheepdog"
			}
			continue
		}
		if _, err := dec.Token(); err != nil { // the children's "]"
			return nil, err
		}
	}
	if _, err := dec.Token(); err != nil { // "}"
		return nil, err
	}
	n.end = int(dec.InputOffset())
	return n, nil
}

// find returns the first node (depth first) that ok accepts, and its parent.
func (n *node) find(ok func(*node) bool) (hit, parent *node) {
	for _, k := range n.kids {
		if ok(k) {
			return k, n
		}
		if hit, parent := k.find(ok); hit != nil {
			return hit, parent
		}
	}
	return nil, nil
}

func isOurs(n *node) bool { return n.ours }

func splice(raw []byte, from, to int, text string) []byte {
	return slices.Concat(raw[:from], []byte(text), raw[to:])
}

// indent is the run of spaces before offset i when it starts a line, else "".
func indent(raw []byte, i int) string {
	j := bytes.LastIndexByte(raw[:i], '\n')
	if j < 0 || len(bytes.TrimLeft(raw[j+1:i], " \t")) > 0 {
		return " "
	}
	return "\n" + string(raw[j+1:i])
}

// AddBlock adds our block to a layout once: into the row work-body before its
// right margin, else at the end of a top row; else ErrNoPlace.
func AddBlock(layout []byte) ([]byte, error) {
	root, err := parseLayout(layout)
	if err != nil {
		return nil, err
	}
	if hit, _ := root.find(isOurs); hit != nil || root.ours {
		return layout, nil
	}
	row, _ := root.find(func(n *node) bool { return n.id == "work-body" && n.typ == "row" })
	if row == nil && root.typ == "row" {
		row = root
	}
	if row == nil || row.open < 0 {
		return nil, ErrNoPlace
	}
	kids := row.kids
	at := len(kids)
	if row.id == "work-body" && at > 0 && strings.HasSuffix(kids[at-1].id, "margin") {
		at--
	}
	switch {
	case at < len(kids):
		return splice(layout, kids[at].start, kids[at].start, ourBlock+","+indent(layout, kids[at].start)), nil
	case at > 0:
		return splice(layout, kids[at-1].end, kids[at-1].end, ","+indent(layout, kids[at-1].start)+ourBlock), nil
	default:
		return splice(layout, row.open+1, row.open+1, ourBlock), nil
	}
}

// HasBlock says whether a layout has our block.
func HasBlock(layout []byte) bool {
	root, err := parseLayout(layout)
	if err != nil {
		return false
	}
	hit, _ := root.find(isOurs)
	return hit != nil || root.ours
}

// RemoveBlock takes our block out of a layout; false when there was none.
func RemoveBlock(layout []byte) ([]byte, bool) {
	root, err := parseLayout(layout)
	if err != nil {
		return nil, false
	}
	hit, parent := root.find(isOurs)
	if hit == nil {
		return nil, false
	}
	i := slices.Index(parent.kids, hit)
	from, to := hit.start, hit.end
	if i+1 < len(parent.kids) {
		to = parent.kids[i+1].start // what AddBlock wrote before a margin
	} else if i > 0 {
		from = parent.kids[i-1].end
	}
	return splice(layout, from, to, ""), true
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
	mk.Layout, mk.LayoutBase = LayoutHash(built), LayoutHash(base)
	return writeMarker(modDir(home), *mk)
}

// editedLayout in the marker's layout says the file is the person's: no hash
// equals it, so it is never rebuilt or removed, and the panel still says when
// herdr-app's window changes.
const editedLayout = "edited"

// backupLayout copies layouts/sheepdog.json to a new sheepdog.json.old-<time>
// before we change a file that is the person's, and returns its path.
func backupLayout(home string, now time.Time) (string, error) {
	path := fmt.Sprintf("%s.old-%d", layoutPath(home), now.Unix())
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			break
		}
		path = fmt.Sprintf("%s.old-%d-%d", layoutPath(home), now.Unix(), i)
	}
	disk, err := os.ReadFile(layoutPath(home))
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, disk, 0o644)
}

// RestoreBlock puts our block back into a layout we wrote that has lost it
// (taken out by hand, or by an uninstall that kept the panel's marker). It
// keeps a backup, which it returns, and leaves the rest of the file's text as
// it was. A layout we did not write is not changed: "", nil.
func RestoreBlock(home string, now time.Time) (string, error) {
	mk, err := ReadMarker(modDir(home))
	disk, readErr := os.ReadFile(layoutPath(home))
	if err != nil || mk.Layout == "" || readErr != nil {
		return "", nil
	}
	built, err := AddBlock(disk)
	if err != nil || bytes.Equal(built, disk) {
		return "", nil // not a layout we can read or place in, or the panel is there
	}
	backup, err := backupLayout(home, now)
	if err != nil {
		return "", err
	}
	if err := writeAtomic(filepath.Join(home, "layouts"), layoutFile, built); err != nil {
		return backup, err
	}
	mk.Layout = editedLayout
	return backup, writeMarker(modDir(home), mk)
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
func RebuildLayout(home string, src Source, now time.Time) (backup string, err error) {
	if LayoutOwner(home, src) == "edited" {
		if backup, err = backupLayout(home, now); err != nil {
			return "", err
		}
	}
	return backup, WriteLayout(home, nil) // on an error the edited file is still there
}
