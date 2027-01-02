// Package presence answers one question: is somebody at this computer now? It
// is asked only while an alert waits for it (internal/push), so that a phone
// does not ring for what the user already sees.
//
// Only here, away or unknown leaves the package: no time, no name and no
// reason, and nothing is logged. Whatever is missing, slow or not understood
// is Unknown, which everybody treats as away: an alert too many is better than
// one that never came.
package presence

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// State is the answer. The zero value is Unknown.
type State int

// The answers.
const (
	Unknown State = iota
	Here          // unlocked, and used within Recent
	Away
)

const (
	// Recent is how long after the last key or movement the user is still here.
	Recent = 3 * time.Minute
	// limit is how long one answer may take, all its programs together.
	limit = 2 * time.Second
)

// Reader asks the system. The fields are replaced in tests.
type Reader struct {
	goos string
	uid  int
	// run is the output of one fixed program, without a shell.
	run func(ctx context.Context, name string, args ...string) (string, error)
}

// New reads this computer.
func New() *Reader {
	return &Reader{goos: runtime.GOOS, uid: os.Getuid(), run: output}
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed programs and arguments
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	return string(out), err
}

// Now reports whether somebody is here.
func (r *Reader) Now(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	state := Unknown
	switch r.goos {
	case "darwin":
		state = r.mac(ctx)
	case "linux":
		state = r.linux(ctx)
	}
	if ctx.Err() != nil {
		return Unknown
	}
	return state
}

// CanTell reports whether this computer has what Now needs: on Linux a screen
// that the user is logged in at. It does not ask whether anybody is there.
func (r *Reader) CanTell(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	switch r.goos {
	case "darwin":
		return true // ioreg is part of macOS
	case "linux":
		return len(r.screens(ctx)) > 0
	}
	return false
}

// fields are the "Key=value" lines of one block of loginctl's output.
func fields(block string) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(block) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			out[k] = v
		}
	}
	return out
}
