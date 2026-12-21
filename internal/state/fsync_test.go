package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// TestPersistLatencyIsFast proves the default (full_fsync=false) persist
// path stays well under the 50ms budget. Before this change every
// mutation paid os.File.Sync, which on Darwin transparently upgrades to
// F_FULLFSYNC (~0.5s observed on this machine, per WP5); the plain
// per-write fsync used now (sync_unix.go) is orders of magnitude
// cheaper.
func TestPersistLatencyIsFast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	const n = 50
	start := time.Now()
	for i := 0; i < n; i++ {
		pane := fmt.Sprintf("w%d:p1", i)
		if _, _, err := s.Apply(tr(pane, "", herdr.StateIdle, t0)); err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	perCall := elapsed / n
	t.Logf("persist: %d calls in %s (%s/call)", n, elapsed, perCall)
	if perCall > 50*time.Millisecond {
		t.Errorf("persist too slow: %s/call, want < 50ms", perCall)
	}
}

// BenchmarkPersistDefault measures one Apply-triggered persist at a time
// (default, full_fsync=false).
func BenchmarkPersistDefault(b *testing.B) {
	path := filepath.Join(b.TempDir(), "state.json")
	s, err := Open(path, Options{})
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pane := fmt.Sprintf("w%d:p1", i)
		if _, _, err := s.Apply(tr(pane, "", herdr.StateIdle, t0)); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPersistFullFsync is the same, with the hardware-durable pass
// on (debounced, so back-to-back calls inside one fsyncDebounce window
// still pay for at most one fullSync).
func BenchmarkPersistFullFsync(b *testing.B) {
	path := filepath.Join(b.TempDir(), "state.json")
	s, err := Open(path, Options{FullFsync: true})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pane := fmt.Sprintf("w%d:p1", i)
		if _, _, err := s.Apply(tr(pane, "", herdr.StateIdle, t0)); err != nil {
			b.Fatal(err)
		}
	}
}

// TestFullFsyncCoalescesBurst proves that with Options.FullFsync a burst
// of Apply calls inside one fsyncDebounce window triggers exactly one
// durable fsync pass, not one per call, and that the on-disk table is
// complete (matches the final Apply) once that pass has run.
func TestFullFsyncCoalescesBurst(t *testing.T) {
	// The test holds the debounce timers and fires them itself, so the
	// result does not depend on how long the burst takes.
	var timers []func()
	origAfter := afterFunc
	afterFunc = func(_ time.Duration, f func()) *time.Timer {
		timers = append(timers, f)
		return time.NewTimer(time.Hour) // stopped by Close; never fires
	}
	t.Cleanup(func() { afterFunc = origAfter })
	fireAll := func() {
		for len(timers) > 0 {
			f := timers[0]
			timers = timers[1:]
			f()
		}
	}

	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path, Options{FullFsync: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	var count int32
	s.onFullSync = func() { atomic.AddInt32(&count, 1) }

	const n = 10
	for i := 0; i < n; i++ {
		pane := fmt.Sprintf("w%d:p1", i)
		if _, _, err := s.Apply(tr(pane, "", herdr.StateIdle, t0)); err != nil {
			t.Fatal(err)
		}
	}
	// The write+rename is never debounced, so the file already has every
	// row right away, before the durable-fsync debounce fires.
	if len(s.List()) != n {
		t.Fatalf("in-memory table has %d rows, want %d", len(s.List()), n)
	}
	assertFileHasRows(t, path, n)
	if got := atomic.LoadInt32(&count); got != 0 {
		t.Fatalf("fullSync ran %d times before the debounce window ended, want 0", got)
	}

	// The window ends: every timer the burst started fires.
	fireAll()
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Errorf("fullSync ran %d times for a %d-call burst, want exactly 1", got, n)
	}
	assertFileHasRows(t, path, n)

	// A change after the pass opens a new window with a pass of its own.
	if _, _, err := s.Apply(tr("w99:p1", "", herdr.StateIdle, t0)); err != nil {
		t.Fatal(err)
	}
	fireAll()
	if got := atomic.LoadInt32(&count); got != 2 {
		t.Errorf("fullSync ran %d times after one more call, want 2", got)
	}
}

// The debounce timer is real in production: with a short window, the
// pass runs by itself, without Close.
func TestFullFsyncTimerFires(t *testing.T) {
	origDebounce := fsyncDebounce
	fsyncDebounce = time.Millisecond
	t.Cleanup(func() { fsyncDebounce = origDebounce })

	s, err := Open(filepath.Join(t.TempDir(), "state.json"), Options{FullFsync: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ran := make(chan struct{}, 1)
	s.onFullSync = func() {
		select {
		case ran <- struct{}{}:
		default:
		}
	}
	if _, _, err := s.Apply(tr("w5:p1", "", herdr.StateIdle, t0)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the debounce timer never ran fullSync")
	}
}

// TestCloseFlushesPendingFullSync proves Close performs the debounced
// durable fsync immediately (synchronously) rather than waiting out the
// debounce window, and that a second Close is a safe no-op.
func TestCloseFlushesPendingFullSync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path, Options{FullFsync: true})
	if err != nil {
		t.Fatal(err)
	}
	var count int32
	s.onFullSync = func() { atomic.AddInt32(&count, 1) }

	if _, _, err := s.Apply(tr("w5:p1", "", herdr.StateIdle, t0)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Fatalf("fullSync ran %d times synchronously from Close, want 1", got)
	}
	assertFileHasRows(t, path, 1)

	// A second Close (and any further scheduling attempt) is a no-op.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Errorf("fullSync ran again on a second Close: %d", got)
	}
}

// TestCloseNoOpWithoutFullFsync proves Close is harmless when
// full_fsync is off (the default): no debounce timer was ever started.
func TestCloseNoOpWithoutFullFsync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Apply(tr("w5:p1", "", herdr.StateIdle, t0)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertFileHasRows(t, path, 1)
}

func assertFileHasRows(t *testing.T, path string, want int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var tbl Table
	if err := json.Unmarshal(data, &tbl); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if got := len(tbl.Agents); got != want {
		t.Fatalf("on-disk table has %d rows, want %d (data=%s)", got, want, data)
	}
}
