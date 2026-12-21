# 0001. Two models: the voice and the orchestrator

Design record · Implemented · Not verified since 2026-11-25 (split out of the old design overview on 2026-12-17)

Decided 2026-10-04 with the dual-brain layer (#122); the full design and its
history are in [0004-dual-brain.md](0004-dual-brain.md). Words follow
[glossary.md](../reference/glossary.md): the user, the voice, the orchestrator,
the workers. "The owner" is the user in the role of the person who decides
what merges.

## Decision

```mermaid
flowchart LR
  U[User] <-- audio --> V["Voice<br/>Gemini Live or GPT-Live"]
  V -- "to_supervisor(user's words), stop()" --> O["Orchestrator<br/>tool-calling text model"]
  O -- "briefings (function responses)" --> V
  O -- "read_screen, run_cli, investigate,<br/>prompt / send_keys behind the rails" --> W["Workers in herdr panes"]
```

The voice is a realtime voice model. It owns the conversation: when to
speak, what, how and in which language. It has two tools only:
`to_supervisor`, which hands the user's words on, and `stop`. The
orchestrator is a stateful tool-calling text model (`internal/brain`).
It reads screens and session logs, investigates, decides and acts on
workers behind the rails ([roles.md](../reference/roles.md),
[architecture.md](../reference/architecture.md)).

The split comes from three earlier designs that failed
([design/0004-dual-brain.md](0004-dual-brain.md), "History check"):

1. **v1 gave the voice model action tools.** It approved worker prompts
   with no user utterance in between, the last two with the mic muted.
   The conclusion: the voice model is good at hearing, speaking, timing
   and register, and unreliable at judgment.
2. **The voice as a mouthpiece**, told to read the orchestrator's text
   exactly. A native-audio model regenerates; it does not play text.
   Gemini Live also has no mid-session system role, so every push was,
   on the wire, the user speaking.
3. **A wave of guardrails** (word lists, coverage thresholds) to police
   the voice. Together they became code that interprets intent.

The current design keeps action out of the voice, sends it facts as
function responses (a channel it cannot mistake for the user), and lets
it retell them in its own words. Against the previous main (#122,
tier 2), non-echo pass rose from 46/90 to 61/90 (p ≈ 0.03), unheard
answers fell from 26/178 to 5/139, and latency p50 went from 5.25 to
4.48 s ([design/0004-dual-brain.md](0004-dual-brain.md),
[eval/reports/2026-10-04-dual-brain.md](../eval/reports/2026-10-04-dual-brain.md)).

One part was walked back. The voice cannot judge how fresh a briefing
is, so questions about agents go to the orchestrator. With that prompt
(v5.1, #141), facts cases went from 50 to 61 % and hand-off from 75 to
90 % ([eval/reports/2026-10-04-fast-brain-facts.md](../eval/reports/2026-10-04-fast-brain-facts.md)).

The orchestrator supports DeepSeek `deepseek-flash` (default), native
Anthropic (`claude-opus-5-5`, [anthropic-adapter.md](../reference/vendors/anthropic-adapter.md)),
Gemini (AI Studio and Vertex; Vertex Gemini 3.5 Flash was 10 pp worse on
segment Understood at tier 1, #201), and any OpenAI-compatible provider
(#219). Alongside voice orchestration, the daemon runs the Go factory
engine v2 (`internal/factory`, [reference/factory/README.md](../reference/factory/README.md))
to drive unattended multi-task projects over `herdr-core`, git worktrees,
and GitHub.
