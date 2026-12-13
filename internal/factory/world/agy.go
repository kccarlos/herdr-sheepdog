package world

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// AgyCLI names Antigravity CLI in a run record or candidate.
const (
	AgyCLI           = "agy"
	agyHistoryScript = `f="$HOME/.gemini/antigravity-cli/history.jsonl"; [ -f "$f" ] && [ ! -L "$f" ] || exit 0; if [ -n "$1" ] && d=$(cd "$1" 2>/dev/null && pwd -P); then printf '%s\n' "$d"; else printf '%s\n' "$1"; fi; tail -n 200 "$f"`
)

// AgyArgv returns the launch argv for agy without GEMINI_API_KEY.
func AgyArgv(model, session, prompt string) []string {
	if model, session = strings.TrimSpace(model), strings.TrimSpace(session); model == "" {
		return nil
	}
	argv := []string{"env", "-u", "GEMINI_API_KEY", AgyCLI, "--model", model, "--dangerously-skip-permissions"}
	if session != "" {
		argv = append(argv, "--conversation", session)
	}
	if prompt != "" {
		argv = append(argv, "-i="+prompt)
	}
	return argv
}

// agyFetchOnlySSH lets git use ssh only to fetch: the remote command (ssh's
// last argument) must be upload-pack or upload-archive with no shell
// metacharacters, so no receive-pack spelling or chained command gets through.
const agyFetchOnlySSH = `f() { for c; do :; done; case "$c" in *[';&|` + "`$<>()\n" + `']*) ;; "git-upload-pack "*|"git upload-pack "*|"git-upload-archive "*|"git upload-archive "*) exec ssh "$@";; esac; echo "sheepdog: reviewers cannot push; ssh is for fetch only" >&2; exit 1; }; f`

// agyNoGitHubWrites is the env(1) part that keeps a read-only agy run from
// writing to GitHub: gh gets a token that cannot work (an env token wins over
// a keychain login, which an empty GH_CONFIG_DIR alone does not hide), git
// uses ssh only to fetch (agyFetchOnlySSH, whatever the URL, pushurl or
// receive-pack name) and rewrites
// https pushes to a scheme that cannot work; an explicit https pushurl gets
// no credentials (helpers cleared, gh's own helper too, no prompt).
// Local-path pushes still work, so project tests that push to a temporary
// bare repo pass under review. It stops accidental and prompt-driven pushes,
// not a deliberate undo (unset env, git -c, ssh by hand).
var agyNoGitHubWrites = []string{
	"-u", "GITHUB_TOKEN", "-u", "GH_ENTERPRISE_TOKEN", "-u", "GITHUB_ENTERPRISE_TOKEN",
	"GH_TOKEN=sheepdog-reviewer-no-token", "GH_CONFIG_DIR=/var/empty", "GIT_TERMINAL_PROMPT=0", "GIT_SSH_VARIANT=ssh",
	"GIT_SSH_COMMAND=" + agyFetchOnlySSH,
	"GIT_CONFIG_COUNT=3",
	"GIT_CONFIG_KEY_0=url.sheepdog-reviewer-no-push://.pushInsteadOf", "GIT_CONFIG_VALUE_0=https://",
	"GIT_CONFIG_KEY_1=url.sheepdog-reviewer-no-push://.pushInsteadOf", "GIT_CONFIG_VALUE_1=http://",
	"GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=",
}

// AgyReviewerArgv returns the launch argv for a read-only agy run (reviewer,
// retro, plan reviewer): a fresh AgyArgv that cannot write to GitHub.
func AgyReviewerArgv(model string) []string {
	argv := AgyArgv(model, "", "")
	if argv == nil {
		return nil
	}
	return slices.Concat(argv[:3], agyNoGitHubWrites, argv[3:])
}

// ArgvCLI returns the executable basename in argv after env/-u/K=V wrappers.
func ArgvCLI(argv []string) string {
	for i := 0; i < len(argv); i++ {
		if a := argv[i]; a == "-u" && i+1 < len(argv) {
			i++
		} else if (i != 0 || filepath.Base(a) != "env") && (!strings.Contains(a, "=") || strings.HasPrefix(a, "-")) {
			return filepath.Base(a)
		}
	}
	return ""
}

// agyEarlyAuth reports agy's brief startup blocked/auth check inside start_minutes.
func agyEarlyAuth(rec flow.RunRecord, t hc.Terminal) bool {
	s := t.Status
	if rec.State != flow.PhaseStarting || s == nil || s.State != "blocked" || deref(s.Kind) != "auth" || (rec.CLI != AgyCLI && s.App != "antigravity") {
		return false
	}
	start, at := rec.StartedAt, time.Now()
	if start.IsZero() && rec.CreatedMS > 0 {
		start = time.UnixMilli(int64(rec.CreatedMS))
	}
	if ms := deref(t.StatusMS); ms > 0 && time.UnixMilli(int64(ms)).After(at) {
		at = time.UnixMilli(int64(ms))
	}
	return !start.IsZero() && at.Sub(start) < time.Duration(flow.DefaultSettings().StartMinutes)*time.Minute
}

// agySession reads the worker's conversation id from agy's history.jsonl via herdr-core.
func agySession(ctx context.Context, client *hc.Client, cwd string, started time.Time) string {
	if cwd = strings.TrimSpace(cwd); client == nil || cwd == "" || started.IsZero() {
		return ""
	}
	sec := 5.0
	res, err := client.Exec(ctx, hc.ExecParams{Argv: []string{"sh", "-c", agyHistoryScript, "sh", cwd}, Timeout: &sec})
	canon, rest, ok := strings.Cut(string(res.Stdout), "\n")
	if err != nil || res.TimedOut || (res.Code != nil && *res.Code != 0) || !ok {
		return ""
	}
	wantA, wantB, since, id := filepath.Clean(cwd), filepath.Clean(strings.TrimSpace(canon)), started.Truncate(time.Millisecond), ""
	for ln := range strings.Lines(rest) {
		var e struct {
			Timestamp                 int64
			Workspace, ConversationID string
		}
		if json.Unmarshal([]byte(ln), &e) != nil || !codexIDRe.MatchString(e.ConversationID) ||
			e.Timestamp <= 0 || time.UnixMilli(e.Timestamp).Before(since) || e.Workspace == "" ||
			(filepath.Clean(e.Workspace) != wantA && filepath.Clean(e.Workspace) != wantB) {
			continue
		}
		if id != "" && id != e.ConversationID {
			return ""
		}
		id = e.ConversationID
	}
	return id
}

func isRuleLine(ln string) bool {
	return strings.HasPrefix(strings.TrimSpace(ln), "────────") && strings.Trim(strings.TrimSpace(ln), "─") == ""
}
func isAgyPromptLine(ln string) bool {
	return ln == ">" || strings.HasPrefix(ln, "> ") || strings.HasPrefix(ln, ">\t") || strings.HasPrefix(ln, ">\u00a0")
}
func isAgyBlockHeader(ln string) bool {
	return strings.HasPrefix(ln, "▸") || strings.HasPrefix(ln, "●")
}

func agyInputAnchor(lines []string) int {
	seenClose := false
	for i := len(lines) - 1; i >= max(0, len(lines)-screenTailLines); i-- {
		if isAgyBlockHeader(lines[i]) {
			return -1
		}
		if isRuleLine(lines[i]) {
			seenClose = true
		} else if seenClose && i > 0 && isAgyPromptLine(lines[i]) && isRuleLine(lines[i-1]) {
			return i - 1
		}
	}
	return -1
}
