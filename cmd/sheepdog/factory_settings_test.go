package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func settingsStub(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, body map[string]any)) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		handle(w, r, body)
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	t.Setenv("SHEEPDOG_WEB_PORT", port)
}

// TestFactorySettingsListsEverySetting (PR 6): one line per setting with its
// name (what propose needs), value, default and the plain explanation.
func TestFactorySettingsListsEverySetting(t *testing.T) {
	var path string
	settingsStub(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"protocol":1,"rows":[
			{"name":"max_running","label":"Tasks at once","help":"How many tasks work in parallel.","value":"1","default":"3","min":1,"max":20},
			{"name":"review_rounds","label":"Reviews before a merge","help":"How many reviews a change passes.","value":"2","default":"2","min":1,"max":5},
			{"name":"design_gate","help":"H.","value":"","default":"","allowed":["","owner","review"]},
			{"name":"models.retro","help":"H.","value":"a/b/low","default":""}]}`))
	})
	var out, errBuf bytes.Buffer
	if code := run(context.Background(), []string{"factory", "settings", "proj-demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("settings code=%d stderr=%s", code, errBuf.String())
	}
	if path != "/api/factory/projects/proj-demo/settings" {
		t.Errorf("asked %s, want the project's settings route", path)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("output has %d lines, want one per setting:\n%s", len(lines), out.String())
	}
	for i, want := range [][]string{{"max_running", "1", "3", "allowed 1–20", "How many tasks work in parallel."}, {"review_rounds: 2 (default, allowed 1–5). How many reviews a change passes."},
		{"design_gate: not set (default, allowed owner, review). H."}, {"models.retro: a/b/low (default not set). H."}} {
		for _, w := range want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("line %d %q misses %q", i, lines[i], w)
			}
		}
	}
}

// TestFactorySettingsProposeSendsOnlyAProposal (PR 6): the command sends the
// coordinator's token and the setting, says the owner must still say yes, and
// shows a refusal's reason; without --why it does not send.
func TestFactorySettingsProposeSendsOnlyAProposal(t *testing.T) {
	var calls []map[string]any
	var paths []string
	settingsStub(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		calls, paths = append(calls, body), append(paths, r.URL.Path)
		if args, _ := body["args"].(map[string]any); args["value"] == "99" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"out_of_range: Tasks at once 99: allowed 1–8"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	t.Setenv("SHEEPDOG_RUN_TOKEN", "tok-coord")
	var out, errBuf bytes.Buffer
	if code := run(context.Background(), []string{"factory", "settings", "propose", "max_running", "3", "--why", "small repo"}, &out, &errBuf); code != 0 {
		t.Fatalf("propose code=%d stderr=%s", code, errBuf.String())
	}
	args, _ := calls[0]["args"].(map[string]any)
	if paths[0] != "/api/factory/setting" || calls[0]["token"] != "tok-coord" ||
		args["name"] != "max_running" || args["value"] != "3" || args["why"] != "small repo" {
		t.Fatalf("sent %s %+v", paths[0], calls[0])
	}
	if o := strings.ToLower(out.String()); !strings.Contains(o, "max_running") || !strings.Contains(o, "owner") || strings.Contains(o, "saved") {
		t.Errorf("output %q must name the setting and say the owner decides, not that it was saved", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run(context.Background(), []string{"factory", "settings", "propose", "max_running", "99", "--why", "x"}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "allowed 1–8") {
		t.Errorf("refused propose: code=%d stderr=%q, want 1 and the reason", code, errBuf.String())
	}
	errBuf.Reset()
	n := len(calls)
	if code := run(context.Background(), []string{"factory", "settings", "propose", "max_running", "3"}, &out, &errBuf); code != 2 || len(calls) != n || !strings.HasPrefix(errBuf.String(), "sheepdog factory settings propose: --why") {
		t.Errorf("propose without --why: code=%d, sent=%d stderr=%q, want 2, nothing sent and that --why is missing", code, len(calls)-n, errBuf.String())
	}
}

// TestFactorySettingsFindsTheFoldersProject (PR 6): with no project named, both
// commands use the project of the folder they run in, as a coordinator's
// terminal does, and show or send nothing where there is none.
func TestFactorySettingsFindsTheFoldersProject(t *testing.T) {
	setFactoryGitSocket(t)
	var paths []string
	var last map[string]any
	settingsStub(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		paths, last = append(paths, r.URL.Path), body
		_, _ = w.Write([]byte(`{"protocol":1,"rows":[{"name":"max_running","help":"H.","value":"1","default":"3"}]}`))
	})
	t.Setenv("SHEEPDOG_RUN_TOKEN", "")
	do := func(args ...string) (int, string) {
		var out, errBuf bytes.Buffer
		code := run(context.Background(), append([]string{"factory", "settings"}, args...), &out, &errBuf)
		return code, errBuf.String()
	}
	repo := t.TempDir()
	t.Chdir(repo)
	if b, err := exec.Command("git", "init", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, b)
	}
	for _, args := range [][]string{{}, {"propose", "max_running", "2", "--why", "x"}} {
		if code, errOut := do(args...); code != 1 || !strings.Contains(errOut, "no factory project") || len(paths) != 0 {
			t.Fatalf("settings %v outside a project: code=%d stderr=%q calls=%v, want 1, the reason and no call", args, code, errOut, paths)
		}
	}
	if b, err := exec.Command("git", "-C", repo, "config", "--local", "sheepdog.projectId", "proj-here").CombinedOutput(); err != nil {
		t.Fatalf("git config: %v: %s", err, b)
	}
	for _, args := range [][]string{{}, {"."}, {repo}} {
		paths = nil
		if code, errOut := do(args...); code != 0 || len(paths) != 1 || paths[0] != "/api/factory/projects/proj-here/settings" {
			t.Errorf("settings %v: code=%d stderr=%q asked %v, want proj-here's settings", args, code, errOut, paths)
		}
	}
	if code, errOut := do("propose", "max_running", "2", "--why", "x"); code != 0 || last["project"] != "proj-here" || last["token"] != "" {
		t.Errorf("owner propose: code=%d stderr=%q sent %v, want project proj-here and no token", code, errOut, last)
	}
}

// TestFactorySettingsErrorsInPlainWords (review 6-b): herdr-core down and an
// unknown project say so, not a socket path or a bare 404.
func TestFactorySettingsErrorsInPlainWords(t *testing.T) {
	settingsStub(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"project not found"}`))
	})
	t.Setenv("HC_SOCKET", filepath.Join(t.TempDir(), "none.sock"))
	t.Setenv("SHEEPDOG_RUN_TOKEN", "")
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args []string
		want string
	}{{nil, "herdr-core"}, {[]string{"propose", "max_running", "2", "--why", "x"}, "herdr-core"}, {[]string{"proj-none"}, "project not found"}} {
		var out, errBuf bytes.Buffer
		code := run(context.Background(), append([]string{"factory", "settings"}, tc.args...), &out, &errBuf)
		if s := errBuf.String(); code != 1 || !strings.Contains(s, tc.want) || strings.Contains(s, "none.sock") || strings.Contains(s, "404") {
			t.Errorf("settings %v: code=%d stderr=%q, want 1 and %q in plain words", tc.args, code, s, tc.want)
		}
	}
}
