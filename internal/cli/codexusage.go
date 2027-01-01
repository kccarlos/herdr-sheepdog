package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// What is left of a Codex plan, without running Codex: with each answer Codex
// writes the limits the service sent into its session record, as an event_msg
// line of type token_count with rate_limits {limit_id, primary, secondary}
// (openai/codex, codex-rs/protocol/src/protocol.rs: TokenCountEvent,
// RateLimitSnapshot, RateLimitWindow).

const (
	// codexUsageFiles and codexUsageTail bound one look: so many of the records
	// written last, and so much of the end of each.
	codexUsageFiles = 5
	codexUsageTail  = 1 << 20
)

// codexSessions is where Codex keeps its records, "" when not known.
func codexSessions() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(user, ".codex")
	}
	return filepath.Join(home, "sessions")
}

// codexUsage is what the newest token_count below dir says; nil when there is
// none, or it has no limits: Codex is signed in with an API key then. Each
// window says when that was. Nothing else of a record is kept.
func codexUsage(dir string) []UsageWindow {
	type record struct {
		path    string
		written time.Time
	}
	var records []record
	paths, _ := filepath.Glob(filepath.Join(dir, "*", "*", "*", "rollout-*.jsonl"))
	for _, p := range paths {
		// By when it was written: a session opened again stays in its old folder.
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			records = append(records, record{p, st.ModTime()})
		}
	}
	slices.SortFunc(records, func(a, b record) int { return b.written.Compare(a.written) })
	var newest codexLimits
	for _, rec := range records[:min(len(records), codexUsageFiles)] {
		if !rec.written.After(newest.at) {
			break // nothing in it can be newer
		}
		if l, ok := lastCodexLimits(rec.path); ok && l.at.After(newest.at) {
			newest = l
		}
	}
	return newest.windows()
}

type codexLimits struct {
	at                 time.Time
	primary, secondary *codexWindow
}

type codexWindow struct {
	UsedPercent   *float64 `json:"used_percent"`
	WindowMinutes int      `json:"window_minutes"`
	// ResetsAt is in Unix seconds. Codex 0.41 to 0.46 wrote the seconds until
	// then instead (the same file at rust-v0.46.0); 0.40 wrote no time at all.
	ResetsAt        int64  `json:"resets_at"`
	ResetsInSeconds *int64 `json:"resets_in_seconds"`
}

// lastCodexLimits reads the end of a record backwards to its last token_count.
func lastCodexLimits(path string) (codexLimits, bool) {
	f, err := os.Open(path)
	if err != nil {
		return codexLimits{}, false
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return codexLimits{}, false
	}
	tail, err := io.ReadAll(io.NewSectionReader(f, max(0, st.Size()-codexUsageTail), codexUsageTail))
	if err != nil {
		return codexLimits{}, false
	}
	for len(tail) > 0 {
		at := bytes.LastIndexByte(tail, '\n') + 1
		line := tail[at:]
		tail = tail[:max(0, at-1)]
		if !bytes.Contains(line, []byte(`"token_count"`)) {
			continue
		}
		var msg struct {
			Timestamp time.Time `json:"timestamp"`
			Type      string    `json:"type"`
			Payload   struct {
				Type       string `json:"type"`
				RateLimits struct {
					LimitID   string       `json:"limit_id"`
					Primary   *codexWindow `json:"primary"`
					Secondary *codexWindow `json:"secondary"`
				} `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &msg) != nil || msg.Type != "event_msg" || msg.Payload.Type != "token_count" || msg.Timestamp.IsZero() {
			continue
		}
		l := msg.Payload.RateLimits
		if l.LimitID != "" && l.LimitID != "codex" {
			continue // the limit of one feature or model, written right after the plan's
		}
		return codexLimits{msg.Timestamp, l.Primary, l.Secondary}, true
	}
	return codexLimits{}, false
}

func (l codexLimits) windows() []UsageWindow {
	var out []UsageWindow
	for _, w := range []*codexWindow{l.primary, l.secondary} {
		if w == nil || w.UsedPercent == nil || *w.UsedPercent < 0 {
			continue
		}
		u := UsageWindow{Minutes: w.WindowMinutes, Left: max(0, 100-int(math.Round(*w.UsedPercent))), AsOf: l.at}
		// The service says 299 or 10079 too; Codex takes what is within 5 %
		// (codex-rs/tui/src/chatwidget/rate_limits.rs, is_approximate_window).
		for _, whole := range []int{5 * 60, 7 * 24 * 60} {
			if d := u.Minutes - whole; max(d, -d)*20 <= whole {
				u.Minutes = whole
			}
		}
		switch {
		case w.ResetsAt > 0:
			u.ResetsAt = time.Unix(w.ResetsAt, 0).UTC()
		case w.ResetsInSeconds != nil:
			u.ResetsAt = l.at.Add(time.Duration(*w.ResetsInSeconds) * time.Second)
		default:
			continue
		}
		out = append(out, u)
	}
	return out
}
