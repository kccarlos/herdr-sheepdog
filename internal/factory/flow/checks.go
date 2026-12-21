package flow

import (
	"cmp"
	"strconv"
	"strings"
)

// Check is one item of GitHub's statusCheckRollup (or REST check-runs): a
// CheckRun (Status, Conclusion) or a StatusContext (State).
type Check struct {
	Kind         string `json:"__typename"`
	ID           int64  `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Context      string `json:"context,omitempty"`
	Status       string `json:"status,omitempty"`
	Conclusion   string `json:"conclusion,omitempty"`
	State        string `json:"state,omitempty"`
	StartedAt    string `json:"startedAt,omitempty"`
	WorkflowName string `json:"workflowName,omitempty"` // or the REST check suite: part of the check's key
	DetailsURL   string `json:"detailsUrl,omitempty"`
	Actions      bool   `json:"-"` // a GitHub Actions check run (set by the snapshot)
	Stop         string `json:"-"` // why CANCELLED, from annotations: "timeout", "external" (canceled by someone), else unknown
}

// RollupOnlyCheck names the one check that stands for all when a token can
// read only the checks' overall state (a fine-grained token cannot be
// given Checks): the check names and runs cannot be read.
const RollupOnlyCheck = "CI (check names unreadable with this token)"

// LatestChecks keeps the newest run per check, keyed by kind, workflow and name:
// same-named checks of two workflows are two checks. An unfinished run (not
// completed) is the newest, so a queued re-run (gh prints its start as
// year 1) replaces the verdict it reruns. Otherwise by StartedAt, else
// ID, else later position. Unnamed checks are kept as-is.
func LatestChecks(checks []Check) []Check {
	idx, out := map[string]int{}, make([]Check, 0, len(checks))
	for _, c := range checks {
		name := cmp.Or(c.Name, c.Context)
		k := c.Kind + "/" + c.WorkflowName + "/" + name // a check run never replaces a status
		if prev, ok := idx[k]; name != "" && ok {
			b := out[prev]
			if cu, bu := c.unfinished(), b.unfinished(); cu != bu {
				if cu {
					out[prev] = c
				}
			} else if c.StartedAt != "" && b.StartedAt != "" && c.StartedAt != b.StartedAt {
				if c.StartedAt > b.StartedAt {
					out[prev] = c
				}
			} else if c.ID == 0 || b.ID == 0 || c.ID >= b.ID {
				out[prev] = c
			}
			continue
		}
		if name != "" {
			idx[k] = len(out)
		}
		out = append(out, c)
	}
	return out
}

func (c Check) unfinished() bool {
	return c.Kind != "StatusContext" && !strings.EqualFold(c.Status, "COMPLETED")
}

// verdict folds one check to "success", "pass" (neutral or skipped: passing,
// but nothing ran), "pending", "stopped_<timeout|unknown|external>" or
// "red". Anything unknown is "red": it is never green.
func (c Check) verdict() string {
	if c.Kind == "StatusContext" {
		switch strings.ToUpper(c.State) {
		case "SUCCESS":
			return "success"
		case "PENDING", "EXPECTED":
			return "pending"
		}
		return "red"
	}
	if strings.ToUpper(c.Status) != "COMPLETED" {
		return "pending"
	}
	switch strings.ToUpper(c.Conclusion) {
	case "SUCCESS":
		return "success"
	case "NEUTRAL", "SKIPPED":
		return "pass"
	case "TIMED_OUT":
		return "stopped_timeout"
	case "CANCELLED":
		return cmp.Or(map[string]string{"timeout": "stopped_timeout", "external": "stopped_external"}[c.Stop], "stopped_unknown")
	}
	return "red"
}

// Rollup is the checks rollup table (design.md 7.3, first match wins), over
// the newest run per check. "No checks" is never green (KB-MRG-15).
func Rollup(checks []Check, workflowPending bool) Checks {
	latest := LatestChecks(checks)
	seen := map[string]bool{}
	for _, c := range latest {
		seen[c.verdict()] = true
	}
	switch {
	case seen["red"]:
		return ChecksRed
	case seen["stopped_timeout"]:
		return ChecksStoppedTimeout
	case seen["stopped_unknown"]:
		return ChecksStoppedUnknown
	case seen["stopped_external"]:
		return ChecksStoppedExternal
	case seen["pending"] || workflowPending:
		return ChecksPending
	case seen["success"]:
		return ChecksGreen
	}
	return ChecksAbsent
}

// CheckRunID returns c's numeric check-run/job ID from c.ID or DetailsURL.
func CheckRunID(c Check) int64 {
	if c.ID > 0 {
		return c.ID
	}
	id, _ := strconv.ParseInt(urlID(c.DetailsURL, "/job/"), 10, 64)
	return id
}

func urlID(u, marker string) string {
	_, after, _ := strings.Cut(u, marker)
	return after[:len(after)-len(strings.TrimLeft(after, "0123456789"))]
}

// Failure is one failing check: its workflow run, job and name.
type Failure struct {
	Run  string `json:"run,omitempty"`
	Job  string `json:"job,omitempty"`
	Name string `json:"name,omitempty"`
}

// FailingRuns lists the latest of checks (all of H's) of a red or outside-cancelled class,
// and whether any check or status has not finished. A run id comes only
// from an Actions check run whose URL is repo's own actions run, and only
// if that run is in failedRuns (H's runs completed with a failure or cancel)
// and none of its checks was stopped by a time limit or for an unread reason.
func FailingRuns(checks []Check, class Checks, repo string, failedRuns map[string]bool) (fails []Failure, running bool) {
	want := map[Checks]string{ChecksRed: "red", ChecksStoppedExternal: "stopped_external"}[class]
	pre, latest, limited := "https://github.com/"+repo+"/actions/runs/", LatestChecks(checks), map[string]bool{}
	for _, c := range checks { // every check, not the latest: a run holding a time limit is never re-run (--failed re-runs dependents)
		if v := c.verdict(); v == "stopped_timeout" || v == "stopped_unknown" {
			limited[urlID(c.DetailsURL, "/actions/runs/")] = true
		}
	}
	for _, c := range latest {
		running = running || c.verdict() == "pending"
		if want != "" && c.verdict() == want {
			f := Failure{Name: cmp.Or(c.Name, c.Context)}
			if c.Actions && len(c.DetailsURL) > len(pre) && strings.EqualFold(c.DetailsURL[:len(pre)], pre) {
				if id := urlID(c.DetailsURL, "/actions/runs/"); failedRuns[id] && !limited[id] {
					f.Run = id
				}
			}
			if id := CheckRunID(c); id > 0 {
				f.Job = strconv.FormatInt(id, 10)
			}
			fails = append(fails, f)
		}
	}
	return fails, running
}
