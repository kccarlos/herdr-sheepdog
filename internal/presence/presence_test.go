package presence

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fake answers by the first argument that tells the calls apart.
func fake(goos string, out map[string]string, slow bool) *Reader {
	return &Reader{goos: goos, uid: 501, run: func(ctx context.Context, name string, args ...string) (string, error) {
		if slow {
			<-ctx.Done()
			return "", ctx.Err()
		}
		for key, text := range out {
			if strings.Contains(name+" "+strings.Join(args, " "), key) {
				return text, nil
			}
		}
		return "", errors.New("not there")
	}}
}

// What ioreg prints. The locked values were recorded on macOS 27.3.1 with
// nobody there; an unlocked Mac was not recorded, so "unlocked" is what is
// left when the keys that say locked are absent or No.
const (
	idleLong = `+-o IOHIDSystem  <class IOHIDSystem, id 0x100000a1b, registered, matched, active, busy 0 (0 ms), retain 40>
    {
      "HIDIdleTime" = 333204007713958
    }
`
	rootLocked = `+-o Root  <class IORegistryEntry, id 0x100000100, retain 30>
    {
      "IOConsoleLocked" = Yes
      "IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes,"kCGSSessionUserIDKey"=501,"CGSSessionScreenIsLocked"=Yes,"CGSSessionScreenLockedTime"=1798000000})
    }
`
	rootOpen = `+-o Root  <class IORegistryEntry, id 0x100000100, retain 30>
    {
      "IOConsoleLocked" = No
      "IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes,"kCGSSessionUserIDKey"=501})
    }
`
)

func idle(d time.Duration) string {
	return strings.Replace(idleLong, "333204007713958", strconv.FormatInt(int64(d), 10), 1)
}

func TestMac(t *testing.T) {
	for _, c := range []struct {
		name, root, idle string
		want             State
	}{
		{"locked, nobody there", rootLocked, idleLong, Away},
		{"locked a moment ago", rootLocked, idle(time.Second), Away},
		{"only the session says locked", strings.Replace(rootLocked, `"IOConsoleLocked" = Yes`, `"IOConsoleLocked" = No`, 1), idle(time.Second), Away},
		{"only the console says locked", strings.Replace(rootOpen, `"IOConsoleLocked" = No`, `"IOConsoleLocked" = Yes`, 1), idle(time.Second), Away},
		{"in use", rootOpen, idle(time.Second), Here},
		{"in use, without IOConsoleLocked", strings.Replace(rootOpen, `"IOConsoleLocked" = No`, "", 1), idle(time.Second), Here},
		{"open, not used for 3 minutes", rootOpen, idle(Recent), Away},
		{"somebody else has the screen", strings.Replace(rootOpen, "=501", "=502", 1), idle(time.Second), Away},
		{"nobody is logged in at the screen", strings.Replace(rootOpen, "ConsoleKey\"=Yes", "ConsoleKey\"=No", 1), idle(time.Second), Away},
		{"no users line", `"IOConsoleLocked" = No`, idle(time.Second), Unknown},
		{"no idle time", rootOpen, "{}", Unknown},
		{"idle time too large to read", rootOpen, strings.Replace(idleLong, "333204007713958", "99999999999999999999", 1), Unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := fake("darwin", map[string]string{"IOHIDSystem": c.idle, "Root": c.root}, false)
			if got := r.Now(context.Background()); got != c.want {
				t.Errorf("Now = %v, want %v", got, c.want)
			}
		})
	}
}

func TestLinux(t *testing.T) {
	session := func(kind, seat, active, idle, since, locked string) string {
		return "Type=" + kind + "\nSeat=" + seat + "\nActive=" + active + "\nIdleHint=" + idle + "\nIdleSinceHint=" + since + "\nLockedHint=" + locked + "\n"
	}
	// Recorded on a server over ssh: IdleHint=no proves nothing for a tty.
	ssh := session("tty", "", "yes", "no", "0", "no")
	for _, c := range []struct {
		name, sessions string
		want           State
		can            bool
	}{
		{"a server over ssh", ssh, Unknown, false},
		{"a text console", session("tty", "seat0", "yes", "no", "1798000000000000", "no"), Unknown, false},
		{"a remote desktop without a seat", session("x11", "", "yes", "no", "1798000000000000", "no"), Unknown, false},
		{"in use", session("wayland", "seat0", "yes", "no", "1798000000000000", "no"), Here, true},
		{"in use, and a login over ssh", ssh + "\n" + session("x11", "seat0", "yes", "no", "1798000000000000", "no"), Here, true},
		{"idle", session("wayland", "seat0", "yes", "yes", "1798000000000000", "no"), Away, true},
		{"locked", session("wayland", "seat0", "yes", "no", "1798000000000000", "yes"), Away, true},
		{"somebody else has the screen", session("wayland", "seat0", "no", "no", "1798000000000000", "no"), Away, true},
		{"a desktop that never set a hint", session("wayland", "seat0", "yes", "no", "0", "no"), Unknown, true},
		{"no locked hint", strings.Replace(session("wayland", "seat0", "yes", "no", "1798000000000000", "no"), "LockedHint=no\n", "", 1), Unknown, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := fake("linux", map[string]string{"show-user 501": "Sessions=3 c1\n", "show-session 3 c1": c.sessions}, false)
			if got := r.Now(context.Background()); got != c.want {
				t.Errorf("Now = %v, want %v", got, c.want)
			}
			if got := r.CanTell(context.Background()); got != c.can {
				t.Errorf("CanTell = %v, want %v", got, c.can)
			}
		})
	}
}

// A program that is missing, hangs or is not known must never hold an alert.
//
// slow: the real limit of 2 s is what is tested.
func TestNoAnswerIsUnknown(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if got := fake(goos, nil, false).Now(context.Background()); got != Unknown {
			t.Errorf("%s without its program = %v", goos, got)
		}
	}
	start := time.Now()
	if got := fake("darwin", nil, true).Now(context.Background()); got != Unknown {
		t.Errorf("a slow answer = %v", got)
	}
	if took := time.Since(start); took > limit+time.Second {
		t.Errorf("it took %v, more than %v", took, limit)
	}
}
