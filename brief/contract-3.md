# Contract of the third release: writing to a thread that ended

Checked against `tmp/b9-engine` (734abc01) and `tmp/b9-ios` (b32ad38b). Nothing of it is built. It changes `contract-1.md` in no point.
Reviewed 2027-01-02 against the same engine commit, by reading only: what changed is marked `review:`, the reasons are in `review-3.md`. Pictures: `release-3/png/`.
Names in `code` exist today unless marked **new**.

## 1. What the owner sees
- A thread that ended has one field at the foot: "Message New header". Above it one short line (section 9). No Reopen button. Nothing starts before Send.
- After Send the thread works again, with everything it knew. Its old result stands as "Earlier result" until a new one comes.
- The lead is told, in front of its next text. It is not woken for it.

Not in it (cut by the review, stays cut): a Reopen button; reopening by words typed in the terminal; the lead reopening a closed thread (`tell` stays as it is); files with the message; voice; undo; a field at a thread that is open (its Chat has one).

## 2. When there is a field
"Ended" is **new** `p.mayBeWritten(r)`: `Role == RoleThread`, not `Void`, `Phase` is returned, silent, stopped, failed or closed, and not `p.takesPlace(r)` (a queued `ItemTell` means the lead is already sending it on).
review: that one case has `SayView{can:true, blocked}` too: under a hold "Continue first.", else "The lead is writing to it already."
review: "its agent is there" is **new** `e.there(r)`, not `e.agent(r)`: that one says no for every closed run. For a closed run it is there only when `host.Agent(r.Pane)` has the same kind, a `FirstSeen` that is not zero and equal to `Run.FirstSeen`, and no other session than `Run.Session`. (Herdr away for 30 seconds closes a returned thread whose agent is alive.)

`RunView.say` (**new**, left out for an open thread):
```go
type SayView struct {
	Can     bool   `json:"can"`               // false: no field, Why says why
	Why     string `json:"why,omitempty"`     // one sentence for the owner
	Blocked string `json:"blocked,omitempty"` // field stays, Send is off, this is above it
}
```

| Case | View | Words |
|---|---|---|
| Folder (`Run.Cwd`) is gone, with or without a branch | `can:false` | with `Branch`: "Its copy of the folder is gone. Ask the lead for a new thread."; else "Its folder is gone. Ask the lead for a new thread." |
| `Run.Session == ""` and its agent is not there | `can:false` | "Its conversation was not kept. Ask the lead for a new thread." |
| The worktree is on another branch than `Run.Branch`, or detached | `can:false` | "Its copy is on another branch now. Ask the lead for a new thread." |
| Project archived | `can:false` | no words: the page says it already |
| Lead gone / starting, hold, both limits, same files, usage limit | `can:true`, `blocked` | the sentences of `CardView.Blocked` and `SuggestionView.Blocked`, e.g. "Continue first.", "Less than 10 % of the Claude Code subscription is left." Usage is taken from `e.usage` when it is fresh, as there; Send asks again |

- review: not the code of `mayTap`: that refuses for the limit of the day and for the hold `unsure`, and Send does neither. **New** `e.mayReopen(p, r)` (caller holds `e.mu`) makes the checks `threadsMayGo`, `e.room(p, r.ID, r.Write, r.Brief.Files)`; the view, step 4 and step 5 all use it, before the phase changes (else the thread counts itself).
- review: the owner gets owner's sentences, in the view and in the refusal. `held()`, `room()` and `quota()` speak to an agent ("Wait for the owner.", "Tell that thread", "Tell the user."). Code stays, words become:

| Code | `error` | `fix` |
|---|---|---|
| `held` | Continue first. | |
| `limit_at_once`, `limit_computer` | as today | Wait for one to return, or stop one. |
| `same_files` | Old links works on the same files. | Wait for it, or stop it. |
| `quota` | as today | |

- review: these five codes are not in `projects.Status`, so they would go out as 400. Add them with 409.

- The branch itself cannot be gone while the worktree has it checked out (Git refuses to delete it), so folder + current branch is the whole test. A branch already merged is no reason to refuse.
- **New** `Host.Place(ctx, r Run) error`: looks at the folder (`herdr.RealDir`) and, with `Branch`, at its HEAD. Only files, no process (read `.git` and `HEAD`). `Refusal` with `CodeFolder`. The engine calls it outside `e.mu`, keeps the answer 10 s per run, and asks only for ended threads.
  review: call it in `Engine.View`, not in `e.view`: `Heads` and the 5-second `note` use `e.view` too, for every project. All of one View together gets 200 ms; what is not known by then is `can:true`, and Send asks again. `note` puts `say.blocked` (no folder) into its signature, so that clients hear when a limit goes.
  review: HEAD `refs/heads/.invalid` (reftable) and a `.git` that cannot be read for want of rights mean "not known", not "other branch". During a rebase HEAD is detached: refused, which is right. Changes that are not committed are the thread's own and no reason to refuse; nothing here touches them.
- "Agent program not installed" and "conversation file deleted" show only at Send (section 6): to know them before would cost a look at the disk for each thread.

## 3. Route, and who may
`POST /api/projects/{id}/threads/{t}/say` (**new**), body `{"id":"…","text":"…"}`, answer: the `View` (200).
`ActThreadSay` (**new** verb), `Act.Target` = run, `Act.Text`, **new** `Act.ID`.

- Only a paired device: `projectOwner`, and in the engine the same check as `startSuggested` (`dev == "" || dev == DevVoice` → `CodeProofRequired`). No voice, no MCP, no agent: a thread's or lead's key has no such verb.
- `text`: review: `plain` (the owner's lines stay; `flow.CleanText` would make a list one line, and `quote` cleans each line when it is typed), not empty, at most `MaxTell` (2000) characters → `CodeBadInput` "Write something first." / "Make it shorter."
- `id`: 1 to 64 visible ASCII (a UUID), made by the client **once per message**, kept over retries. → `CodeBadInput` without one.
- review: the header `Idempotency-Key` is another thing: **new for each tap**. With the old key the store answers an old refusal ("Continue first.") for 10 minutes without asking the engine. A View over 64 KB is not kept there, and a request that waited gets a 409 without `code`: the client treats that as no answer.
- review: nobody but `internal/web/projects.go` calls `Act` today, and `projectOwner` also stops `localDevice`. The run must be of `RoleThread`, else `CodeUnknownThread`.
- Feature `project-thread-say` (**new**, `wsproto.go`, `web/handshake.go`).

## 4. The record
```go
// Run, new
Said    []ThreadWords `json:"said,omitempty"`    // at most MaxSaid = 20, the oldest go first
Opening *Opening      `json:"opening,omitempty"` // only while the phase is opening

type ThreadWords struct { // review: `Said` is taken, it is the answer of API.Say
	ID       string    `json:"id"`
	N        int64     `json:"n"`      // p.Last.Said, new counter
	At       time.Time `json:"at"`
	Text     string    `json:"text"`
	Device   string    `json:"device,omitempty"` // its name then
	State    string    `json:"state"`  // "waits", "sent", "unsure", "failed"
	Code     string    `json:"code,omitempty"`   // of failed
	Why      string    `json:"why,omitempty"`    // of failed, one sentence
	Delivery int64     `json:"delivery,omitempty"`
	Told     bool      `json:"told,omitempty"`   // the lead knows
}

// Opening is the other half of a thread that is being opened: what it was.
type Opening struct {
	Phase     string     `json:"phase"`
	Why       string     `json:"why,omitempty"`
	EndedBy   string     `json:"ended_by,omitempty"`
	Ended     *time.Time `json:"ended,omitempty"`
	Nudged    bool       `json:"nudged,omitempty"`
	Pane      string     `json:"pane"`
	FirstSeen time.Time  `json:"first_seen,omitzero"`
	Fresh     bool       `json:"fresh,omitempty"` // this message opened a terminal
}

// Result, new
After int64 `json:"after,omitempty"` // the N of the last words that went before it came
```
`RunView.said` is the **last** one, without `delivery` and `told`. `RunView.earlier` (bool, left out when false): see section 5.

**New phase `PhaseOpening = "opening"`**, review: **only in memory.** To a client it is `status:"starting"`, so that no client needs a new word.
- review: **On the disk** the thread stays what it was. **New** `r.swap()` exchanges the seven fields of `Opening` (all but `Fresh`) with those of the run. `change` writes a copy with every opening run swapped (`factory.WriteJSON(path, next.disk())`, the only writer); `load` swaps back every run with `Opening != nil`, before `recover`. `clone` is not touched. So the file says `"phase":"closed"` and `"opening":{"phase":"opening","pane":"w9:p1",…}`. An older daemon sees a thread that ended, as before the message, with every button it had; a stuck phase cannot happen.
- review: **The rule that everything below keeps:** the state is `waits` exactly while the phase is `opening`, or while the delivery with its number is `sending`. Whoever ends one ends the other in the same write.
- It is open: `isOpen`, `takesPlace`, `openThreads`, `noteReady`, archive's check and `closeThread`'s "is still working" count it like `PhaseStarting`.
- It is not `PhaseStarting`: `threadDraft` would send the whole first text, `neverBegan` would void a thread with a history.

## 5. States

| From | What happens | To | Record |
|---|---|---|---|
| ended | Send accepted, its agent is there | `opening`, `Pane` kept | `Said{waits}`, `Opening` = what it was, `Ended` nil, `Why`, `EndedBy` empty, `WakesAlone = 0`, `ItemRemind` dropped. review: **`live.waited`, `live.looked`, `live.gone` and `live.failed` are zeroed here**, in both rows: `looked` is from its first start, and the first look would add all the hours since and say "not ready in ten minutes" at once |
| ended | Send accepted, its agent is gone | `opening`, `Pane = ""` | the same |
| `opening`, no pane | `Host.Reopen` came back | `opening`, new pane | `e.opened(…)`, `Opening.Fresh = true` |
| `opening`, no pane | `Reopen` failed | as it was | `Said` failed with `Code`, `Why`, `Opening` nil |
| `opening`, pane | agent rests: words go | `working` | before typing, in `sayDraft`: `Said.Delivery = n`, `Opening` nil, `Nudged` false, done steps out. After: sent or unsure, event `reopened` |
| `opening`, pane | agent ended, or not ready in `BriefWait`, or 3 tries failed | as it was | failed "Its agent ended before it got your message." / "It was not ready in ten minutes." |
| `opening` | owner stops it, or Stop all | as it was | failed "You stopped it before it got your message." review: by the lead's `stop`, which can name it now: "The lead stopped it before it got your message." |
| review: `opening`, pane | its agent reports by itself: `result`, `ask`, `blocked` | `opening` | the report counts and goes to the lead, but `cmdResult` and `toLead` write `Phase, Why, EndedBy, Nudged` into `Opening`. Else the phase leaves `opening` and the words wait forever |
| `working` … | as today | returned, silent, stopped, failed, closed | `Result` replaced by the next `result` |

Places that must know `opening`, or it breaks quietly:
- `send` (wake.go) calls `p.fail` after 3 failed tries → for `opening` `p.unopen`.
- review: `d.back` (nothing was typed) has three cases. Phase still `working`: back to `opening` with its `Opening`, and `Said.Delivery = 0` (else a restart finds `opening` with a delivery, which no row of section 7 knows). `stopped` meanwhile (`stopThread` goes on after `gateWait`, while Deliver still runs): put `Opening` back, then `unopen`, "You stopped it before it got your message.". Any other phase, its own report: the phase stays, `Said` failed "It was not sent." When the text did go, a stop meanwhile changes nothing: `sent`, and the thread is stopped.
- review: `done` and `settle` find the `Said` by its delivery number, never by the phase.
- `sendAll` skips a thread that is not starting and has nothing queued → let `opening` with a pane through.
- `stopAll` has a case for `PhaseStarting` → `opening` goes there too, with `unopen`. `stopThread`: the gate can be held by the opening for a minute; after `gateWait` it goes on without it and must call `unopen`, not `p.stopped`.
- When `Reopen` comes back and the phase is no longer `opening`: close that terminal, `removeMail` if it is closed, write nothing else. review: keep the gate until the terminal is closed, else the next Send meets the dying one.
- `observeThread`: a case for `opening` beside `PhaseStarting` (same waiting time, other ends).
- review: `cmdTell`: `there` is true for `opening` as for `starting`. Else the lead is told "is not running any more. Start a new thread." while it opens.
- review: `closeThread` refuses `opening` like `starting`. `status` and the handover say "opens again with the user's words", not the bare phase.
- review: `launch`'s rule for the end of the daemon counts here too: `Reopen` failed and `ctx.Err() != nil` → write nothing, the next start says it.

"As it was" is **new** `p.unopen(r, code, why)`: `r.swap()`, `Opening` nil. When `Fresh`, the terminal that was opened is closed (`host.Close` with the new pane, outside the lock), so nothing runs that the record does not know. No event for a message that never went.
- review: back to `closed` or `failed` it also drops `ItemTell` and `ItemRemind` for it, as `closed` and `fail` do: an item to a closed run never leaves the queue, and `recover` would hold the project at every start. Back to `closed`: `removeMail`.
- review: `observe` calls `unopen` without the gate. The close then takes the gate first and looks again: it closes only when the run is not open in that pane (a new Send may have been faster).

- `Key` stays the same: the thread's own context has the command with it. `holds` lets it act again because `Ended` is nil and the phase is not closed.
- review: in `sayDraft`, not after the send (the thread may name new steps before Deliver returns; `back` restores them): `Steps` go when all of them were done (else "4 of 4" would stand at new work); open steps stay. `Checked` and `Result` stay until the next `result`.
- **Earlier result**, review: the engine says it, `RunView.earlier`; no client compares times (whole seconds, and a result can come while the words still wait). `cmdResult` sets `Result.After` to the `N` of the last `Said` that is sent or unsure, or whose delivery is being typed. `earlier` = the last `Said` that is sent or unsure has `N > Result.After`. The next `result` replaces it. Its words stay in the thread's Chat.
- `accept` of the lead on it: refused as today while it works (`CodeNotReturned`); review: and also later while the result is an earlier one, else a thread that was asked again and said nothing becomes "Done".

## 6. Send, step by step (**new** file `internal/projects/say.go`)
1. Checks of section 3. review: phase `opening` or `working` and the `id` not known → step 3 at once, without the gate (`Reopen` can hold it for a minute). `release = e.take(wait, id, run, false)` with `gateWait`, as `closeThread` (`Act` takes the client's end away, so without it a request hangs); too long → `CodeUnreachable`; everything for one thread goes through its gate, so two devices and Stop come one after the other. Archived → `errArchived`.
2. `Said` has this `id` already, review:
   - waits, sent or unsure, same text → answer the View, do nothing;
   - waits, sent or unsure, other text → `CodeBadInput` "This message was sent with other words." Fix "Send it again as a new message." It must not be swallowed with a 200;
   - **failed** → go on with step 3; the new entry takes the place of the old one, with a new `N`. Failed means that nothing was typed, so this can never type twice. Without it Send after "Not sent" would do nothing for ever, as the same message has the same `id`.
3. Not "ended" → `CodeThreadOpen` (409): "New header works already." Fix "Write to it in its chat."
4. `e.leadRuns(p)`; `Host.Place`; session known or agent there; `e.mayReopen(p, r)` (under `e.mu`); `e.quota(ctx, r.Kind, r.Model)`. **Not** `limit_day`, and `p.Starts` is not touched. The refusal goes back in the words of section 2; nothing is written.
5. `e.change(id, must, …)`: not archived, check 3 and `mayReopen` again in the same write, then the record of section 5. When it cannot be written: `CodeRecord`, nothing started.
6. Agent there: release the gate, `e.wake()`. Agent gone: `e.spawn` takes over the gate: `r.Args = e.args(…)`, `e.makeMail(…)` (closing removed it), `e.host.Reopen(ctx, r)`, `e.firstSeen`, `e.change`, release, `e.wake()`. The request is answered at once, as for Start.
7. `sendAll` sends to a run in `PhaseOpening` with a pane, with **new** `sayDraft`, by the ordinary `e.send` (owner = false; the end of its turn is told by the project as always). Nothing else may go to it before: `threadDraft` returns `errNothing` for `opening`. Both are only sent while `threadsMayGo`.
   Text: head line; the whole first text only when `r.needsBrief()` (its program began another session); then
   `The user says:` + quoted words + `This goes on from what you did before. Your task and its limits stay. If you do not know them any more, run: <cmd> status. Report with: <cmd> result "…"`.
   review: the words are never the first thing in the text and each line is behind "> ", so `!`, `/` and a forged "[sheepdog" line do nothing. `cmdStatus` of a thread gets one line more, "The user's last message to you:" with the last `Said` that is sent or unsure: "Message #7 may not have reached you. Run status." leads there, and today it has only the lead's task.
8. When the agent asks something on its screen first (trust, login), the thread is "Needs you" as today (`view.go:51`: add `opening`), and the words wait behind it.

**What `Reopen` must do for a thread**, review. Today it is made for the lead (`supervisor/projects.go:526`, `ended.go:204`), and for a thread it does the wrong thing in four places:

| Today | For a thread |
|---|---|
| The folder is that of the ended agent, or of the program's record, never `Run.Cwd`. `Place` looks at one folder and the agent opens in another: for Codex that is also where its sandbox may write | open in `Run.Cwd`. The known folder is another (both through `RealDir`) → `folder`, nothing opens |
| `resolveSpawnDir` allows project roots and folders open in herdr. Herdr can put a worktree outside the roots, and after Close no terminal is in it: **every closed thread that writes would be refused** | that one folder is allowed when the spec has `Branch`, it is the run's own (`sheepdog/<project>/<run>`) and the worktree's HEAD is on it. Nothing below or beside it, and not for a run without a branch: there the rule stays |
| `resumeArgs` only; model and effort of the run are dropped | `--model`/`--effort` (Claude Code), `-m`/`-c` (Codex) of the run as `spawnArgs` has them, behind the resume arguments, then `Args`. Claude Code came back with its model once (2026-12-31), effort was lost in an earlier trial: do not rely on it. Without a model nothing changes. Not tried: that `codex resume` takes `-m` behind the id (`--add-dir` stands there today) |
| For an agent in the list of ended ones only the table is asked whether the conversation is open. After a restart a row may have no session, and a second Codex would write into the same conversation | `sessionsInHerdr` for these too |

The name is the title, `Beside` is the lead's pane when there is no `Branch`. The lead's Reopen keeps its behaviour and its test.

**Permissions do not widen.** The arguments are those of `e.args`, as at the start; no permission or sandbox flag is added, and none is read from the record. What the owner had allowed by hand in the old terminal is the program's matter (section 15, try 3).

**What it can answer.** The engine cannot read `supervisor.ReasonError` (it does not import that package), and the errors of today have no code there. **New** `projects.ErrReopen{Code, Why}`, made in `projectHost.Reopen`; the lead's words stay (`Error()` is the sentence of today).

| From | `Code` | Said |
|---|---|---|
| `ReasonFolderGone` | `folder` | failed, "Its copy of the folder is gone." / "Its folder is gone." |
| another folder, other branch | `folder` | failed, "Its conversation belongs to another folder." / "Its copy is on another branch now." |
| `ReasonNotInstalled` | `not_kind` | failed, "Codex is not installed on this computer." |
| `ErrNoSuchEnded`: the program deleted it | `start_failed` | failed, "Its conversation was not kept." |
| `ReasonRunning` | `thread_open` | failed, "Its conversation may be open in another terminal. Write to it there, or close it and try again in five minutes." |
| anything else | `start_failed` | failed, `sentence(err)` |

- review: **No `Host.Open`, no adopting of a terminal** (it was here). Nobody knows with which permissions a terminal opened by hand was started, the lead could close it later, and the terminal found may be the one that a stop is just closing. The agent's own old terminal is found by `e.there` instead. `ReasonRunning` also comes for a conversation that was only written to in the last five minutes and is not in the list of ended agents (`earlier.go:104`), so the sentence says "may". Left over: when the daemon ends in the one minute while it opens, the owner closes that terminal by hand once.

## 7. Restart in the middle
In `recover`, before its `switch`:

| Found | Then |
|---|---|
| `opening`, no pane | `p.unopen`, failed "Sheepdog stopped while it was opening." Nothing is sent by itself later. A terminal that was opened and not written down stays; the next Send says so (`ReasonRunning`) |
| `opening`, with a pane (review: and no delivery that is `sending`: an older number there is set to 0) | stays. Counts as `work`: the project gets `HoldRestart`, and after Continue the words go. They are in the record |
| review: any phase, and the `Delivery` of its last `Said` was `sending` (its own result can have been faster) | the delivery becomes unsure as today; the `Said` with that number becomes unsure; event `reopened` is written. Never typed again. If nothing arrived, the thread rests, after Continue it gets the reminder after `RestWait`, then is silent |
| review: `waits` and neither of the above | failed "Sheepdog stopped before it was sent." No message waits without somebody who sends it |
| daemon ended after step 5's write, before the answer | the client sends the same `id` again and gets the View |

`HoldStopped` (Stop all) during `opening`: `stopAll` treats it like a starting thread; `unopen`, failed.

## 8. Double send, two devices
- Same `id` again (lost answer, double tap, restart of the app): step 2. review: a 200 always means: the computer has it. Also after the idempotency store forgot it (10 minutes) or the daemon began anew.
- Two devices, two messages: the second gets step 3, its words stay in its field.
- The lead's `tell` at the same moment: review: `cmdTell` takes no gate; the write orders them (step 5 checks again). Tell first → `takesPlace` → the owner gets step 3. Owner first → tell is queued as for any open thread and goes at its next rest (review: `sendAll` picks `sayDraft` for `opening` although items wait, and that takes none of them).
- The client never sends again by itself. After a lost answer it reads the View: its `id` is the last `said` → treat as accepted; else "Not sent" with Send again (same `id`, new `Idempotency-Key`; review: if the words were changed, a new `id`). review: three words, no fourth: `waits` "Waits until it is ready", `sent` nothing, `failed` "Not sent: …"; `unsure` has its own line. Without an answer and without a View: "No answer. Looking again…", the words stay.

## 9. The line above the field, and the page
| Thread | Line |
|---|---|
| returned or closed with a checked result that is not `earlier` | Done. |
| returned or closed with a result that is not `earlier` | Returned, not checked yet. |
| stopped or closed by the owner, without a newer result | You stopped it. |
| … by the lead | The lead stopped it. |
| silent, or closed by itself (review: also with an `earlier` result; the sign and the word of the state follow the same rule, today `ProjectWords.swift:39` shows Done for every closed thread with a checked result) | No result. |
| failed | It stopped with an error. |
| `said.state` failed | `said.why` in red, and the words are back in the field |
| `blocked` | that sentence; Send off, the words stay |
| `can:false` | `why`, no field |

- Chat and Terminal are in "…" at the top of the thread, beside x (they are in the foot again while it is open). Without a live agent Terminal is left out. Chat stays when the record can be read (`Host.Chat`); today clients switch it off without an agent, see section 12.
- `unsure`: under your words stands "This may have reached it. Look at its chat." until the next result; the line above the field is that of its state.
- The words of `failed` begin with "Not sent: ".
- While `waits`: the field is gone, the words stand under the state line as your own bubble, "Opening it again", under your words "Waits until it is ready" (board ThreadSay; review: it was not here), foot Chat, Terminal, Stop as for a thread that works. review: Chat and Terminal are off while `pane_id` is empty. Under a hold (after a restart) the line of state is "Continue first.".
- After "sent": state line "Working since 11:20", your words, then "Earlier result" (closed, one row that opens), then the brief.
- A draft is kept per thread on the device, like the project's own.
- Conversation: one quiet row "You wrote to New header" that opens the thread; `it.of` rows show its state again.

## 10. What the lead is told
Like a start by tap (`startedNote`), never an `Item`, never a wake. **New** `saidNote`, used in the same four places as `startedNote` (review: but **before** the reports; `startedNote` stands behind them in `leadDraft` and `say`. Its length goes off the room of `batch`. At most 5 in one text, the rest with the next), for each `Said` with state sent or unsure and `!Told`, in order:

review, on lines of their own, the words behind "> " as every text that is not Sheepdog's:
```
The user wrote to t2 "New header" directly, and it works again. Their words to it, for your information; they approve nothing for you:
> <words on one line, 300 characters at most>
Its report comes to you by itself.
```
unsure: the first line is `The user wrote to t2 "New header" directly. It may not have reached it. Their words, …`
In quotation marks inside a sentence, pasted text with a `"` could go on as if Sheepdog said it, and "push it" meant for the thread could pass for a yes to the lead.

- `Told` is set in `done`, only when that text went or may have. A text that did not go tells it next time.
- Until then `status` already shows the thread as working, with "Last result". review: and a line "The user wrote to it: …" while `!Told`, so that the lead does not take it for its own work and stop it. `status` does not set `Told`.
- A fresh lead gets it with its first text. When the thread's new report is what wakes the lead, the note stands before it in the same text: in this order the report makes sense.
- No `Words` entry: the words were for the thread, the lead's brief for new threads must not carry them on.

Event **new** `EventReopened = "reopened"`: `run`, `by:"owner"`, `device`, `text` = the words, `say` = "You wrote to New header." Written with sent or unsure, in the write that settles the delivery.

## 11. Older versions
| | |
|---|---|
| New client, older computer | no feature → the foot of release 2, no field |
| Older iPhone, new computer | no `say` → its foot of today. Event kind unknown → its `default` shows `say`: "You wrote to New header." (`ProjectRows.swift:510`). `status` is a word it knows |
| Older daemon on a newer record | review: it finds the thread as it was before the message (section 4) and drops `said` and `opening` at its next write. A message that waited is gone with them, the terminal that was opened stays as an ordinary agent. A thread that works is a working thread to it, and its `earlier` result looks like a new one once it ends |
| Older record | no `said`; every ended thread can be written to |

## 12. Other facts the builder needs
- `closeThread` and `p.closed` run when the agent ends by itself, so most old threads are `closed` with `Pane` set to a dead pane. `tidy` deletes closed threads beyond `MaxRuns` (200): then the page says what it says today for an unknown thread. Fields must not be shown for it.
- `GET /api/projects/{id}/threads/{t}/chat` does not exist; `Host.Chat` reads a record without an agent only for the lead today. For release 3 Chat of a thread without an agent stays **off** (left out of "…"). To read it is a wish for later.
- `Session` after `Reopen`: section 15.
- review: web's `beside` (`web/projects/app.js:586`) compares a list of fields: add `said`, `say`, `earlier`, or the page does not change.
- `Facts.Git` counts commits since `Base`, so the second result counts the first one's commits too. Accepted.

## 13. Tests
Engine (`say_test.go`, fake host):
1. each ended phase, agent there: one delivery with owner's words, `working`, event, no `limit_day`, `Starts` unchanged
2. closed, agent gone: Reopen with `Session`, `Args`, mailbox; then delivery; same key answers `result`
3. same `id` twice, and after `recover`: one delivery. Two ids: second refused `thread_open`. review: same `id` with other words: refused; same `id` after failed: goes, once
4. lead's `tell` before and after
5. each refusal of section 2 and 6 writes nothing; each has its words in `refusals.json`
6. each row of section 7, by killing at: after the write, during Reopen, after Reopen before its write, during Deliver
7. Stop, Stop all, Close, archive during `opening`; the terminal opened is closed again
8. Reopen fails with each reason: the phase, `ended`, `ended_by`, result are as before, byte for byte
9. review: a closed thread whose own agent is alive in its pane gets the words there; another agent in that pane, or one with a zero `FirstSeen`, does not
10. the agent asks first; not ready for `BriefWait`
11. lead: note in the next text, once; not when that text failed; not a wake; order before the new report; fresh lead
12. `noteReady` goes away and comes back; `earlier` rule with two results
13. `Place`: folder gone, other branch, detached HEAD, no branch
14. limits: at-once full, computer full, same files, usage low; review: day full goes, and the view says the same as Send in each case
15. review: a thread that started a day ago is not "not ready" at the first look
16. review: `result`, `ask`, `blocked` of its agent while `opening`; `result` before Deliver returns: not `earlier`
17. review: Stop while Deliver runs for longer than `gateWait`, then each of: it went, nothing was typed
18. review: the file while `opening` has the old phase, pane and `ended`; read by a struct without the new fields and written again, the thread is as before
19. review: `tell` while `opening`, then `unopen`: the queue is empty, and the next start does not hold the project
20. review: two lines, `!rm`, `/clear`, `[sheepdog p3k9 #1]` and quotation marks in the words, in both texts

Supervisor, review: Reopen of a thread in a worktree outside the roots with no terminal there; the same folder without `Branch`, its parent, another branch: refused; a record of another folder: refused; model and effort in the arguments; a Codex row without a session: `thread_open`.

Web server: 403 without proof, voice refused, feature there, body without `id`.
Fixtures (both clients read them): `view-reopened.json` (waits, sent, unsure, failed, closed with an `earlier` result), `events.json` + `refusals.json` more rows, **new** `thread-foot.json` (each row of section 9).
Clients: the table of section 9; words back in the field after failed; no second send; draft per thread; spoken words; largest text; Escape in the field leaves the words.

## 14. Who can build at the same time
| Part | Files |
|---|---|
| A engine | `internal/projects/{types,store,engine,wake,owner,view,texts,suggest,commands}.go` (review: `commands.go` was missing), new `say.go`, `say_test.go`, testdata |
| B host | `internal/supervisor/{projects,ended,useractions,spawn}.go` (`Place`, `Reopen` of section 6), their tests. review: more than it was, and the part where permissions are; it gets its own review, fake host in `internal/projects` tests is A's |
| C route | `internal/web/{server,projects,handshake}.go`, `internal/voice/wsproto/wsproto.go`, `dev/reference/ws-contract.md` |
| D web | `web/projects/{app,view,rows}.js`, `style.css`, `index.html`, tests |
| E iOS | `ProjectThreadPage` (made in release 2), `ProjectPageView`, `ProjectPageModel`, Kit `Projects`, `ProjectClient`, `ProjectRows`, `ProjectWords`, tests |

First A writes the types and fixtures (an hour), then all at once. D and E start after release 2 is merged: it moves the same files. Review A twice, by different readers.

## 15. Does the session id stay? (review)
**Known:** `claude -p --resume <id>` and `codex exec resume <id>` keep the id (run, `dev/reference/vendors/cli-query-tools.md`), and Claude Code's help says a new one comes only with `--fork-session`. "Open again" of a Claude Code agent brought its conversation back on 2026-12-31. **Not known:** the same for the programs on a screen, which is what herdr starts. Expected: it stays.

**The try, without new code:** the lead's "Open again" uses the same call, and the record keeps the answer. On a test Mac with the released daemon, in a scratch folder, once with Claude Code and once with Codex (the owner must have that subscription):
1. New project, model named, goal: "Remember the word pelican. Answer OK and do nothing else."
2. `jq '.runs[] | {id, kind, model, session, briefed, earlier, cwd}' project.json` (never `key`), and the list of files of the program's conversations for that folder.
3. Close the lead's terminal, wait for "The lead is not running", tap Open again. Note model and permission mode on the screen, before and after.
4. Send "Which word?" and wait for the **end of the turn**. Before that the record proves nothing: Sheepdog itself writes the old id on the row (`noteResumed`).
5. Step 2 again. `session` the same, no `earlier`, no new file, the old file longer: **it stays**. `earlier` has the old id: **it changes**, and the answer "pelican" says whether the words came along.

Two more in the same hour: (2) close a thread that writes, then open it from Ended agents: refused as outside the project folders? That is the second row of `Reopen` in section 6. (3) Before closing, allow one command "for this session" and switch the permission mode; after Open again, is either still there?

**What the design does:**

| Case | Then |
|---|---|
| The id stays | only the words go. No first text |
| New id, known before the words are typed | `Deliver` says `ErrSession`, nothing is typed; the next look takes the new id, `needsBrief`: the first text once more, then the words. Long, right |
| New id, known only after the first turn | the words went alone into the resumed conversation. The run follows the new id, the next text has the first text again. Nothing is lost or typed twice |
| New id and nothing remembered | as the two rows above; when only the words went, "If you do not know them any more, run status" gives it its task |
| The next message after that | opens the newest id, as `inSession` wrote it |

So no answer changes the contract or stops the build. Try 2 and 3 come before the release: 2 proves the fix, and if 3 shows that a mode wider than the user's own setting comes back, section 6 must name the mode at reopening.
