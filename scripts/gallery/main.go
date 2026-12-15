// Command gallery writes the herdr.dev listings' generated mod folders from
// mods/sheepdog (herdrsheepdog.Gallery). Run from the repository root:
// make sync-layout.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gallery:", err)
		os.Exit(1)
	}
}

func run() error {
	ignore, err := os.ReadFile("mods/sheepdog/.gitignore")
	if err != nil {
		return err
	}
	for _, g := range herdrsheepdog.Gallery {
		files, err := g.Files()
		if err != nil {
			return err
		}
		files[".gitignore"] = ignore
		dir := filepath.FromSlash(g.ModDir())
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		for rel, b := range files {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, b, 0o644); err != nil {
				return err
			}
		}
		fmt.Printf("wrote %s (%d files)\n", dir, len(files))
	}
	return nil
}
