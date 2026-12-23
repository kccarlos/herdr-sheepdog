package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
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
}

// TestDemoWithoutAKey: a newcomer without any key opens the page, sees a
// question, answers it with one tap and ends the demo with exit 0. The
// agents wait for the page, a reload starts nothing again, and nothing is
// left behind on the disk.
func TestDemoWithoutAKey(t *testing.T) {
	for _, k := range []string{"GEMINI_API_KEY", "GEMINI_API_KEY_1", "OPENAI_API_KEY", "SHEEPDOG_GEMINI_BACKEND"} {
		t.Setenv(k, "") // restored at the end
		_ = os.Unsetenv(k)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	t.Chdir(home)
	oldPace := demoPace
	demoPace = 1000
	t.Cleanup(func() { demoPace = oldPace })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, errb := &syncBuffer{}, &syncBuffer{}
	port := freePort(t)
	exit := make(chan int, 1)
	go func() { exit <- run(ctx, []string{"demo", "--no-open", "--port", strconv.Itoa(port)}, out, errb) }()
	waitFor(t, func() bool { return strings.Contains(out.String(), "Ctrl-C ends the demo.") || len(exit) > 0 })
	if len(exit) > 0 {
		t.Fatalf("exit %d without a key: %s", <-exit, errb.String())
	}

	base := "http://127.0.0.1:" + strconv.Itoa(port)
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

	cancel()
	if code := <-exit; code != 0 {
		t.Errorf("exit %d: %s", code, errb.String())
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
