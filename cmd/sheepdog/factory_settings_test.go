package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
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
			{"name":"max_running","label":"Tasks at once","help":"How many tasks work in parallel.","value":"1","default":"3"},
			{"name":"review_rounds","label":"Reviews before a merge","help":"How many reviews a change passes.","value":"2","default":"2"}]}`))
	})
	var out, errBuf bytes.Buffer
	if code := run(context.Background(), []string{"factory", "settings", "proj-demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("settings code=%d stderr=%s", code, errBuf.String())
	}
	if path != "/api/factory/projects/proj-demo/settings" {
		t.Errorf("asked %s, want the project's settings route", path)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("output has %d lines, want one per setting:\n%s", len(lines), out.String())
	}
	for i, want := range [][]string{{"max_running", "1", "3", "How many tasks work in parallel."}, {"review_rounds", "2", "How many reviews a change passes."}} {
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
	if paths[0] != "/api/factory/report" || calls[0]["verb"] != "setting" || calls[0]["token"] != "tok-coord" ||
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
	n := len(calls)
	if code := run(context.Background(), []string{"factory", "settings", "propose", "max_running", "3"}, &out, &errBuf); code != 2 || len(calls) != n {
		t.Errorf("propose without --why: code=%d, sent=%d, want 2 and nothing sent", code, len(calls)-n)
	}
}
