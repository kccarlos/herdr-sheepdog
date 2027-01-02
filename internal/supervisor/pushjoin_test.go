package supervisor

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/presence"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// phoneWorld is a runWorld whose finishes go through the real sender to one phone
// that wants every finish, and only while its owner is away from the computer.
type phoneWorld struct {
	*runWorld
	mu    sync.Mutex
	here  presence.State
	texts []string
}

// RoundTrip is Apple's server.
func (w *phoneWorld) RoundTrip(r *http.Request) (*http.Response, error) {
	var body struct {
		APS struct{ Alert struct{ Body string } }
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	w.mu.Lock()
	defer w.mu.Unlock()
	if r.Header.Get("apns-push-type") == "alert" {
		w.texts = append(w.texts, body.APS.Alert.Body)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

func (w *phoneWorld) want(when string, texts ...string) {
	w.t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Equal(w.texts, texts) {
		w.t.Errorf("%s: the phone got %q, want %q", when, w.texts, texts)
	}
}

// pass lets the time go by, and the sender looks each second of it.
func (w *phoneWorld) pass(by time.Duration) {
	for ; by > 0; by -= time.Second {
		w.tick(time.Second)
		time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
		synctest.Wait()
	}
}

func newPhoneWorld(t *testing.T) *phoneWorld {
	w := &phoneWorld{runWorld: newRunWorld(t), here: presence.Here}
	now := w.clock.Now()
	if _, err := w.store.Update(runPane, func(a *state.Agent) { a.CurrentTask, a.LastInteraction = "build it", &now }); err != nil {
		t.Fatal(err)
	}
	return w
}

// send runs the sender, which has to begin inside the bubble.
func (w *phoneWorld) send(t *testing.T) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(t.TempDir(), "AuthKey_TEST.p8")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := push.New(push.Config{KeyPath: key, KeyID: "KEYID12345", TeamID: "TEAM123456", Topic: "com.example.app",
		ProductionURL: "https://apple.test", SandboxURL: "https://apple.test", Client: &http.Client{Transport: w}, Now: w.clock.Now}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetHost(push.Host{
		NeedsYou: func(context.Context) int { return 0 }, Asks: w.sup.PushAsks, Question: w.sup.PushQuestion,
		FinishStands: w.sup.PushFinishStands, StillRuns: w.sup.PushStillRuns, CanTell: func(context.Context) bool { return true },
		Here: func(context.Context) presence.State { w.mu.Lock(); defer w.mu.Unlock(); return w.here },
	})
	if _, err := s.RegisterDevice(push.Registration{Token: strings.Repeat("a", 64), Environment: push.EnvProduction, DeviceID: "phone", When: push.WhenAway, Finishes: true}); err != nil {
		t.Fatal(err)
	}
	w.sup.cfg.Notifier = s
	go s.Run(t.Context())
}

// The supervisor and the sender together. You sit at the computer, your agent ends
// its turn and one of its commands runs on; it ends, Claude Code wakes the agent for
// a turn of its own, and then you leave. Catches a finish that the sender drops when
// that turn begins, while the supervisor takes it for told: no push ever came.
func TestOneFinishReachesThePhone(t *testing.T) {
	t.Run("you leave after the command ended", func(t *testing.T) {
		w := newPhoneWorld(t)
		synctest.Test(t, func(t *testing.T) {
			w.send(t)
			w.record(9)
			w.finish()
			w.pass(3 * time.Minute)
			w.want("you are there")
			w.work() // herdr sees it before the record says so
			w.pass(3 * time.Second)
			w.record(13)
			w.pass(20 * time.Second)
			w.record(14)
			w.finish()
			w.pass(20 * time.Second)
			w.want("still there")
			w.mu.Lock()
			w.here = presence.Away
			w.mu.Unlock()
			w.pass(6 * time.Second)
			w.want("you left", "auth finished. 2 commands still run.")
			w.record(19) // another ends
			w.work()
			w.pass(5 * time.Second)
			w.finish()
			w.pass(20 * time.Minute)
			w.want("and that is all", "auth finished. 2 commands still run.")
		})
	})
	t.Run("you gave it new work", func(t *testing.T) {
		w := newPhoneWorld(t)
		synctest.Test(t, func(t *testing.T) {
			w.send(t)
			w.record(9)
			w.finish()
			w.pass(time.Minute)
			w.record(20) // your next words
			w.transition(runPane, herdr.StateDone, herdr.StateWorking)
			w.pass(3 * time.Second)
			w.mu.Lock()
			w.here = presence.Away
			w.mu.Unlock()
			w.pass(20 * time.Second)
			w.want("its finish is old")
		})
	})
}
