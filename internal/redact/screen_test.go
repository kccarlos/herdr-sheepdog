package redact

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var testMe = Me{Home: "/Users/alice", Names: []string{"alice", "Alice Quill", "Quill", "office-mac.local", "office-mac", "Alice's MacBook"}}

// screenSecrets are texts with one secret each; the keys are put together here
// so that no scanner takes them for real ones.
var screenSecrets = []struct{ name, before, secret string }{
	{"configured value", "saw ", "plum-Vex7-orchid-Quoz"},
	{"openai", "using ", "sk-" + "Jx7vQp2LmZ9wRt4K"},
	{"stripe", "using ", "sk_live_" + "Jx7vQp2LmZ9w"},
	{"github", "remote uses ", "ghp" + "_Jx7vQp2LmZ9wRt4K"},
	{"github fine", "remote uses ", "github" + "_pat_Jx7vQp2LmZ9w"},
	{"google", "key ", "AIza" + "Jx7vQp2LmZ9wRt4K"},
	{"aws", "id ", "AKIA" + "JXVQPLMZWRTKCBNY"},
	{"slack", "bot ", "xoxb" + "-73918-Jx7vQp2LmZ"},
	{"jwt", "cookie ", "eyJ" + "hbGciOiJx7.eyJzdWIiO.KcB8nYd3"},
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

// labelled are more ways a secret stands on a screen, with it between « and ».
// Each stands alone on its row; the values are made up.
var labelled = []string{
	"Cookie: «session=wobblyfence; theme=plank»", "Set-Cookie: «connect.sid=s%3Awobblyfence»", "curl -b '«sid=wobblyfence»' x", "curl -b «sid=wobblyfence»",
	"DB_PASS=«wobblyfence»", "SMTP_PASS=«wobblyfence»", "MYSQL_PWD=«wobblyfence»", "PGPASSWORD=«wobblyfence» psql", "Server=db;Uid=me;Pwd=«wobblyfence;Port=1»",
	"SECRET_KEY_BASE=«wobblyfence»", "API_KEY_PROD=«wobblyfence»", "dbPassword: «\"wobbly, fence\"»,", "stripeSecretKey: «'wobblyfence'»", "\"pass\": «\"wobblyfence\"» }",
	"login --pass «wobblyfence»", "login --db-token-file «wobblyfence»", "{\\\"password\\\": \\\"«wobblyfence»\\\"}", "token => «'wobblyfence'»", "Password -> «wobblyfence»", "config[\"token\"] = «wobblyfence»",
	"<password>«wobblyfence»</password>", "<add key=\"DbPassword\" value=\"«wobblyfence»\"/>", "{\"name\": \"DB_TOKEN\", \"value\": \"«wobblyfence»\"}",
	"Proxy: Basic «d29iOmZlbmNl»", "\"auth\": \"«d29iYmx5OmZlbmNl»\"", "X-Auth: «wobblyfence»", "machine example.com login me password «wobblyfence»", "mysql -h db -p«wobblyfence» shop",
	"token：«wobblyfence»", "密码：«wobblyfence»", "数据库口令 = «wobblyfence»", "example.com/reset?tok=«wobblyfence»&x=«fenceplank»", "**Password:** «wobblyfence»",
	"PASSWORD=«wobbly&fence;plank}quiver'jib»", "DB_PASSWORD=«ab7&wobblyfence»", "DB_PASSWORD=«Xk9,wobblyfence»", "password=«ab1»", "Authorization: Digest «username=\"bob\", response=\"wobblyfence\"»",
	"TOKEN=«'wobbly'\\''fence'»", "password: \"«wobbly\\\"fence»\"", "passphrase: «wobbly fence plank quiver»",
	"see «ya29." + "a0Jx7vQp2LmZ9wRt4K»", "see «GOCSPX" + "-Jx7vQp2LmZ9wRt4KcB8n»", "see «SG" + ".Jx7vQp2LmZ9wRt4K.cB8nYd3FhG5sAq6X»", "see «7391845620:AA" + "Jx7vQp2LmZ9wRt4KcB8n»", "see «dop" + "_v1_7c9e6679f1b2c3d4»",
	"see «Jx7vQp2LmZ/wRt4KcB8n/Yd3FhG5sAq6X+uEoPz1»",
	"ssh «bob@buildhost»", "ssh «bob@203.0.113.7:/srv/plank»", "clone «git@github.com:acme/payroll.git»", "at «203.0.113.77» now", "at «203.0.113.77:8443»", "at «2001:db8::7c9e:6679»", "[«fe80::1c2d:3e4f»]", "on «Box.tail1234.ts.net»", "on «mini.local»",
	"curl --user «bob:wobblyfence» x", "curl --user=«bob:wobblyfence»", "curl -u «bob:wobblyfence»", "JWT=«wobblyfence»", "docker login -u me -p «wobblyfence» x", "sshpass -p «'wobbly fence'» ssh x", "sshpass -p«wobblyfence» x",
	"set -gx API_TOKEN «wobblyfence»", "ENV API_TOKEN «wobbly fence»", "setx DB_PASS_PROD «\"wobblyfence\"»",
	"your new password:\n\n  «wobblyfence»", "password:┃«wobblyfence»", "password=«wobbly»│«fence»", "password:→«wobblyfence»", "call «+41 44 555 01 77»", "call «(415) 555-0134»", "call «13800138000»",
}

// Nobody can list the names people give their secrets: a word in the name and
// what stands after it are enough, also where the screen cuts the value.
func TestScreenMasksLabelledSecrets(t *testing.T) {
	for _, c := range labelled {
		text := strings.NewReplacer("«", "", "»", "").Replace(c)
		var secrets []string
		for _, part := range strings.Split(c, "«")[1:] {
			secret, _, _ := strings.Cut(part, "»")
			secrets = append(secrets, secret)
		}
		before, _, _ := strings.Cut(c, "«")
		middle := len(before) + len(secrets[0])/2
		for _, screen := range []string{text + "\n\n", text[:middle] + "\n" + text[middle:] + "\n\n"} {
			out, _ := New().Screen(screen, Me{})
			for _, secret := range secrets {
				if left := leaks(out, strings.ReplaceAll(secret, " ", "")); left != "" {
					t.Errorf("%q is left of %q: %q", left, screen, out)
				}
			}
			if label := strings.Fields(before)[0]; strings.Contains(label, "=") && !strings.Contains(label, "?") && !strings.Contains(out, strings.TrimRight(label, "\"'")) {
				t.Errorf("the label of %q is gone: %q", screen, out)
			}
		}
	}
}

// A quote's or a comment's mark, a row's number and a \ at its end stand
// between the parts of a secret.
func TestScreenMasksASecretBehindRowMarks(t *testing.T) {
	one, two, three := "sk-"+"Jx7vQp2LmZ", "wobblyfence", "plankquiver"
	for _, screen := range []string{
		"> " + one + "\n> " + two + "\n> " + three, "12 " + one + "\n13 " + two + "\n14 " + three, " 9: " + one + "\n10: " + two + "\n11: " + three,
		"# " + one + "\n# " + two + "\n# " + three, "// " + one + "\n// " + two + "\n// " + three, one + "\\\n  " + two + "\\\n  " + three, one + "…\n" + two + "…\n" + three,
		"│ > " + one + " │\n│ > " + two + " │\n│ > " + three + " │",
	} {
		out, _ := New().Screen(screen, Me{})
		for _, part := range []string{one, two, three} {
			if left := leaks(out, part); left != "" {
				t.Errorf("%q is left of %q: %q", left, screen, out)
			}
		}
	}
}

// A file full of labels must not hold the daemon: eight times the text takes
// about eight times as long, not sixty-four.
func TestScreenTimeGrowsWithTheText(t *testing.T) {
	r := New()
	for _, word := range []string{"key", "密码", "key="} {
		took := func(size int) time.Duration {
			text, best := strings.Repeat(word, size/len(word)), time.Hour
			for range 5 { // the best of five: a busy machine must not decide
				start := time.Now()
				r.Screen(text, Me{})
				best = min(best, time.Since(start))
			}
			return best
		}
		if small, large := took(512), took(4<<10); large > 30*small {
			t.Errorf("%q: 512 B take %v, 4 KB %v", word, small, large)
		}
	}
}

// leaks names a piece of secret, 5 letters long, that is still in out.
func leaks(out, secret string) string {
	flat := strings.Join(strings.Fields(strings.NewReplacer("│", "", "~", "").Replace(out)), "")
	n := min(5, len(secret))
	for i := 0; i+n <= len(secret); i++ {
		piece := secret[i : i+n]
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
		t.Run(c.name, func(t *testing.T) {
			text := c.before + c.secret
			if out, _ := r.Screen("$ "+text+" \nnext", testMe); leaks(out, c.secret) != "" {
				t.Errorf("on one row: %q is left in %q", leaks(out, c.secret), out)
			}
			for width := 12; width < len(text); width++ {
				box := width%2 == 0
				if out, _ := r.Screen(wrap(text, width, box), testMe); leaks(out, c.secret) != "" {
					t.Errorf("%d columns, box %v: %q is left in\n%s", width, box, leaks(out, c.secret), out)
				}
			}
		})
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
		"  src/very/long/path/to/a/component/file_name.go:120\n  fix/keep-the-names-of-long-branches\n- old := parse(token)\n+ new := parse(token)\n  Press any key to go on\n  Tab key  next · key 2  back\n  Keyboard: ↑/↓ Navigate  enter Select\n" +
		"  at 12:30:45 on 2026-12-25, std::cout, settings.local.json, 1.2.3\n  esc to cancel · tab to amend"
	if out, parts := New("unrelated-value").Screen(text, testMe); out != text || len(parts) != 0 {
		t.Errorf("changed (%q):\n%s", parts, out)
	}
	if out, _ := New().Screen("https://example.com/a?b=c\n❯ 1. Yes\n  2. No", Me{}); out != "https://example.com/"+Mask+"\n❯ 1. Yes\n  2. No" {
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
