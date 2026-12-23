package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/bench/voiceclient"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/eval"
)

func TestDemoRefuses(t *testing.T) {
	for _, k := range []string{"GEMINI_API_KEY", "GEMINI_API_KEY_1", "OPENAI_API_KEY", "SHEEPDOG_GEMINI_BACKEND"} {
		t.Setenv(k, "")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	env := filepath.Join(dir, "none.env")
	var out, errb strings.Builder
	if code := run(context.Background(), []string{"demo", "--port", "7777"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "7777 is the daemon's own port") {
		t.Errorf("7777: exit %d, %q", code, errb.String())
	}
	errb.Reset()
	if code := run(context.Background(), []string{"demo", "--config", cfg, "--env-file", env}, &out, &errb); code == 0 {
		t.Errorf("a missing --env-file was accepted")
	}
}

func TestHasVoiceKey(t *testing.T) {
	c := config.Default()
	c.Gemini.APIKey = ""
	if hasVoiceKey(c) {
		t.Error("no key counts as one")
	}
	c.Gemini.APIKey = "k"
	if !hasVoiceKey(c) {
		t.Error("a Gemini key does not count")
	}
	c.Gemini.APIKey = ""
	c.Gemini.Backend = "vertex"
	if !hasVoiceKey(c) {
		t.Error("Vertex does not count")
	}
	c = config.Default()
	c.Voice.OpenAI.APIKey = "k"
	if hasVoiceKey(c) {
		t.Error("an OpenAI key counts while the voice is Gemini")
	}
	c.Voice.Provider = "openai"
	if !hasVoiceKey(c) {
		t.Error("an OpenAI voice key does not count")
	}
	c.Voice.Enabled = false
	if hasVoiceKey(c) {
		t.Error("the demo talks although the person chose no voice")
	}
}

// startTestDemo runs `sheepdog demo` in an empty home with a quick story,
// without a key but for env, until it said how to end it.
func startTestDemo(t *testing.T, env map[string]string, args ...string) (base, home string, out *syncBuffer, stop func() int) {
	t.Helper()
	for _, k := range []string{"GEMINI_API_KEY", "GEMINI_API_KEY_1", "OPENAI_API_KEY", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_VOICE_ENABLED", "SHEEPDOG_VOICE_PROVIDER", "SHEEPDOG_BRAIN_PROVIDER"} {
		t.Setenv(k, "") // restored at the end
		_ = os.Unsetenv(k)
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	t.Chdir(home)
	old := demoScenario
	demoScenario = func(dir string) (eval.SimScenario, string, error) {
		sc, screens, err := old(dir)
		for i := range sc.Events {
			sc.Events[i].AtMS = min(sc.Events[i].AtMS, demoPace)
		}
		return sc, screens, err
	}
	t.Cleanup(func() { demoScenario = old })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	out = &syncBuffer{}
	errb := &syncBuffer{}
	port := strconv.Itoa(freePort(t))
	exit := make(chan int, 1)
	go func() { exit <- run(ctx, append([]string{"demo", "--no-open", "--port", port}, args...), out, errb) }()
	waitFor(t, func() bool { return strings.Contains(out.String(), "Ctrl-C ends the demo.") || len(exit) > 0 })
	if len(exit) > 0 {
		t.Fatalf("exit %d: %s", <-exit, errb.String())
	}
	return "http://127.0.0.1:" + port, home, out, func() int { cancel(); return <-exit }
}

// TestDemoWithAKey: with a voice key the agents begin when a voice client
// connects, and the page alone starts nothing.
func TestDemoWithAKey(t *testing.T) {
	gemini := httptest.NewServer(http.NotFoundHandler()) // no call leaves this computer
	defer gemini.Close()
	base, _, out, stop := startTestDemo(t, map[string]string{"GEMINI_API_KEY": "made-up", "GOOGLE_GEMINI_BASE_URL": gemini.URL})
	if !strings.Contains(out.String(), "press Talk") {
		t.Errorf("the terminal does not say to press Talk: %s", out.String())
	}
	resp, err := http.Get(base + "/voice")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	asked := func() bool {
		resp, err := http.Get(base + "/api/state")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var st struct {
			Demo      bool
			Questions []struct{ Agent string }
		}
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
			t.Fatal(err)
		}
		if st.Demo {
			t.Fatal("the state says demo, and the page would hide Talk")
		}
		return len(st.Questions) == 1
	}
	// sleep-ok: a window that only asserts nothing happens; the story takes a few ms once started.
	time.Sleep(200 * time.Millisecond)
	if asked() {
		t.Error("a question came before a voice client connected")
	}
	if strings.Contains(out.String(), "workers are moving") {
		t.Errorf("the agents began before a voice client connected: %s", out.String())
	}
	c, err := voiceclient.Dial(context.Background(), voiceclient.Options{BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	waitFor(t, asked)
	waitFor(t, func() bool { return strings.Contains(out.String(), "Connected: the workers are moving.") })
	if code := stop(); code != 0 {
		t.Errorf("exit %d", code)
	}
}

// TestDemoStartNowWithoutAKey: the agents work at once, and the terminal
// does not say that they wait for the page.
func TestDemoStartNowWithoutAKey(t *testing.T) {
	_, _, out, stop := startTestDemo(t, nil, "--start-now")
	if s := out.String(); strings.Contains(s, "when it opens") || !strings.Contains(s, "agents are working.") {
		t.Errorf("the terminal says: %s", s)
	}
	if code := stop(); code != 0 {
		t.Errorf("exit %d", code)
	}
}

// TestDemoWithoutAKey: a newcomer without any key opens the page, sees a
// question, answers it with one tap and ends the demo with exit 0. The
// agents wait for the page, a reload starts nothing again, and nothing is
// left behind on the disk.
func TestDemoWithoutAKey(t *testing.T) {
	base, home, out, stop := startTestDemo(t, nil)
	type agent struct {
		Alias, State string
		LastBlock    *struct{ Answer string } `json:"last_block"`
	}
	type demoState struct {
		Demo      bool
		Invite    bool `json:"mcp_invite"`
		Voice     struct{ Mode string }
		Brain     any
		Questions []struct {
			ID, Agent string
			Options   []struct {
				Index int
				Label string
			}
		}
		Agents []agent
	}
	state := func() (st demoState) {
		resp, err := http.Get(base + "/api/state")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	open := func() {
		resp, err := http.Get(base + "/voice")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /voice = %d", resp.StatusCode)
		}
	}
	st := state()
	if !st.Demo || st.Voice.Mode != "off" || st.Brain != nil {
		t.Errorf("demo %v, voice %q, orchestrator %v; want the demo with both off", st.Demo, st.Voice.Mode, st.Brain)
	}
	if st.Invite {
		t.Error("the demo invites to connect an assistant to it")
	}
	for _, a := range st.Agents {
		if a.State != "working" {
			t.Errorf("%s is %s before the page was opened", a.Alias, a.State)
		}
	}
	if strings.Contains(out.String(), "The page is open") {
		t.Error("the agents began before the page was opened")
	}

	open()
	waitFor(t, func() bool { st = state(); return len(st.Questions) == 1 })
	q := st.Questions[0]
	for _, want := range []string{q.Agent + " asks", q.Options[0].Label} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the terminal does not name %q: %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "press Talk") {
		t.Error("the terminal says to press Talk, and there is no voice")
	}
	open() // a reload
	body := fmt.Sprintf(`{"id":%q,"option":%d}`, q.ID, q.Options[0].Index)
	resp, err := http.Post(base+"/api/pending/answer", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("answer = %d", resp.StatusCode)
	}
	waitFor(t, func() bool {
		st = state()
		return len(st.Questions) == 0 && slices.ContainsFunc(st.Agents, func(a agent) bool {
			return a.Alias == q.Agent && a.State == "working" && a.LastBlock != nil && a.LastBlock.Answer == q.Options[0].Label
		})
	})
	if n := strings.Count(out.String(), "The page is open"); n != 1 {
		t.Errorf("the agents began %d times", n)
	}

	if code := stop(); code != 0 {
		t.Errorf("exit %d", code)
	}
	if left, _ := os.ReadDir(home); len(left) > 0 {
		t.Errorf("the demo left %v", left)
	}
}

func TestPickDemoPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, pStr, _ := net.SplitHostPort(ln.Addr().String())
	busy, _ := strconv.Atoi(pStr)

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, pStr2, _ := net.SplitHostPort(ln2.Addr().String())
	free, _ := strconv.Atoi(pStr2)
	_ = ln2.Close()

	// Without an explicit --port, pickDemoPort skips the busy port and picks the next free one.
	got, err := pickDemoPort(0, []int{busy, free})
	if err != nil || got != free {
		t.Errorf("pickDemoPort(0, [%d, %d]) = %d, %v; want %d, nil", busy, free, got, err, free)
	}
	// With an explicit --port that is busy, pickDemoPort refuses.
	if _, err := pickDemoPort(busy, []int{busy, free}); err == nil || !strings.Contains(err.Error(), "is in use") {
		t.Errorf("pickDemoPort(%d) = %v, want in-use error", busy, err)
	}
}
