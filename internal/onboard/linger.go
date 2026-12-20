package onboard

import (
	"context"
	"fmt"
	"os/exec"
	"os/user"
	"strings"
	"time"
)

// ParseLinger reads the output of `loginctl show-user <user> -p Linger
// --value`: "yes" or "no".
func ParseLinger(out string) (bool, error) {
	switch strings.TrimSpace(out) {
	case "yes":
		return true, nil
	case "no":
		return false, nil
	}
	return false, fmt.Errorf("unexpected loginctl output %q", strings.TrimSpace(out))
}

// lingerTimeout bounds the loginctl call: a stuck dbus must not hang
// doctor or report.
const lingerTimeout = 3 * time.Second

// SystemLinger asks systemd whether lingering is on for the current user.
// An error (no loginctl, no systemd session, a timeout) means it could not
// tell.
func SystemLinger(ctx context.Context) (on bool, name string, err error) {
	return systemLinger(ctx, lingerTimeout, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).Output()
	})
}

// systemLinger is SystemLinger with the command runner and the timeout
// injected.
func systemLinger(ctx context.Context, timeout time.Duration, run func(ctx context.Context, name string, args ...string) ([]byte, error)) (on bool, name string, err error) {
	u, err := user.Current()
	if err != nil {
		return false, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := run(ctx, "loginctl", "show-user", u.Username, "-p", "Linger", "--value")
	if err != nil {
		return false, u.Username, err
	}
	on, err = ParseLinger(string(out))
	return on, u.Username, err
}
