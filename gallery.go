package herdrsheepdog

import (
	"path"

	"github.com/kccarlos/herdr-sheepdog/internal/modcopy"
)

// GalleryCopy is a herdr.dev listing folder that holds a generated copy of
// the panel: Dir/mods/<Variant.Name()>/.
type GalleryCopy struct {
	Dir     string
	Variant modcopy.Variant
}

// Gallery is every generated copy: the layout listing's panel, unchanged, and
// the software factory mod. `make sync-layout` writes them (scripts/gallery);
// TestGalleryCopiesStayInSync fails when one is stale.
var Gallery = []GalleryCopy{
	{Dir: "sheepdog-layout", Variant: modcopy.Panel},
	{Dir: "gallery/factory", Variant: modcopy.Factory},
}

// ModDir is the copy's mod folder, from the repository root.
func (g GalleryCopy) ModDir() string { return path.Join(g.Dir, "mods", g.Variant.Name()) }

// Files is what the copy's mod folder holds, by slash path inside it.
func (g GalleryCopy) Files() (map[string][]byte, error) { return g.Variant.Files(Panel) }
