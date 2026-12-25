package plans

import (
	"context"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const helloWorld = "octocat/hello-world"

// github is a server of its own with helloWorld, and Repos that clone from it.
type github struct {
	*Repos
	srv    *httptest.Server
	asked  atomic.Int32
	before atomic.Value // func(http.ResponseWriter, *http.Request) bool
}

// on runs f before each request is answered; true: f answered it.
func (g *github) on(f func(http.ResponseWriter, *http.Request) bool) { g.before.Store(f) }

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func newGithub(t *testing.T) *github {
	t.Helper()
	g := &github{}
	served, work := t.TempDir(), t.TempDir()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.asked.Add(1)
		if f, _ := g.before.Load().(func(http.ResponseWriter, *http.Request) bool); f == nil || !f(w, r) {
			http.FileServer(http.Dir(served)).ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	g.srv = srv
	cert := filepath.Join(t.TempDir(), "cert.pem")
	write(t, cert, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})), 0o600)

	git(t, work, "init", "-q")
	write(t, filepath.Join(work, "README"), "hello", 0o644)
	write(t, filepath.Join(work, ".gitmodules"), "[submodule \"sub\"]\n\tpath = sub\n\turl = "+srv.URL+"/octocat/sub.git\n", 0o644)
	git(t, work, "add", ".")
	git(t, work, "update-index", "--add", "--cacheinfo", "160000,1111111111111111111111111111111111111111,sub")
	git(t, work, "commit", "-qm", "one")
	bare := filepath.Join(served, helloWorld+".git")
	git(t, work, "clone", "-q", "--bare", work, bare)
	git(t, bare, "update-server-info") // plain files are enough for git

	g.Repos = NewRepos([]string{t.TempDir()})
	g.from, g.env, g.limit = srv.URL+"/", []string{"GIT_SSL_CAINFO=" + cert}, time.Minute
	g.free = func(string) uint64 { return diskFloor }
	return g
}

func (r *Repos) plan(t *testing.T, repo string) Plan {
	t.Helper()
	d := draft("one")
	d.Repo = repo
	var err error
	if d.Folder, err = r.Folder(repo); err != nil {
		t.Fatal(err)
	}
	return Plan{ID: "pln-1", Draft: d}
}

// left is what is in the project folder now.
func (r *Repos) left(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(r.root)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func TestRepoNames(t *testing.T) {
	r := NewRepos([]string{"/code"})
	good := map[string]string{helloWorld: "/code/hello-world", "a/b.c_d": "/code/b.c_d", "corp_user/_x": "/code/_x"}
	for repo, want := range good {
		if got, err := r.Folder(repo); got != want || err != nil {
			t.Errorf("%q goes to %q, %v; want %q", repo, got, err, want)
		}
	}
	for _, repo := range []string{
		"a", "a/", "/a", "a/b/c", "../x", "a/..", "a/.", "a/../../x", "a/.ssh", "a/b.git", "a/b.GIT", "~/x",
		"-u/x", "a/-x", "a/--upload-pack=x", "https://github.com/a/b", "github.com/a/b", "git@github.com:a/b", "me:x@example.com/a",
		"evil.example/b", "a/b@main", "a/b#main", "a/b?x", "a/b c", "a/b\n", "a/b\x00", "a\\b/c", "a/b" + unseen, "a/\xd0\xb2", "a/%2e%2e",
		"a/" + strings.Repeat("b", 101), strings.Repeat("a", 40) + "/b",
	} {
		if got, err := r.Folder(repo); code(err) != "bad_plan" {
			t.Errorf("%q goes to %q, %v", repo, got, err)
		}
		d := draft("one")
		d.Repo = repo
		if _, err := open(t, "").Propose(d); code(err) != "bad_plan" {
			t.Errorf("a plan for %q = %v", repo, err)
		}
	}
	if _, err := NewRepos(nil).Folder(helloWorld); code(err) != "bad_plan" {
		t.Errorf("without a project folder = %v", err)
	}
}

// A clone uses none of the person's git settings, helpers or hooks, takes no submodule and
// leaves nothing beside it. The second time it is used as it is.
func TestCloneIntoPlace(t *testing.T) {
	g := newGithub(t)
	trap, home := filepath.Join(t.TempDir(), "ran"), t.TempDir()
	run := "#!/bin/sh\necho x >> '" + trap + "'\n"
	write(t, filepath.Join(home, "template/hooks/post-checkout"), run, 0o755)
	write(t, filepath.Join(home, "ask"), run, 0o755)
	write(t, filepath.Join(home, ".gitconfig"), "[init]\n\ttemplateDir = "+home+"/template\n[credential]\n\thelper = "+home+"/ask\n[core]\n\thooksPath = "+home+"/template/hooks\n[submodule]\n\trecurse = true\n", 0o644)
	for _, k := range []string{"GIT_ASKPASS", "SSH_ASKPASS"} {
		t.Setenv(k, home+"/ask")
	}
	t.Setenv("HOME", home)
	t.Setenv("GIT_TEMPLATE_DIR", home+"/template")

	p := g.plan(t, helloWorld)
	if there, err := g.There(t.Context(), p); there || err != nil || g.asked.Load() != 0 {
		t.Fatalf("before = %v, %v, %d requests", there, err, g.asked.Load())
	}
	if err := g.Get(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.Folder, "README")); err != nil || string(b) != "hello" || g.left(t) != "hello-world" {
		t.Errorf("README = %q, %v; the project folder holds %s", b, err, g.left(t))
	}
	if sub, _ := os.ReadDir(filepath.Join(p.Folder, "sub")); len(sub) != 0 {
		t.Errorf("the submodule was fetched: %v", sub)
	}
	g.on(func(w http.ResponseWriter, _ *http.Request) bool { // as GitHub does for a private one
		w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
		w.WriteHeader(http.StatusUnauthorized)
		return true
	})
	if err := g.Get(t.Context(), g.plan(t, "octocat/secret")); code(err) != RefuseRepo || !strings.Contains(err.Error(), "a private repository does not work") || g.left(t) != "hello-world" {
		t.Errorf("a private one = %v; the project folder holds %s", err, g.left(t))
	}
	if b, err := os.ReadFile(trap); err == nil {
		t.Errorf("a hook or a helper of the person ran: %q", b)
	}
	git(t, p.Folder, "remote", "set-url", "origin", "git@github.com:Octocat/Hello-World.git")
	asked := g.asked.Load()
	if err := g.Get(t.Context(), p); err != nil || g.asked.Load() != asked {
		t.Errorf("the second time = %v, %d requests", err, g.asked.Load()-asked)
	}
}

// Only a real folder with the same repository of github.com is used.
func TestFolderThatIsThere(t *testing.T) {
	r := NewRepos([]string{t.TempDir()})
	p := r.plan(t, helloWorld)
	clone := func(dir, origin string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "init", "-q")
		if origin != "" {
			git(t, dir, "remote", "add", "origin", origin)
		}
	}
	for origin, want := range map[string]bool{
		"https://github.com/octocat/hello-world": true, "https://github.com/Octocat/Hello-World.git": true, "https://me@github.com/octocat/hello-world.git": true,
		"git@github.com:octocat/hello-world.git": true, "ssh://git@github.com/octocat/hello-world": true,
		"https://github.com/other/hello-world": false, "https://github.com.evil.example/octocat/hello-world": false, "https://evil.example/octocat/hello-world": false,
		"https://evil.example/github.com/octocat/hello-world": false, "/tmp/octocat/hello-world": false, "": false,
	} {
		clone(p.Folder, origin)
		if there, err := r.There(t.Context(), p); there != want || (err == nil) != want {
			t.Errorf("origin %q = %v, %v; want %v", origin, there, err, want)
		}
		_ = os.RemoveAll(p.Folder)
	}
	right, elsewhere := "https://github.com/"+helloWorld, filepath.Join(t.TempDir(), "x")
	clone(elsewhere, right)
	for name, put := range map[string]func() error{
		"a link to a clone": func() error { return os.Symlink(elsewhere, p.Folder) },
		"a dead link":       func() error { return os.Symlink("nowhere", p.Folder) },
		"a file":            func() error { return os.WriteFile(p.Folder, nil, 0o600) },
		"a folder inside another clone": func() error {
			clone(r.root, right)
			return os.Mkdir(p.Folder, 0o755)
		},
		"another push address": func() error {
			clone(p.Folder, right)
			git(t, p.Folder, "remote", "set-url", "--push", "origin", "https://github.com/other/x")
			return nil
		},
	} {
		if err := put(); err != nil {
			t.Fatal(err)
		}
		if err := r.Get(t.Context(), p); code(err) != RefuseRepo || !strings.Contains(err.Error(), "is there already") {
			t.Errorf("%s = %v", name, err)
		}
		_ = os.RemoveAll(p.Folder)
	}
}

// On a disk that ignores case, a folder in other letters is the same folder.
func TestFolderInOtherLetters(t *testing.T) {
	g := newGithub(t)
	p := g.plan(t, helloWorld)
	other := filepath.Join(g.root, "Hello-World")
	write(t, filepath.Join(other, "mine"), "mine", 0o600)
	_, serr := os.Lstat(p.Folder)
	err := g.Get(t.Context(), p)
	if serr != nil { // this disk tells them apart
		if err != nil || g.left(t) != "Hello-World hello-world" {
			t.Errorf("clone = %v, %s", err, g.left(t))
		}
	} else if code(err) != RefuseRepo || g.left(t) != "Hello-World" {
		t.Errorf("clone = %v, %s", err, g.left(t))
	}
	if b, _ := os.ReadFile(filepath.Join(other, "mine")); string(b) != "mine" {
		t.Errorf("the other folder now holds %q", b)
	}
}

// Another address, a time limit, a stopped daemon or something put in the way: nothing is left,
// what was there stays, and git's helpers end too.
func TestCloneThatFails(t *testing.T) {
	// stop calls end once git's helper waits for an answer, however late git starts.
	stop := func(t *testing.T, g *github, ctx context.Context, end func(), want string) {
		ended := make(chan struct{}, 9)
		g.on(func(_ http.ResponseWriter, r *http.Request) bool {
			end()
			<-r.Context().Done() // the helper that asks went away
			ended <- struct{}{}
			return true
		})
		if err := g.Get(ctx, g.plan(t, helloWorld)); code(err) != RefuseRepo || !strings.Contains(err.Error(), want) {
			t.Errorf("clone = %v, want %s", err, want)
		}
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			t.Error("git's helper goes on")
		}
	}
	for name, try := range map[string]func(*testing.T, *github) (left string){
		"redirect": func(t *testing.T, g *github) string {
			g.on(func(w http.ResponseWriter, r *http.Request) bool {
				if strings.HasPrefix(r.URL.Path, "/octocat/moved.git") {
					http.Redirect(w, r, strings.Replace(r.URL.String(), "moved", "hello-world", 1), http.StatusMovedPermanently)
					return true
				}
				return false
			})
			if err := g.Get(t.Context(), g.plan(t, "octocat/moved")); code(err) != RefuseRepo {
				t.Errorf("clone = %v", err)
			}
			return ""
		},
		"not HTTPS": func(t *testing.T, g *github) string {
			dir := t.TempDir()
			git(t, dir, "init", "-q", "--bare", helloWorld+".git")
			g.from = "file://" + dir + "/"
			if err := g.Get(t.Context(), g.plan(t, helloWorld)); code(err) != RefuseRepo {
				t.Errorf("clone = %v", err)
			}
			return ""
		},
		"time limit": func(t *testing.T, g *github) string {
			g.on(func(_ http.ResponseWriter, r *http.Request) bool {
				<-r.Context().Done()
				return true
			})
			g.limit = 50 * time.Millisecond // git may not even have asked by then
			if err := g.Get(t.Context(), g.plan(t, helloWorld)); code(err) != RefuseRepo || !strings.Contains(err.Error(), "took longer") {
				t.Errorf("clone = %v", err)
			}
			return ""
		},
		"daemon stops": func(t *testing.T, g *github) string {
			ctx, cancel := context.WithCancel(t.Context())
			stop(t, g, ctx, cancel, "could not be read")
			return ""
		},
		"disk fills up": func(t *testing.T, g *github) string {
			var full atomic.Bool
			g.free = func(string) uint64 {
				if full.Load() {
					return diskFloor - 1
				}
				return diskFloor
			}
			stop(t, g, t.Context(), func() { full.Store(true) }, "GB is free")
			return ""
		},
		"disk is full": func(t *testing.T, g *github) string {
			g.free = func(string) uint64 { return diskFloor - 1 }
			if err := g.Get(t.Context(), g.plan(t, helloWorld)); code(err) != RefuseRepo || !strings.Contains(err.Error(), "GB is free") || g.asked.Load() != 0 {
				t.Errorf("clone = %v, %d requests", err, g.asked.Load())
			}
			return ""
		},
		"no connection": func(t *testing.T, g *github) string {
			g.srv.Close()
			if err := g.Get(t.Context(), g.plan(t, helloWorld)); code(err) != RefuseRepo || !strings.Contains(err.Error(), "cannot reach") {
				t.Errorf("clone = %v", err)
			}
			return ""
		},
		"not there": func(t *testing.T, g *github) string {
			if err := g.Get(t.Context(), g.plan(t, "octocat/gone")); code(err) != RefuseRepo || !strings.Contains(err.Error(), "could not be read") {
				t.Errorf("clone = %v", err)
			}
			return ""
		},
		"a link in the way": func(t *testing.T, g *github) string {
			p, away := g.plan(t, helloWorld), t.TempDir()
			g.on(func(http.ResponseWriter, *http.Request) bool {
				_ = os.Symlink(away, p.Folder)
				return false
			})
			if err := g.Get(t.Context(), p); code(err) != RefuseRepo || !strings.Contains(err.Error(), "is there already") {
				t.Errorf("clone = %v", err)
			}
			if in, _ := os.ReadDir(away); len(in) != 0 {
				t.Errorf("written through the link: %v", in)
			}
			return "hello-world"
		},
		"a folder in the way": func(t *testing.T, g *github) string {
			p := g.plan(t, helloWorld)
			g.on(func(http.ResponseWriter, *http.Request) bool {
				_ = os.MkdirAll(filepath.Join(p.Folder, "mine"), 0o755)
				return false
			})
			if err := g.Get(t.Context(), p); code(err) != RefuseRepo {
				t.Errorf("clone = %v", err)
			}
			if _, err := os.Stat(filepath.Join(p.Folder, "mine")); err != nil {
				t.Error(err)
			}
			return "hello-world"
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newGithub(t)
			if want := try(t, g); g.left(t) != want {
				t.Errorf("the project folder holds %q, want %q", g.left(t), want)
			}
		})
	}
}

// Without a git that runs nobody can say whose clone a folder is, or fetch one. macOS has one that only fails.
func TestCloneWithoutGit(t *testing.T) {
	g := newGithub(t)
	fails, hangs := t.TempDir(), t.TempDir()
	write(t, filepath.Join(fails, "git"), "#!/bin/sh\nexit 1\n", 0o755)
	write(t, filepath.Join(hangs, "git"), "#!/bin/sh\nexec /bin/sleep 600\n", 0o755)
	for _, path := range []string{t.TempDir(), fails, hangs} {
		t.Setenv("PATH", path)
		if path == hangs {
			g.look = 50 * time.Millisecond
		}
		if err := g.Get(t.Context(), g.plan(t, helloWorld)); code(err) != RefuseRepo || !strings.Contains(err.Error(), "git does not work") {
			t.Errorf("clone = %v", err)
		}
	}
}

// Two plans for one repository: the second is told to wait, and then uses the first one's clone.
func TestOneCloneAtATime(t *testing.T) {
	g := newGithub(t)
	p := g.plan(t, helloWorld)
	asked, goOn, first := make(chan struct{}, 99), make(chan struct{}), make(chan error, 1)
	g.on(func(http.ResponseWriter, *http.Request) bool {
		asked <- struct{}{}
		<-goOn
		return false
	})
	go func() { first <- g.Get(context.Background(), p) }()
	<-asked
	err := g.Get(t.Context(), p)
	close(goOn)
	if code(err) != RefuseRepo || !strings.Contains(err.Error(), "another plan") {
		t.Errorf("the second at the same time = %v", err)
	}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	git(t, p.Folder, "remote", "set-url", "origin", "https://github.com/"+helloWorld)
	n := g.asked.Load()
	if err := g.Get(t.Context(), p); err != nil || g.asked.Load() != n || g.left(t) != "hello-world" {
		t.Errorf("the second = %v, %d requests, %s", err, g.asked.Load()-n, g.left(t))
	}
}

// The folder on the card is the one that is used, and it must be possible to use it.
func TestProjectFolderChanged(t *testing.T) {
	r := NewRepos([]string{filepath.Join(t.TempDir(), "code")})
	p := r.plan(t, helloWorld)
	if err := r.Get(t.Context(), p); code(err) != RefuseRepo || !strings.Contains(err.Error(), "There is no folder") {
		t.Errorf("no project folder = %v", err)
	}
	if err := NewRepos([]string{t.TempDir()}).Get(t.Context(), p); code(err) != RefuseRepo || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("another project folder = %v", err)
	}
}

// What a daemon that died left goes; a clone that runs, a link and the person's folders stay.
func TestSweepOfClones(t *testing.T) {
	r, away := NewRepos([]string{t.TempDir()}), t.TempDir()
	write(t, filepath.Join(away, "mine"), "", 0o600)
	for _, name := range []string{clonePrefix + "old", clonePrefix + "new", "sheepdog-clone-mine"} {
		path := filepath.Join(r.root, name)
		write(t, filepath.Join(path, "repository/x"), "", 0o600)
		if old := time.Now().Add(-3 * cloneLimit); !strings.HasSuffix(name, "new") {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Symlink(away, filepath.Join(r.root, clonePrefix+"link")); err != nil {
		t.Fatal(err)
	}
	r.Sweep()
	if got := r.left(t); got != ".sheepdog-clone-link .sheepdog-clone-new sheepdog-clone-mine" {
		t.Errorf("left %s", got)
	}
	if _, err := os.Stat(filepath.Join(away, "mine")); err != nil {
		t.Error(err)
	}
}

// Start takes the repository that was shown, from an app that shows it.
func TestStartShowsTheRepository(t *testing.T) {
	s := open(t, t.TempDir())
	propose := func(repo, folder string) Plan {
		d := draft("one")
		d.Repo, d.Folder = repo, folder
		p, err := s.Propose(d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := propose("a/x", "/code/x")
	other, moved, place := propose("b/x", "/code/x"), propose("a/x", "/work/x"), propose("", "/code/x")
	for _, q := range []Plan{other, moved, place} {
		if q.ID == p.ID || q.Fingerprint() == p.Fingerprint() {
			t.Errorf("%q in %s is the same card as %s in %s", q.Repo, q.Folder, p.Repo, p.Folder)
		}
	}
	if again := propose("a/x", "/code/x"); again.ID != p.ID {
		t.Error("the same plan got a second card")
	}
	for _, c := range [][3]string{{p.Fingerprint(), "", RefuseRepoShown}, {p.Fingerprint(), "b/x", RefuseRepoShown}, {other.Fingerprint(), "a/x", "plan_changed"}, {p.Fingerprint(), "a/x", "<nil>"}} {
		_, err := s.Start(p.ID, Choice{Fingerprint: c[0], Repo: c[1], As: AsFactory}, func(Plan) (Result, error) { return Result{Project: "x"}, nil })
		if code(err) != c[2] {
			t.Errorf("start of %q = %v, want %s", c[1], err, c[2])
		}
	}
}

// A clone takes minutes. When the assistant is disconnected meanwhile and the start then fails,
// its plan does not wait again; another assistant's does.
func TestDisconnectedWhileStarting(t *testing.T) {
	for connection, want := range map[string]State{"c1": Declined, "c2": Waiting} {
		s := open(t, t.TempDir())
		p, _ := s.Propose(draft("one"))
		got, err := s.Start(p.ID, Choice{Fingerprint: p.Fingerprint(), As: AsFactory}, func(Plan) (Result, error) {
			if _, err := s.Decline(p.ID); code(err) != "already_closed" {
				t.Errorf("decline during the start = %v", err)
			}
			if ids, err := s.DeclineFrom(connection); len(ids) != 0 || err != nil {
				t.Errorf("declined %v, %v", ids, err)
			}
			return Result{}, fmt.Errorf("no")
		})
		if now, _ := s.Get(p.ID); err == nil || got.State != want || now.State != want {
			t.Errorf("%s ended: %s, kept %s, %v; want %s", connection, got.State, now.State, err, want)
		}
	}
}
