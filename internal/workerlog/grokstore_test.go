package workerlog

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// grokHome2 has session grokID as Grok Build 2 keeps it; set makes it one of
// the states in testdata/grokstore.
func grokHome2(t *testing.T) (r *Reader, set func(state string)) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "agent-host", "sessions", grokID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	return New(Options{GrokHome: home}), func(state string) {
		t.Helper()
		at = at.Add(time.Second)
		for _, name := range []string{grokStoreName, "meta.json"} {
			b, err := os.ReadFile(filepath.Join("testdata", "grokstore", state, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(filepath.Join(dir, name), at, at)
		}
	}
}

func TestGrokStore(t *testing.T) {
	r, set := grokHome2(t)
	w := &chatWorld{t: t, r: r, sess: grokSession()}
	set("first")
	p := w.get(ChatQuery{})
	w.want(p,
		"user: Fix the total. [picture.png]",
		"thinking: Rounding, maybe.",
		"assistant: Looking.",
		"run failed: go test ./... > Exit code: 1\nFAIL",
		"edit running: /work/calc/total.go < -x\n+y",
	)
	if pic, err := r.Picture(t.Context(), w.sess, p.Items[0].Images[0].Ref, nil); err != nil || string(pic.Data) != string(pngBytes) {
		t.Errorf("Picture = %q, %v", pic.Data, err)
	}
	from := p.Items[4].Line
	if !w.get(ChatQuery{Rev: p.Rev, From: &from}).Unchanged {
		t.Error("nothing changed, but there is news")
	}
	if d, err := r.Read("w1:p1", w.sess); err != nil || !reflect.DeepEqual(d.Instructions, []string{"Fix the total."}) || !reflect.DeepEqual(d.Files, []string{"total.go"}) {
		t.Errorf("Read = %+v, %v", d, err)
	}

	set("more")
	news := w.get(ChatQuery{Rev: p.Rev, From: &from})
	w.want(news, "edit done: /work/calc/total.go < -x\n+y > {\"ok\":true}", "assistant: The total now rounds half up.")
	if news.Reset {
		t.Error("it only went on: no reset")
	}
	if d, err := r.Read("w1:p1", w.sess); err != nil || len(d.Instructions) != 0 || d.LastAssistant != "The total now rounds half up." {
		t.Errorf("Read of what is new = %+v, %v", d, err)
	}
	if m, err := r.LastMessage(w.sess, nil); err != nil || m.Text != "The total now rounds half up." {
		t.Errorf("LastMessage = %+v, %v", m, err)
	}

	// The root is not in the database yet: what was there stays.
	meta := filepath.Join(filepath.Dir(r.locateGrokID(grokID)), "meta.json")
	if err := os.WriteFile(meta, []byte(`{"latestRootBlobIdHex":"`+strings.Repeat("ab", 32)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := w.get(ChatQuery{Rev: news.Rev, From: &from}); !got.Unchanged {
		t.Errorf("while Grok writes: %q", short(got))
	}

	// Its description is half written: the same.
	if err := os.WriteFile(meta, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := w.get(ChatQuery{Rev: news.Rev, From: &from}); !got.Unchanged {
		t.Errorf("while Grok writes what it is about: %q", short(got))
	}

	set("compacted")
	anew := w.get(ChatQuery{Rev: news.Rev, From: &from})
	w.want(anew, "notice: Conversation compacted", "user: And the tax?", "assistant: Also?", "user: yes", "assistant: Now?", "user: yes")
	if epoch, _, _ := parseRev(news.Rev); !anew.Reset || strings.HasPrefix(anew.Rev, epoch) {
		t.Error("the conversation was summed up, but the client keeps what it has")
	}
	if d, err := r.Read("w1:p1", w.sess); err != nil || !reflect.DeepEqual(d.Instructions, []string{"And the tax?", "yes"}) || d.Bytes < 2000 {
		t.Errorf("Read after that = %+v, %v", d, err)
	}
}

// The lines of a session nobody reads do not stay in memory, and whoever reads
// it again hears only what is new.
func TestGrokStoreIdle(t *testing.T) {
	r, set := grokHome2(t)
	w := &chatWorld{t: t, r: r, sess: grokSession()}
	synctest.Test(t, func(t *testing.T) {
		held := func() (n int) {
			r.storeMu.Lock()
			defer r.storeMu.Unlock()
			for _, s := range r.stores {
				n += len(s.lines) + len(s.said)
			}
			return n
		}
		idle := func() {
			t.Helper()
			time.Sleep(grokStoreKept + time.Second) // sleep-ok: the bubble's virtual clock
			synctest.Wait()
			if n := held(); n != 0 {
				t.Errorf("%d held of a session nobody reads", n)
			}
		}
		set("first")
		p := w.get(ChatQuery{})
		if _, err := r.Read("w1:p1", w.sess); err != nil {
			t.Fatal(err)
		}
		time.Sleep(grokStoreKept - time.Second) // sleep-ok: the bubble's virtual clock
		w.get(ChatQuery{})
		time.Sleep(grokStoreKept - time.Second) // sleep-ok: the bubble's virtual clock
		synctest.Wait()
		if held() == 0 {
			t.Error("not held for as long as it is read")
		}

		idle()
		if d, err := r.Read("w1:p1", w.sess); err != nil || d.Bytes != 0 || d.Fresh {
			t.Errorf("Read of nothing new = %+v, %v", d, err)
		}
		from := p.Items[4].Line
		if !w.get(ChatQuery{Rev: p.Rev, From: &from}).Unchanged {
			t.Error("nothing changed, but there is news")
		}

		// Grok writes when it is read again: an error, not an empty session.
		idle()
		meta := filepath.Join(filepath.Dir(r.locateGrokID(grokID)), "meta.json")
		if err := os.WriteFile(meta, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Read("w1:p1", w.sess); Reason(err) != ReasonUnreadable {
			t.Errorf("while Grok writes: %v", err)
		}

		set("more")
		if d, err := r.Read("w1:p1", w.sess); err != nil || len(d.Instructions) != 0 || d.LastAssistant != "The total now rounds half up." {
			t.Errorf("Read of what is new = %+v, %v", d, err)
		}

		idle()
		set("compacted")
		if !w.get(ChatQuery{Rev: p.Rev, From: &from}).Reset {
			t.Error("the conversation was summed up, but the client keeps what it has")
		}
		if d, err := r.Read("w1:p1", w.sess); err != nil || !reflect.DeepEqual(d.Instructions, []string{"And the tax?", "yes"}) {
			t.Errorf("Read after that = %+v, %v", d, err)
		}
		idle()
	})
}

// Two devices that open the chat at once hold the same one.
func TestGrokStoreReadAtOnce(t *testing.T) {
	r, set := grokHome2(t)
	set("more")
	revs := make(chan string, 8)
	for range cap(revs) {
		go func() {
			p, _ := r.Chat(grokSession(), ChatQuery{})
			revs <- p.Rev
		}()
	}
	first := <-revs
	for range cap(revs) - 1 {
		if rev := <-revs; rev != first || rev == "" {
			t.Errorf("%q and %q", first, rev)
		}
	}
}

func TestGrokStoreThatCannotBeRead(t *testing.T) {
	r, set := grokHome2(t)
	set("first")
	path := r.locateGrokID(grokID)
	meta := filepath.Join(filepath.Dir(path), "meta.json")
	for _, c := range []struct{ name, meta, db, want string }{
		{"a root that is not there", `{"latestRootBlobIdHex":"` + strings.Repeat("ab", 32) + `"}`, "", ReasonUnreadable},
		{"no database", `{}`, "words", ReasonUnreadable},
	} {
		_ = os.WriteFile(meta, []byte(c.meta), 0o600)
		if c.db != "" {
			_ = os.WriteFile(path, []byte(c.db), 0o600)
		}
		if _, err := r.Chat(grokSession(), ChatQuery{}); Reason(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	set("first")
	_ = os.WriteFile(meta, []byte(`{"title":"New"}`), 0o600)
	if p, err := r.Chat(grokSession(), ChatQuery{}); err != nil || len(p.Items) != 0 {
		t.Errorf("a session with nothing said yet: %+v, %v", p, err)
	}
}
