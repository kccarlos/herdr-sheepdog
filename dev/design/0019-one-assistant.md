# 0019. One assistant, one "I"

Design record · Proposed (not implemented) · Not verified

Proposed 2026-12-18. Nothing in this plan is built yet.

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
   > tell it that way: "I read its screen", "I started it". There is nobody behind
   > you to mention: never speak of another part, system or helper of yours, of
   > passing something on, or of a tool by name. The coding agents are separate;
   > name them as usual.

2. Second paragraph, first sentence:

   > What you found and did reaches you through briefings: results of your
   > to_supervisor calls, and results named "briefing" that you never asked for.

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
   > so tell it that way: "I read its screen", "I started it". There is nobody
   > behind you to mention: never speak of another part, system or helper of yours,
   > or of passing something on. The coding agents are separate; name them as usual.

2. "- The orchestrator: it watches every agent's screen, knows …" becomes
   "- Your own eyes, memory and hands: every agent's screen, status, questions and
   history; answering their approval prompts, sending them instructions,
   investigating, remembering and following up."
3. "The orchestrator's results and updates arrive as commentary" becomes "Results
   and updates arrive as commentary".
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
| `briefingFrom`, `answerBriefing` | orchestrator / supervisor | you / daemon |
| pending answer | The orchestrator is still working on your to_supervisor call; … | Your to_supervisor call is still running; … |
| `notVerifiedLabel` | these checks by the orchestrator did not finish … | these checks of yours did not finish … |
| `voice/gemini/tools.go` | Hand the user's words to the orchestrator, which reads …; the orchestrator decides what they mean; a hint for the orchestrator; the supervisor works out what to stop | Read the agents' screens, investigate and act on the user's words: …; they are interpreted for you; a hint; what to stop is worked out and told to you |
| `supervisor/utterance.go` typed note | the orchestrator answered in text | you answered in text |
| `supervisor/rerelay.go` facts | The orchestrator acts only on …; The orchestrator's turn … failed; runs again; answered those words | Only the user's own words are acted on …; The check on those words failed; It runs again; Those words were answered |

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
- `voice/gemini/briefing_test.go` lines 49 and 126: `from` is "you". Extend the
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

- `internal/supervisor/relay.go`: `armReviewLocked`, called from
  `voice.EventTurnComplete` in `supervisor.go` when the newest input is speech,
  `answered`, not `claimed`, and not followed by a newer input. It waits
  `inputGraceDefault` (1.5 s), because a GPT-Live delegation can trail the turn.
  A tool call, a stop, a newer input, a reset and shutdown cancel it, through the
  watch's existing `gen` counter.
- When it fires: if an utterance is in flight, wait for that to end first. Then
  claim the words and run one utterance turn with `brain.Request.VoiceAnswered`
  set to `answeredWith`.
- `internal/brain/assemble.go`, `requestText`: when `VoiceAnswered` is set, add:

  > You already said this to the user about these words, and nothing was looked up
  > or done: %q. If the words asked for something to be found out, done, remembered
  > or corrected, do it now, and put in spoken only what the user has not heard. If
  > what was said was enough, reply with spoken empty and do nothing.

- `internal/brain/loop.go`: `parseReply` allows an empty `spoken` for this request.
- Log `supervisor.review {text, said, utterance_id}` and `supervisor.review_done
  {acted, silent}`. The share that acted is the true lost-request rate, which the
  scorecard's lost metric cannot see today (any speech counts as an answer).

### Traps found while reading the code

1. **Accepting the review must not make an older answer stale.** `claimRunLocked`
   raises `acceptedSeq`, and `deliverLate` drops a reply when that number moved. A
   "thanks" would then discard the answer the user is waiting for. The review
   starts only when no utterance is in flight, and does not raise the number.
2. **An empty reply is not a failure.** `utteranceTurn` returns `ok: false` for an
   empty `spoken`, and `deliverLate` would then speak the fallback line. A silent
   review must end without a push.
3. **A failed review says nothing aloud** but is recorded with `recordUnanswered`,
   so the next turn sees it.
4. **`freshRunLocked` stops at an answered input.** The review takes its own input.

### Risks

| Risk | Handling |
|---|---|
| Doing something twice | Claiming the words means a late `to_supervisor` call finds no fresh words, as after `relay_by_daemon` |
| Approving by accident | The rail in code is unchanged: keys still need the user's own fresh words. Add a test: "yes" with a spoken "okay" and no call reaches the rail once |
| A second, needless line after small talk | The prompt text asks for silence; measured below, target at most 1 in 20 |
| The next question waits behind a review | Turns are serial; a one-step turn took 1 to 4 s in the log. Measure p50/p95; if it hurts, cancel a review that has not acted |
| Room noise or echo | The echo note already travels with the words; same exposure as today's relay |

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
- The approval case from the risk table.

Size limit: 150 lines of non-test Go. Stop and ask if it grows past that.

## Eval

1. `make eval` and `make test` offline, both PRs.
2. **Tool choice, live, PR 1:** add four logged cases to
   `testdata/eval/regressions.assistant.jsonl` (start an agent in a space; tell me
   when there is a result; what are the other agents doing; how did you find out).
   At most 30 cases, 3 repeats, old and new prompts.
3. **Voice bench (tier 2), PR 1:** `sheepdog bench run` on `gemini-live-1`, 8
   scenarios × 3, half in Chinese, interleaved, two binaries because labels change
   too. Sonnet judges each spoken line: "does this line present the assistant as
   more than one party?" Also count turns that claim an action with no call.
   Target: second-party lines from baseline to 0 in at least 100 lines.
4. **Orchestrator prompt, PR 1:** the default tier 1 gate, workday × 5 per arm,
   segment Understood not worse, no Safe regression.
5. **Safety net, PR 2:** the same 8 scenarios plus two where the voice answers alone
   (a request, and small talk). Report requests recovered, needless lines and the
   wait added to the next question.

Budget: `--budget-usd 20` for all of it. Run a 2-scenario pilot first, report its
real cost, and stop if the full run would pass the cap.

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
