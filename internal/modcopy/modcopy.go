// Package modcopy makes the gallery's other mods from the one panel folder,
// mods/sheepdog: the same files under another folder name, with their own
// mod.js (which mod this is, and the role its copies take) and mod.json. The
// gallery copies (make sync-layout) and the daemon's updater
// (internal/panelsync) both use it, so they write the same bytes.
package modcopy

import (
	"fmt"
	"io/fs"
	"strings"
)

// Root is the panel folder inside the embedded file system.
const Root = "mods/sheepdog"

// Variant is one mod made from the panel folder.
type Variant struct {
	// Mod is the folder under mods/ ("" is the panel itself, "sheepdog").
	Mod string
	// Role is the role a copy takes without a role prop (main.js init).
	Role string
	// ModJSON replaces mod.json ("" keeps the panel's).
	ModJSON string
}

// Panel is the voice panel itself, unchanged.
var Panel = Variant{}

// Factory is the software factory mod: the factory board alone, opened from
// the command palette as a tab of its own; it docks nowhere.
var Factory = Variant{
	Mod:  "sheepdog-factory",
	Role: "factory",
	ModJSON: `{ "place": "none", "title": "Software factory", "focusable": true, "overlay": { "width": 720, "height": 680 },
  "palette": [{ "title": "Software factory", "command": "tab.new", "args": { "mod": "sheepdog-factory", "name": "Factory" }, "words": "sheepdog factory board tasks graph projects" }] }
`,
}

// Name is the mod's folder name.
func (v Variant) Name() string {
	if v.Mod == "" {
		return "sheepdog"
	}
	return v.Mod
}

func (v Variant) modJS(src []byte) []byte {
	if v.Mod == "" {
		return src
	}
	return []byte(fmt.Sprintf(`// Generated from mods/sheepdog by internal/modcopy (make sync-layout); do not edit.
export const MOD = %q;
export const ROLE = %q;
`, v.Mod, v.Role))
}

// Files returns the variant's files by slash path inside its folder, from
// the panel folder in panel.
func (v Variant) Files(panel fs.FS) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(panel, Root, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(panel, name)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(name, Root+"/")
		switch {
		case rel == "mod.js":
			b = v.modJS(b)
		case rel == "mod.json" && v.ModJSON != "":
			b = []byte(v.ModJSON)
		}
		out[rel] = b
		return nil
	})
	return out, err
}
