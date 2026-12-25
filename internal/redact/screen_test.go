package redact

import (
	"fmt"
	"strings"
	"testing"
)

var testMe = Me{Home: "/Users/alice", Names: []string{"alice", "Alice Quill", "Quill", "office-mac.local", "office-mac", "Alice's MacBook"}}

// screenSecrets are texts with one secret each; the keys are put together here
// so that no scanner takes them for real ones.
var screenSecrets = []struct{ name, before, secret string }{
	{"configured value", "saw ", "plum-Vex7-orchid-Quoz"},
	{"openai", "using ", "sk-" + "Jx7vQp2LmZ9wRt4KcB8nYd3F"},
	{"stripe", "using ", "sk_live_" + "Jx7vQp2LmZ9wRt4KcB8nYd3F"},
	{"github", "remote uses ", "ghp" + "_Jx7vQp2LmZ9wRt4KcB8nYd3FhG5sAq6X1uEo"},
	{"github fine", "remote uses ", "github" + "_pat_Jx7vQp2LmZ9wRt4KcB8nYd3F_hG5sAq6X1uEo"},
	{"google", "key ", "AIza" + "Jx7vQp2LmZ9wRt4KcB8nYd3FhG5sAq6X1uE"},
	{"aws", "id ", "AKIA" + "JXVQPLMZWRTKCBNY"},
	{"slack", "bot ", "xoxb" + "-7391845620-Jx7vQp2LmZ9wRt4K"},
	{"jwt", "cookie ", "eyJ" + "hbGciOiJx7vQp2.eyJzdWIiOiLmZ9wRt4.KcB8nYd3FhG5sAq6X1uE"},
	{"env line", "export DB_PASSWORD=", "wobblyfenceplank"},
	{"json", "{\"clientSecret\": \"", "wobblyfenceplank"},
	{"flag", "deploy --token ", "wobblyfenceplank"},
	{"header", "Authorization: Basic ", "d29iYmx5ZmVuY2VwbGFuaw"},
	{"curl user", "curl -u ", "wobbly:fenceplankquiver"},
	{"link query", "open https://files.example.com/", "get/wobblyfence?sig=plankquiver"},
	{"link user", "clone https://", "wobbly:fenceplank@"},
	{"no known kind", "id ", "Jx7vQp2LmZ9wRt4KcB8nYd3FhG5sAq6X"},
	{"e-mail", "author ", "wobbly.fence@plankquiver.example.com"},
	{"home folder", "open ", "/Users/alice"},
	{"another home folder", "open ", "/home/developer"},
	{"account", "run by ", "alice"},
	{"account in a folder name", "in -Users-", "alice"},
	{"computer", "on ", "office-mac.local"},
}

// leaks names a piece of secret, 5 letters long, that is still in out.
func leaks(out, secret string) string {
	flat := strings.Join(strings.Fields(strings.NewReplacer("│", "", "~", "").Replace(out)), "")
	for i := 0; i+5 <= len(secret); i++ {
		piece := secret[i : i+5]
		if piece != "/User" && piece != "Users" && piece != "sers/" && piece != "/home" && piece != "home/" && strings.Contains(flat, piece) {
			return piece
		}
	}
	return ""
}

func wrap(text string, width int, box bool) string {
	var rows []string
	for r := []rune(text); len(r) > 0; {
		n := min(width, len(r))
		row := string(r[:n])
		if box {
			row = fmt.Sprintf("│ %-*s │", width, row)
		}
		rows, r = append(rows, row), r[n:]
	}
	return strings.Join(rows, "\n")
}

// Every kind of secret is gone from a screen, on one row and cut by the
// screen's width at any place, plain and inside a box.
func TestScreenMasksSecretsAlsoWrapped(t *testing.T) {
	r := New("plum-Vex7-orchid-Quoz")
	for _, c := range screenSecrets {
		text := c.before + c.secret
		if out, _ := r.Screen("$ "+text+" \nnext", testMe); leaks(out, c.secret) != "" {
			t.Errorf("%s on one row: %q is left in %q", c.name, leaks(out, c.secret), out)
		}
		for width := 12; width < len(text); width++ {
			for _, box := range []bool{false, true} {
				if out, _ := r.Screen(wrap(text, width, box), testMe); leaks(out, c.secret) != "" {
					t.Errorf("%s, %d columns, box %v: %q is left in\n%s", c.name, width, box, leaks(out, c.secret), out)
				}
			}
		}
	}
}

// A private key can be longer than the screen: what is left of it goes, too.
func TestScreenMasksACutPrivateKey(t *testing.T) {
	begin, end := "-----BEGIN PRIVATE "+"KEY-----", "-----END PRIVATE "+"KEY-----"
	for name, text := range map[string]string{
		"whole":  "cat key\n" + begin + "\nwobblyfence\nplankquiver\n" + end + "\n$ ls",
		"top":    "cat key\n" + begin + "\nwobblyfence\nplankquiver",
		"bottom": "wobblyfence\nplankquiver\n" + end + "\n$ ls",
	} {
		out, _ := (*Redactor)(nil).Screen(text, Me{})
		if strings.Contains(out, "wobbly") || strings.Contains(out, "plank") {
			t.Errorf("%s: %q", name, out)
		}
	}
}

// What a maintainer needs to find the fault stays as it was.
func TestScreenKeepsTheRest(t *testing.T) {
	text := "╭──────────────────────────────╮\n│ Do you want to run this?     │\n╰──────────────────────────────╯\n" +
		"  npm install p-retry@6.2.0\n\n❯ 1. Yes\n  2. Yes, and don't ask again for npm install\n  3. No, and tell Claude what to do (esc)\n\n" +
		"  src/very/long/path/to/a/component/file_name.go:120\n- old := parse(token)\n+ new := parse(token)\n  esc to cancel · tab to amend"
	if out, parts := New("unrelated-value").Screen(text, testMe); out != text || len(parts) != 0 {
		t.Errorf("changed (%q):\n%s", parts, out)
	}
	if out, _ := New().Screen("https://example.com/a?b=c done", Me{}); out != "https://example.com/"+Mask+" done" {
		t.Errorf("link = %q", out)
	}
	if out, _ := New().Screen("in /Users/alice/src/app.go", testMe); out != "in ~/src/app.go" {
		t.Errorf("home = %q", out)
	}
}

// The end of a wrapped secret, read alone from the same screen, is known.
func TestScreenKnowsTheParts(t *testing.T) {
	r := New("plum-Vex7-orchid-Quoz")
	_, parts := r.Screen("echo plum-Vex7-or\nchid-Quoz", Me{})
	if out, _ := r.Screen("echo plum-Vex7-or chid-Quoz", Me{}, parts...); strings.Contains(out, "plum") || strings.Contains(out, "Quoz") {
		t.Errorf("command = %q", out)
	}
}
