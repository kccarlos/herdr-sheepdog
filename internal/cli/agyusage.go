package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Antigravity does not say what is left of its plans, but CodexBar's command
// line does when it is installed: `codexbar usage --provider antigravity --json`
// asks agy's own quota summary with agy's own sign-in and starts no model. The
// factory reads Claude Code's and Codex's limits from it too.

// Agy is not a Backend that Runner can ask a question; only Usage knows it.
const Agy Backend = "agy"

const codexBarBin = "codexbar"

var agyUsageArgs = []string{"usage", "--provider", "antigravity", "--json"}

// QuotaWindow is one limit as CodexBar says it. Family ("gemini" or "3p") and
// Group, its name for people, are Antigravity's: it has limits of its own for
// each group of models. Reset is zero when it was not said.
type QuotaWindow struct {
	Minutes int
	Left    int
	Reset   time.Time
	Family  string
	Group   string
}

// Quota is what CodexBar says of one provider. At is when that was true.
type Quota struct {
	At      time.Time
	Windows []QuotaWindow
}

type codexBarWindow struct {
	UsedPercent   *float64 `json:"usedPercent"`
	WindowMinutes int      `json:"windowMinutes"`
	ResetsAt      string   `json:"resetsAt"`
}

func (w *codexBarWindow) quota() (QuotaWindow, bool) {
	if w == nil || w.UsedPercent == nil || math.IsNaN(*w.UsedPercent) || math.IsInf(*w.UsedPercent, 0) {
		return QuotaWindow{}, false
	}
	reset, _ := time.Parse(time.RFC3339Nano, w.ResetsAt)
	return QuotaWindow{Minutes: w.WindowMinutes, Left: max(0, min(100, int(math.Round(100-*w.UsedPercent)))), Reset: reset}, true
}

func antigravityFamily(s string) string {
	if low := strings.ToLower(s); strings.Contains(low, "gemini") {
		return "gemini"
	} else if strings.Contains(low, "3p") || strings.Contains(low, "claude") || strings.Contains(low, "gpt") {
		return "3p"
	}
	return ""
}

// ParseCodexBar reads `codexbar usage --provider <p> --json`. It reports false
// when there is no number in it. The account it names is not read.
func ParseCodexBar(provider, stdout string) (Quota, bool) {
	var entries []struct {
		Provider         string            `json:"provider"`
		RateWindowLabels map[string]string `json:"rateWindowLabels"`
		Usage            *struct {
			UpdatedAt          string
			Primary, Secondary *codexBarWindow
			ExtraRateWindows   []struct {
				ID, Title string
				Window    *codexBarWindow
			}
		}
	}
	if json.Unmarshal([]byte(stdout), &entries) != nil {
		return Quota{}, false
	}
	for _, ent := range entries {
		if !strings.EqualFold(ent.Provider, provider) || ent.Usage == nil {
			continue
		}
		var q Quota
		q.At, _ = time.Parse(time.RFC3339Nano, ent.Usage.UpdatedAt)
		named := []struct {
			label string
			raw   *codexBarWindow
		}{{ent.RateWindowLabels["primary"], ent.Usage.Primary}, {ent.RateWindowLabels["secondary"], ent.Usage.Secondary}}
		if !strings.EqualFold(provider, "antigravity") {
			for _, n := range named {
				if w, ok := n.raw.quota(); ok {
					q.Windows = append(q.Windows, w)
				}
			}
		} else {
			groups := map[string]string{} // the names people see, by family
			for _, n := range named {
				if fam := antigravityFamily(n.label); fam != "" && groups[fam] == "" {
					groups[fam] = groupName(n.label)
				}
			}
			for _, extra := range ent.Usage.ExtraRateWindows {
				if w, ok := extra.Window.quota(); ok {
					w.Family = cmp.Or(antigravityFamily(extra.ID), antigravityFamily(extra.Title))
					w.Group = cmp.Or(groups[w.Family], groupName(extra.Title))
					q.Windows = append(q.Windows, w)
				}
			}
			extras := len(q.Windows)
			for _, n := range named { // the same limits again, one of each group
				w, ok := n.raw.quota()
				w.Family, w.Group = antigravityFamily(n.label), groupName(n.label)
				if ok && !slices.ContainsFunc(q.Windows[:extras], func(have QuotaWindow) bool {
					return w.Family != "" && have.Family == w.Family || have.Group == w.Group || have.Minutes == w.Minutes && have.Reset.Equal(w.Reset) && have.Left == w.Left
				}) {
					q.Windows = append(q.Windows, w)
				}
			}
		}
		if len(q.Windows) > 0 {
			return q, true
		}
	}
	return Quota{}, false
}

// groupName is the group in a name of CodexBar: "Gemini" of "Gemini Models"
// and of "Gemini weekly".
func groupName(s string) string {
	words := strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s))
	for len(words) > 1 && slices.Contains([]string{"models", "weekly", "5-hour", "week", "session"}, strings.ToLower(words[len(words)-1])) {
		words = words[:len(words)-1]
	}
	name := []rune(strings.Join(words, " "))
	return strings.TrimSpace(string(name[:min(len(name), 40)]))
}

// agyUsage runs CodexBar. Without it nothing is known, and that is no error.
func (r *Runner) agyUsage(ctx context.Context) ([]UsageWindow, error) {
	if !onPath(codexBarBin) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	start := time.Now()
	res := runCommand(ctx, append([]string{codexBarBin}, agyUsageArgs...), os.TempDir(), usageMaxBytes, r.cfg.WithholdEnv)
	var q Quota
	if res.Exit == 0 && !res.Killed {
		q, _ = ParseCodexBar("antigravity", res.Stdout)
	}
	var windows []UsageWindow
	for _, w := range q.Windows {
		windows = append(windows, UsageWindow{Minutes: w.Minutes, Group: w.Group, Left: w.Left, ResetsAt: w.Reset, AsOf: q.At})
	}
	r.cfg.Log.Log("cli", "cli.usage", "", map[string]any{
		"backend": string(Agy), "exit": res.Exit, "killed": res.Killed, "dur_ms": time.Since(start).Milliseconds(), "known": len(windows) > 0,
	})
	if len(windows) == 0 {
		return nil, ErrUsage
	}
	return windows, nil
}
