package cli

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"time"
)

// UsageWindow is one limit of the user's own subscription: how much of it is
// left and when it starts again. Minutes is its length (300 is Claude Code's
// 5 hours, 10080 a week); Model is the one model it is for, "" for all. AsOf is
// when the number was true, zero for now.
type UsageWindow struct {
	Minutes  int       `json:"minutes"`
	Model    string    `json:"model,omitempty"`
	Left     int       `json:"left"`
	ResetsAt time.Time `json:"resets_at"`
	AsOf     time.Time `json:"as_of,omitzero"`
}

const (
	usageTimeout  = 15 * time.Second
	usageMaxBytes = 256 << 10
)

// claudeUsageArgs ask Claude Code for its own /usage report: no model runs, no
// session is kept, and neither the user's hooks nor a project's settings do
// anything (code.claude.com/docs/en/agent-sdk/typescript#sdkusagereport).
var claudeUsageArgs = []string{
	"-p", "/usage",
	"--output-format", "stream-json", "--verbose",
	"--no-session-persistence",
	"--strict-mcp-config",
	"--tools", "",
	"--setting-sources", "user",
	"--settings", `{"disableAllHooks":true}`,
}

// Usage asks backend what is left of the user's subscription. Claude Code
// fetches it itself, with its own sign-in; Codex is not run (codexusage.go). nil
// means not known: another backend, not signed in with a plan, an older Claude
// Code, a failed run. The log says only that it was asked, never a number.
func (r *Runner) Usage(ctx context.Context, backend Backend) []UsageWindow {
	if backend == Codex {
		start := time.Now()
		windows := codexUsage(codexSessions())
		r.cfg.Log.Log("cli", "cli.usage", "", map[string]any{
			"backend": string(backend), "dur_ms": time.Since(start).Milliseconds(), "known": len(windows) > 0,
		})
		return windows
	}
	if backend != Claude || !r.det.Claude {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	start := time.Now()
	argv := append([]string{r.cfg.ClaudeBin}, claudeUsageArgs...)
	res := runCommand(ctx, argv, os.TempDir(), usageMaxBytes, r.cfg.WithholdEnv)
	var windows []UsageWindow
	if res.Exit == 0 && !res.Killed {
		windows = parseClaudeUsage(res.Stdout)
	}
	r.cfg.Log.Log("cli", "cli.usage", "", map[string]any{
		"backend": string(backend), "exit": res.Exit, "killed": res.Killed, "dur_ms": time.Since(start).Milliseconds(), "known": len(windows) > 0,
	})
	return windows
}

// claudeLimit is a row of usage_report.rate_limits.limits. Its shape may
// change: a row that does not read as expected is left out.
type claudeLimit struct {
	Kind     string    `json:"kind"`
	Percent  *float64  `json:"percent"`
	ResetsAt time.Time `json:"resets_at"`
	Scope    *struct {
		Model *struct {
			DisplayName string `json:"display_name"`
		} `json:"model"`
		Surface json.RawMessage `json:"surface"`
	} `json:"scope"`
}

func parseClaudeUsage(stdout string) []UsageWindow {
	var out []UsageWindow
	for line := range strings.Lines(stdout) {
		var msg struct {
			Report struct {
				RateLimits struct {
					Limits []json.RawMessage `json:"limits"`
				} `json:"rate_limits"`
			} `json:"usage_report"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil {
			continue
		}
		for _, raw := range msg.Report.RateLimits.Limits {
			var l claudeLimit
			if json.Unmarshal(raw, &l) != nil {
				continue
			}
			if w, ok := l.window(); ok {
				out = append(out, w)
			}
		}
	}
	return out
}

func (l claudeLimit) window() (UsageWindow, bool) {
	if l.Percent == nil || *l.Percent < 0 || *l.Percent > 100 || l.ResetsAt.IsZero() {
		return UsageWindow{}, false
	}
	w := UsageWindow{Left: 100 - int(math.Round(*l.Percent)), ResetsAt: l.ResetsAt}
	switch l.Kind {
	case "session":
		w.Minutes = 5 * 60
	case "weekly_all":
		w.Minutes = 7 * 24 * 60
	case "weekly_scoped":
		if l.Scope == nil || l.Scope.Model == nil || l.Scope.Model.DisplayName == "" || hasValue(l.Scope.Surface) {
			return UsageWindow{}, false
		}
		w.Minutes, w.Model = 7*24*60, l.Scope.Model.DisplayName
	default:
		return UsageWindow{}, false
	}
	return w, true
}

func hasValue(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }
