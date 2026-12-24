package docscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// movedStubs are user pages that only say where their content went. They stay
// so old GitHub links and the app keep working; the website redirects their
// old addresses, so the index must not list them.
var movedStubs = map[string]bool{"iphone-app.md": true, "desktop.md": true,
	"ipad.md": true, "overview.md": true, "faq.md": true}

// indexRowRe is a link to a page in a table row, as scripts/site/build.py reads it.
var indexRowRe = regexp.MustCompile(`\]\(([\w-]+\.md)\)`)

// TestEveryUserPageIsInTheIndex: the website builds its docs menu from the
// tables under the "## " headings of docs/README.md and refuses to deploy with
// a page in none of them.
func TestEveryUserPageIsInTheIndex(t *testing.T) {
	root := repoRoot(t)
	index, err := os.ReadFile(filepath.Join(root, "docs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	grouped := false
	for _, line := range strings.Split(string(index), "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			grouped = true
		case grouped && strings.HasPrefix(line, "|"):
			for _, m := range indexRowRe.FindAllStringSubmatch(line, -1) {
				listed[m[1]] = true
			}
		}
	}
	pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		name := filepath.Base(page)
		switch {
		case name == "README.md":
		case movedStubs[name] && listed[name]:
			t.Errorf("docs/README.md lists %s, which only says the page moved", name)
		case !movedStubs[name] && !listed[name]:
			t.Errorf("docs/%s is in no table under a ## heading of docs/README.md, so the website cannot be built", name)
		}
	}
	for name := range movedStubs {
		b, err := os.ReadFile(filepath.Join(root, "docs", name))
		if err != nil {
			t.Errorf("docs/%s: %v (old links point at it)", name, err)
			continue
		}
		if !strings.Contains(string(b), "moved") {
			t.Errorf("docs/%s should say where the page moved", name)
		}
	}
}

// TestNoComingAfterShipping: a feature is described with the version that
// has it ("Needs: app 0.2.16 or later"), never as coming in a next version,
// which is how Show screen stayed "coming" after it shipped.
func TestNoComingAfterShipping(t *testing.T) {
	root := repoRoot(t)
	coming := regexp.MustCompile(`(?i)coming (in|with) (the|a) next (app |sheepdog )?(version|release|update)|coming soon`)
	var files []string
	for _, f := range userDocs(t, root) {
		if !filepath.IsAbs(f) {
			f = filepath.Join(root, f)
		}
		files = append(files, f)
	}
	langs, _ := filepath.Glob(filepath.Join(root, "site", "lang", "*", "*.json"))
	files = append(files, langs...)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, f)
		for i, line := range strings.Split(string(b), "\n") {
			if m := coming.FindString(line); m != "" {
				t.Errorf("%s:%d says %q: name the version that has it instead", rel, i+1, m)
			}
		}
	}
}

// TestPairingStartsWithPhoneAccess: phone access is off by default, and
// pairing without it is the most common first-run failure, so every set of
// pairing steps names it before the code is shown.
func TestPairingStartsWithPhoneAccess(t *testing.T) {
	root := repoRoot(t)
	pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	sectionRe := regexp.MustCompile(`(?m)^#{1,6} `)
	checked := 0
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, page)
		if movedStubs[filepath.Base(page)] {
			continue // only says where the section went
		}
		md := string(b)
		starts := sectionRe.FindAllStringIndex(md, -1)
		for i, s := range starts {
			end := len(md)
			if i+1 < len(starts) {
				end = starts[i+1][0]
			}
			section := md[s[0]:end]
			heading := strings.SplitN(section, "\n", 2)[0]
			if !regexp.MustCompile(`(?i)^#+ pair\b`).MatchString(heading) {
				continue
			}
			checked++
			lower := strings.ToLower(section)
			access := strings.Index(lower, "phone access")
			code := strings.Index(lower, "sheepdog pair")
			if access < 0 || (code >= 0 && code < access) {
				t.Errorf("%s %q: name phone access before the pairing code", rel, heading)
			}
		}
	}
	if checked == 0 {
		t.Error("found no pairing steps (a heading starting with Pair) in docs/")
	}
}

// statusLineRe is the line under a dev reference or design page's title:
// "Kind · Status · Last verified …" or "… · Not verified since …".
var statusLineRe = regexp.MustCompile(`^[A-Z][^·\n]* · [^\n]+ · [^\n]*(?i:verified|checked)`)

// TestDevDocsCarryAStatusLine lets a reader (or an agent) tell a page that
// must match the code from history before trusting it.
func TestDevDocsCarryAStatusLine(t *testing.T) {
	root := repoRoot(t)
	unedited := map[string]bool{"dev/reference/brand.md": true} // kept as the designer wrote it
	checked := 0
	for _, dir := range []string{"dev/reference", "dev/design"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".md") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			// Folders of images and their captions belong to the record beside them.
			if strings.Count(strings.TrimPrefix(rel, dir+"/"), "/") > 0 && strings.HasPrefix(rel, "dev/design/") {
				return nil
			}
			if unedited[rel] {
				return nil
			}
			checked++
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lines := strings.Split(string(b), "\n")
			if len(lines) > 6 {
				lines = lines[:6]
			}
			for _, l := range lines {
				if statusLineRe.MatchString(strings.TrimSpace(l)) {
					return nil
				}
			}
			t.Errorf("%s: add the line \"Kind · Status · Last verified <date> against <tag>\" under the title", rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked == 0 {
		t.Error("found no dev/reference or dev/design pages")
	}
}
