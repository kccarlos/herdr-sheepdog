package web

import (
	"crypto/tls"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	static "github.com/kccarlos/herdr-sheepdog/web"
)

func newFactoryPageServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	elog, err := eventlog.Open(dir, eventlog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = elog.Close() })
	st, err := state.Open(filepath.Join(dir, "state.json"), state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv, err := New(Deps{Log: elog, Store: st, DataDir: dir, Factory: &stubFactory{}})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

// The factory page's files open from anywhere, like /voice's; its data needs a
// paired device, and what an agent's terminal may do stays on this computer.
func TestFactoryRoutesFromTheNetwork(t *testing.T) {
	srv := newFactoryPageServer(t)
	remote := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.RemoteAddr, r.Host = "192.168.1.50:5000", "192.168.1.20:7777"
		r.TLS = &tls.ConnectionState{}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, r)
		return w
	}
	want := map[string]int{
		"GET /factory": 200, "GET /factory/": 200, "GET /factory/app.js": 200, "GET /factory/style.css": 200,
		"GET /factory/testdata/": 404, "GET /factory/testdata/plan-20.state.json": 404, "GET /factory/asks.test.mjs": 404,
		"GET /projects": 200, "GET /projects/app.js": 200, "GET /projects/style.css": 200, "GET /projects/view.test.mjs": 404,
		"GET /voice/testdata": 404, "GET /static/": 404, "GET /static": 404, "GET /static/fonts/": 404, "GET /static/tokens.css": 200,
		"GET /api/factory/status": 403, "POST /api/factory/start": 403, "POST /api/factory/stop": 403,
		"POST /api/factory/setting": 403, "POST /api/factory/report": 403,
	}
	table, err := srv.routeTable()
	if err != nil {
		t.Fatal(err)
	}
	for _, rt := range table {
		if m, p := samplePath(rt.pattern); strings.HasPrefix(p, "/api/factory/") && want[m+" "+p] == 0 {
			want[m+" "+p] = 401
		}
	}
	for route, code := range want {
		method, path, _ := strings.Cut(route, " ")
		w := remote(method, path)
		if w.Code != code || code == 403 && !strings.Contains(w.Body.String(), "loopback_only") {
			t.Errorf("%s from the network = %d %.200s, want %d", route, w.Code, w.Body, code)
		}
	}
	if w := remote("GET", "/factory"); !strings.Contains(w.Body.String(), `src="/factory/app.js"`) {
		t.Errorf("GET /factory does not load app.js: %.200s", w.Body)
	}
}

// The page's words and shape that a reader can check without a browser: one h1
// per page, the round chip counts finished rounds (why_waiting names the running
// one), an empty task log says it only looked at the last 100 lines, and a hash
// that does not decode cannot throw out of poll.
func TestFactoryPageWording(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(static.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	html, js := read("factory/index.html"), read("factory/app.js")
	if strings.Contains(html, "<h1") {
		t.Error("index.html has an h1; the page's one h1 is the board title or the task title")
	}
	body := func(fn string) string {
		_, rest, ok := strings.Cut(js, "function "+fn+"(")
		if !ok {
			t.Fatalf("app.js has no function %s", fn)
		}
		end, _, _ := strings.Cut(rest, "\n}\n")
		return end
	}
	for _, fn := range []string{"boardHTML", "taskHTML"} {
		if n := strings.Count(body(fn), "<h1"); n != 1 {
			t.Errorf("%s renders %d h1, want 1", fn, n)
		}
	}
	if !strings.Contains(js, "round${t.rounds > 1 ? 's' : ''} done") || strings.Contains(js, "`round ${t.rounds}`") {
		t.Error("the rounds chip must say how many rounds are done, not 'round n' next to 'In review round n+1'")
	}
	if !strings.Contains(js, "Nothing logged for this task yet.") {
		t.Error("an empty task log must use slice14-wording's tk.log.empty sentence")
	}
	for _, line := range strings.Split(js, "\n") {
		if strings.Contains(line, "decodeURIComponent") && !strings.Contains(line, "try {") {
			t.Errorf("decodeURIComponent outside a try: %s", strings.TrimSpace(line))
		}
	}
}

// Every API URL the page fetches resolves to a GET factory view route, and the
// page uses all three W0 views (and no POST route: the page writes nothing).
func TestFactoryPageFetchesW0Routes(t *testing.T) {
	src, err := fs.ReadFile(static.FS, "factory/app.js")
	if err != nil {
		t.Fatal(err)
	}
	table, err := newFactoryPageServer(t).routeTable()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, rt := range table {
		mux.HandleFunc(rt.pattern, func(http.ResponseWriter, *http.Request) {})
	}
	urls := regexp.MustCompile("[`'\"](/api/[^`'\"]*)").FindAllStringSubmatch(string(src), -1)
	used := map[string]bool{}
	for _, m := range urls {
		url := regexp.MustCompile(`\$\{[^}]*\}`).ReplaceAllString(m[1], "p1")
		_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, url, nil))
		if !strings.HasPrefix(pattern, "GET /api/factory/") {
			t.Errorf("app.js fetches %s, which matches %q, not a factory view route", m[1], pattern)
		}
		used[pattern] = true
	}
	for _, want := range []string{"GET /api/factory/projects", "GET /api/factory/projects/{id}/graph", "GET /api/factory/projects/{id}/log", "GET /api/factory/projects/{id}/settings"} {
		if !used[want] {
			t.Errorf("app.js never fetches %s", want)
		}
	}
	if strings.Contains(string(src), "POST") || strings.Contains(string(src), "method:") {
		t.Error("app.js sends a write; the factory page is read-only")
	}
}

// The page offers a spoken answer only from this field.
func TestFactoryAsksSayWhetherTheVoiceAnswers(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	for _, tc := range []struct {
		mode        string
		setup, want bool
	}{{"gemini", false, true}, {"gemini", true, false}, {"off", false, false}} {
		f.srv.deps.VoiceMode, f.srv.deps.SetupNeeded = tc.mode, func() bool { return tc.setup }
		w := f.doLoopback(http.MethodGet, "/api/factory/asks", nil, "")
		if want := fmt.Sprintf(`"voice": %v`, tc.want); !strings.Contains(w.Body.String(), want) {
			t.Errorf("voice %s, setup needed %v: %s, want %s", tc.mode, tc.setup, w.Body, want)
		}
	}
}
