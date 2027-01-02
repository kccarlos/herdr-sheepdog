package presence

import (
	"context"
	"strconv"
	"strings"
)

const loginctl = "loginctl"

// screens are this user's sessions at a screen of this computer. A login over
// ssh or on a text console is none: its IdleHint says "no" whatever happens.
func (r *Reader) screens(ctx context.Context) []map[string]string {
	user, err := r.run(ctx, loginctl, "show-user", strconv.Itoa(r.uid), "-p", "Sessions")
	if err != nil {
		return nil
	}
	ids := strings.Fields(fields(user)["Sessions"])
	if len(ids) == 0 {
		return nil
	}
	args := append([]string{"show-session"}, ids...)
	for _, p := range []string{"Type", "Seat", "Active", "IdleHint", "IdleSinceHint", "LockedHint"} {
		args = append(args, "-p", p)
	}
	out, err := r.run(ctx, loginctl, args...)
	if err != nil {
		return nil
	}
	var screens []map[string]string
	for block := range strings.SplitSeq(out, "\n\n") {
		if s := fields(block); (s["Type"] == "x11" || s["Type"] == "wayland") && s["Seat"] != "" {
			screens = append(screens, s)
		}
	}
	return screens
}

// linux believes the desktop: it sets IdleHint after its own idle time, which
// is the nearest there is to Recent. IdleSinceHint is the time of its last
// change; while it is 0 the desktop never set a hint (many window managers
// never do), and "not idle" then says nothing.
func (r *Reader) linux(ctx context.Context) State {
	state := Unknown
	for _, s := range r.screens(ctx) {
		switch {
		case s["LockedHint"] == "yes", s["IdleHint"] == "yes", s["Active"] == "no":
			state = Away
		case s["LockedHint"] != "no" || s["IdleHint"] != "no" || s["Active"] != "yes":
			// not understood
		case s["IdleSinceHint"] != "" && s["IdleSinceHint"] != "0":
			return Here
		}
	}
	return state
}
