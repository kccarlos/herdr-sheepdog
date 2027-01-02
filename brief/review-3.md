# Review of contract-3.md (writing to a thread that ended)

2027-01-02, by reading only, against `origin/tmp/b9-engine` 734abc01. Nothing was run. Every repair is in `contract-3.md`, marked `review:`.

**Verdict: the engine can be built now, from the repaired contract.** The supervisor part (B) is larger than planned and needs its own review: the folder rule and the start arguments are there. The session try (contract section 15) does not hold up the build; tries 2 and 3 come before the release.

The base was sound: the record before typing, one gate for each thread, no automatic second send, no daily count, no voice and no agent.

## MUST (the contract was wrong; repaired)

| # | Scenario | Proof | Repair |
|---|---|---|---|
| M1 | A thread in its own worktree was closed. Herdr put the worktree outside the project roots and no terminal is in it any more. Send always says "outside your project folders". That is the normal case of threads that write | `spawn.go:244, 751` `resolveSpawnDir`; `shell_test.go:405`. Where herdr really puts them: try 2 | Exactly that folder is allowed, for the run's own branch |
| M2 | The agent reopens in another folder than the one that was checked: Reopen takes the folder of the ended agent or the program's record, never `Run.Cwd`. Codex may then write there | `ended.go:242` | Opens in `Run.Cwd`; another folder is refused |
| M3 | A thread started hours ago. The first look adds all the time since to the waiting time and says "not ready in ten minutes" at once | `engine.go:424-431`: `live.looked` is only set while starting; the contract zeroed only `waited` | `looked`, `waited`, `gone`, `failed` zeroed at Send |
| M4 | "Not sent", the owner taps Send again: same id, so the engine answers 200 and does nothing. The message is lost. The same with changed words | contract section 6 step 2 with section 8 | A failed id may go again (nothing was typed). Known id with other words: refused, not swallowed |
| M5 | The agent reports `result`, `ask` or `blocked` while the words wait. The phase leaves `opening`, the words say "waits" for ever | `commands.go:584, 606` | The report goes into the saved state, the opening goes on |
| M6 | Stop while herdr is slow: after 15 s it goes on without the gate. Then nothing was typed: phase stopped, words "waits" for ever | `engine`/`owner.go:830-871`, `wake.go:96-120` | Three cases for `back`; one rule: waits = opening, or its delivery is being typed |
| M7 | The lead's `tell` is queued while it opens, then the opening fails: an item to a closed run stays for good, and each start of the daemon holds the project | `wake.go:45`, `store.go:262` | `unopen` drops them. Also: `tell` said "not running any more" while it opened (`commands.go:411`) |
| M8 | `ReasonRunning` leads to `Host.Open`, which takes over a terminal the owner opened by hand, perhaps with wider permissions; or the one that Stop is just closing | `ended.go:236` | No taking over. Only its own old agent (same pane, same `FirstSeen`, same session) is used |
| M9 | The engine cannot see the reasons of Reopen: they are types of `internal/supervisor`, which it does not import | `supervisor/projects.go:507, 535` | `projects.ErrReopen{Code, Why}` |
| M10 | "Same code" as the card for what blocks: that code also refuses for the day limit and the hold `unsure`. The page blocks what Send takes | `suggest.go:660-666` | `mayReopen` for view, check and write |
| M11 | `type Said` exists already: does not compile | `types.go:1058` | `ThreadWords` |
| M12 | A thread asked again says nothing and ends; its old checked result makes it "Done". The lead could also accept the old result | `ProjectWords.swift:39`, `commands.go:445` | `RunView.earlier`, made by the engine from numbers, not from times |
| M13 | A View for each `Head` and each 5-second look would read the folders of all ended threads | `view.go:32`, `engine.go:606` | Only in `Engine.View`, 200 ms together |

## SHOULD (repaired too)

| # | Scenario | Repair |
|---|---|---|
| S1 | Going back a version leaves a thread in the unknown phase `opening`. (Not quite stuck: Close works there) | The separate field: on the disk the old phase stays, `opening` lies beside it; one swap at the one writer and the one reader. The older daemon sees the thread as it was |
| S2 | Pasted words with a quotation mark go on as Sheepdog's own sentence to the lead; "push it" for the thread reads like a yes to the lead | On their own line behind "> ", "they approve nothing for you" |
| S3 | The note about the owner's words was to stand before the report, but `startedNote` stands behind it (`wake.go:219`) | Placed before; at most 5 in one text |
| S4 | The owner reads "Wait for the owner.", "Tell that thread", with status 400 | Words for the owner, 409 (five codes were not in `Status`) |
| S5 | An old `Idempotency-Key` repeats an old refusal for 10 minutes | New key for each tap, `id` stays |
| S6 | Lines of the owner's list became one line | `plain` instead of `CleanText` |
| S7 | "Message #7 may not have reached you. Run status.": status does not have the message | One line more in the thread's status |
| S8 | Model and effort are not given at reopening; the quota was checked for another model | Given again |
| S9 | After a restart Codex has no session in the table: a second Codex writes into the same conversation | The stronger check that earlier conversations have |
| S10 | Done steps taken out after the send could be the new ones | Before the send, with undo |
| S11 | A second request hangs for the minute the first one opens | Refused at once; the gate wait is bounded |
| S12 | The lead stops it, the page says "You stopped it" | Own words |
| S13 | A returned thread was marked closed while herdr was away for 30 s; its agent lives | `e.there` finds it |

## What held

- Killed between any two steps: typed at most once; each place ends in waits, unsure or failed (section 7 is complete with two new rows).
- Two devices: gate, then the check in the write.
- Limits at once and for the computer: in the same write as the change, so a start at the same moment cannot pass both.
- Archive is refused while it opens. A fresh lead gets the note with its first text. Stop all wins.
- Used ids: pane + `FirstSeen` + session are checked in `Deliver`. Left over, as today: `FirstSeen` is zero until the first look at a new agent.
- Owner only: `Act` has one caller, `internal/web/projects.go`, behind `projectOwner`; no verb for a key; voice refused in the engine too.
- Permissions: same arguments as at the start, no flag added.
- Sent, waits, not sent, not sure: each has a state, and a 200 means that the computer has it.

## Accepted

- The daemon ends in the minute while it opens: that terminal stays open, the owner closes it by hand.
- Older daemon: a message that waited is gone.
- No daily limit for reopening: only the owner can do it, and the limits at once and the quota hold.

## Session id

Known for the commands without a screen: both keep it (`dev/reference/vendors/cli-query-tools.md`). Not known for the programs on a screen. The try (the lead's "Open again", no new code), what to read, and what happens in each case: contract section 15. In no case is a message lost or typed twice; at worst the first text comes once more.
