package web

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeGH puts a gh first on PATH that prints what answer wrote and notes each
// call: its arguments, its folder and whether it may ask for input.
func fakeGH(t *testing.T) (answer func(out string), calls func() []string) {
	t.Helper()
	dir := t.TempDir()
	writeT(t, filepath.Join(dir, "gh"), `#!/bin/sh
echo "$* in $PWD prompt=$GH_PROMPT_DISABLED" >> '`+dir+`/calls'
case "$*" in *statusCheckRollup*) if [ -e '`+dir+`/denied' ]; then cat '`+dir+`/denied' >&2; exit 1; fi;; esac
cat '`+dir+`/out'
`)
	if err := os.Chmod(filepath.Join(dir, "gh"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	answer = func(out string) {
		name := "out"
		if strings.HasPrefix(out, "GraphQL:") {
			name = "denied"
		}
		writeT(t, filepath.Join(dir, name), out)
	}
	return answer, func() []string {
		raw, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")[:strings.Count(string(raw), "\n")]
	}
}

// githubRepo is codeRepo with its origin on github.com and a commit on work.
func githubRepo(t *testing.T) (dir, head string) {
	t.Helper()
	dir = codeRepo(t)
	gitT(t, dir, "config", "remote.origin.url", "git@github.com:acme/demo.git")
	commitT(t, dir, "b.txt", "b\n")
	return dir, headOf(t, dir)
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	out, _, err := gitRunner{bin: "git", dir: dir}.run(context.Background(), 64, false, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func prJSON(head, more string) string {
	return fmt.Sprintf(`{"number":12,"url":"https://github.com/acme/demo/pull/12","state":"OPEN","headRefName":"work","headRefOid":%q%s}`, head, more)
}

func checksJSON(checks ...string) string {
	return `,"statusCheckRollup":[` + strings.Join(checks, ",") + `]`
}

// What gh answers is untrusted and may be about another commit or another
// pull request: a wrong line is worse than none.
func TestReadPR(t *testing.T) {
	const (
		green   = `{"__typename":"CheckRun","name":"a","status":"COMPLETED","conclusion":"SUCCESS"}`
		skipped = `{"__typename":"CheckRun","name":"s","status":"COMPLETED","conclusion":"SKIPPED"}`
		red     = `{"__typename":"CheckRun","name":"b","status":"COMPLETED","conclusion":"FAILURE"}`
		late    = `{"__typename":"CheckRun","name":"c","status":"COMPLETED","conclusion":"TIMED_OUT"}`
		stopped = `{"__typename":"CheckRun","name":"d","status":"COMPLETED","conclusion":"CANCELLED"}`
		runs    = `{"__typename":"CheckRun","name":"e","status":"IN_PROGRESS"}`
		rerun   = `{"__typename":"CheckRun","name":"b","status":"QUEUED"}`
	)
	swap := func(s, old, new string) string { return strings.Replace(s, old, new, 1) }
	for name, c := range map[string]struct{ out, want string }{
		"running":                {prJSON("h", checksJSON(green, runs)), "checks running"},
		"failed while one runs":  {prJSON("h", checksJSON(red, late, runs)), "2 checks failed"},
		"a failed one runs anew": {prJSON("h", checksJSON(red, rerun)), "checks running"},
		"passed":                 {prJSON("h", checksJSON(green, skipped)), "checks passed"},
		"cancelled":              {prJSON("h", checksJSON(green, stopped)), "1 check cancelled"},
		"nothing ran":            {prJSON("h", checksJSON(skipped)), "open"},
		"checks of other commit": {prJSON("old", checksJSON(green)), "open"},
		"draft":                  {prJSON("h", `,"isDraft":true`+checksJSON(green)), "draft"},
		"merged":                 {swap(prJSON("h", ""), "OPEN", "MERGED"), "merged"},
		"merged, work went on":   {swap(prJSON("old", ""), "OPEN", "MERGED"), ""},
		"closed":                 {swap(prJSON("h", ""), "OPEN", "CLOSED"), ""},
		"a fork's branch":        {prJSON("h", `,"isCrossRepository":true`), ""},
		"another branch":         {swap(prJSON("h", ""), `"work"`, `"other"`), ""},
		"another host":           {swap(prJSON("h", ""), "github.com", "github.com.evil.example"), ""},
		"not https":              {swap(prJSON("h", ""), "https:", "javascript:"), ""},
		"another number":         {swap(prJSON("h", ""), "pull/12", "pull/13"), ""},
		"not JSON":               {"no", ""},
	} {
		want := PullRequest{}
		if c.want != "" {
			want = PullRequest{Line: "PR #12: " + c.want, URL: "https://github.com/acme/demo/pull/12"}
		}
		if got := readPR([]byte(c.out), prAt{branch: "work", head: "h"}); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

// The answer shows beside the line of the agent. GitHub is asked again only
// after a while, what an agent's turn may have changed is not shown until
// then, and an old answer goes.
func TestPullRequestFollowsTheAgent(t *testing.T) {
	answer, calls := fakeGH(t)
	dir, head := githubRepo(t)
	now := time.Now()
	h := newHarness(t, harnessOpts{})
	h.srv.code.clock = func() time.Time { return now }
	trackIn(t, h, "w1:p1", dir)
	h.moveTo("w1:p1", "done")
	want := func(when, line string, asked int) {
		t.Helper()
		var st StateResponse
		h.getJSON("/api/state", &st)
		got := ""
		if pr := st.Agents[0].PullRequest; pr != nil {
			got = pr.Line
		}
		if got != line || len(calls()) != asked {
			t.Fatalf("%s: %q after %d calls; want %q after %d", when, got, len(calls()), line, asked)
		}
	}
	look := func() { // as the worker does
		h.srv.code.ask(dir, false)
		cwd, _ := h.srv.code.next()
		h.srv.lookAt(context.Background(), cwd)
		h.srv.code.next() // none left
	}

	answer(prJSON(head, checksJSON(`{"__typename":"StatusContext","context":"ci","state":"PENDING"}`)))
	look()
	want("the first look", "PR #12: checks running", 1)
	if got := calls()[0]; !strings.HasPrefix(got, "pr view --repo github.com/acme/demo --json ") || !strings.HasSuffix(got, " -- work in "+dir+" prompt=1") {
		t.Errorf("gh was called as %q", got)
	}
	answer(prJSON(head, checksJSON(`{"__typename":"StatusContext","context":"ci","state":"SUCCESS"}`)))
	now = now.Add(prEvery - time.Second)
	look()
	want("opened again at once", "PR #12: checks running", 1)
	h.srv.code.forget(dir) // an agent worked here
	look()
	want("a stop right after", "", 1)
	now = now.Add(time.Second)
	look()
	want("a while later", "PR #12: checks passed", 2)
	now = now.Add(prFresh + time.Second)
	want("an old answer", "", 2)
	again := h.srv.code.seen[dir]
	again.pr.when = now
	if !h.srv.code.keep(dir, again) {
		t.Error("clients are not told that the same answer shows again")
	}
	look()
	want("asked once more", "PR #12: checks passed", 3)
	commitT(t, dir, "c.txt", "c\n")
	look()
	want("a commit by hand since", "", 3)
}

// Without the right to read checks the pull request still shows, without them.
func TestPullRequestChecksDenied(t *testing.T) {
	answer, calls := fakeGH(t)
	dir, head := githubRepo(t)
	answer("GraphQL: Resource not accessible by personal access token (node.statusCheckRollup.nodes.0)")
	answer(prJSON(head, ""))
	if got := askGitHub(context.Background(), prAt{dir, "acme/demo", "work", head}); got.Line != "PR #12: open" || len(calls()) != 2 {
		t.Errorf("%+v after %d calls", got, len(calls()))
	}
}

// Where there can be no pull request GitHub is not asked.
func TestPullRequestNotAskedFor(t *testing.T) {
	dir, head := githubRepo(t)
	at := func() prAt { return gitRunner{bin: "git", dir: dir}.prAt(context.Background()) }
	if got, want := at(), (prAt{dir, "acme/demo", "work", head}); got != want {
		t.Fatalf("on a branch: %+v, want %+v", got, want)
	}
	gitT(t, dir, "config", "remote.origin.url", "https://github.com.evil.example/acme/demo.git")
	if got := at(); got != (prAt{}) {
		t.Errorf("origin elsewhere: %+v", got)
	}
	gitT(t, dir, "config", "remote.origin.url", "https://github.com/acme/demo.git")
	gitT(t, dir, "switch", "-q", "main")
	if got := at(); got != (prAt{}) {
		t.Errorf("on the default branch: %+v", got)
	}
	gitT(t, dir, "switch", "-q", "--detach")
	if got := at(); got != (prAt{}) {
		t.Errorf("on no branch: %+v", got)
	}
}
