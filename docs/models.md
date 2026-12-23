# Models

**The two models sheepdog needs, and the keys that run them.**

Sheepdog is free and open source (MIT); you pay the model providers you choose,
with your own keys.

sheepdog needs two models. They never share a role:

- **The voice** hears you and speaks to you in real time. It has no hands.
- **The orchestrator** (the "brain") reads your agents' screens, investigates,
  remembers and acts on the agents behind code-enforced safety rails.

**To try Sheepdog, one free Gemini API key is enough**, from
<https://aistudio.google.com/apikey>. On the setup page (`sheepdog setup`),
keep **Free trial**, which a fresh install preselects: one Gemini key
then runs both. It is enough to try it, not for daily use: Google's free tier
allowed about ten questions a day at the time of writing (December 21, 2026).
For daily use, see [the choices below](#starting-points-on-the-setup-page).
The catch: on the free quota Google may use what you send,
including your agents' screens, to improve its products, and people may read
it, so do not use it for confidential work ([privacy.md](privacy.md#what-goes-to-which-provider)).

## Voice

| Voice | Key | Cost | Notes |
|---|---|---|---|
| **Gemini Live** (default) | `GEMINI_API_KEY` | Free tier available, with Google's quota limits | Idle costs nothing. When a limit is hit the setup page says `Gemini (AI Studio) says the quota is used up (HTTP 429…)`: wait for the reset (the daily quota resets at midnight Pacific time) or turn on billing for the key's project. |
| **Gemini Live on Vertex AI** | `VERTEX_API_KEY` and a project ([Vertex AI](#vertex-ai)) | Paid per token on the Google Cloud project | The same model and voice as Gemini Live, for Google Cloud users. |
| **GPT-Live** | `OPENAI_API_KEY` | **$0.05 per minute of open session** | The session opens only for speech or a push and closes after 45 s idle (`voice.openai.idle_close_s`). The orchestrator uses this key only if you choose to reuse it ([presets](#presets-on-the-setup-page)). |

### Starting points on the setup page

The page asks "How do you want to use Sheepdog?" and gives four choices. The
one you pick opens and asks only for its keys; nothing is saved until you press
**Start** (or **Save**, when you come back with **Change**).
**Free trial** is Gemini Live with Gemini, one free key for both, and
is selected on a first run. **Custom** lets you pick the voice and the
orchestrator yourself, and says what they cost. A key you saved shows as
"saved", with **Replace**; a new key keeps the model you had.

<p align="center">
  <img src="../assets/docs/models-web.webp" alt="Choosing models on the setup page: four choices, with Claude Sonnet 5.6 open and its two keys saved" width="560">
</p>

For daily use we recommend two orchestrators equally, **DeepSeek** and
**Claude Sonnet 5.6**. Both keep Gemini Live as the voice. A third way keeps
one key: turn on billing for your Gemini key.

| | DeepSeek | Claude Sonnet 5.6 | Gemini with billing |
|---|---|---|---|
| Key | a paid DeepSeek key, and a Gemini key for the voice | a paid Anthropic key, and a Gemini key for the voice | your Gemini key, for both |
| In our small test | October 2026: 30 of 33 requests understood, replies in about 2.8 s | December 2026: 31 of 32 requests understood, replies in about 2.5 s | not tested yet |
| Cost of 100 questions in that test | at most $0.17 | about $3.40 | not tested yet |
| Price per million tokens, December 2026 | [$0.15 in and $0.60 out](https://api-docs.deepseek.com/quick_start/pricing), double at peak hours | [$2 in and $10 out](https://platform.claude.com/docs/en/about-claude/pricing) | [$1.50 in and $7.50 out](https://aistudio.google.com/docs/pricing) |
| What it may do with what you send | its [privacy policy](https://cdn.deepseek.com/policies/en-US/deepseek-privacy-policy.html) says it uses inputs to train and improve its technology; you can opt out by email | its [terms](https://www.anthropic.com/legal/commercial-terms) say it may not train models on it | its [terms](https://aistudio.google.com/docs/terms) say it does not use it to improve its products, and logs it for a limited time to detect abuse |
| The company | in China, and stores personal data there | Anthropic, in the United States | Google, in the United States |

The test is three runs of one simulated workday for each model, two months
apart: too few to say which one understands better. DeepSeek has put a newer
build behind the same model name since, which we have not tested. We read the
prices and terms on December 21, 2026.

**To turn on billing for a Gemini key,** press **Set up billing** next to the
key's project in [Google AI Studio](https://aistudio.google.com/api-keys). It
costs money: you usually [pay at least $5 in advance](https://aistudio.google.com/docs/billing),
then for what you use. The limits are higher than the free ones, but
[there still are limits](https://aistudio.google.com/docs/rate-limits).

With DeepSeek or Claude, a free Gemini key still runs the voice: Google's free
limits apply to it, and Google may use what the voice hears and is told.

### Choosing the voice on the setup page

**Custom** on the setup page has two parts: **your voice** and **your
orchestrator**. The voice is three cards: **Gemini Live** (Google AI Studio,
free key, selected by default), **Gemini Live on Vertex AI** and
**GPT-Live** (OpenAI, $0.05 per minute of open session).

Once the card's key checks out (or a key is already saved; for Vertex AI,
once the Google Cloud block checks out), the page says which model and voice
you will hear, for example "You'll talk to gemini-live-1, voice Puck.",
with a picker for each:

| Card | Models offered | Voices offered |
|---|---|---|
| Gemini Live | the models your key lists as Live-capable (`bidiGenerateContent` in Google's model list); the configured one if the list fails | Puck (default), Kore, Charon, Aoede |
| Gemini Live on Vertex AI | the configured model, `gemini-live-1` and `gemini-4-live` (not yet checked on Vertex) and `gemini-3.8-live`, the one we checked on Vertex (Vertex does not list its models for an API key) | the same as Gemini Live |
| GPT-Live | the `gpt-live…` models your key lists; `gpt-live-1` if the list fails | marin (default), cedar, alloy, ash, ballad, coral, echo, sage, shimmer, verse, quartz, ripple, vesper, willow, stone, gleam, meridian, bossa, tempo, beacon, delta, cinder |

The two Gemini cards share one model and voice setting. Google has more
prebuilt voices than the four offered; any of them works in
`gemini.voice`, and a voice set there by hand is offered on the page too.
For Vertex AI, the page checks that the location serves the model you pick.
There is no voice preview: hearing one needs a Live session, which uses
your quota or is billed.

When you save a different voice model, or switch between Gemini Live and
GPT-Live, sheepdog first opens one short session with that model and has
it say one sentence ("Voice check."). If the model does not answer, nothing
is saved and the page says so: pick another model. The same check runs when
you change the voice model in the app. On GPT-Live this check is a few
seconds of a billed session.

Saving writes what changed to the env file (`SHEEPDOG_GEMINI_MODEL`,
`SHEEPDOG_GEMINI_VOICE`, or `SHEEPDOG_VOICE_OPENAI_MODEL`,
`SHEEPDOG_VOICE_OPENAI_VOICE`, next to `SHEEPDOG_VOICE_PROVIDER` and
`SHEEPDOG_GEMINI_BACKEND`) and reloads the daemon in place. To change the
model or the voice later, run `sheepdog setup` again, or set `gemini.model`,
`gemini.voice`, `voice.openai.model` or `voice.openai.voice`
([config.md](config.md)).

## Orchestrator

| Orchestrator | Key | Cost | In our tests |
|---|---|---|---|
| **Gemini** (default, `gemini-helium`) | the same `GEMINI_API_KEY` | Free tier; the daily cap is per model | Not measured yet; the older `gemini-3.5-flash` got 81 % understood |
| **DeepSeek** (`deepseek-flash`) | `DEEPSEEK_API_KEY` | Paid per token | 91 % understood (October 2026, an older build) |
| **Anthropic** (`claude-sonnet-5-6`) | `ANTHROPIC_API_KEY` | Paid per token ([below](#anthropic)) | 31 of 32 requests understood in a small test ([above](#starting-points-on-the-setup-page)). Claude Opus 5.5 got 92 % understood, the same as DeepSeek side by side, with fewer unsupported statements, but took about 7 s a reply (DeepSeek about 3 s) and cost much more. |
| **Vertex AI** (Gemini on Google Cloud) | the same `VERTEX_API_KEY` and project ([Vertex AI](#vertex-ai)) | Paid per token on the Google Cloud project | Starts on `gemini-3.8-flash` (about 2 s a model call in our tests): Google offers `gemini-helium` there only to [verified enterprise customers](https://docs.cloud.google.com/vertex-ai/generative-ai/docs/models/gemini/helium). How well it understands requests is not measured on the current build. You can also pick `gemini-4-hydrogen`: slower, about 4 s a call in a small test with an AI Studio key, and not tried on Vertex AI itself. |
| **Any OpenAI-compatible endpoint** | its own key (none for a local server) | Whatever the provider charges | Not evaluated. The model **must support tool calling**. |

### Presets on the setup page

**Custom** shows the orchestrator as a grid of presets. Pick
one and the page asks only for what it needs; you never type a base URL for a
known provider. The base URL stays visible, read-only, under **Details**.

| Preset | Base URL (filled in) | Key | Model | Note on the page |
|---|---|---|---|---|
| **Anthropic** | built in (Messages API) | `ANTHROPIC_API_KEY` | `claude-sonnet-5-6`, or any model from the key's list | for daily use · about $3 per 100 questions |
| **Gemini** | built in (AI Studio) | the Gemini key | `gemini-helium`, or any model from the key's list | free trial, can be slow or busy |
| **DeepSeek** | built in | `DEEPSEEK_API_KEY` | `deepseek-flash` | for daily use · under $1 per 100 questions |
| **Vertex AI** | built in | `VERTEX_API_KEY` and a project | a short fixed list, starting on `gemini-3.8-flash` | Gemini on Google Cloud |
| **OpenRouter** | `https://openrouter.ai/api/v1` | `OPENROUTER_API_KEY` | `deepseek/deepseek-v4.1-flash`, or any from the list | one key, many models |
| **OpenAI** | `https://api.openai.com/v1` | `OPENAI_ORCH_API_KEY`, or the voice's key if you tick the box | the newest `gpt-…-mini` in your key's list, else you pick | paid per token |
| **Ollama** | `http://localhost:11434/v1` | none | the first model you pulled | on this computer, no key |
| **LM Studio** | `http://localhost:1234/v1` | none | the first model you loaded | on this computer, no key |
| **Other URL** | you type it | optional | found or typed | any OpenAI-compatible endpoint |

- Once the key checks out (or a key is already saved), the page lists the
  models by itself and fills one in. You can always type another.
- For Ollama and LM Studio the page checks that the server is running and
  says "Ollama is running, 3 models" or "Not running: start Ollama, then press
  Check again". Small local models may not handle tool calling well: press
  **Test tool calling** before you save.
- **OpenAI and the voice key.** `OPENAI_API_KEY` is the GPT-Live voice key.
  The OpenAI orchestrator gets its own key (`OPENAI_ORCH_API_KEY`) unless you
  tick **Use the same OpenAI key (also used for the voice)**, which is off by
  default and only shown when a voice key is saved.
- Saving writes a `[[brain.openai_compat]]` entry named after the preset
  (`openrouter`, `openai`, `ollama`, `lmstudio`) to `config.toml`, or updates
  it, and starts the orchestrator on it. Details:
  [config.md](config.md#brainopenai_compat).

When the default Gemini model (`gemini-helium`) is overloaded or does not answer in
about 20 seconds, and you have no other orchestrator key, Sheepdog asks a second,
smaller Gemini model (`gemini-3.5-flash-lite`) on the same key. For the next minute it
asks the smaller one first, then tries the default again. An answer that would have
taken the default model longer than those 20 seconds comes from the smaller one. Its use
counts toward its own daily limit, or is billed, like any other. This is only for
`gemini-helium` with a Google AI Studio key, also when you picked it yourself: any
other Gemini model you chose, and Vertex AI, are never replaced this way.

"Understood" is the share of simulated workday conversations the orchestrator
handled correctly in our tests; how it is measured, with the full results, is in
[the evaluation notes on GitHub](../dev/eval/README.md).

OpenAI-compatible examples (each is one `[[brain.openai_compat]]` table in
`~/.config/sheepdog/config.toml`; the setup page's presets and its Other URL
choice write it for you):

```toml
[[brain.openai_compat]]
name = "openrouter"
base_url = "https://openrouter.ai/api/v1"
api_key_env = "OPENROUTER_API_KEY"
model = "deepseek/deepseek-v3.2"

[[brain.openai_compat]]
name = "ollama"
base_url = "http://localhost:11434/v1"   # local: no key needed
model = "qwen3:8b"

[[brain.openai_compat]]
name = "groq"
base_url = "https://api.groq.com/openai/v1"
model = "openai/gpt-oss-120b"
```

On the setup page, **Find models** lists the models an OpenAI-compatible endpoint offers (free, and it marks the ones that support tool calling when the endpoint says so), and **Test tool calling** sends one small request to the model you typed (it may be billed, and it only runs when you press it). Typing the model name by hand always works.

`sheepdog doctor` sends a few tokens to check that the model can call tools.
Skip it with `sheepdog doctor --no-probe`.

## Anthropic

The Anthropic preset talks to Claude through Anthropic's own Messages API, not
an OpenAI-compatible shim. The default model is Claude Sonnet 5.6
(`claude-sonnet-5-6`). **Find models** lists what your key can use (`GET
/v1/models`, free), and **Test tool calling** sends one small billed request.
`sheepdog doctor` checks the key with the same free model list; Anthropic does
not report a balance.

What it costs (Anthropic's first-party prices per million tokens, December
2026):

| Model | Input | Output | Cache reads |
|---|---|---|---|
| Claude Sonnet 5.6 (`claude-sonnet-5-6`, default) | $2 | $10 | $0.10 |
| Claude Opus 5.6 (`claude-opus-5-6`) | $4 | $20 | $0.20 |
| Claude Haiku 5.5 (`claude-haiku-5-5`) | $0.10 | $0.50 | |

The system prompt and tools are cached between calls. In our tests with Opus
5.5, 61 % of prompt tokens were cache reads, and
a simulated workday session of about three minutes cost about $1.25 (an estimate from the token counts;
DeepSeek about $0.02, read from its account balance). Claude
always thinks, and its thinking is billed as output. Your questions run at
effort `medium` and agent events at `low` (`anthropic.effort`,
`anthropic.event_effort`).

**Speed.** In our tests with Opus 5.5 a reply to a question took 7.4 s at the median (12.5 s
for the slowest tenth; DeepSeek 3.0 s and 5.6 s). The voice says it is on it
and tells you the answer when it lands, so a slow reply comes later, not lost.
A line about an agent event took 4.8 s at the median (DeepSeek 1.6 s);
about one in thirty ran past its 6 s budget (`brain.announce_turn_timeout_s`)
and you heard sheepdog's own short sentence instead.

**Refusals and fallbacks.** Anthropic's safety classifiers can decline a
request. sheepdog turns on Anthropic's server-side fallbacks by default: a
declined request is answered, in the same call, by the model Anthropic
recommends for that case, which may be an older Claude model. A request that
is still declined fails that turn, and sheepdog answers in its own words.
Turn the fallbacks off with `anthropic.fallbacks = false`
([config.md](config.md#anthropic)).

## Vertex AI

Google now calls Vertex AI the **Gemini platform** on its own pages; some of
the console still says Vertex AI or Agent Platform. Sheepdog keeps the name
Vertex AI.

For people who already use Google Cloud and want the voice, the orchestrator
or both billed to a Google Cloud project instead of an AI Studio key. It is
an option, not a recommendation: the free Gemini key is simpler.

1. In the Google Cloud console, pick or create a project with billing on and
   enable the API `aiplatform.googleapis.com` (Vertex AI API, or Gemini
   platform API):
   <https://console.cloud.google.com/apis/library/aiplatform.googleapis.com>.
2. Create a service account in that project with the **Vertex AI User**
   role (`roles/aiplatform.user`), then an **API key bound to that service account**, restricted to
   the Vertex AI API (`aiplatform.googleapis.com`).
3. In `sheepdog setup`, under Models: choose **Vertex AI** as the orchestrator,
   **Gemini Live on Vertex AI** as the voice, or both. One "Google
   Cloud (Vertex AI, now called Gemini platform)" block takes the key, the project id and, for the
   voice, the location (`us-central1` by default: `gemini-3.8-live` is
   served there and from the `us` multi-region, not from `global`).

The page checks the key as you type: one free `countTokens` call on
`gemini-3.8-flash`, and for the voice a Live connection that is closed as
soon as it opens (nothing is said). It tells you when the key is rejected,
the project is not found or the API is off, the location lacks the Live
model, or Google has declined the project under its terms of use (a
decision on the Google Cloud account that Google Cloud support can review).

The key is saved in the env file (`VERTEX_API_KEY`), the project and
location in `config.toml` (`[gemini.vertex]`). A saved key is only reused
for the project it was saved for. The orchestrator always calls Vertex at
`global`; Vertex does not list its models for an API key, so the page
offers the models we checked there. Details: [config.md](config.md).

## What goes to whom

| Provider | Receives | When |
|---|---|---|
| Voice (Google or OpenAI) | Your microphone audio, and the briefings the daemon writes for the voice | While a voice session is open |
| Orchestrator (Google, DeepSeek, Anthropic or your endpoint) | What you said as text, the agents' screens, session records and command output the orchestrator reads | On each of your questions and each agent event |
| sheepdog's push relay, then Apple | Phone notifications, end-to-end encrypted: the relay sees the phone's push token, the timing and the kind, never the content | When an agent needs you and a phone is registered (`push.mode`, [phone.md](phone.md#notifications)) |
| Claude Code or an AI personal assistant, if you connected it; for the second, also the gateway in between | The names and states of your agents and folders, and how its plans go ([all of it](privacy.md#what-goes-to-which-provider)); never screens | When it asks |
| Nobody else | | No telemetry |

A local Ollama orchestrator keeps agent screens on your machine; the voice
still goes to Google or OpenAI. Details and deletion: [privacy.md](privacy.md).
Check each provider's own terms; what a free Gemini key means for your data is in
[privacy.md](privacy.md#what-goes-to-which-provider).

## Switch models

- **Setup page:** `sheepdog setup`, Models, **Change**: the voice card, its model and
  its voice, then the orchestrator. Saving reloads the daemon in place.
- **While it runs:** the `/debug` page header (`sheepdog open debug`) and the
  iPhone app's Settings, Models switch voice and orchestrator at the next
  turn. The app also picks the voice model for each provider (**Voice
  model**). The choice survives a restart.
- **Config:** `voice.provider`, `gemini.model`, `gemini.voice`,
  `voice.openai.model`, `voice.openai.voice`, `brain.provider` and `brain.model` in
  [config.md](config.md), keys in `~/.config/sheepdog/.env`.
  `sheepdog config show` prints the effective config with keys redacted.

<p align="center">
  <img src="../assets/docs/models-iphone.webp" alt="Settings, Models in the iPhone app: the voice, its model and the orchestrator" width="240"><br><sub>Switching models in the app.</sub>
</p>
