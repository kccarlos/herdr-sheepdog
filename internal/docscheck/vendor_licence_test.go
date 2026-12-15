package docscheck

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Rules for the vendored folder. Source files (Swift, C, headers, Metal) must
// carry an Apache-2.0 marker in their header; libsrtp's C files carry the BSD
// 3-Clause text instead. Data files (strings catalogs, fixtures, Package.resolved)
// have no comment syntax and need no marker. No file may say GPL or name the
// two GPL targets of Marionette. The root README.md and NOTICE say so on
// purpose, to record what was left out, so they are exempt from those two rules.
var (
	vendorSourceExt = map[string]bool{".swift": true, ".c": true, ".h": true, ".m": true, ".mm": true, ".metal": true}
	vendorGPL       = regexp.MustCompile(`\b[AL]?GPL\b|(?i:GNU (?:Affero |Lesser )?General Public License)`)
	vendorVNC       = regexp.MustCompile(`VNCBackend|SwiftVNCClient`)
	vendorHeaderLen = 4096
)

// checkVendorLicences returns one problem line per bad file under root.
func checkVendorLicences(root string) []string {
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return []string{fmt.Sprintf("%s is missing or not a folder", root)}
	}
	var problems []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var why []string
		if vendorSourceExt[strings.ToLower(filepath.Ext(rel))] {
			head := string(b[:min(len(b), vendorHeaderLen)])
			isSRTP := strings.Contains(rel, "/libsrtp/") || strings.HasPrefix(rel, "libsrtp/")
			ok := strings.Contains(head, "SPDX-License-Identifier: Apache-2.0")
			if isSRTP && strings.Contains(head, "Redistribution and use in source and binary forms") {
				ok = true
			}
			if !ok {
				why = append(why, "no licence marker (Apache-2.0 SPDX header, or libsrtp BSD text)")
			}
		}
		if (rel != "README.md" && rel != "NOTICE") && !bytes.Contains(b, []byte{0}) {
			if vendorGPL.Match(b) {
				why = append(why, "mentions GPL")
			}
			if m := vendorVNC.Find(b); m != nil {
				why = append(why, "mentions "+string(m)+", a GPL target")
			}
		}
		if len(why) > 0 {
			problems = append(problems, rel+": "+strings.Join(why, "; "))
		}
		return nil
	})
	if err != nil {
		problems = append(problems, "walk failed: "+err.Error())
	}
	sort.Strings(problems)
	return problems
}

const vendorDir = "ios/Vendor/Marionette"

// TestMarionetteVendorLicences is the proof that no GPL code came over with the
// Apache-2.0 packages vendored from Marionette: its App/ folder and the
// SwiftVNCClient package are GPL-3.0-or-later and must never land here.
func TestMarionetteVendorLicences(t *testing.T) {
	root := filepath.Join(repoRoot(t), filepath.FromSlash(vendorDir))
	if problems := checkVendorLicences(root); len(problems) > 0 {
		t.Fatalf("%s breaks the licence rules:\n  %s", vendorDir, strings.Join(problems, "\n  "))
	}
}

// copyTree copies src into a fresh temp dir so a test can plant a bad file.
func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

const apacheHeader = "// Copyright 2026 Someone\n// SPDX-License-Identifier: Apache-2.0\n\n"

func TestVendorLicenceCheckCatchesBadFiles(t *testing.T) {
	realRoot := filepath.Join(repoRoot(t), filepath.FromSlash(vendorDir))
	if p := checkVendorLicences(realRoot); len(p) > 0 {
		t.Skipf("the real tree is already bad, see TestMarionetteVendorLicences: %v", p)
	}
	cases := []struct {
		name, file, body, want string
	}{
		{"swift file without a marker", "RemoteDesktopCore/Sources/New.swift", "import Foundation\n", "no licence marker"},
		{"swift file with a GPL header", "RemoteDesktopCore/Sources/Gpl.swift", "// SPDX-License-Identifier: GPL-3.0-or-later\n", "GPL"},
		{"GPL next to an Apache header", "RemoteDesktopCore/Sources/Both.swift", apacheHeader + "// copied from a GPL file\n", "GPL"},
		{"AGPL word", "RemoteDesktopCore/Sources/Agpl.swift", apacheHeader + "// AGPL\n", "GPL"},
		{"GPL spelled out", "NOTES.txt", "GNU General Public License\n", "GPL"},
		{"import VNCBackend", "RemoteDesktopCore/Sources/Vnc.swift", apacheHeader + "import VNCBackend\n", "VNCBackend"},
		{"testable import SwiftVNCClient", "RemoteDesktopCore/Tests/VncTests.swift", apacheHeader + "@testable import SwiftVNCClient\n", "SwiftVNCClient"},
		{"manifest depends on SwiftVNCClient", "RemoteDesktopCore/Package.swift", apacheHeader + "let d = [\"SwiftVNCClient\"]\n", "SwiftVNCClient"},
		{"C file without a marker", "SwiftSRTP/Sources/CLibSRTP/extra.c", "int x;\n", "no licence marker"},
		{"C file with only an MIT notice", "SwiftSRTP/Sources/CLibSRTP/mit.c", "/* Permission is hereby granted, free of charge */\n", "no licence marker"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := copyTree(t, realRoot)
			dst := filepath.Join(root, filepath.FromSlash(c.file))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			problems := checkVendorLicences(root)
			if len(problems) != 1 || !strings.Contains(problems[0], c.file) || !strings.Contains(problems[0], c.want) {
				t.Fatalf("want one problem naming %s and %q, got %v", c.file, c.want, problems)
			}
		})
	}

	t.Run("a good Apache file and a BSD libsrtp file pass", func(t *testing.T) {
		root := copyTree(t, realRoot)
		must := func(rel, body string) {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		must("RemoteDesktopCore/Sources/Good.swift", apacheHeader+"import Foundation\n")
		must("SwiftSRTP/Sources/CLibSRTP/libsrtp/good.c", "/* Redistribution and use in source and binary forms, with or without modification */\n")
		if p := checkVendorLicences(root); len(p) > 0 {
			t.Fatalf("good files were flagged: %v", p)
		}
	})

	t.Run("a missing folder fails instead of passing empty", func(t *testing.T) {
		if p := checkVendorLicences(filepath.Join(t.TempDir(), "nope")); len(p) == 0 {
			t.Fatal("a missing root must be a problem")
		}
	})
}

// screenSecrets: the vendored backend's diagnostics hook describes pasteboards,
// and its keyLog prints the SRTP audio keys. No app file that imports
// AppleScreenSharing may name either (design-sound-clipboard R3).
var screenSecrets = regexp.MustCompile(`\b(diagnostics|keyLog)\b|@_spi\(Diagnostics\)`)

func TestScreenNeverLogsKeysOrPasteboards(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(filepath.Join(repoRoot(t), "ios", "Sources"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".swift" {
			return err
		}
		b, err := os.ReadFile(p)
		if err == nil && bytes.Contains(b, []byte("import AppleScreenSharing")) {
			if m := screenSecrets.Find(b); m != nil {
				bad = append(bad, fmt.Sprintf("%s: %s", filepath.Base(p), m))
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Errorf("screen code turns on the backend's key or pasteboard logging: %v", bad)
	}
}
