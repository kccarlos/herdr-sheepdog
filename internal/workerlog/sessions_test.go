package workerlog

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	sidA = "aaaaaaaa-1111-4111-8111-111111111111"
	sidB = "bbbbbbbb-2222-4222-8222-222222222222"
	sidC = "cccccccc-3333-4333-8333-333333333333"
)

// table is a Reader over a made-up process table, and a function that writes
// the session file of one of its processes, which started at "7".
func table(t *testing.T, rows ...procRow) (*Reader, func(pid int, sid, more string)) {
	t.Helper()
	dir := t.TempDir()
	r := New(Options{
		ClaudeProjects: filepath.Join(dir, "projects"),
		ProcStart:      func(int) string { return "7" },
	})
	for i := range rows {
		rows[i].start = "7"
	}
	r.rows = func(context.Context) []procRow { return rows }
	return r, func(pid int, sid, more string) {
		t.Helper()
		if more == "half" {
			writeJSONFile(t, filepath.Join(dir, "sessions", fmt.Sprintf("%d.json", pid)), `{"sessionId":"`)
			return
		}
		writeJSONFile(t, filepath.Join(dir, "projects", "-work", sid+".jsonl"), "{}\n")
		writeJSONFile(t, filepath.Join(dir, "sessions", fmt.Sprintf("%d.json", pid)), fmt.Sprintf(`{"sessionId":%q,"cwd":"/work","procStart":"7"%s}`, sid, more))
	}
}

const sdk, cli = `,"entrypoint":"sdk-cli"`, `,"entrypoint":"cli"`

func ids(list []LiveSession) []string {
	var out []string
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}

// look is Sessions for one terminal.
func look(t *testing.T, r *Reader, roots ProcessRoots) []LiveSession {
	t.Helper()
	list, err := r.Sessions(context.Background(), []ProcessRoots{roots})
	if err != nil {
		t.Fatal(err)
	}
	return list[0]
}

// Which sessions a terminal carries, and that an ordinary one keeps the
// session, and with it the chat, that it always had. The shell is 100 and the
// foreground process 200, which is remote-control where sessions are wanted.
func TestSessionsOfATerminal(t *testing.T) {
	type file struct {
		pid       int
		sid, more string
	}
	shell, front := procRow{100, 1, 100, ""}, procRow{200, 100, 200, ""}
	for _, c := range []struct {
		name  string
		rows  []procRow
		files []file
		want  []string // the sessions listed
		own   string   // else the terminal's own
	}{
		{"two under one remote-control", []procRow{{201, 200, 200, ""}, {202, 200, 200, ""}},
			[]file{{201, sidA, sdk}, {202, sidB, sdk}}, []string{sidA, sidB}, ""},
		{"one under it", []procRow{{201, 200, 200, ""}}, []file{{201, sidA, sdk}}, []string{sidA}, ""},
		{"behind a wrapper", []procRow{{201, 200, 200, ""}, {202, 201, 200, ""}, {203, 201, 200, ""}},
			[]file{{202, sidA, sdk}, {203, sidB, sdk}}, []string{sidA, sidB}, ""},
		{"what a session runs itself is not one", []procRow{{201, 200, 200, ""}, {202, 201, 202, ""}, {203, 202, 202, ""}},
			[]file{{201, sidA, sdk}, {203, sidB, sdk}}, []string{sidA}, ""},
		{"a file left by an earlier process", []procRow{{201, 200, 200, ""}, {202, 200, 200, ""}},
			[]file{{201, sidA, sdk + `,"procStart":"6"`}, {202, sidB, sdk}}, []string{sidB}, ""},
		{"one whose file is half written", []procRow{{201, 200, 200, ""}, {202, 200, 200, ""}, {203, 202, 202, ""}},
			[]file{{201, sidA, sdk}, {202, "", "half"}, {203, sidC, sdk}}, []string{sidA, ""}, ""},

		{"an ordinary terminal", nil, []file{{200, sidA, cli}}, nil, sidA},
		{"with claude -p in its shell", []procRow{{201, 200, 201, ""}, {202, 201, 201, ""}, {203, 201, 201, ""}},
			[]file{{200, sidA, cli}, {202, sidB, sdk}, {203, sidC, sdk}}, nil, sidA},
		{"claude -p itself", nil, []file{{200, sidA, sdk}}, nil, sidA},
		{"claude behind npx, with claude -p in its shell", []procRow{{201, 200, 200, ""}, {202, 201, 202, ""}},
			[]file{{201, sidA, cli}, {202, sidB, sdk}}, nil, sidA},
		{"claude behind op run, with an entrypoint it was given", []procRow{{201, 200, 200, ""}}, []file{{201, sidA, sdk}}, nil, sidA},
		{"a script with two claude -p", []procRow{{201, 200, 200, ""}, {202, 200, 200, ""}}, []file{{201, sidA, sdk}, {202, sidB, sdk}}, nil, sidA},
		{"another claude put aside in the shell", []procRow{{150, 100, 150, ""}},
			[]file{{150, sidB, cli}, {200, sidA, cli}}, nil, sidA},
		{"claude -p in the background of the shell", []procRow{{150, 100, 150, ""}},
			[]file{{150, sidB, sdk}, {200, sidA, cli}}, nil, sidA},
		{"an older Claude Code that says nothing", []procRow{{201, 200, 200, ""}}, []file{{201, sidA, ""}}, nil, sidA},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, write := table(t, append([]procRow{shell, front}, c.rows...)...)
			for _, f := range c.files {
				write(f.pid, f.sid, f.more)
			}
			roots := ProcessRoots{PID: 200, Pgrp: 200, ShellPID: 100, RemoteControl: c.want != nil}
			if got := ids(look(t, r, roots)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("sessions %v, want %v", got, c.want)
			}
			res, err := r.Resolve(Session{Pane: "t1", Agent: "claude", Roots: roots})
			if res.ID != c.own {
				t.Errorf("its own session is %q (%v), want %q", res.ID, err, c.own)
			}
			if c.want != nil && Reason(err) != ReasonCarrier {
				t.Errorf("a terminal that carries sessions says %v", err)
			}
		})
	}
}

// A terminal's own session was found and cached while it had one; then
// remote-control ran in it.
func TestSessionsReplaceACachedOne(t *testing.T) {
	r, write := table(t, procRow{100, 1, 100, ""}, procRow{200, 100, 200, ""}, procRow{201, 200, 200, ""})
	write(201, sidA, sdk)
	sess := Session{Pane: "t1", Agent: "claude", Roots: ProcessRoots{PID: 200, Pgrp: 200, ShellPID: 100}}
	if res, err := r.Resolve(sess); err != nil || res.ID != sidA {
		t.Fatalf("Resolve = %+v, %v", res, err)
	}
	sess.Roots.RemoteControl = true
	if res, err := r.Resolve(sess); Reason(err) != ReasonCarrier {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

// Fields of another type than today's cost only what they say, never the
// session: Claude Code documents none of them.
func TestSessionFileFields(t *testing.T) {
	r, write := table(t, procRow{200, 100, 200, ""}, procRow{201, 200, 200, ""})
	roots := ProcessRoots{PID: 200, Pgrp: 200, RemoteControl: true}
	read := func(more string) LiveSession {
		t.Helper()
		write(201, sidA, more)
		list := look(t, r, roots)
		if len(list) != 1 {
			t.Fatalf("%s: %+v", more, list)
		}
		return list[0]
	}
	got := read(sdk + `,"name":"Fix the login","nameSource":"auto","status":"busy","startedAt":1000,"statusUpdatedAt":2000`)
	if got.Name != "Fix the login" || got.Status != "busy" || got.Started.UnixMilli() != 1000 || got.Since.UnixMilli() != 2000 || got.Cwd != "/work" {
		t.Errorf("%+v", got)
	}
	if got := read(sdk + `,"name":"orch-0c","nameSource":"derived"`); got.Name != "" || got.Status != "" || !got.Since.IsZero() {
		t.Errorf("a derived name, no status: %+v", got)
	}
	if got := read(sdk + `,"name":{"en":"x"},"status":3,"startedAt":"noon","statusUpdatedAt":2000`); got.Name != "" || got.Status != "" || got.Since.UnixMilli() != 2000 {
		t.Errorf("other types: %+v", got)
	}
}

// Remote-control's own file, not whole: an ordinary terminal, as far as is known.
func TestAFrontWithAHalfWrittenFileCarriesNothing(t *testing.T) {
	r, write := table(t, procRow{200, 100, 200, ""}, procRow{201, 200, 200, ""})
	write(200, "", "half")
	write(201, sidA, sdk)
	if list := look(t, r, ProcessRoots{Pgrp: 200, RemoteControl: true}); len(list) != 0 {
		t.Errorf("%+v", list)
	}
}

// Several terminals with several sessions cost one look at the processes, and
// ordinary ones none; processes that cannot be read are no terminals without
// sessions.
func TestSessionsReadTheProcessesOnce(t *testing.T) {
	r, write := table(t, procRow{200, 1, 200, ""}, procRow{201, 200, 200, ""}, procRow{202, 200, 200, ""}, procRow{300, 1, 300, ""}, procRow{301, 300, 300, ""})
	r.opts.ProcStart = func(int) string { t.Error("a process was asked by itself"); return "7" }
	for pid, sid := range map[int]string{201: sidA, 202: sidB, 301: sidC} {
		write(pid, sid, sdk)
	}
	made, reads := r.rows, 0
	r.rows = func(ctx context.Context) []procRow { reads++; return made(ctx) }
	list, err := r.Sessions(context.Background(), []ProcessRoots{{Pgrp: 200, RemoteControl: true}, {Pgrp: 300, RemoteControl: true}, {Pgrp: 200}})
	if err != nil || len(list[0]) != 2 || len(list[1]) != 1 || len(list[2]) != 0 || reads != 1 {
		t.Errorf("%+v, %v, %d reads", list, err, reads)
	}
	if _, err := r.Sessions(context.Background(), []ProcessRoots{{Pgrp: 200}}); err != nil || reads != 1 {
		t.Errorf("ordinary: %v, %d reads", err, reads)
	}
	r.rows = func(context.Context) []procRow { return nil }
	if _, err := r.Sessions(context.Background(), []ProcessRoots{{Pgrp: 200, RemoteControl: true}}); err == nil {
		t.Error("no processes, no error")
	}
}

func TestMayCarrySessions(t *testing.T) {
	r, write := table(t)
	if r.MayCarrySessions() {
		t.Error("without a folder")
	}
	write(200, sidA, cli)
	if r.MayCarrySessions() {
		t.Error("with ordinary sessions only")
	}
	write(201, sidB, sdk)
	if !r.MayCarrySessions() {
		t.Error("not with an sdk-cli one")
	}
	write(201, "", "half")
	if !r.MayCarrySessions() {
		t.Error("not while its file is written")
	}
}

// The first words of a session are what its chat shows first of the user, and
// only the beginning of its record is read for them.
func TestFirstWords(t *testing.T) {
	line := func(more, text string) string {
		return fmt.Sprintf(`{"type":"user"%s,"message":{"role":"user","content":%q}}`+"\n", more, text)
	}
	not := line("", "<system-reminder>Be brief.</system-reminder>") + line(`,"isMeta":true`, "Caveat") + line(`,"isCompactSummary":true`, "The summary.") +
		line("", "<command-name>/model</command-name><command-args>opus</command-args>") + line("", "<local-command-stdout>Set model</local-command-stdout>") +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Hello."}]}}` + "\n"
	long := line(`,"isMeta":true`, strings.Repeat("x", firstWindow))
	for _, c := range []struct {
		name, record, want string
		final              bool
	}{
		{"after what is not the user's", not + line("", "\n Fix the login \nand then the rest") + line("", "No, the other."), "Fix the login", true},
		{"nothing yet", not, "", false},
		{"a line that is not whole yet", strings.TrimSuffix(line("", "Fix it"), "\n"), "", false},
		{"too far down", long + line("", "Fix it"), "", true},
		{"a secret", line("", "Use hunter2 here"), "Use *** here", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, _ := table(t)
			writeJSONFile(t, filepath.Join(r.opts.ClaudeProjects, "-work", sidA+".jsonl"), c.record)
			got, final := r.FirstWords(sidA, "/work", func(s string) string { return strings.ReplaceAll(s, "hunter2", "***") })
			if got != c.want || final != c.final {
				t.Errorf("%q, %v; want %q, %v", got, final, c.want, c.final)
			}
		})
	}
	r, _ := table(t)
	if got, final := r.FirstWords(sidA, "/work", nil); got != "" || final {
		t.Errorf("without a record: %q, %v", got, final)
	}
}
