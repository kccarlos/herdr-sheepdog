package docscheck

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// repoRoot walks up from the test's directory to the one holding go.mod.
func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

var (
	fenceRe      = regexp.MustCompile("(?s)(^|\n)(```|~~~).*?\n(```|~~~)[^\n]*")
	inlineCodeRe = regexp.MustCompile("`[^`\n]*`")
	mdLinkRe     = regexp.MustCompile(`!?\[[^\]\n]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	htmlRefRe    = regexp.MustCompile(`(?i)\b(?:href|src|srcset)="([^"]+)"`)
	headingRe    = regexp.MustCompile(`(?m)^#{1,6}\s+(.+?)\s*#*\s*$`)
)

// siteDocRe is the website's address of a user doc: /docs/<name>/, or /docs/ for docs/README.md.
var siteDocRe = regexp.MustCompile(`^https://sheepdog\.top/docs/(?:([a-z0-9-]+)/)?(#.*)?$`)

// siteDoc turns such an address into the file it is made from; anything else stays.
func siteDoc(link string) string {
	m := siteDocRe.FindStringSubmatch(link)
	if m == nil {
		return link
	}
	if m[1] == "" {
		return "docs/README.md" + m[2]
	}
	return "docs/" + m[1] + ".md" + m[2]
}

func TestSiteDoc(t *testing.T) {
	for link, want := range map[string]string{
		"https://sheepdog.top/docs/":                     "docs/README.md",
		"https://sheepdog.top/docs/install/#first-herdr": "docs/install.md#first-herdr",
		"https://sheepdog.top/docs/agent-setup.md":       "https://sheepdog.top/docs/agent-setup.md",
		"https://sheepdog.top/changelog/":                "https://sheepdog.top/changelog/",
		"docs/install.md":                                "docs/install.md",
	} {
		if got := siteDoc(link); got != want {
			t.Errorf("siteDoc(%q) = %q, want %q", link, got, want)
		}
	}
}

// skipDirs are not scanned: vendored code, VCS data, and recorded run
// output whose links belong to the run, not to the docs (bench-results/,
// gitignored, is where `sheepdog bench run` writes by default).
func skipDir(rel string) bool {
	switch {
	case rel == ".git", rel == "node_modules", strings.HasSuffix(rel, "/node_modules"):
		return true
	case rel == "bench-results", strings.HasSuffix(rel, "/bench-results"):
		return true
	}
	return false
}

// slug is GitHub's heading anchor: lowercase, punctuation dropped, spaces to dashes.
func slug(h string) string {
	h = inlineCodeRe.ReplaceAllStringFunc(h, func(s string) string { return strings.Trim(s, "`") })
	h = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(h, "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		switch {
		case r == ' ' || r == '-':
			b.WriteRune('-')
		case r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127 && r != ' ':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func anchors(md string) map[string]bool {
	out := map[string]bool{}
	for _, m := range headingRe.FindAllStringSubmatch(fenceRe.ReplaceAllString(md, ""), -1) {
		out[slug(m[1])] = true
	}
	return out
}

// TestMarkdownLinks fails for every relative link in a tracked Markdown file
// whose target file or directory does not exist, and, for the README and the
// user docs, whose #fragment names no heading. External URLs are skipped, but
// the README's links to the website's docs are checked against docs/.
// slow: walks and parses every tracked Markdown file in the repo (thousands after the docs move), by design.
func TestMarkdownLinks(t *testing.T) {
	root := repoRoot(t)
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDir(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		// CHANGELOG.md is generated from changes/*.md (scripts/changelog/changes.py).
		if strings.HasSuffix(rel, ".md") && rel != "CHANGELOG.md" {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cache := map[string]map[string]bool{}
	bad := 0
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := inlineCodeRe.ReplaceAllString(fenceRe.ReplaceAllString(string(raw), "\n"), "")
		var targets []string
		for _, m := range mdLinkRe.FindAllStringSubmatch(text, -1) {
			targets = append(targets, m[1])
		}
		for _, m := range htmlRefRe.FindAllStringSubmatch(text, -1) {
			targets = append(targets, m[1])
		}
		for _, tgt := range targets {
			if rel == "README.md" {
				tgt = siteDoc(tgt)
			}
			if strings.Contains(tgt, "://") || strings.HasPrefix(tgt, "mailto:") || strings.HasPrefix(tgt, "tel:") || strings.HasPrefix(tgt, "data:") {
				continue
			}
			path, frag, _ := strings.Cut(tgt, "#")
			if i := strings.IndexByte(path, '?'); i >= 0 {
				path = path[:i]
			}
			if u, err := url.PathUnescape(path); err == nil {
				path = u
			}
			dest := filepath.ToSlash(filepath.Join(filepath.Dir(rel), path))
			if path == "" {
				dest = rel
			} else if strings.HasPrefix(path, "/") {
				dest = strings.TrimPrefix(path, "/")
			}
			if _, err := os.Stat(filepath.Join(root, dest)); err != nil {
				t.Errorf("%s: link %q: %s does not exist", rel, tgt, dest)
				bad++
				continue
			}
			userDoc := dest == "README.md" || strings.HasPrefix(dest, "docs/") || dest == "CONTRIBUTING.md" || dest == "ios/README.md"
			if frag == "" || !userDoc || !strings.HasSuffix(dest, ".md") {
				continue
			}
			set, ok := cache[dest]
			if !ok {
				b, err := os.ReadFile(filepath.Join(root, dest))
				if err != nil {
					t.Fatal(err)
				}
				set = anchors(string(b))
				cache[dest] = set
			}
			if !set[strings.ToLower(frag)] {
				t.Errorf("%s: link %q: no heading #%s in %s", rel, tgt, frag, dest)
				bad++
			}
		}
	}
	t.Logf("checked %d Markdown files, %d broken links", len(files), bad)
}

// sheepdog doctor links to these headings: renaming one breaks the link.
func TestDoctorHelpHeadings(t *testing.T) {
	md, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "troubleshooting.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, a := range onboard.HelpAnchors {
		if !anchors(string(md))[a] {
			t.Errorf("check %q: docs/troubleshooting.md has no heading #%s", name, a)
		}
	}
}

// TestUserDocsStayOutOfDev keeps the user docs readable on their own: a page
// under docs/ links into the developer docs (dev/) only for the evaluation
// notes, which the models and safety pages cite as evidence.
func TestUserDocsStayOutOfDev(t *testing.T) {
	root := repoRoot(t)
	pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no docs/*.md pages found")
	}
	const allowed = "dev/eval/README.md"
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		md := fenceRe.ReplaceAllString(string(b), "\n")
		md = inlineCodeRe.ReplaceAllString(md, "")
		var targets []string
		for _, m := range mdLinkRe.FindAllStringSubmatch(md, -1) {
			targets = append(targets, m[1])
		}
		for _, m := range htmlRefRe.FindAllStringSubmatch(md, -1) {
			targets = append(targets, m[1])
		}
		rel, _ := filepath.Rel(root, page)
		for _, target := range targets {
			if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			p := target
			if i := strings.IndexAny(p, "#?"); i >= 0 {
				p = p[:i]
			}
			resolved := filepath.ToSlash(filepath.Clean(filepath.Join("docs", p)))
			if (resolved == "dev" || strings.HasPrefix(resolved, "dev/")) && resolved != allowed {
				t.Errorf("%s links to %s: user docs may link into dev/ only for %s", rel, target, allowed)
			}
		}
	}
}
