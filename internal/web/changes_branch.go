package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The changes view's second choice, "This branch" (dev/reference/ws-contract.md
// "Changes"): everything since the branch left its base, committed or not. The
// base is the code state line's (code_state.go), and so are git's rules here: no
// hook, no filter program, no fetch.

// branchBase is where the checked-out branch left its base.
type branchBase struct {
	g          gitRunner // strict, for every call of the branch view
	name, fork string
}

// branchBase finds the base of branch; not ok on the base branch itself, and
// where it is not certain.
func (g gitRunner) branchBase(ctx context.Context, branch string) (branchBase, bool) {
	ctx, cancel := context.WithTimeout(ctx, codeLookTimeout)
	defer cancel()
	g, _, remotes, ok := g.inert(ctx)
	if !ok {
		return branchBase{}, false
	}
	name, refs := g.baseRefs(ctx, remotes)
	if name == "" || name == branch {
		return branchBase{}, false
	}
	shallow, _, err := g.run(ctx, 64, false, "rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(string(shallow)) != "false" {
		return branchBase{}, false
	}
	// origin's and this computer's may differ: the branch left the nearer one.
	base, nearest := branchBase{g: g, name: name}, -1
	for _, ref := range refs {
		fork, _, err := g.run(ctx, 1<<10, false, "merge-base", ref, "HEAD")
		if err != nil {
			continue // no common history
		}
		at := strings.TrimSpace(string(fork))
		if n, ok := g.number(ctx, "rev-list", "--count", at+"..HEAD"); ok && (nearest < 0 || n < nearest) {
			base.fork, nearest = at, n
		}
	}
	return base, nearest >= 0
}

// diffArgs is `git diff` from a commit to the working folder. A submodule's own
// changes are not looked for: git would run in it, with its own settings.
func diffArgs(base string, more ...string) []string {
	return append([]string{"diff", base, "-M", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=dirty", "--submodule=short"}, more...)
}

// listBranch is listChanges against the base instead of HEAD.
func listBranch(ctx context.Context, b branchBase, root string) (resp ChangesResponse, hidden []ChangedFile, err error) {
	resp = ChangesResponse{Repo: true, Root: root, View: viewBranch, Base: b.name, Files: []ChangedFile{}}
	// git diff does not name the files it does not know yet, nor the conflicts.
	out, cut, err := b.g.run(ctx, changesStatusMax, false, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return resp, nil, err
	}
	now, branch := parseStatusV2(out, cut)
	resp.Branch = branch
	names, namesCut, err := b.g.run(ctx, changesStatusMax, false, diffArgs(b.fork, "--name-status", "-z", "--")...)
	if err != nil {
		return resp, nil, err
	}
	resp.Truncated = cut || namesCut
	all := parseNameStatus(names, namesCut)
	for _, f := range now {
		i := slices.IndexFunc(all, func(o ChangedFile) bool { return o.Path == f.Path })
		switch {
		case f.Status == "untracked" && i >= 0:
			all[i] = f // taken out of the index, still in the folder
		case f.Status == "untracked":
			all = append(all, f)
		case f.Status == "conflicted" && i >= 0:
			all[i].Status = f.Status
		}
	}
	files := []ChangedFile{}
	for _, f := range all {
		if sensitiveChange(f) {
			hidden = append(hidden, f)
		} else {
			files = append(files, f)
		}
	}
	resp.Hidden = len(hidden)
	slices.SortFunc(files, func(a, b ChangedFile) int { return strings.Compare(a.Path, b.Path) })
	if len(files) > changesMaxFiles {
		files, resp.Truncated = files[:changesMaxFiles], true
	}
	ns, nsCut, err := b.g.run(ctx, changesStatusMax, false, diffArgs(b.fork, "--numstat", "-z", "--")...)
	if err != nil {
		return resp, hidden, err
	}
	resp.Truncated = resp.Truncated || nsCut
	addCounts(&resp, files, parseNumstat(ns))
	return resp, hidden, nil
}

// parseNameStatus reads `git diff --name-status -z -M`.
func parseNameStatus(out []byte, cut bool) (files []ChangedFile) {
	fields := strings.Split(string(out), "\x00")
	if cut {
		fields = fields[:len(fields)-1]
	}
	for i := 0; i+1 < len(fields); i += 2 {
		f := ChangedFile{Path: fields[i+1], Status: statusWord(fields[i])}
		if strings.HasPrefix(fields[i], "R") {
			if i+2 >= len(fields) {
				break
			}
			f = ChangedFile{OldPath: fields[i+1], Path: fields[i+2], Status: "renamed"}
			i++
		}
		// A conflict is named twice, as unmerged and then as modified.
		if n := len(files); n > 0 && files[n-1].Path == f.Path {
			files[n-1] = f
			continue
		}
		files = append(files, f)
	}
	return files
}

// markDiffs sets each file's Hash, which changes when its diff does: what the
// base holds and what the folder holds now. A client keeps it to know that a
// file it marked as viewed is still that one. No hash where that is not known.
func markDiffs(ctx context.Context, g gitRunner, base string, files []ChangedFile) {
	out, cut, err := g.run(ctx, changesStatusMax, false, diffArgs(base, "--raw", "--no-abbrev", "-z", "--")...)
	if err != nil || cut {
		return
	}
	// ":<mode> <mode> <id> <id> <status>" NUL path, and a second path for a rename.
	old := map[string]string{}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		was := fields[i]
		if parts := strings.Fields(was); len(parts) == 5 && strings.HasPrefix(parts[4], "R") {
			i++
		}
		old[fields[i+1]] = was
	}
	for i := range files {
		f := &files[i]
		now, ok := contentID(filepath.Join(g.dir, filepath.FromSlash(f.Path)))
		if !ok && f.Status != "deleted" {
			continue
		}
		sum := sha256.Sum256([]byte(strings.Join([]string{f.Status, f.OldPath, f.Path, old[f.Path], now}, "\x00")))
		f.Hash = hex.EncodeToString(sum[:8])
	}
}

// contentID tells one content of a file from another; a file over
// untrackedCountMax is told by its size and time. Not ok for a folder (a
// submodule) and for what cannot be read.
func contentID(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		to, err := os.Readlink(path)
		return "link " + to, err == nil
	}
	if !info.Mode().IsRegular() {
		return "", false
	}
	if info.Size() > untrackedCountMax {
		return fmt.Sprint(info.Mode(), info.Size(), info.ModTime().UnixNano()), true
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, untrackedCountMax)); err != nil {
		return "", false
	}
	return fmt.Sprintf("%v %x", info.Mode(), h.Sum(nil)), true
}
