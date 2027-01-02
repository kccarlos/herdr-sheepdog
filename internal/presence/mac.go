package presence

import (
	"context"
	"regexp"
	"strconv"
	"time"
)

const ioreg = "/usr/sbin/ioreg"

var (
	// idleRe is the time since the last key or movement, in nanoseconds.
	idleRe = regexp.MustCompile(`(?m)^[\s|]*"HIDIdleTime" = (\d+)\s*$`)
	// lockedRe is either sign that the screen is locked.
	lockedRe = regexp.MustCompile(`"(?:IOConsoleLocked|CGSSessionScreenIsLocked)"\s*=\s*Yes`)
	// usersRe is the line of the logged-in users, userRe one of them.
	usersRe   = regexp.MustCompile(`(?m)^[\s|]*"IOConsoleUsers" = (.*)$`)
	userRe    = regexp.MustCompile(`\{[^{}]*\}`)
	consoleRe = regexp.MustCompile(`"kCGSSessionOnConsoleKey"\s*=\s*Yes`)
	userIDRe  = regexp.MustCompile(`"kCGSSessionUserIDKey"\s*=\s*(\d+)`)
)

func (r *Reader) mac(ctx context.Context) State {
	root, err := r.run(ctx, ioreg, "-n", "Root", "-d1")
	if err != nil {
		return Unknown
	}
	users := usersRe.FindStringSubmatch(root)
	if users == nil {
		return Unknown
	}
	if lockedRe.MatchString(root) || !r.atConsole(users[1]) {
		return Away
	}
	idle, err := r.run(ctx, ioreg, "-c", "IOHIDSystem", "-r", "-d", "1", "-k", "HIDIdleTime")
	if err != nil {
		return Unknown
	}
	m := idleRe.FindStringSubmatch(idle)
	if m == nil {
		return Unknown
	}
	ns, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return Unknown
	}
	if time.Duration(ns) >= Recent {
		return Away
	}
	return Here
}

// atConsole reports whether this user has the screen. After a fast user
// switch somebody else has it, and does not see what the agents here ask.
func (r *Reader) atConsole(users string) bool {
	for _, user := range userRe.FindAllString(users, -1) {
		if !consoleRe.MatchString(user) {
			continue
		}
		id := userIDRe.FindStringSubmatch(user)
		if id == nil || id[1] == strconv.Itoa(r.uid) {
			return true
		}
	}
	return false
}
