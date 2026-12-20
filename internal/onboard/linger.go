package onboard

import (
	"fmt"
	"os/exec"
	"os/user"
	"strings"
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

// SystemLinger asks systemd whether lingering is on for the current user.
// An error (no loginctl, no systemd session) means it could not tell.
func SystemLinger() (on bool, name string, err error) {
	u, err := user.Current()
	if err != nil {
		return false, "", err
	}
	out, err := exec.Command("loginctl", "show-user", u.Username, "-p", "Linger", "--value").Output()
	if err != nil {
		return false, u.Username, err
	}
	on, err = ParseLinger(string(out))
	return on, u.Username, err
}
