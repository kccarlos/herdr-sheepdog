# Security review of tmp/b9-r3-host (c528b530)

2027-01-02. By reading only: nothing was built or run. Base `origin/tmp/b9-engine`. Lines are those of `origin/tmp/b9-r3-host`, files in `internal/supervisor/` unless said. The caller's side was looked at in `tmp/b9-r3-engine` (fc2c94a9), which has the same supervisor files.

**Verdict: no MUST.** No path lets an agent choose another folder, get more arguments, or join another conversation by editing files in its own worktree. S1 breaks the letter of "opens in r.Cwd and nowhere else" and should be repaired before the release. It is no MUST because it needs a process that can replace the project folder itself (write access to the folder above it) within seconds, and the result still lies inside the project roots or is a folder open in herdr.

## SHOULD

### S1. A thread without a worktree is not checked again at the start
- Where: `projects.go:535` (the only check), `spawn.go:247` (second check, only with `Project.Branch`), `spawn.go:256` (`resolveSpawnDir` follows links). `ended.go:290-291` does not help: both sides are resolved anew, so both follow the new link.
- Scenario: read-only thread in `/roots/app`. After `projects.go:535` come the process look at each terminal, the scan of records and `InstalledKinds`: this can take seconds. Meanwhile `/roots/app` becomes a link to `/roots/other`. The agent opens in `/roots/other`; for Codex that is also where its sandbox may write. `tmp/b9-r3-engine` `say.go` then sets `got.Cwd = r.Cwd`, so the record does not show it.
- Repair: for every project start with `Session` and `Folder`, call `threadDir` in `startAgent`. Without a branch keep `resolveSpawnDir` too, and refuse when `dir.Path` is not the folder `threadDir` returned. Test: as `TestTheWorktreeIsCheckedAtTheStart`, without a branch, the swap in `lookPath`.
- Left over, for both kinds: some milliseconds between the last check and `workspace.create`/`tab.create`, which take a path. `pane.Cwd` of the answer is ignored (`spawn.go:351` reports `dir.Path`). Compare it, when not empty, with `dir.Path` through `RealDir` before `StartAgent` (`spawn.go:333`); else close the terminal and refuse. That also covers a herdr that opens somewhere else when the folder has just gone.

### S2. What cannot be read is called "gone"
- Where: `threadfolder.go:65-68`, and `RealDir` at 51, which gives "" for every error.
- Scenario: too many open files, an I/O error or a stale network folder. The owner reads "Its copy of the folder is gone. Ask the lead for a new thread." and may give up work that is there. `types.go` (Host.Place) promises the contrary: "what cannot be read is not known". Only `fs.ErrPermission` inside `worktreeHead` is treated so. An external disk that is not mounted also reads as gone.
- Repair: "gone" only for `fs.ErrNotExist`, `ENOTDIR`, `EISDIR` and the two errors of its own ("no worktree", "somewhere else"). Every other error: `errBranchUnread`, or a sibling for the folder. Do the same for the `EvalSymlinks` at 51.

### S3. Files the agent can write are read without a limit
- Where: `threadfolder.go:88, 99, 120` (`os.ReadFile`).
- Scenario: the agent replaces `.git` in its worktree by a FIFO, or points `.git` to a folder of its own whose `gitdir` or `HEAD` is a FIFO or a link to `/dev/zero`. With the FIFO, `Reopen` never returns and keeps the thread's gate; its context does not end the read. With `/dev/zero` the daemon's memory grows until it is killed, and looking at the project page is enough (`Place`). The engine limits how long the page waits, not the read. `herdr.GitInfo` has the same weakness already, so this is no new class.
- Repair: one small helper: open with `O_NONBLOCK`, `Stat` the open file, regular files only, read at most 4 KB.

### S4. Folders are compared as text
- Where: `ended.go:291, 305`; also the map keys in `earlier.go:151, 155`.
- Scenario A (an honest thread is always refused): the disk of a Mac ignores case. The root is configured as `~/documents`, the disk has `Documents`. `RealDir` keeps the case it was given, while a program's `getcwd` may give that of the disk. The record then says `/Users/x/Documents/app`, the run `/Users/x/documents/app`: "Its conversation belongs to another folder.", for ever. `worktreeHead` compares with `os.SameFile` for this very reason.
- Scenario B (the safe side fails): the same difference in `unknown`/`silent` means that a second Codex there is not noticed.
- Repair: a helper `sameDir(a, b)` with `os.Stat` and `os.SameFile`, used in all these places.

### S5. An empty agent in the project folder blocks its read-only threads, with a wrong reason
- Where: `ended.go:303` (`open.silent`), `earlier.go:154`.
- Scenario: the owner has a fresh Codex open in the project folder and has said nothing to it; herdr has no session of it. Every closed Codex thread without a worktree in that folder is refused: "Its conversation may be open in another terminal … try again in five minutes." Five minutes do not help, and the page shows the field as usable. For Claude Code the same happens without its herdr hook, although its process file names another session, which is proof that it is not this one.
- Repair: `silent` only for Codex, or for Claude Code only when its process file is missing or unread. For a refusal by `unknown` or `silent` a sentence of its own: "Another Codex is open in this folder, and its conversation is not known. Close it and try again." Code `thread_open` can stay.

### S6. A second Codex in another folder is not noticed
- Where: `ended.go:303`: `unknown` and `silent` count only for the thread's folder.
- Scenario: the owner ran `codex resume <id>` by hand in a herdr terminal whose folder is another one, then the daemon began anew; herdr has no session and the process does not tell. The thread is in the list of ended agents and nothing was written for a while. Two Codex are then in one conversation.
- Repair: for Codex let an unknown session in any local terminal count when its command line has the id (`ProcessInfo` gives `Argv`). If that is too much now: write it down as accepted. A Codex at rest outside herdr is not noticed either; that is known and documented in `earlier.go`.

### S7. Tests that prove less than they say
| Test (`threadfolder_test.go`) | What it does not prove |
|---|---|
| `TestTheWorktreeIsCheckedAtTheStart` :232 | only with a branch (S1) |
| `TestAThreadOpensInItsOwnWorktree` :129 | the second Reopen accepts any error; want `thread_open` |
| `TestABranchThatTheFilesDoNotSay` :402 | the false `git` ignores its arguments. Neither the folder asked nor the command with a real reftable worktree is proven. Check the arguments in the script; one real `git init --ref-format=reftable` case, skipped with an old git |
| "a link on the way to it" :168 | only links made later. No good case for a folder herdr reports through an old link (`/tmp`, `/var`): `newThreadWorld` takes `RealDir` first. By reading it works |
| "the program deleted it" :342 | uses an id that never existed. When the agent is in the list and its record is gone, `ended.go:304` finds nothing and starts anyway: `start_failed` with the program's words, not `SayNotKept` |
| `seesStarts`, all starts | the false herdr opens where it is told. No test has a terminal that opened elsewhere |

Missing too: different case, a FIFO, an I/O error.

## The six questions
1. **Folder.** With a branch: nothing found but the milliseconds in S1. The path comes only from the daemon's record (`r.Cwd`), never from `.git`. An agent can forge the whole chain (`.git` to a folder of its own with `gitdir` and `HEAD`) and so look as if it were on its branch. It gains only its own folder, where it was before. Pointing to another worktree is refused, as `gitdir` must lead back. Parent, subfolder, copy, link, main checkout: refused. Without a branch: S1.
2. **Permission.** The arguments are resume, model, effort, `e.args`: the same as at the first start, none from the record but model and effort, which are checked again. No flag is added. The session must be a UUID. **But the same arguments are not the same permissions:** see "Not decided" 1 and 2. The git call at `threadfolder.go:131` reads settings an agent can write; I know of none that lets `symbolic-ref` start a program. It should still use the guard the engine has (`internal/projects/facts.go`, `git`).
3. **Two agents, wrong agent.** Two calls at once: `s.reopening` holds, also against the owner's Open again. Claude Code: its process files are asked. Codex: S4 B and S6. No terminal is taken over and nothing is typed here; `Deliver` is not changed.
4. **Other rules.** Not changed. `UserReopen` has no `project`, a lead has no `Folder`, New agent has no `Session`; `threadDir` needs all. The order of arguments changed only where model and resume come together, which did not exist before. `EarlierAgents` and `has` do not read `silent`. The lead's words stay (`ErrReopen.Error`).
5. **Reasons.** S2, S4, S5. `/tmp`, `/private/var` and a linked home are handled: `threadFolder` resolves the run's folder, and git writes the real path into `gitdir`. A worktree moved to another disk with a link left behind reads "gone": safe, but not quite true.
6. **Tests.** S7.

## Branch names and herdr's place
- **Branch: read correctly.** `internal/projects/suggest.go:563` makes `"sheepdog/" + p.ID + "/" + r.ID` and puts the same into the run. `worktree.create` gets it unchanged (`internal/herdr/client.go:319`). `p.ID` is `p` and four letters, the key is `project.run.random` (`store.go:702`), so the cut at the first dot gives the project.
- **Place: what the code says is used correctly, but the code does not know it.** Herdr chooses (`client.go:312-314`). The run's folder is the `cwd` of the new terminal (`spawn.go`, `cwd = pane.Cwd`), not herdr's `checkout_path`. So "outside the project folders" is an assumption of the contract, and that `cwd` is the top of the checkout is one of this change. Should herdr open a subfolder when the project is a subfolder of its repository, `.git` is not there and every such thread is refused as "gone".

## Not decided by reading
1. Whether Claude Code and Codex bring back a permission or sandbox mode given by hand in the old terminal (contract section 15, try 3).
2. Whether settings the agent wrote into its worktree (`.claude/settings.local.json`, `.codex/config.toml`) give it more at reopening. The code neither looks at them nor says so. At the first start these files came from the commit. Try: write an allow rule there, close, reopen, look.
3. Where herdr puts a worktree, what `cwd` it reports, also for a project in a subfolder (try 2, with a monorepo).
4. Where herdr opens a terminal when the folder is gone at that moment.
5. Whether `codex resume <id>` takes `-m`, `-c` and `--add-dir` behind the id.
6. Which case of letters each program writes into its record on a Mac (S4 A).
7. Whether herdr's `cwd` of a terminal moves when the agent changes folder. If so, `ended.go:291` refuses an honest thread though the program's own record is right; then the record should decide.
