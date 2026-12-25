package factory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

var gitVersionRe = regexp.MustCompile(`git version (\d+)\.(\d+)`)

// ghRepoView is the part of `gh repo view --json` the start checks read.
type ghRepoView struct {
	DefaultBranchRef struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
	ViewerPermission string `json:"viewerPermission"`
}

// startRepo is what the checks learn about the folder's GitHub repo.
type startRepo struct {
	root, remote, slug string
	empty              bool
	view               *ghRepoView
	originErr          error
}

func (o DoctorOptions) run(ctx context.Context, dir string, argv ...string) CommandOutput {
	c, cancel := context.WithTimeout(ctx, o.AuthTimeout)
	defer cancel()
	return o.RunCommand(c, dir, nil, argv...)
}

func cmdOK(c CommandOutput) bool { return c.Err == nil && !c.TimedOut && c.Exit == 0 }

// StartChecks are the checks `sheepdog factory start` makes before it starts
// anything (design.md 11): each line is ok, warn or fail with one fix. All
// external calls go through opts.RunCommand, so tests use a fake.
func StartChecks(ctx context.Context, opts DoctorOptions) []onboard.Result {
	o := opts.withDefaults()
	run, projectRun := o.RunCommand, o.RunCommand
	inHC := opts.HCSocket != ""
	if inHC {
		projectRun = hcExecRunner(o.HCSocket)
		if opts.RunCommand == nil {
			run = projectRun
		}
	}
	var gitFailure []onboard.Result
	o.RunCommand = func(ctx context.Context, dir string, env []string, argv ...string) CommandOutput {
		if argv[0] == "gh" {
			return projectRun(ctx, dir, append(slices.Clone(env), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_HOST=github.com", "GH_REPO="), argv...)
		}
		if argv[0] == "ssh" {
			return projectRun(ctx, dir, env, argv...)
		}
		if argv[0] != "git" {
			return run(ctx, dir, env, argv...)
		}
		if gitFailure != nil {
			return CommandOutput{Exit: -1}
		}
		env = append(slices.Clone(env), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
		c := projectRun(ctx, dir, env, argv...)
		args := argv[1:]
		if args[0] == "-C" {
			args = args[2:]
		}
		verb := args[0]
		missing := c.Err == nil && c.Exit == 1 && (verb == "config" || verb == "symbolic-ref" || verb == "rev-parse" && slices.Contains(args, "--quiet"))
		missing = missing || c.Err == nil && c.Exit == 2 && verb == "remote" && args[1] == "get-url"
		if inHC && !cmdOK(c) && !missing && (verb != "fetch" || c.Err != nil || c.TimedOut) {
			detail, fix := "git failed", "run git "+strings.Join(args, " ")+" in the project folder and resolve the error"
			var gitErr *world.GitError
			var rpcErr *hc.Error
			if errors.As(c.Err, &gitErr) && gitErr.RPC != nil && (!errors.As(gitErr.RPC, &rpcErr) || rpcErr.Kind == "unavailable") {
				detail, fix = "herdr-core unavailable", "run: hc server start (or check the configured hc socket)"
			}
			gitFailure = []onboard.Result{resFail("start git", detail+": "+cleanReason(firstNonEmpty(c.Stderr, errText(c.Err))), fix)}
		}
		return c
	}
	if _, err := os.Stat(o.Folder); o.Folder != "" && errors.Is(err, fs.ErrNotExist) {
		return []onboard.Result{resFail("start folder", "This folder does not exist", "")}
	}
	top := gitLine(ctx, o, o.Folder, "rev-parse", "--show-toplevel")
	r := startRepo{root: firstNonEmpty(top, o.Folder), remote: "origin"}
	r.slug, r.originErr = readGitHubOrigin(ctx, o, r.root, inHC)
	out := []onboard.Result{checkGitVersion(ctx, o)}
	if r.slug != "" { // like the engine
		fetch, cancel := context.WithTimeout(ctx, world.GitNetworkTimeout)
		defer cancel()
		if !cmdOK(o.RunCommand(fetch, o.TempDir, nil, "git", "-C", r.root, "fetch", "--prune", r.remote)) {
			out = append(out, resWarn("start fetch", "git failed to fetch "+r.remote+", so the refs below may be stale", "run: git fetch "+r.remote+" (sign in to git if it asks)"))
		}
	}
	if gitFailure != nil {
		return gitFailure
	}
	gh := checkStartGH(ctx, o, &r)
	r.empty = r.view != nil && r.view.DefaultBranchRef.Name == ""
	s := storedStart(o, r, inHC)
	out = append(append(out, checkStartCLIs(ctx, o, s)...), checkStartDisk(ctx, o, r.root, s.Settings)...)
	out = append(out, gh, checkChecksRead(ctx, o, r), checkStartRemote(ctx, o, r), checkPRWorkflow(ctx, o, r))
	if gitFailure != nil {
		return gitFailure
	}
	return append(out, checkStartProtection(ctx, o, r)...)
}

func checkGitVersion(ctx context.Context, o DoctorOptions) onboard.Result {
	const name, fix = "git version", "install or upgrade git to 2.38 or later (needed by git merge-tree --write-tree)"
	c := o.run(ctx, o.TempDir, "git", "--version")
	m := gitVersionRe.FindStringSubmatch(c.Stdout)
	if !cmdOK(c) || m == nil {
		return resFail(name, "could not read git version: "+cleanReason(firstNonEmpty(c.Stderr, c.Stdout, "no answer")), fix)
	}
	maj, _ := strconv.Atoi(m[1])
	if minV, _ := strconv.Atoi(m[2]); maj < 2 || (maj == 2 && minV < 38) {
		msg := fmt.Sprintf("git %d.%d is older than 2.38 (needed by git merge-tree --write-tree)", maj, minV)
		return resFail(name, msg, fix)
	}
	return resOK(name, firstLine(c.Stdout))
}

// DiskCheck names the start check that a full volume adds, and DiskHolds ends its detail.
const DiskCheck, DiskHolds = "disk", ", so the factory holds its agents"

// checkStartDisk warns of a volume at the limit, where J3 holds every agent. It does not
// refuse the start: the limit can be changed only once the project exists.
func checkStartDisk(ctx context.Context, o DoctorOptions, root string, s flow.Settings) []onboard.Result {
	read := func(path string) DiskReading {
		if path == "" {
			return DiskReading{}
		}
		if c := o.run(ctx, o.TempDir, "df", "-kP", path); cmdOK(c) {
			return parseDF(c.Stdout)
		}
		return DiskReading{}
	}
	causes, vols := fullVolumes(cmp.Or(s.DiskFullPercent, flow.DefaultSettings().DiskFullPercent), read(root), read(o.DataDir))
	if len(causes) == 0 {
		return nil
	}
	return []onboard.Result{resWarn(DiskCheck, strings.Join(causes, "; ")+DiskHolds, "free space on "+strings.Join(vols, ", "))}
}

// storedStart is the folder's stored project, with the settings chosen for this start.
func storedStart(o DoctorOptions, r startRepo, inHC bool) flow.State {
	var s flow.State
	if o.DataDir != "" {
		match := underFolderLocal
		if inHC {
			match = underFolder
		}
		if id, err := findStoredProjectWith(Paths{DataDir: o.DataDir}, r.root, match); err == nil {
			s, _ = LoadState(Paths{DataDir: o.DataDir}.State(id))
		}
	}
	if o.Settings != nil {
		s.Settings = *o.Settings
	}
	return s
}

func checkStartCLIs(ctx context.Context, o DoctorOptions, s flow.State) []onboard.Result {
	used := map[string]bool{}
	for _, c := range projectCandidates(s) {
		used[c.CLI] = true
	}
	order := []string{"claude", world.CodexCLI, world.AgyCLI}
	probed := make(map[string]onboard.Result, len(order))
	for _, cli := range order {
		if !used[cli] {
			continue
		}
		switch cli {
		case "claude":
			probed[cli] = checkStartCLI(ctx, o, "claude", claudeLoggedIn, "claude", "auth", "status", "--json")
		case world.CodexCLI:
			probed[cli] = checkStartCLI(ctx, o, "codex", codexLoggedIn, "codex", "login", "status")
		case world.AgyCLI:
			probed[cli] = checkStartAgy(ctx, o)
		}
	}
	// O31 (design.md section 6 J1a–J1c): refuse only when every candidate of a
	// project role (coordinator, worker, reviewer) is positively out.
	blocked := map[string][]string{}
	for _, role := range []string{flow.RoleCoordinator, flow.RoleWorker, flow.RoleReviewer} {
		cands := flow.Candidates(role, flow.Task{}, s.Settings)
		if len(cands) == 0 {
			continue
		}
		allOut := true
		for _, c := range cands {
			if res, ok := probed[c.CLI]; !ok || res.Status != onboard.Fail {
				allOut = false
				break
			}
		}
		if !allOut {
			continue
		}
		for _, c := range cands {
			if !slices.Contains(blocked[c.CLI], role) {
				blocked[c.CLI] = append(blocked[c.CLI], role)
			}
		}
	}
	var out []onboard.Result
	for _, cli := range order {
		res, ok := probed[cli]
		if !ok {
			continue
		}
		if res.Status == onboard.Fail {
			if roles := blocked[cli]; len(roles) > 0 {
				res.Detail = fmt.Sprintf("%s, and the project has no other model that works as %s. Fix it, or choose other models when you start the project, on the factory page or with --set (the second look and plan check need claude or agy)", res.Detail, strings.Join(roles, " or "))
			} else {
				res.Status = onboard.Warn
			}
		}
		out = append(out, res)
	}
	return out
}

// cliLogin is the command that signs the owner in to each agent CLI.
var cliLogin = map[string]string{"claude": "claude auth login", world.CodexCLI: "codex login", world.AgyCLI: "agy"}

func cliAuthFix(cli string, installed bool) string {
	p := map[string][2]string{"claude": {"Claude Code", "run: claude auth login"}, world.CodexCLI: {"Codex CLI", "run: codex login"}, world.AgyCLI: {"Antigravity CLI (agy)", "run agy without arguments and sign in"}}[cli]
	return map[bool]string{true: p[1], false: "install " + p[0] + ", then " + p[1]}[installed]
}

func checkStartAgy(ctx context.Context, o DoctorOptions) onboard.Result {
	const name = "start agy"
	c := o.run(ctx, o.TempDir, world.AgyCLI, "models")
	switch {
	case c.Exit == 127 || errors.Is(c.Err, exec.ErrNotFound):
		return withCommand(resFail(name, "agy is not installed", cliAuthFix(world.AgyCLI, false)), "")
	case cmdOK(c) && len(parseAgyModels(c.Stdout)) > 0:
		return resOK(name, "agy is signed in")
	case agySignedOut(c):
		return withCommand(resFail(name, "agy is not signed in", cliAuthFix(world.AgyCLI, true)), cliLogin[world.AgyCLI])
	default:
		return resWarn(name, "agy sign-in unknown ("+agyUnreadableReason(c)+")", "run agy models in a terminal and check herdr-core")
	}
}

func checkStartCLI(ctx context.Context, o DoctorOptions, cli string, ok func(CommandOutput) bool, argv ...string) onboard.Result {
	name, env := "start "+cli, map[bool][]string{true: {"DISABLE_AUTOUPDATER=1"}}[cli == "claude"]
	cCtx, cancel := context.WithTimeout(ctx, o.AuthTimeout)
	c := o.RunCommand(cCtx, o.TempDir, env, argv...)
	cancel()
	if c.Exit == 127 || errors.Is(c.Err, exec.ErrNotFound) {
		return withCommand(resFail(name, cli+" is not installed", cliAuthFix(cli, false)), "")
	} else if why, unk := authProbeUnknown(c); unk {
		return resWarn(name, cli+" sign-in "+why, "run: "+strings.Join(argv, " "))
	} else if !ok(c) {
		return withCommand(resFail(name, cli+" is not signed in", cliAuthFix(cli, true)), cliLogin[cli])
	}
	return resOK(name, cli+" is signed in")
}

// PushCheck names the start check of the owner's right to push.
const PushCheck = "gh push access"

func checkStartGH(ctx context.Context, o DoctorOptions, r *startRepo) onboard.Result {
	const name, fix = PushCheck, "run: gh auth login (an account with push access to the repo)"
	if r.slug == "" {
		return resSkip(name, "no GitHub remote to check access to")
	}
	c := o.run(ctx, r.root, "gh", "repo", "view", r.slug, "--json", "defaultBranchRef,viewerPermission")
	if c.Exit == 127 || errors.Is(c.Err, exec.ErrNotFound) || world.HCExecNotFound(c.Err) {
		return resFail(name, "gh is not installed", "install GitHub CLI (https://cli.github.com), then "+fix)
	}
	if why, unk := authProbeUnknown(c); unk {
		return resWarn(name, "gh access to "+r.slug+" "+why, "run: gh repo view "+r.slug)
	}
	var v ghRepoView
	if !cmdOK(c) || json.Unmarshal([]byte(c.Stdout), &v) != nil {
		return withCommand(resFail(name, "cannot read "+r.slug+" with gh (not signed in or no access): "+cleanReason(firstNonEmpty(c.Stderr, "no answer")), fix), "gh auth login")
	}
	if p := v.ViewerPermission; p != "WRITE" && p != "MAINTAIN" && p != "ADMIN" {
		return resFail(name, fmt.Sprintf("your access to %s is %q, not push", r.slug, p), fix)
	}
	r.view = &v
	return resOK(name, fmt.Sprintf("signed in; push access to %s", r.slug))
}

// checkChecksRead makes the reads the engine needs to see a PR's CI
// finish with a token that cannot be given Checks (a fine-grained one):
// the checks' overall state of the base, and the workflow runs, without
// which a green state is never trusted. A token refused either never sees
// CI finish, so nothing merges.
func checkChecksRead(ctx context.Context, o DoctorOptions, r startRepo) onboard.Result {
	const name, fix = "gh checks read", "give the token read access to Pull requests, Commit statuses and Actions (a fine-grained token: Repository permissions, Read-only), or sign in with: gh auth login"
	if r.view == nil || r.view.DefaultBranchRef.Name == "" {
		return resSkip(name, "needs the gh check above to pass")
	}
	owner, repo, _ := strings.Cut(r.slug, "/")
	for _, read := range []struct {
		what string
		argv []string
	}{
		{"the checks state", []string{"gh", "api", "graphql", "-f", "owner=" + owner, "-f", "name=" + repo, "-f", "head=" + r.view.DefaultBranchRef.Name, "-f", "query=" + world.RollupStateQuery}},
		{"the workflow runs", []string{"gh", "api", "repos/" + r.slug + "/actions/runs?per_page=1"}},
	} {
		c := o.run(ctx, r.root, read.argv...)
		reason := cleanReason(firstNonEmpty(c.Stderr, c.Stdout, errText(c.Err), "no answer"))
		switch why, unknown := authProbeUnknown(c); {
		case unknown:
			return resWarn(name, read.what+" of "+r.slug+" "+why, "run: sheepdog factory doctor again")
		case cmdOK(c):
			continue
		case world.GHDenied(c.Stderr + "\n" + c.Stdout):
			return withCommand(resFail(name, "gh cannot read "+read.what+" of "+r.slug+": "+reason, fix), "gh auth login")
		default:
			return resWarn(name, "could not read "+read.what+" of "+r.slug+": "+reason, "run: sheepdog factory doctor again")
		}
	}
	return resOK(name, "gh can read the checks state and workflow runs of "+r.slug)
}

func checkStartRemote(ctx context.Context, o DoctorOptions, r startRepo) onboard.Result {
	const name = "github remote"
	switch {
	case r.slug == "":
		return resFail(name, cleanReason(errText(r.originErr)), originFix(r.originErr))
	case r.empty:
		base := firstNonEmpty(gitLine(ctx, o, r.root, "symbolic-ref", "--quiet", "--short", "HEAD"), "main")
		return resFail(name, r.slug+" is an empty repository (no commits or default branch)",
			"push a first commit to "+base)
	case r.view == nil:
		return resSkip(name, r.slug+": needs the gh check above to pass")
	}
	base := r.view.DefaultBranchRef.Name
	local := strings.TrimPrefix(gitLine(ctx, o, r.root, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+r.remote+"/HEAD"), r.remote+"/")
	fix := "run: git remote set-head " + r.remote + " -a"
	switch {
	case local == "":
		return resWarn(name, r.slug+" default branch is "+base+", but "+r.remote+"/HEAD is not set here", fix)
	case local != base:
		return resFail(name, fmt.Sprintf("%s/HEAD says %s but the default branch on GitHub is %s", r.remote, local, base), fix+" (or change the default branch on GitHub)")
	}
	return resOK(name, fmt.Sprintf("%s is %s; its default branch %s is the base", r.remote, r.slug, base))
}

// checkPRWorkflow parses the YAML `on:` trigger of workflows on the remote base
// the engine builds on, not the working tree.
func checkPRWorkflow(ctx context.Context, o DoctorOptions, r startRepo) onboard.Result {
	const name = "pr workflow"
	switch {
	case r.empty:
		return resSkip(name, "repo is empty (no default branch yet)")
	case r.slug == "":
		return resSkip(name, "needs the github remote check above to pass")
	}
	ref, base := r.remote+"/HEAD", ""
	if r.view != nil {
		base = r.view.DefaultBranchRef.Name
		ref = r.remote + "/" + base
	} else {
		base = strings.TrimPrefix(gitLine(ctx, o, r.root, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+r.remote+"/HEAD"), r.remote+"/")
	}
	if gitLine(ctx, o, r.root, "rev-parse", "--verify", "--quiet", ref) == "" {
		if r.view != nil {
			return resFail(name, "cannot read "+ref+" locally", "run: git fetch "+r.remote)
		}
		return resSkip(name, ref+" does not exist yet (push the base branch)")
	}
	var filteredFile string
	for _, f := range strings.Split(gitOut(ctx, o, r.root, "ls-tree", "--name-only", ref, ".github/workflows/"), "\n") {
		if ext := filepath.Ext(f); ext != ".yml" && ext != ".yaml" {
			continue
		}
		if hasPR, filtered := parsePRWorkflow(gitOut(ctx, o, r.root, "show", ref+":"+f), base); hasPR && !filtered {
			return resOK(name, filepath.Base(f)+" on "+ref+" runs on pull requests")
		} else if hasPR && filteredFile == "" {
			filteredFile = filepath.Base(f)
		}
	}
	if filteredFile != "" {
		return resWarn(name, filteredFile+" on "+ref+" filters on.pull_request with paths/paths-ignore; "+
			"a PR touching only filtered paths gets no checks and waits at N35",
			"remove paths/paths-ignore from on.pull_request or add an unfiltered PR workflow")
	}
	return resFail(name, "no workflow in .github/workflows on "+ref+" runs on pull_request for "+firstNonEmpty(base, "the base branch")+", so no PR would ever get checks",
		"add .github/workflows/ci.yml with `on: pull_request` covering "+firstNonEmpty(base, "the base branch")+" that runs your tests, commit it to the base branch and push")
}

// checkStartProtection reads protection and rulesets of the base: a required
// approving review fails (the engine merges itself); protection itself is only
// reported. Any reader can see `protected` and the rulesets; the classic
// approval count needs admin, so a refused read warns.
func checkStartProtection(ctx context.Context, o DoctorOptions, r startRepo) []onboard.Result {
	const review, prot = "review rule", "base protection"
	if r.empty || r.view == nil {
		msg := "needs the gh check above to pass"
		if r.empty {
			msg = "repo is empty (no default branch yet)"
		}
		return []onboard.Result{resSkip(review, msg), resSkip(prot, msg)}
	}
	base := r.view.DefaultBranchRef.Name
	path := "repos/" + r.slug + "/branches/" + url.PathEscape(base)
	byHand := "check by hand that " + base + " does not require an approving review"
	unread := func(what string, c CommandOutput) []onboard.Result {
		return []onboard.Result{resWarn(review, "could not read "+what+" of "+base+": "+cleanReason(firstNonEmpty(c.Stderr, errText(c.Err), c.Stdout, "no answer")), byHand), resSkip(prot, "unknown")}
	}
	bc := o.run(ctx, r.root, "gh", "api", path)
	var b struct {
		Protected bool `json:"protected"`
	}
	if !cmdOK(bc) || json.Unmarshal([]byte(bc.Stdout), &b) != nil {
		return unread("the branch", bc)
	}
	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			Count int  `json:"required_approving_review_count"`
			Owner bool `json:"require_code_owner_review"`
		} `json:"parameters"`
	}
	rc := o.run(ctx, r.root, "gh", "api", "repos/"+r.slug+"/rules/branches/"+url.PathEscape(base))
	noRulesets := rc.Err == nil && !rc.TimedOut && strings.Contains(rc.Stderr+rc.Stdout, "403") && strings.Contains(strings.ToLower(rc.Stderr+rc.Stdout), "upgrade to github pro")
	switch {
	case cmdOK(rc):
		_ = json.Unmarshal([]byte(rc.Stdout), &rules)
	case !noRulesets:
		return unread("rulesets", rc)
	}
	need, owner := 0, false
	for _, x := range rules {
		if x.Type == "pull_request" {
			need = max(need, x.Parameters.Count)
			owner = owner || x.Parameters.Owner
		}
	}
	var warn *CommandOutput
	if b.Protected {
		pc := o.run(ctx, r.root, "gh", "api", path+"/protection")
		var p struct {
			Reviews struct {
				Count int  `json:"required_approving_review_count"`
				Owner bool `json:"require_code_owner_reviews"`
			} `json:"required_pull_request_reviews"`
		}
		all := pc.Stderr + pc.Stdout
		notClassic := pc.Err == nil && !pc.TimedOut && strings.Contains(all, "404") && strings.Contains(strings.ToLower(all), "not protected") // protected by a ruleset only
		if !notClassic && (!cmdOK(pc) || json.Unmarshal([]byte(pc.Stdout), &p) != nil) {
			warn = &pc
		}
		need, owner = max(need, p.Reviews.Count), owner || p.Reviews.Owner
	}
	res := []onboard.Result{resOK(review, base+" requires no approving review")}
	switch {
	case need > 0 || owner:
		what := fmt.Sprintf("%d approving review(s)", need)
		if need == 0 {
			what = "a code-owner review"
		} else if owner {
			what += " and a code-owner review"
		}
		res[0] = resFail(review, fmt.Sprintf("%s requires %s and the engine merges by itself", base, what),
			"in GitHub, set required approvals on "+base+" to 0 and turn off code-owner review in its branch protection rule or ruleset")
	case warn != nil:
		res[0] = unread("the approval count (protected; needs admin)", *warn)[0]
	}
	if b.Protected || len(rules) > 0 {
		return append(res, resOK(prot, base+" has a branch protection rule or ruleset"))
	}
	return append(res, resWarn(prot, base+" has no branch protection or ruleset (not required)", "optional: require the CI check on "+base+" in GitHub settings"))
}

func isPRTrigger(k string) bool { return k == "pull_request" || k == "pull_request_target" }

type prTrigger struct {
	hasPaths    bool
	hasBranches bool
	branches    []string
	hasIgnore   bool
	branchesIgn []string
}

func (t prTrigger) matchesBase(base string) bool {
	if t.hasBranches && t.hasIgnore {
		return false
	}
	if base == "" {
		return true
	}
	if t.hasBranches {
		return matchBranchList(t.branches, base)
	}
	if t.hasIgnore {
		return !matchBranchList(t.branchesIgn, base)
	}
	return true
}

func matchBranchList(patterns []string, branch string) bool {
	matched := false
	for _, p := range patterns {
		neg := strings.HasPrefix(p, "!")
		if neg {
			p = p[1:]
		}
		if p == "" {
			continue
		}
		if re, err := globToRegexp(p); err == nil && re.MatchString(branch) {
			matched = !neg
		}
	}
	return matched
}

// globToRegexp compiles a GitHub Actions filter pattern (* no slash, ** any,
// ? one non-slash char, [...] classes, \ escapes) into a full-match regexp.
func globToRegexp(pat string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pat); {
		switch {
		case pat[i] == '\\' && i+1 < len(pat):
			b.WriteString(regexp.QuoteMeta(pat[i+1 : i+2]))
			i += 2
		case (i == 0 || pat[i-1] == '/') && strings.HasPrefix(pat[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(pat[i:], "**"):
			b.WriteString(".*")
			i += 2
		case pat[i] == '*':
			b.WriteString("[^/]*")
			i++
		case pat[i] == '?':
			b.WriteString("[^/]")
			i++
		case pat[i] == '[':
			j := i + 1
			neg := j < len(pat) && (pat[j] == '!' || pat[j] == '^')
			if neg {
				j++
			}
			start := j
			if j < len(pat) && pat[j] == ']' {
				j++
			}
			for j < len(pat) && pat[j] != ']' {
				if pat[j] == '\\' && j+1 < len(pat) {
					j += 2
					continue
				}
				j++
			}
			if j >= len(pat) {
				return nil, fmt.Errorf("unclosed character class in %q", pat)
			}
			var cls strings.Builder
			if neg {
				cls.WriteString("^/")
			}
			writeClassByte := func(c byte) {
				if c == '\\' || c == ']' || c == '-' || c == '^' || c == '[' {
					cls.WriteByte('\\')
				}
				cls.WriteByte(c)
			}
			for k := start; k < j; {
				lo := pat[k]
				if lo == '\\' {
					lo, k = pat[k+1], k+2
				} else {
					k++
				}
				if k+1 < j && pat[k] == '-' {
					hi := pat[k+1]
					if hi == '\\' {
						hi, k = pat[k+2], k+3
					} else {
						k += 2
					}
					if !neg && lo <= '/' && '/' <= hi {
						if lo < '/' {
							writeClassByte(lo)
							if lo < '.' {
								cls.WriteString("-.")
							}
						}
						if hi > '/' {
							cls.WriteByte('0')
							if hi > '0' {
								cls.WriteByte('-')
								writeClassByte(hi)
							}
						}
						continue
					}
					writeClassByte(lo)
					cls.WriteByte('-')
					writeClassByte(hi)
					continue
				}
				if !neg && lo == '/' {
					continue
				}
				writeClassByte(lo)
			}
			if cls.Len() == 0 {
				b.WriteString(`[^\s\S]`)
			} else {
				b.WriteByte('[')
				b.WriteString(cls.String())
				b.WriteByte(']')
			}
			i = j + 1
		default:
			b.WriteString(regexp.QuoteMeta(pat[i : i+1]))
			i++
		}
	}
	b.WriteByte('$')
	return regexp.Compile(b.String())
}

func stripYAMLAnchor(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "&") {
		return s
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return strings.TrimSpace(s[i:])
	}
	return ""
}

func trimYAMLQuote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1]
	}
	return s
}

func isYAMLListItem(s string) bool {
	return len(s) > 0 && s[0] == '-' && (len(s) == 1 || s[1] == ' ' || s[1] == '\t')
}

func parseYAMLList(v string) []string {
	v = stripYAMLAnchor(v)
	if v == "" {
		return nil
	}
	if len(v) >= 2 && v[0] == '[' && v[len(v)-1] == ']' {
		inner := strings.TrimSpace(v[1 : len(v)-1])
		if inner == "" {
			return nil
		}
		items, _ := yamlFlow(inner)
		var out []string
		for _, it := range items {
			if s := trimYAMLQuote(it); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{trimYAMLQuote(v)}
}

func parsePRFlowMap(v string, t *prTrigger) {
	v = stripYAMLAnchor(v)
	if len(v) < 2 || v[0] != '{' || v[len(v)-1] != '}' {
		return
	}
	items, _ := yamlFlow(v[1 : len(v)-1])
	for _, it := range items {
		k, val, ok := yamlKey(it)
		if !ok {
			continue
		}
		switch k {
		case "paths", "paths-ignore":
			t.hasPaths = true
		case "branches":
			t.hasBranches, t.branches = true, parseYAMLList(val)
		case "branches-ignore":
			t.hasIgnore, t.branchesIgn = true, parseYAMLList(val)
		}
	}
}

// parsePRWorkflow inspects a workflow's top-level YAML `on:` trigger (string,
// list or map). It returns hasPR when pull_request or pull_request_target is a
// trigger covering base (respecting branches and branches-ignore), and filtered
// when every such trigger defines paths or paths-ignore.
func parsePRWorkflow(src, base string) (bool, bool) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(src, "\uFEFF"), "\r\n", "\n"), "\n")
	for i, ln := range lines {
		if j := yamlScan(ln, func(j int, c byte) bool {
			return c == '#' && (j == 0 || ln[j-1] == ' ' || ln[j-1] == '\t')
		}); j >= 0 {
			ln = ln[:j]
		}
		lines[i] = strings.TrimRight(ln, " \t")
	}
	collect := func(i int, b string) (string, int) {
		for _, d := yamlFlow(b); len(b) > 0 && (b[0] == '[' || b[0] == '{') && d > 0 && i+1 < len(lines); {
			i, b = i+1, b+" "+strings.TrimSpace(lines[i+1])
			_, d = yamlFlow(b)
		}
		return b, i
	}
	trimTrigger := func(s string) bool { return isPRTrigger(trimYAMLQuote(s)) }
	for i, ln := range lines {
		if k, rest, ok := yamlKey(ln); len(ln) > 0 && ln[0] != ' ' && ln[0] != '\t' && ok && k == "on" {
			if rest = stripYAMLAnchor(rest); rest != "" {
				v, _ := collect(i, rest)
				if len(v) < 2 || (v[0] != '[' || v[len(v)-1] != ']') && (v[0] != '{' || v[len(v)-1] != '}') {
					return trimTrigger(v), false
				}
				items, _ := yamlFlow(v[1 : len(v)-1])
				if v[0] == '[' {
					return slices.ContainsFunc(items, trimTrigger), false
				}
				hasPR, unfilt := false, false
				for _, it := range items {
					if tk, val, tok := yamlKey(it); tok && isPRTrigger(tk) {
						var tr prTrigger
						parsePRFlowMap(val, &tr)
						if tr.matchesBase(base) {
							hasPR, unfilt = true, unfilt || !tr.hasPaths
						}
					} else if !tok && trimTrigger(it) {
						hasPR, unfilt = true, true
					}
				}
				return hasPR, hasPR && !unfilt
			}
			baseInd, child, hasPR, unfilt := -1, -1, false, false
			var cur *prTrigger
			var listTarget *[]string
			finish := func() {
				if cur != nil && cur.matchesBase(base) {
					hasPR, unfilt = true, unfilt || !cur.hasPaths
				}
				cur, child, listTarget = nil, -1, nil
			}
			for j := i + 1; j < len(lines); j++ {
				tr := strings.TrimSpace(lines[j])
				if tr == "" {
					continue
				}
				ind := len(lines[j]) - len(strings.TrimLeft(lines[j], " "))
				if (ind == 0 && tr[0] != '-') || (baseInd >= 0 && ind < baseInd) {
					break
				}
				if baseInd < 0 {
					baseInd = ind
				}
				if ind > baseInd {
					if cur == nil {
						continue
					}
					if child < 0 {
						child = ind
					}
					if ind == child {
						if listTarget != nil && isYAMLListItem(tr) {
							if s := trimYAMLQuote(tr[1:]); s != "" {
								*listTarget = append(*listTarget, s)
							}
							continue
						}
						listTarget = nil
						if fk, fval, fok := yamlKey(tr); fok {
							switch fk {
							case "paths", "paths-ignore":
								cur.hasPaths = true
							case "branches", "branches-ignore":
								target := &cur.branches
								if fk == "branches-ignore" {
									cur.hasIgnore, target = true, &cur.branchesIgn
								} else {
									cur.hasBranches = true
								}
								if fval = stripYAMLAnchor(fval); fval != "" {
									var raw string
									raw, j = collect(j, fval)
									*target = parseYAMLList(raw)
								} else {
									listTarget = target
								}
							}
						}
					} else if ind > child && listTarget != nil {
						if isYAMLListItem(tr) {
							if s := trimYAMLQuote(tr[1:]); s != "" {
								*listTarget = append(*listTarget, s)
							}
						} else if v := stripYAMLAnchor(tr); strings.HasPrefix(v, "[") {
							var raw string
							raw, j = collect(j, v)
							*listTarget = append(*listTarget, parseYAMLList(raw)...)
							listTarget = nil
						}
					}
					continue
				}
				finish()
				if isYAMLListItem(tr) && trimTrigger(tr[1:]) {
					return true, false
				}
				if tk, val, tok := yamlKey(tr); tok && isPRTrigger(tk) {
					cur = &prTrigger{}
					if val = stripYAMLAnchor(val); val != "" {
						var raw string
						raw, j = collect(j, val)
						parsePRFlowMap(raw, cur)
						finish()
					}
				}
			}
			finish()
			return hasPR, hasPR && !unfilt
		}
	}
	return false, false
}

func yamlScan(s string, stop func(int, byte) bool) int {
	for i, q := 0, byte(0); i < len(s); i++ {
		if q == '"' && s[i] == '\\' {
			i++
		} else if q != 0 && s[i] == q {
			q = 0
		} else if q == 0 && (s[i] == '\'' || s[i] == '"') {
			q = s[i]
		} else if q == 0 && stop(i, s[i]) {
			return i
		}
	}
	return -1
}

func yamlFlow(s string) ([]string, int) {
	out, depth, start := []string(nil), 0, 0
	yamlScan(s, func(i int, c byte) bool {
		if depth += map[byte]int{'[': 1, '{': 1, ']': -1, '}': -1}[c]; c == ',' && depth == 0 {
			out, start = append(out, strings.TrimSpace(s[start:i])), i+1
		}
		return false
	})
	return append(out, strings.TrimSpace(s[start:])), depth
}

func yamlKey(s string) (string, string, bool) {
	s = strings.TrimSpace(s)
	if i := yamlScan(s, func(i int, c byte) bool {
		return c == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t')
	}); s != "" && s[0] != '-' && i >= 0 {
		return strings.Trim(strings.TrimSpace(s[:i]), "\"'"), strings.TrimSpace(s[i+1:]), true
	}
	return "", "", false
}
