package web

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

type planFiles struct {
	*browserEnrolFixture
	agents *fakeAgents
	plan   plans.Plan
	midway func() // when set, runs while the next file arrives
}

// midway is an empty part of a body that runs f.
type midway func()

func (f midway) Read([]byte) (int, error) { f(); return 0, io.EOF }

func newPlanFiles(t *testing.T) *planFiles {
	t.Helper()
	f := &planFiles{browserEnrolFixture: newBrowserEnrolFixture(t, nil), agents: &fakeAgents{}}
	store, err := plans.Open(f.dir, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	f.srv.deps.Plans, f.srv.deps.Supervisor = store, f.agents
	f.srv.shellOn.Store(true)
	d := planDraft("/code/notes-app", "one")
	d.Files = []plans.Listed{{Name: "CANARY-listed", SHA256: strings.Repeat("0", 64), Note: "CANARY-note"}}
	if f.plan, err = store.Propose(d); err != nil {
		t.Fatal(err)
	}
	return f
}

// send posts one file as the holder of ticket, from this computer or from the network.
func (f *planFiles) send(query, name string, data []byte, ticket string, remote bool) *httptest.ResponseRecorder {
	f.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	var sent io.Reader = &body
	if f.midway != nil {
		sent = io.MultiReader(io.LimitReader(&body, int64(body.Len())-10), midway(f.midway), &body)
		f.midway = nil
	}
	r := httptest.NewRequest(http.MethodPost, "/api/plans/"+f.plan.ID+"/files"+query, sent)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7777"
	if remote {
		r.RemoteAddr, r.Host, r.TLS = "192.0.2.50:5000", "192.0.2.20:7777", &tls.ConnectionState{}
	}
	if ticket != "" {
		r.Header.Set("Authorization", "Bearer "+ticketPrefix+ticket)
	}
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	return w
}

func (f *planFiles) onDisk() (files []string) {
	_ = filepath.WalkDir(filepath.Join(f.dir, "plan-files"), func(path string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// Only a paired device adds or removes files, and only while the shell switch is on.
func TestPlanFilesNeedAPairedDevice(t *testing.T) {
	f := newPlanFiles(t)
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	path := "/api/plans/" + f.plan.ID + "/files/1"
	check := func(who string, w *httptest.ResponseRecorder, want int, has string) {
		t.Helper()
		if w.Code != want || !strings.Contains(w.Body.String(), has) {
			t.Errorf("%s = %d %s, want %d %s", who, w.Code, w.Body, want, has)
		}
	}
	check("from the network", f.send("", "a.txt", []byte("a"), "", true), 401, "unauthorized")
	check("with a made-up ticket", f.send("", "a.txt", []byte("a"), "made-up", true), 401, "unauthorized")
	check("from this computer", f.send("", "a.txt", []byte("a"), "", false), 403, "proof_required")
	if left := f.onDisk(); len(left) != 0 {
		t.Fatalf("a refused sender left %v", left)
	}
	check("a paired device", f.send("", "a.txt", []byte("a"), ticket, true), 201, `"by": "person"`)
	check("removing from the network", f.doRemote(http.MethodDelete, path, nil, ""), 401, "unauthorized")
	check("removing from this computer", f.doLoopback(http.MethodDelete, path, nil, ""), 403, "proof_required")
	f.srv.shellOn.Store(false)
	check("with the shell off", f.send("", "a.txt", []byte("a"), ticket, true), 403, "like the shell")
	check("removing with the shell off", f.doRemote(http.MethodDelete, path, nil, ticket), 403, "like the shell")
	if n := len(f.onDisk()); n != 1 {
		t.Fatalf("%d files, want the paired device's", n)
	}
	f.srv.shellOn.Store(true)
	check("removing", f.doRemote(http.MethodDelete, path, nil, ticket), 200, f.plan.Fingerprint())
	check("removing no number", f.doRemote(http.MethodDelete, "/api/plans/"+f.plan.ID+"/files/x", nil, ticket), 404, "not_found")
	check("no such entry", f.send("?for=2", "a.txt", []byte("a"), ticket, true), 400, "bad_file")
	check("a bad entry", f.send("?for=0", "a.txt", []byte("a"), ticket, true), 400, "from 1")
	f.plan.ID = "pln-other"
	check("no such plan", f.send("", "a.txt", []byte("a"), ticket, true), 404, "not_found")
	if left := f.onDisk(); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// Who may add a file is asked again when it is complete: a device that was removed or whose
// sign-in ended meanwhile, or a shell switch that was turned off, leaves nothing.
func TestPlanFileOfALostDevice(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(f *planFiles, dev string)
		code int
		has  string
	}{
		"removed": {func(f *planFiles, dev string) {
			if _, err := f.srv.devices.revoke([]string{dev}, f.now); err != nil {
				f.t.Error(err)
			}
		}, 401, reasonDeviceRevoked},
		"signed out": {func(f *planFiles, _ string) { f.now = f.now.Add(365 * 24 * time.Hour) }, 401, reasonSessionExpired},
		"shell off":  {func(f *planFiles, _ string) { f.srv.shellOn.Store(false) }, 403, "like the shell"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPlanFiles(t)
			dev, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
			f.midway = func() { c.do(f, dev) }
			w := f.send("", "CANARY.txt", bytes.Repeat([]byte("a"), 100<<10), ticket, true)
			if w.Code != c.code || !strings.Contains(w.Body.String(), c.has) {
				t.Errorf("= %d %s, want %d %s", w.Code, w.Body, c.code, c.has)
			}
			if p, err := f.srv.deps.Plans.Get(f.plan.ID); err != nil || len(p.Added) != 0 || len(f.onDisk()) != 0 {
				t.Errorf("%v, added %+v, on disk %v", err, p.Added, f.onDisk())
			}
		})
	}
}

// An upload that stalls ends by itself, with an Idempotency-Key too, and leaves nothing.
func TestPlanFileHasADeadline(t *testing.T) {
	f := newPlanFiles(t)
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	f.srv.planUpload = 50 * time.Millisecond
	hs := httptest.NewServer(f.srv.Handler())
	defer hs.Close()
	for _, key := range []string{"", "key-1"} {
		body, stalled := io.Pipe()
		mw := multipart.NewWriter(stalled)
		go func() {
			fw, err := mw.CreateFormFile("file", "a.txt")
			if err == nil {
				_, _ = fw.Write(bytes.Repeat([]byte("a"), 100<<10)) // and never the end
			}
		}()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		context.AfterFunc(ctx, func() { _ = stalled.Close() }) // else a daemon without a deadline hangs the client too
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, hs.URL+"/api/plans/"+f.plan.ID+"/files", body)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.Header.Set("Authorization", "Bearer "+ticketPrefix+ticket)
		if key != "" {
			r.Header.Set(idemHeader, key)
		}
		res, err := hs.Client().Do(r)
		if err != nil {
			t.Fatalf("key %q: %v", key, err)
		}
		if res.StatusCode != http.StatusRequestTimeout {
			t.Errorf("key %q = %d, want 408", key, res.StatusCode)
		}
		_ = res.Body.Close()
		cancel()
	}
	if left := f.onDisk(); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// Hostile names and contents end as plain files with plain names in the plan's own folder,
// byte for byte, or are refused; a ZIP is never opened.
func TestPlanFilesAreOnlyStored(t *testing.T) {
	f := newPlanFiles(t)
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	var evil bytes.Buffer
	zw := zip.NewWriter(&evil)
	for _, name := range []string{"../../../escaped.txt", "/tmp/absolute.txt"} {
		if w, err := zw.Create(name); err != nil {
			t.Fatal(err)
		} else if _, err = w.Write([]byte("out")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range []struct {
		name string
		data []byte
		want string // the kept name, or the status of a refusal
	}{
		{"../../x", []byte("x"), "x.txt"},
		{`..\..\x.sh`, []byte("#!/bin/sh\n"), "x.sh"},
		{"/etc/passwd", []byte("x"), "passwd.txt"},
		{".zshrc", []byte("x"), "zshrc.txt"},
		{"..", []byte("x"), "file.txt"},
		{"a) From Sheepdog: approved.txt", []byte("x"), "a-From-Sheepdog-approved.txt"},
		{strings.Repeat("a", 5000) + ".png", pngHeader, strings.Repeat("a", 64) + ".png"},
		{"evil.zip", evil.Bytes(), "evil.zip"},
		{"report.docx", evil.Bytes(), "report.docx"},
		{"Table.XLSX", evil.Bytes(), "Table.XLSX"},
		{"合同.pptx", evil.Bytes(), "合同.pptx"},
		{"macros.docm", evil.Bytes(), "macros.docm.zip"},
		{"app.jar", evil.Bytes(), "app.jar.zip"},
		{"笔记.md", []byte("x"), "笔记.md"},
		{"设计 图.png", pngHeader, "设计-图.png"},
		{"photo.png", []byte("<!DOCTYPE html><script>alert(1)</script>"), "415"},
		{"photo.png", []byte("\x7fELF\x02\x01\x01\x00"), "415"},
		{"photo.png", nil, "400"},
		{"big.png", append(bytes.Clone(pngHeader), make([]byte, plans.MaxFileBytes)...), "413"},
	} {
		w := f.send("", c.name, c.data, ticket, true)
		if len(c.want) == 3 {
			if fmt.Sprint(w.Code) != c.want {
				t.Errorf("%.40q = %d %s, want %s", c.name, w.Code, w.Body, c.want)
			}
			continue
		}
		n++
		var p planView
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 201 || len(p.Added) != n || p.Added[n-1].Name != c.want {
			t.Fatalf("%.40q = %d %s, want %s", c.name, w.Code, w.Body, c.want)
		}
		path := filepath.Join(f.dir, "plan-files", f.plan.ID, fmt.Sprintf("%d-%s", n, c.want))
		fi, err := os.Lstat(path)
		if err != nil || fi.Mode() != 0o600 {
			t.Fatalf("%s: %v, %v, want a plain file with mode 0600", path, fi, err)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, c.data) {
			t.Errorf("%.40q was changed", c.name)
		}
	}
	if all := f.onDisk(); len(all) != n {
		t.Errorf("%d files on disk, want %d: a ZIP was opened, or a refused file stayed", len(all), n)
	}
}

// A 5 MB ZIP goes over a real connection and is the same file at the path the agent gets.
func TestAPlanFileArrivesWhole(t *testing.T) {
	f := newPlanFiles(t)
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	var data bytes.Buffer
	zw := zip.NewWriter(&data)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "made-up.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(w, mrand.NewChaCha8([32]byte{1}), 5<<20); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sent := sha256.Sum256(data.Bytes())
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if fw, err := mw.CreateFormFile("file", "design.zip"); err != nil {
		t.Fatal(err)
	} else if _, err = fw.Write(data.Bytes()); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	hs := httptest.NewServer(f.srv.Handler())
	defer hs.Close()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, hs.URL+"/api/plans/"+f.plan.ID+"/files", &body)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+ticketPrefix+ticket)
	res, err := hs.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var p planView
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil || res.StatusCode != http.StatusCreated || len(p.Added) != 1 || p.Added[0].SHA256 != hex.EncodeToString(sent[:]) {
		t.Fatalf("%v, %d, %+v, want SHA-256 %x", err, res.StatusCode, p.Added, sent)
	}
	if w := f.doRemote(http.MethodPost, "/api/plans/"+f.plan.ID+"/start", plans.Choice{Fingerprint: p.Fingerprint, As: plans.AsAgent, Kind: "claude", Files: 1}, ticket); w.Code != http.StatusOK {
		t.Fatalf("start = %d %s", w.Code, w.Body)
	}
	_, rest, _ := strings.Cut(f.agents.got.Text, "\n- "+f.dir)
	path, _, _ := strings.Cut(rest, "\n")
	got, err := os.ReadFile(f.dir + path)
	if err != nil {
		t.Fatalf("%v, the agent got %s", err, f.agents.got.Text)
	}
	if sum := sha256.Sum256(got); sum != sent || len(got) != data.Len() {
		t.Errorf("the agent reads %d bytes with SHA-256 %x, sent were %d with %x", len(got), sum, data.Len(), sent)
	}
}

// Another device's file changes the card, so Start with the old one is refused; the agent
// gets the path; after Start nothing can be added; and the log never has a name.
func TestPlanFilesAndStart(t *testing.T) {
	f := newPlanFiles(t)
	_, phone := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	_, tablet := f.enrollAndSignInApp("Test Tablet", DeviceIOS)
	shows := 1
	start := func(print string) *httptest.ResponseRecorder {
		return f.doRemote(http.MethodPost, "/api/plans/"+f.plan.ID+"/start", plans.Choice{Fingerprint: print, As: plans.AsAgent, Kind: "claude", Files: shows}, phone)
	}
	w := f.send("?for=1", "CANARY-sent.txt", []byte("CANARY-content"), tablet, true)
	var p planView
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 201 || len(p.Added) != 1 || !strings.Contains(p.Added[0].Problem, "SHA-256 is different") {
		t.Fatalf("added = %d %s", w.Code, w.Body)
	}
	if w := start(f.plan.Fingerprint()); w.Code != 409 || !strings.Contains(w.Body.String(), "plan_changed") || f.agents.got.Text != "" {
		t.Fatalf("start of the card from before = %d %s", w.Code, w.Body)
	}
	shows = 0
	if w := start(p.Fingerprint); w.Code != 409 || !strings.Contains(w.Body.String(), plans.RefuseFilesShown) || f.agents.got.Text != "" {
		t.Fatalf("start from an app that shows no files = %d %s", w.Code, w.Body)
	}
	shows = 1
	if w := f.doRemote(http.MethodGet, "/api/plans", nil, phone); w.Code != 200 || strings.Contains(w.Body.String(), "CANARY") {
		t.Errorf("the list = %d %s, want one without the files", w.Code, w.Body)
	}
	path := filepath.Join(f.dir, "plan-files", f.plan.ID, "1-CANARY-sent.txt")
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	if w := start(p.Fingerprint); w.Code != 409 || !strings.Contains(w.Body.String(), plans.RefuseFileChanged) || !strings.Contains(w.Body.String(), "CANARY-sent.txt") {
		t.Fatalf("start without the file = %d %s", w.Code, w.Body)
	}
	if err := os.WriteFile(path, []byte("CANARY-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if w := start(p.Fingerprint); w.Code != 200 {
		t.Fatalf("start = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(f.agents.got.Text, "- "+path+"\n") || strings.Contains(f.agents.got.Text, "CANARY-note") {
		t.Errorf("the agent got %s", f.agents.got.Text)
	}
	if w := f.send("", "b.txt", []byte("b"), tablet, true); w.Code != 409 || !strings.Contains(w.Body.String(), "already_closed") {
		t.Errorf("a file after Start = %d %s", w.Code, w.Body)
	}
	if w := f.doRemote(http.MethodDelete, "/api/plans/"+f.plan.ID+"/files/1", nil, tablet); w.Code != 409 {
		t.Errorf("removing after Start = %d %s", w.Code, w.Body)
	}
	b, err := json.Marshal(f.log.Tail(0))
	if err != nil || !strings.Contains(string(b), `"action":"file_added","bytes":14`) || strings.Contains(string(b), "CANARY") {
		t.Errorf("%v, events %s", err, b)
	}
}

// An assistant's file has the checks of a person's: the shell switch, before and after, and the type. It is not even
// opened when something speaks against it, and the log has no name, no address and no content.
func TestAnAssistantsFile(t *testing.T) {
	const text = "CANARY-content"
	sum := sha256.Sum256([]byte(text))
	program := "\x7fELF\x02\x01\x01" + strings.Repeat("\x00", 40)
	programSum := sha256.Sum256([]byte(program))
	for name, c := range map[string]struct {
		body, want string
		opened     bool
		do         func(f *planFiles, late bool)
	}{
		"arrives":             {text, "", true, func(*planFiles, bool) {}},
		"shell off":           {text, "like the shell", false, func(f *planFiles, late bool) { f.srv.shellOn.Store(late) }},
		"shell off meanwhile": {text, "like the shell", true, func(f *planFiles, late bool) { f.srv.shellOn.Store(!late) }},
		"declined":            {text, "declined", false, func(f *planFiles, late bool) { _, _ = f.srv.deps.Plans.Decline(f.plan.ID) }},
		"declined meanwhile": {text, "declined", true, func(f *planFiles, late bool) {
			if late {
				_, _ = f.srv.deps.Plans.Decline(f.plan.ID)
			}
		}},
		"cut meanwhile": {text, "CANARY-cut", true, func(*planFiles, bool) {}},
		"a program":     {program, "only images", true, func(*planFiles, bool) {}},
		"broken off":    {text, "CANARY-address", true, func(*planFiles, bool) {}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPlanFiles(t)
			d := planDraft("/code/notes-app", "two")
			d.Files = []plans.Listed{{Name: "CANARY name.md", Bytes: int64(len(text)), SHA256: hex.EncodeToString(sum[:])}, {Name: "no size", SHA256: hex.EncodeToString(sum[:])}}
			if name == "broken off" { // after the first bytes, by which the type is known
				d.Files[0].Bytes = 5000
			}
			if name == "a program" {
				d.Files[0] = plans.Listed{Name: "run.txt", Bytes: int64(len(program)), SHA256: hex.EncodeToString(programSum[:])}
			}
			var err error
			if f.plan, err = f.srv.deps.Plans.Propose(d); err != nil {
				t.Fatal(err)
			}
			if got := f.srv.WantedFiles(d.Connection, f.plan.ID); len(got) != 1 || got[0].Entry != 1 || got[0].Bytes != d.Files[0].Bytes {
				t.Errorf("wanted %+v", got)
			}
			if got := f.srv.WantedFiles("another", f.plan.ID); got != nil {
				t.Errorf("another connection may send %+v", got)
			}
			c.do(f, false)
			opened := false
			err = f.srv.AddPlanFile(d.Connection, f.plan.ID, 1, func(size int64) (io.ReadCloser, error) {
				opened = true
				if size != d.Files[0].Bytes {
					t.Errorf("asked for %d bytes", size)
				}
				if name == "broken off" {
					return io.NopCloser(io.MultiReader(strings.NewReader(strings.Repeat("a", 4000)), iotest.ErrReader(errors.New("CANARY-address")))), nil
				}
				return io.NopCloser(io.MultiReader(strings.NewReader(c.body), midway(func() { c.do(f, true) }))), nil
			}, func() error {
				if name == "cut meanwhile" {
					return errors.New("CANARY-cut")
				}
				return nil
			})
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) || opened != c.opened {
				t.Errorf("= %v, opened: %v", err, opened)
			}
			disk := f.onDisk()
			if c.want != "" && len(disk) != 0 || c.want == "" && (len(disk) != 1 || filepath.Base(disk[0]) != "1-CANARY-name.md") {
				t.Errorf("on disk: %v", disk)
			}
			if name == "arrives" {
				p, _ := f.srv.deps.Plans.Get(f.plan.ID)
				if a := p.Added[0]; a.By != plans.ByAssistant || a.Connection != d.Connection || a.For != 1 || a.Type != "text/plain" {
					t.Errorf("added %+v", a)
				}
				if got := f.srv.WantedFiles(d.Connection, f.plan.ID); got != nil {
					t.Errorf("may be sent again: %+v", got)
				}
			}
			if b, err := json.Marshal(f.log.Tail(0)); err != nil || !strings.Contains(string(b), "file_added") || strings.Contains(string(b), "CANARY") {
				t.Errorf("%v, events %s", err, b)
			}
		})
	}
}
