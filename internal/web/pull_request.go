package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
)

// The pull request of the branch a stopped agent is on, beside its code line
// (dev/reference/ws-contract.md "Code state"). Only the user's own gh asks
// GitHub, read-only, as part of a look at the folder. When anything is not
// known there is none, and nothing is said about it.

const (
	// prTimeout bounds gh for one look.
	prTimeout = 5 * time.Second
	// prMax caps what gh prints.
	prMax = 1 << 20
	// prEvery is how often GitHub is asked about one folder and branch.
	prEvery = 30 * time.Second
	// prFresh is how long an answer is shown: checks end without telling us.
	prFresh = 10 * time.Minute
)

// PullRequest is a branch's pull request, for an agent of GET /api/state.
type PullRequest struct {
	// Line is its state in the daemon's words ("PR #12: checks running").
	Line string `json:"line"`
	// URL is its page on github.com.
	URL string `json:"url"`
}

// prAt is what a pull request is looked up by. Checks and a merge count only
// for the commit that is checked out.
type prAt struct{ root, repo, branch, head string }

// prSeen is GitHub's last answer; a zero pr is "none, or not known".
type prSeen struct {
	prAt
	pr   PullRequest
	when time.Time
}

func (p prSeen) shown(now time.Time) PullRequest {
	if now.Sub(p.when) > prFresh {
		return PullRequest{}
	}
	return p.pr
}

// prAt finds the branch in g's repository; the zero prAt when it can have no
// pull request: the default branch, no branch, or an origin not on github.com.
func (g gitRunner) prAt(ctx context.Context) prAt {
	g = g.strict()
	read := func(args ...string) (string, error) {
		out, cut, err := g.run(ctx, 4<<10, false, args...)
		if cut {
			err = errors.New("too long")
		}
		return strings.TrimSpace(string(out)), err
	}
	ref, err := read("symbolic-ref", "--quiet", "HEAD")
	branch, isBranch := strings.CutPrefix(ref, "refs/heads/")
	if err != nil || !isBranch {
		return prAt{}
	}
	// As the factory reads it, without asking ssh what an alias stands for.
	repo, err := world.GitHubOrigin(read, nil)
	if err != nil {
		return prAt{}
	}
	if name, _ := g.defaultBranch(ctx); name == "" || name == branch {
		return prAt{}
	}
	head, err := read("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return prAt{}
	}
	return prAt{g.dir, repo, branch, head}
}

// lookAtPR asks GitHub about at, unless it was asked just now: then wait is
// how long until it may be.
func (c *codeStates) lookAtPR(ctx context.Context, at prAt) (seen prSeen, wait time.Duration) {
	now, key := c.clock(), at.root+"\x00"+at.branch
	for k, when := range c.asked {
		if now.Sub(when) >= prEvery {
			delete(c.asked, k)
		}
	}
	if when, ok := c.asked[key]; ok {
		return prSeen{}, prEvery - now.Sub(when)
	}
	c.asked[key] = now
	return prSeen{prAt: at, pr: askGitHub(ctx, at), when: now}, 0
}

const prFields = "number,url,state,isDraft,headRefName,headRefOid,isCrossRepository"

func askGitHub(ctx context.Context, at prAt) PullRequest {
	ctx, cancel := context.WithTimeout(ctx, prTimeout)
	defer cancel()
	out, stderr, err := ghPR(ctx, at, prFields+",statusCheckRollup")
	if err != nil && (world.GHDenied(stderr) || strings.Contains(stderr, "statusCheckRollup")) {
		out, _, err = ghPR(ctx, at, prFields) // a token that may not read checks
	}
	if err != nil {
		return PullRequest{}
	}
	return readPR(out, at)
}

// ghPR runs the one gh command there is. With --repo gh starts no git in the
// folder, and "--" keeps the branch's name from being an option.
func ghPR(ctx context.Context, at prAt, fields string) (out []byte, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "gh", "pr", "view", "--repo", "github.com/"+at.repo, "--json", fields, "--", at.branch)
	cmd.Dir = at.root
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1", "GH_HOST=github.com", "GH_REPO=", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second // a child of gh may hold the pipes
	stdout, errs := &capWriter{max: prMax}, &capWriter{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = stdout, errs
	err = cmd.Run()
	if err == nil && stdout.over {
		err = errors.New("gh printed too much")
	}
	return stdout.buf.Bytes(), errs.buf.String(), err
}

var prURL = regexp.MustCompile(`^https://github\.com/[\w.-]+/[\w.-]+/pull/(\d+)$`)

// readPR turns gh's answer into the line. Everything in it is untrusted:
// only the number, an address of the known form and our own words come out.
func readPR(out []byte, at prAt) PullRequest {
	var v struct {
		Number                              int
		URL, State, HeadRefName, HeadRefOid string
		IsDraft, IsCrossRepository          bool
		StatusCheckRollup                   []flow.Check
	}
	// gh takes a branch named "12" for a number: the name must be ours.
	if json.Unmarshal(out, &v) != nil || v.HeadRefName != at.branch || v.IsCrossRepository {
		return PullRequest{}
	}
	m := prURL.FindStringSubmatch(v.URL)
	if m == nil || m[1] != strconv.Itoa(v.Number) {
		return PullRequest{}
	}
	here := v.HeadRefOid == at.head
	var says string
	switch {
	case v.State == "MERGED" && here: // else the branch went on after it
		says = "merged"
	case v.State != "OPEN":
		return PullRequest{}
	case v.IsDraft:
		says = "draft"
	case here:
		says = checksSay(v.StatusCheckRollup)
	default:
		says = "open" // its checks are of another commit
	}
	return PullRequest{Line: fmt.Sprintf("PR #%d: %s", v.Number, says), URL: v.URL}
}

// checksSay judges each check as the factory does.
func checksSay(checks []flow.Check) string {
	n := map[flow.Checks]int{}
	for _, c := range flow.LatestChecks(checks) {
		n[flow.Rollup([]flow.Check{c}, false)]++
	}
	switch failed := n[flow.ChecksRed] + n[flow.ChecksStoppedTimeout]; {
	case failed > 0:
		return count(failed, "check") + " failed"
	case n[flow.ChecksPending] > 0:
		return "checks running"
	case n[flow.ChecksStoppedUnknown] > 0:
		return count(n[flow.ChecksStoppedUnknown], "check") + " cancelled"
	case n[flow.ChecksGreen] > 0:
		return "checks passed"
	}
	return "open"
}
