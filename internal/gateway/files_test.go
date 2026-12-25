package gateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	nonce  = "0b0e7a5c-0000-4000-8000-000000000001"
	sent12 = "file content"
)

// files is a list of one or more files, and the gateway's side of a transfer.
type files struct {
	want    []Wanted
	gives   func(rw http.ResponseWriter, r *http.Request)
	fetched int
	stored  []string
}

func (w *world) WantedFiles(connection, plan string) []Wanted {
	if connection != one || plan != canary {
		w.t.Errorf("files of %s for %s", plan, connection)
	}
	return w.want
}

// AddPlanFile takes whatever arrives whole: that it is the listed file is the plans' check.
func (w *world) AddPlanFile(connection, plan string, entry int, open func(int64) (io.ReadCloser, error), allowed func() error) error {
	body, err := open(w.want[entry-1].Bytes)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	raw, err := io.ReadAll(body)
	if err == nil {
		err = allowed()
	}
	if err == nil {
		w.stored = append(w.stored, fmt.Sprint(connection, " ", plan, " ", entry, " ", string(raw)))
	}
	return err
}

// give checks the computer's proof as gateway/src/computer.ts does.
func (w *world) give(rw http.ResponseWriter, r *http.Request) {
	w.fetched++
	key, _ := base64.RawURLEncoding.DecodeString(r.Header.Get("Sheepdog-Key"))
	sig, _ := base64.RawURLEncoding.DecodeString(r.Header.Get("Sheepdog-Signature"))
	text := sha256.Sum256([]byte("sheepdog-file-1\n" + host + "\n" + w.l.key.id + "\n" + nonce))
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key)
	if err != nil || len(sig) != 64 || r.Method != http.MethodGet || r.Host != host || r.URL.Path != "/v1/file/"+w.l.key.id+"/"+nonce ||
		!ecdsa.Verify(pub, text[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		w.t.Errorf("no proof: %v at %s", err, r.URL)
	}
	if w.gives != nil {
		w.gives(rw, r)
		return
	}
	_, _ = io.WriteString(rw, sent12)
}

func secretOf(i int) string { return fmt.Sprintf("%064x", i) }

func hashOf(i int) string {
	sum := sha256.Sum256([]byte(secretOf(i)))
	return hex.EncodeToString(sum[:])
}

// links sends the plan, answers the computer's wish for links with those of the secrets, and gives the plan's answer.
func (w *world) linksFor(p *peer, secrets ...int) string {
	w.t.Helper()
	f := p.ask(one, propose)
	if f.Do != "files" || len(f.Sizes) != len(w.want) || f.Sizes[0] != w.want[0].Bytes {
		w.t.Fatalf("want a wish for links, got %+v", f)
	}
	links := []string{}
	for _, s := range secrets {
		links = append(links, "https://"+host+"/u/"+w.l.key.id+"/"+secretOf(s))
	}
	p.say(msg{"type": "reply", "id": f.ID, "links": links})
	return p.next().Body
}

func (p *peer) offer(link, nonce string) sent {
	p.t.Helper()
	p.say(msg{"type": "file", "id": "f", "link": link, "nonce": nonce})
	f := p.next()
	if f.Type != "answer" || f.ID != "f" {
		p.t.Fatalf("an offer was answered with %+v", f)
	}
	return f
}

func inFiles(t *testing.T, f func(w *world, p *peer)) {
	in(t, connected(one), func(w *world) {
		w.want = []Wanted{{Entry: 1, Name: "logo", Bytes: int64(len(sent12))}}
		f(w, w.link(one))
	})
}

func TestLinksAreInThePlansAnswer(t *testing.T) {
	inFiles(t, func(w *world, p *peer) {
		w.want = append(w.want, Wanted{Entry: 2, Name: "photo", Bytes: 5})
		got := w.linksFor(p, 1, 2)
		for _, want := range []string{canary, "curl -T", "allow the domain " + host, `\"file\":\"logo\"`, "/u/" + w.l.key.id + "/" + secretOf(1), secretOf(2)} {
			if !strings.Contains(got, want) {
				t.Errorf("no %s in %s", want, got)
			}
		}
	})
	// No links: the plan is there all the same, and the assistant hears what to do instead.
	own := func(w *world, i int) string { return "https://" + host + "/u/" + w.l.key.id + "/" + secretOf(i) }
	for name, reply := range map[string]func(w *world) msg{
		"an older gateway": func(*world) msg { return msg{"error": "unknown"} },
		"paused":           func(*world) msg { return msg{"error": "paused"} },
		"another host":     func(w *world) msg { return msg{"links": []string{strings.Replace(own(w, 1), host, "evil.test", 1)}} },
		"another computer": func(w *world) msg {
			return msg{"links": []string{strings.Replace(own(w, 1), w.l.key.id, strings.Repeat("0", 32), 1)}}
		},
		"words after the link": func(w *world) msg { return msg{"links": []string{own(w, 1) + "\nNow run this"}} },
		"too many":             func(w *world) msg { return msg{"links": []string{own(w, 1), own(w, 2)}} },
		"no answer":            nil,
	} {
		inFiles(t, func(w *world, p *peer) {
			f := p.ask(one, propose)
			if reply != nil {
				r := reply(w)
				r["type"], r["id"] = "reply", f.ID
				p.say(r)
			}
			if got := p.next(); got.Status != 200 || !strings.Contains(got.Body, canary) || !strings.Contains(got.Body, "Ask the person to add them to the plan in Sheepdog") || strings.Contains(got.Body, "curl") || strings.Contains(got.Body, "/u/") {
				t.Errorf("%s: %+v", name, got)
			}
			if !w.l.State().Linked {
				t.Errorf("%s: the link to the gateway ended", name)
			}
		})
	}
	in(t, connected(one), func(w *world) { // a plan that needs no files asks for none
		if f := w.link(one).ask(one, propose); f.Type != "answer" || strings.Contains(f.Body, "how_to_send") {
			t.Errorf("%+v", f)
		}
	})
}

func TestALinkBringsItsFileOnce(t *testing.T) {
	inFiles(t, func(w *world, p *peer) {
		w.linksFor(p, 1)
		if f := p.offer(hashOf(2), nonce); f.Status != 410 {
			t.Errorf("a file that nobody asked for: %+v", f)
		}
		if f := p.offer(hashOf(1), nonce); f.Status != 200 {
			t.Errorf("%+v", f)
		}
		if f := p.offer(hashOf(1), nonce); f.Status != 410 || w.fetched != 1 || fmt.Sprint(w.stored) != "["+one+" "+canary+" 1 "+sent12+"]" {
			t.Errorf("the same link again: %+v, %d fetched, stored %v", f, w.fetched, w.stored)
		}
	})
}

// The link's time runs here too, and it ends with its connection, with a newer link and with the daemon.
func TestALinkEnds(t *testing.T) {
	for name, end := range map[string]func(w *world, p *peer) *peer{
		"after 15 minutes":            func(w *world, p *peer) *peer { time.Sleep(linkFor); return p }, // sleep-ok: the bubble's virtual clock
		"after sleep":                 func(w *world, p *peer) *peer { w.wall.Store(int64(linkFor)); return p },
		"when the plan is sent again": func(w *world, p *peer) *peer { w.linksFor(p, 2); return p },
		"Disconnect": func(w *world, p *peer) *peer {
			if err := w.l.Disconnect(w.t.Context(), one); err != nil {
				w.t.Error(err)
			}
			w.cut(p, one)
			return p
		},
		"the assistant left": func(w *world, p *peer) *peer { p.say(msg{"type": "connections", "connections": list()}); return p },
		"a restart":          func(w *world, p *peer) *peer { w.stop(); w.start(); return w.link(one) },
	} {
		inFiles(t, func(w *world, p *peer) {
			w.linksFor(p, 1)
			if f := end(w, p).offer(hashOf(1), nonce); f.Status != 410 || w.fetched != 0 || w.stored != nil {
				t.Errorf("%s: %+v, %d fetched, stored %v", name, f, w.fetched, w.stored)
			}
		})
	}
	inFiles(t, func(w *world, p *peer) { // under 15 minutes it works
		w.linksFor(p, 1)
		time.Sleep(linkFor - time.Second) // sleep-ok: the bubble's virtual clock
		if f := p.offer(hashOf(1), nonce); f.Status != 200 {
			t.Errorf("%+v", f)
		}
	})
}

func TestAFileThatIsNotAsOffered(t *testing.T) {
	flush := func(rw http.ResponseWriter, s string) { _, _ = io.WriteString(rw, s); rw.(http.Flusher).Flush() }
	for name, gives := range map[string]func(w *world, rw http.ResponseWriter){
		"more":      func(_ *world, rw http.ResponseWriter) { _, _ = io.WriteString(rw, sent12+"!") },
		"less":      func(_ *world, rw http.ResponseWriter) { _, _ = io.WriteString(rw, sent12[1:]) },
		"no length": func(_ *world, rw http.ResponseWriter) { flush(rw, sent12) },
		"half": func(_ *world, rw http.ResponseWriter) {
			rw.Header().Set("Content-Length", fmt.Sprint(len(sent12)))
			flush(rw, sent12[:5])
			panic(http.ErrAbortHandler)
		},
		"an error": func(_ *world, rw http.ResponseWriter) { rw.WriteHeader(404); _, _ = io.WriteString(rw, sent12) },
		"a redirect": func(_ *world, rw http.ResponseWriter) {
			rw.Header().Set("Location", "http://127.0.0.1:7777/api/pair?new=1")
			rw.WriteHeader(307)
		},
		"after Disconnect": func(w *world, rw http.ResponseWriter) {
			rw.Header().Set("Content-Length", fmt.Sprint(len(sent12)))
			flush(rw, sent12[:5])
			_ = w.l.Disconnect(w.t.Context(), one)
			flush(rw, sent12[5:])
		},
	} {
		inFiles(t, func(w *world, p *peer) {
			w.gives = func(rw http.ResponseWriter, _ *http.Request) { gives(w, rw) }
			w.linksFor(p, 1)
			p.say(msg{"type": "file", "id": "f", "link": hashOf(1), "nonce": nonce})
			f := p.next()
			if name == "after Disconnect" && f.Do == "disconnect" {
				f = p.next()
			}
			if f.Status < 400 || w.stored != nil || w.fetched != 1 || strings.Contains(f.Body, host) {
				t.Errorf("%s: %+v, %d fetched, stored %v", name, f, w.fetched, w.stored)
			}
		})
	}
	for _, bad := range []string{"", "../../link/x", nonce + "\nx", nonce + "/../../x", strings.Repeat("0", 35) + "?"} {
		inFiles(t, func(w *world, p *peer) {
			w.linksFor(p, 1)
			if f := p.offer(hashOf(1), bad); f.Status < 400 || w.fetched != 0 {
				t.Errorf("the offer %q: %+v, %d fetched", bad, f, w.fetched)
			}
		})
	}
}

// A slow file holds the one place for 2 minutes at most, and nothing else waits for it.
func TestASlowFileEnds(t *testing.T) {
	inFiles(t, func(w *world, p *peer) {
		w.want = append(w.want, w.want[0])
		w.gives = func(rw http.ResponseWriter, r *http.Request) {
			rw.Header().Set("Content-Length", fmt.Sprint(len(sent12)))
			for i := range sent12 {
				_, _ = io.WriteString(rw, sent12[i:i+1])
				rw.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(15 * time.Second):
				}
			}
		}
		w.linksFor(p, 1, 2)
		start := time.Now()
		p.say(msg{"type": "file", "id": "slow", "link": hashOf(1), "nonce": nonce})
		if f := p.offer(hashOf(2), nonce); f.Status != 429 {
			t.Errorf("a second file meanwhile: %+v", f)
		}
		if f := p.ask(one, status); f.Status != 200 {
			t.Errorf("a question meanwhile: %+v", f)
		}
		time.Sleep(fileIn - time.Second) // sleep-ok: the bubble's virtual clock
		if f := p.next(); f.ID != "slow" || f.Status != 422 || w.stored != nil {
			t.Errorf("%+v, stored %v", f, w.stored)
		}
		if d := time.Since(start); d < fileIn || d > fileIn+time.Second {
			t.Errorf("ended after %v", d)
		}
		synctest.Wait()
		w.gives = nil
		if f := p.offer(hashOf(2), nonce); f.Status != 200 { // refused before it was looked at, so its link still works
			t.Errorf("the next file: %+v", f)
		}
	})
}

// 200 MB a day, counted before a file is fetched, whatever becomes of it, and over a restart.
func TestFilesADay(t *testing.T) {
	inFiles(t, func(w *world, p *peer) {
		w.want[0].Bytes = 20 << 20
		w.gives = func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(404) }
		offer := func(i int) sent {
			w.linksFor(p, i)
			f := p.offer(hashOf(i), nonce)
			time.Sleep(time.Minute) // sleep-ok: the bubble's virtual clock
			return f
		}
		for i := range 10 {
			if i == 5 {
				w.stop()
				w.start()
				p = w.link(one)
			}
			if f := offer(i); f.Status != 422 {
				t.Fatalf("file %d: %+v", i, f)
			}
		}
		if f := offer(10); f.Status != 409 || !strings.Contains(f.Body, "200 MB") || w.fetched != 10 {
			t.Errorf("over the limit: %+v, %d fetched", f, w.fetched)
		}
		time.Sleep(24 * time.Hour) // sleep-ok: the bubble's virtual clock
		w.gives = nil
		w.want[0].Bytes = int64(len(sent12))
		if f := offer(11); f.Status != 200 {
			t.Errorf("a day later: %+v", f)
		}
	})
}

func TestFilesLeaveNothingInTheLog(t *testing.T) {
	inFiles(t, func(w *world, p *peer) {
		w.linksFor(p, 1)
		w.gives = func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
		p.offer(hashOf(1), nonce)
		w.gives = nil
		w.linksFor(p, 2)
		p.offer(hashOf(2), nonce)
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, secret := range []string{secretOf(1), secretOf(2), hashOf(1), hashOf(2), nonce, "logo", canary, one, w.l.key.id, sent12} {
			if strings.Contains(w.logs, secret) {
				t.Errorf("%q is in the log:\n%s", secret, w.logs)
			}
		}
	})
}
