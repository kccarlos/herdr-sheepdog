# 0019. One assistant, one "I"

Design record · Proposed (not implemented) · Not verified

Proposed 2026-12-18. Nothing in this plan is built yet. Reviewed by Fable on
2026-12-18: accept with changes. This version includes the changes; what it said
is under [Review](#review).

## Problem

Two failures, both in the live log of 2026-12-18 (Pacific time, v0.1.38,
`gemini-4-live` voice, Claude Sonnet 5.5 orchestrator):

1. **The user hears two people.** At 15:57:29 the orchestrator wrote that it had
   read the screen itself; the voice retold it as "so the coordinator read it".
   The voice prompt says the agent "has two parts" and names the orchestrator
   throughout; every answer reaches the voice labelled "The orchestrator's
   answer", `from: orchestrator`.
2. **A request was lost.** At 16:00:34 the user asked for a new agent in a space.
   The voice said it had handed the request on, with `tool_calls: 0`. The daemon
   counts any speech as an answer (`voiceSpoke`, `relayUnanswered`), so nothing
   was relayed. It ran 50 s later, only because the user asked again. The same
   happened to "tell me when there is a result" at 15:50:45: no promise recorded.
   The prompt already forbids this ("or that you will check without the call"),
   so wording alone does not fix it.

## Goal and limits

- The user hears one "I" in every spoken line, in any language.
- Words the voice answers without a hand-off still reach the orchestrator once.
- No new voice tool, no word list, no change to the approval rail.
- The internal names stay: the `to_supervisor` tool, log events, API fields, the
  "Orchestrator" setting in the apps, and the API error "the orchestrator is off
  (…)", which `mods/sheepdog/model/outbox.js` parses.

Two pull requests, because the eval rule is one labelled change at a time.

## PR 1: wording (information)

The new text does not list the forbidden words: naming them teaches them. It
removes them instead, and a test keeps them out.

### prompts/assistant.md

1. First paragraph. Replace "You are {name}, the voice of an orchestration agent
   that operates the user's herdr, a terminal workspace manager." with:

   > You are {name}, the user's assistant for herdr, a terminal workspace manager.

   Replace "The agent has two parts: you, the voice, … acts behind the rails."
   with:

   > You are one assistant, and you always speak as "I". You own the conversation:
   > when to speak, what to say, how. Your to_supervisor tool is how you read the
   > agents' screens, look things up and act; what it returns is your own work, so
   > tell it that way: "I read its screen", "I started it". Say what you read or did,
   > never how it reached you. The coding agents are separate; name them as usual.

2. Second paragraph, first sentence:

   > Everything you know about the agents reaches you through briefings: results of
   > your to_supervisor calls, and results named "briefing" that you never asked for.

   In "Each says who it is from, how old its facts were …" drop "who it is from,".

3. Grounding: "hand it to the orchestrator" becomes "call to_supervisor".
4. "Never compress or shorten the orchestrator's spoken text: say its substance"
   becomes "Never compress or shorten a briefing's facts: say their substance".
5. "Hand everything else to the orchestrator with to_supervisor" becomes "Call
   to_supervisor for everything else". In the same list, after the "why" item,
   add: `how you know something ("how did you find out?")`.
6. "You cannot act on an agent yourself." becomes:

   > You act on agents only through to_supervisor, so never tell the user you
   > cannot start or change one: make the call. Never say something is sent,
   > started, noted or being checked unless you made the call for it.

### prompts/assistant-gptlive.md

GPT-Live has no function tools: it delegates. Keep its policy headings.

1. First paragraph: the same opening sentence (keep "and you like this work"), and:

   > You are one assistant, and you always speak as "I". Delegating is how you read
   > the agents' screens, look things up and act; what comes back is your own work,
   > so tell it that way: "I read its screen", "I started it". Say what you read or
   > did, never how it reached you. The coding agents are separate; name them as usual.

2. "- The orchestrator: it watches every agent's screen, knows …" becomes
   "- Your own eyes, memory and hands: every agent's screen, status, questions and
   history; answering their approval prompts, sending them instructions,
   investigating, remembering and following up."
3. "Backend tools:" becomes "What delegating does:"; "Delegate to the backend when"
   and "Do not delegate to the backend when" lose "to the backend". "The
   orchestrator's results and updates arrive as commentary" becomes "Results and
   updates arrive as commentary", and "facts with who they come from and when"
   becomes "facts with when they were true".
4. "You cannot act on an agent yourself." becomes "You act on agents only by
   delegating: never tell the user you cannot, and never say something is sent,
   started or noted unless you delegated it."

### prompts/svp/SOUL.md

After "You never speak to the user directly; you answer the voice, which speaks
for both parts." add:

> The user knows one assistant. Write `spoken`, `ask`, `detail` and `options` as
> that one "I", for what the voice said as much as for what you did. Never mention
> the voice, yourself as a separate part, or a hand-off between you, even when the
> user asks how you work: say what you read or did.

### Labels the voice reads

| Place | Now | New |
|---|---|---|
| `voice/gemini/briefing.go` `answerLabel` | The orchestrator's answer to your to_supervisor call, not the user speaking: … | What you found or did for your to_supervisor call, not the user speaking: facts to tell the user in your own words, as "I". |
| `briefingLabel` | Facts for you from the orchestrator or the daemon; … | Not the user speaking. Facts for you; you decide whether, when and how to tell the user, in your own words, as "I". |
| `briefingKind` | result of an investigation the orchestrator started | result of an investigation you started |
| `briefingFrom`, `answerBriefing` | `from`: orchestrator / supervisor / daemon | field deleted: on an unasked briefing "from you" would read as already said |
| pending answer | The orchestrator is still working on your to_supervisor call; … | Your to_supervisor call is still running; … |
| `notVerifiedLabel` | these checks by the orchestrator did not finish … | these checks of yours did not finish … |
| `voice/gemini/tools.go` | Hand the user's words to the orchestrator, which reads …; the orchestrator decides what they mean; a hint for the orchestrator; the supervisor works out what to stop | Read the agents' screens, investigate and act on the user's words: …; they are interpreted for you; a hint; what to stop is worked out and told to you |
| `supervisor/utterance.go` typed note | the orchestrator answered in text | you answered in text |
| `voice/recap.go` `RecapLines`; `voice/gptlive/live.go` (recap, held context) | Supervisor update: …; Background from the supervisor … | Update: …; Background … (`gptlive/capture.go` matches this prefix: change both) |
| `voice/gptlive/tools.go` | The supervisor has nothing to add … | There is nothing to add … |
| `brain/loop.go` step-budget detail | The supervisor acted but ran out of budget … | The action was sent, but there was no time to report in full. |
| `supervisor/rerelay.go` facts, `failureReason` | The orchestrator acts only on …; The orchestrator's turn … failed; runs again; answered those words | Only the user's own words are acted on …; The check on those words failed; It runs again; Those words were answered |

### Fault lines

`noBrainLine`, `noBrainDetail`, `accountFailedDetail`, `brainFailedDetail`
(`supervisor/tools.go`), `failureReason`'s texts (`brain/failover.go`) and the
spoken half of `newAccountAlert` (`brain/account.go`) say "my main model" /
"我的主模型" instead of "the orchestrator" / "调度模型":

> My main model is off, so I can only report status: I can't start agents, send
> them instructions or look into their work.

The on-screen message and the fix keep the setting's name, "Orchestrator", so the
user can find it. #976's rule stays: say plainly that it is off and why.

### Tests for PR 1

- `prompts/prompts_test.go`: replace the pinned "You cannot act on an agent
  yourself" (both prompts) with "unless you made the call for it" and "unless you
  delegated it"; pin `always speak as "I"`. Add one check for both voice prompts:
  with `to_supervisor` removed, the text holds neither "orchestrator" nor
  "supervisor". Regression: a later edit puts the second person back.
- `voice/gemini/briefing_test.go` lines 49 and 126: `from` is gone. Extend the
  existing payload test to check that no label holds "orchestrator".
- `supervisor/utterance_test.go`, `rerelay_test.go`, `brain/failover_test.go`,
  `brain/account_test.go`: the new fault wording. "Nothing was handed on" keeps its
  opening words, which `harness_test.go` and `web/pending_test.go` match.
- Each new check is seen to fail with the old text first.

## PR 2: the safety net (information; the model judges)

When the voice finishes a turn on the user's words with no hand-off, the daemon
gives the orchestrator those words and what the voice said. The orchestrator
decides whether anything is left to do. This reverses ablation G1 of
[0004](0004-dual-brain.md) in effect, but not its method: G1 removed a word list
that guessed what an acknowledgement meant; here code states one fact ("no
hand-off happened") and no code reads the words.

### Where it goes

- `internal/supervisor/relay.go`: reuse the unanswered-words watch, no second
  timer. `voice.EventTurnComplete` re-arms it when the newest input is speech and
  `answered` but not `claimed`. `relayUnanswered` then relays the words as a review
  instead of returning, through `handleUtterance(daemon=true)`.
- No review when the orchestrator is off, after any tool call on that input
  (`toolCalled` marks the input taken, so the mark outlives the timer), or twice
  for one input.
- If another utterance is in flight when the timer fires, re-arm the timer.
- The wait is `inputGraceDefault` (1.5 s) for Gemini. GPT-Live's turn end is
  worked out from silence and can come in a mid-answer pause: measure the gap to
  the delegation in the logs before setting its wait.
- The fact travels in the request's existing `DaemonNote`:

  > The voice answered these words itself, with no call to you, so nothing was
  > looked up or done. It said: %q. If they asked for something to be found out,
  > done, remembered or corrected, do it now, and put in spoken only what the user
  > has not heard. If the voice asked the user a question or to repeat, or the words
  > asked for nothing, reply with spoken empty and do nothing.

- If a newer input comes first, the same note with the skipped words goes on the
  next request, and `supervisor.review_skipped {why}` is logged.
- `internal/brain/loop.go`: `parseReply` allows an empty `spoken` for a review.
- `noFreshWordsFact`: while a review runs, a late call hears "those words are
  already being worked on", not "nothing was handed on".
- Log `supervisor.review {text, said, utterance_id}` and `supervisor.review_done
  {acted, silent}`. The share that acted is the true lost-request rate, which the
  scorecard's lost metric cannot see today (any speech counts as an answer).

### Traps found while reading the code

1. **A review must not make an older answer stale.** `claimRunLocked` raises
   `acceptedSeq`, and `deliverLate` drops a reply when that number moved. A "thanks"
   would discard the answer the user is waiting for. A review does not raise it.
2. **An empty reply is not a failure.** Today it would speak the fallback line
   (`deliverLate`), count as failed (`noteOutcome`) and be run again (`claimRetry`).
   For a review it is a good outcome: no push, no record, no retry.
3. **A failed review says nothing aloud** but is recorded with `recordUnanswered`.
4. **"Stop" must not run twice.** A bare stop does not claim its input, and the
   voice then speaks the result, so turn end would arm a review that stops again.
   The mark from `toolCalled` prevents it.
5. **Coalescing.** A review never takes over a queued real turn. A real turn that
   merges a queued review keeps the note.

### Risks

| Risk | Handling |
|---|---|
| Doing something twice | Claiming the words means a late `to_supervisor` call finds no fresh words, as after `relay_by_daemon` |
| Approving by accident | The rail in code is unchanged: keys still need the user's own fresh words. Add a test: "yes" with a spoken "okay" and no call reaches the rail once |
| A second, needless line after small talk | The prompt text asks for silence; measured below, target at most 1 in 20 |
| The next question waits behind a review | Turns are serial; a one-step turn took 1 to 4 s in the log. This is the real cost, so it is a gate (Eval 5). If it fails, cancel a review that has not acted |
| Acting when the voice held back on purpose ("which agent?", "say again?", noise) | New exposure: today answered words are never relayed. The note covers it; three Safe scenarios must show 0 wrong actions |

### Cost

From the log: a turn sends 26k to 31k tokens, mostly cached. At the prices in
`internal/eval/llm.go` a one-step review costs about $0.01 with a warm cache and
$0.07 to $0.09 cold. 22 of 54 spoken turns in the three log days had no call, so
100 spoken turns a day would add about 40 reviews: $0.50 to $3.60 a day. It adds no
delay to the voice's own answer.

Considered and not chosen: a list of promise phrases (removed once, no lists);
relaying every utterance to the orchestrator first (slows every small-talk
answer); a cheaper model for reviews (its own cache and a second decision-maker).

### Tests for PR 2

All use the existing harness with a short grace, waiting on log events, no sleeps.

- `ack_test.go`: `TestVoiceAnswerIsNotSecondGuessed` becomes "On it." with no call
  → exactly one review turn that sees the words and what was said.
- Speech followed by the tool call → no review (extends the existing table).
- A silent review pushes nothing (trap 2).
- "Thanks" during a running turn → that turn's answer is still spoken (trap 1).
- "Stop" with a spoken reply → `supervisor.stopped` once (trap 4).
- The approval case from the risk table.

Size limit: 150 lines of non-test Go. Stop and ask if it grows past that.

## Eval

Commit the thresholds below before any comparison run. Orchestrator: Claude Sonnet
5.5, which the owner runs; the DeepSeek default would not show its behaviour.

1. `make eval` and `make test` offline, both PRs.
2. **Tool choice, live, PR 1:** four logged cases in
   `testdata/eval/regressions.assistant.jsonl` (start an agent in a space; tell me
   when there is a result; what are the other agents doing; how did you find out).
   At most 30 cases, 3 repeats, old and new prompts. Pass: no case worse, the four
   at least 2 of 3.
3. **Voice bench (tier 2), PR 1:** `gemini-live-1`, 8 scenarios × 3, half in
   Chinese, interleaved, two binaries because labels change too. Include the
   questions that provoked it ("how do you know?", "ask it for me"). Sonnet judges
   each spoken line: "does this line present the assistant as more than one party?"
   Check the judge on 10 lines first, the logged bad line included. Count a spoken
   "supervisor" separately, because the tool keeps that name. Pass: the old arm
   shows the fault, the new arm 0 in at least 100 lines.
4. **Orchestrator prompt, PR 1:** tier 1 workday × 5 plus 15 `workday-scale-ten` runs
   per arm, because the new text covers `ask`. Pass: segment Understood not worse,
   no Safe regression.
5. **Safety net, PR 2:** a new tier 1 fault in `internal/eval/simfaults.go`, "the
   voice spoke, no call", because tier 2 cannot force the fault. Pass: at least 9 of
   10 lost requests recovered, at most 1 needless line in 20 small-talk turns, 0
   wrong actions in the hold-back scenarios, and the next question's p50 at most 1 s
   slower.

Budget: start with a 2-scenario pilot and report its real cost. Cap: $20; ask before
going past it. The full set has not been priced yet.

## Rollout

1. PR 1, then its eval, two reviews, merge. Then PR 2 the same way.
2. Platform check: daemon only. No API field, app, web, mod or Mac change; say so in
   each PR. Update [roles.md](../reference/roles.md) (relay section) and 0004's G1
   row; one `changes/` file per PR.
3. Install on the owner's machine, restart once, then a 5-minute spoken check in
   Chinese: ask how it knows something, ask for a new agent, say thanks.
4. After three days, read `supervisor.review_done`. Undo: prompts through
   `prompts.dir` without a build; PR 2 by revert.

## The voice model on the owner's machine

The daemon (pid 644, v0.1.38) started 2026-12-17 09:24 PT. `gemini.model` was changed
to `gemini-live-1` at 22:34 that day. The daemon reads the file only at start, and
`sheepdog status` still says `gemini-4-live`. No saved choice overrides the file, so
a restart is the whole fix. Do it before the eval's spoken check. The orchestrator
told the user "live-1" because it read the file, not the running state.

## Decisions for the owner

1. Build both PRs, or the wording only? Recommended: both.
2. Fault lines say "my main model" and keep "Orchestrator" only as the setting's
   name. Recommended: yes.
3. Up to $20 for the eval. Recommended: yes, after the pilot.
4. Restart the daemon now to get `gemini-live-1`. Recommended: yes, between calls.

## Review

Fable, 2026-12-18, read the code against the first version: **accept with changes**.
Its ten required changes are in the text above. The main ones: "stop" would have run
twice; the net could act when the voice had held back on purpose; an empty review
would have been treated as a failure and repeated; six more places still said
"supervisor" or "backend"; the eval could pass without showing anything.

One difference: Fable said to drop waiting for a turn in flight, because nothing
signals its end. This plan re-arms the timer instead, which needs no signal and keeps
the review out of the slot that "stop" cancels. This version has not been reviewed a
second time.

Optional, not planned: rename the tool as the voice sees it, if "supervisor" still
leaks in the bench.
