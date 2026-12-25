package config

import "fmt"

// Template returns the commented config.toml template `sheepdog config
// init` writes. Every key is present but commented out, showing its
// built-in default (Default()) or a placeholder for secrets, so the file
// is a safe starting point: uncommenting a line is the only way to
// change anything. See docs/config.md for what each key does and its
// SHEEPDOG_* environment override, if it has one.
func Template() string {
	d := Default()
	return fmt.Sprintf(`# sheepdog config — see https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/config.md for every key, its SHEEPDOG_* env
# override (env always wins over this file) and its default. Every line
# below is commented out with its built-in default; uncomment and edit to
# change it. This file is optional: sheepdog runs on defaults alone.

# data_dir = %[1]q
# debounce_ms = %[2]d
# snapshot_interval_s = %[3]d
# pending_ttl_s = %[4]d

# Spoken names for panes, keyed by herdr pane id (TOML-only, no env
# override). Example:
# [aliases]
# "w9:p1" = "auth"

[herdr]
# backend = "auto"   # auto, herdr or hc (herdr-core); auto takes whichever answers at startup
# socket = %[5]q
# hc_socket = ""     # herdr-core's socket; empty follows hc's own rules (HC_SOCKET, HC_SESSION)
# bin = ""   # the herdr binary for the phone's terminal; empty finds it on PATH or in ~/.local/bin

[state]
# path = %[6]q
# full_fsync = %[7]t   # hardware-durable fsync; slower, off by default

[gemini]
# api_key is normally left unset here: GEMINI_API_KEY is read from the
# environment instead, so the key never sits in a checked-in file.
# api_key = "AIza..."
# An old api_keys list still loads, but only one key is used.
# model = %[8]q
# voice = %[9]q
# stall_after_s = %[18]d   # no model response this long after an utterance logs voice.stalled; twice recycles the connection
# start_sensitivity = "low"   # Live speech-start detection: "low" | "high" | "default"; low keeps room noise from being transcribed
# end_sensitivity = "default"   # Live speech-end detection: "low" | "high" | "default"
# briefing_channel = "function_response"   # how briefings reach Live: "function_response" (labelled tool results) | "user_turn" (marked user-role turns, the old way)
# backend = "aistudio"   # "aistudio" (Google AI Studio, api_key) | "vertex" (Vertex AI, [gemini.vertex])

[gemini.vertex]
# Used when backend = "vertex". api_key and project are normally left
# unset here: VERTEX_API_KEY and VERTEX_PROJECT are read from the environment.
# api_key = ""
# project = ""
# location = "us-central1"   # the Live model is not served from "global"

[voice]
# name = %[37]q   # what the dog calls itself, substituted into the voice prompt as {name}
# enabled = true   # false: no voice; you type and click (sheepdog setup, "No voice for now")
# provider = "gemini"   # "gemini" (Gemini Live) | "openai" (GPT-Live, billed per minute); the runtime pick in the state file wins

[voice.openai]
# GPT-Live (billed per second of open session; closed when idle).
# api_key is normally left unset here: OPENAI_API_KEY is read from the
# environment instead. The voice only: the brain never uses it.
# api_key = ""
# model = "gpt-live-1"
# voice = "marin"
# idle_close_s = 45   # close the GPT-Live session after this long without speech, a reply or a push

[deepseek]
# The second supervisor-brain provider (paid per token). api_key is
# normally left unset here: DEEPSEEK_API_KEY is read from the
# environment instead. With a key, deepseek appears in the /debug model
# picker whatever brain.provider says.
# api_key = ""
# base_url = %[33]q
# thinking = %[34]t   # DeepSeek's thinking mode
# reasoning_effort = %[35]q   # "low" | "high" | "max"; low fits the 8 s ask budget

[anthropic]
# The native Anthropic orchestrator provider, Claude (paid per token;
# docs/models.md). api_key is normally left unset here:
# ANTHROPIC_API_KEY is read from the environment instead. With a key,
# anthropic appears in the /debug model picker whatever brain.provider
# says; brain.provider = "anthropic" starts on claude-sonnet-5-6.
# api_key = ""
# base_url = %[53]q
# effort = %[54]q   # utterance turns: "low" | "medium" | "high" | "xhigh" | "max"
# event_effort = %[55]q   # event and announce turns
# fallbacks = %[56]t   # server-side refusal fallbacks (fallbacks "default")

[web]
# bind = %[43]q   # loopback only by default; a LAN or Tailscale address (or "0.0.0.0") lets paired devices in, over TLS
# port = %[10]d
# dev = false
# dev_testdata_dir = ""   # default: testdata/audio relative to the working directory
# shell = true   # paired devices may open the phone shell, send attachments and add files to plans; set on the setup page
# files = true   # paired devices may browse files
# advertise = []   # more host:port addresses for the pairing code, e.g. ["100.101.1.1:7777"] for a router's port forward
# tailscale_https = false   # a real *.ts.net certificate for browsers; logs the machine name publicly; set on the setup page

[cli]
# prefer = %[11]q   # "codex" | "claude" | "auto"
# codex_bin = %[12]q
# claude_bin = %[13]q
# claude_model = %[14]q
# codex_reasoning = %[15]q
# timeout_s = %[16]d
# max_output_kb = %[17]d
# codex_cmd / claude_cmd and codex_resume_cmd / claude_resume_cmd (argv
# templates; TOML-only, see https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/config.md) keep their built-in defaults
# unless set here.

[supervisor]
# chattiness = %[19]q   # "quiet" | "normal" | "chatty"; the /debug switch overrides it at runtime
# recent_minutes = %[20]d   # "normal" announces a finish only for agents you dealt with this recently
# promise_ttl_s = %[30]d   # how long "tell me when it's done" waits for its event before it expires silently
# cancel_window_s = %[38]d   # how soon after an instruction a "stop" still interrupts the agent with Ctrl-C
# reprompt_poll_s = %[41]d   # how long the post-answer poll watches a pane for a different prompt after keys go to it
# repeat_window_s = %[42]d   # how long an unchanged roster sentence counts as "already reported"; a status question inside it gets a "no change" note instead of the roster repeated in full
# authorise_window_s = %[44]d   # how recent your own words (voice, typed or a tap) must be to answer a worker's approval prompt
# project_roots = ["~/Documents"]   # a new agent may be started by voice in a subdirectory of one of these, or in an existing workspace's directory

[brain]
# enabled = %[21]t   # the stateful supervisor brain behind to_supervisor and the announcements; serve --brain=off overrides
# provider = %[36]q   # "gemini" | "deepseek" | "vertex" (Gemini on Vertex AI with [gemini.vertex]) | "anthropic" | the name of a [[brain.openai_compat]] entry: the provider the brain starts on; the /debug picker switches at runtime
# model = %[22]q   # a function-calling model of that provider
# max_steps = %[23]d   # model calls per turn before the daemon answers for itself
# utterance_timeout_s = %[24]d   # budget of one turn over your relayed words (tools included)
# window_tokens = %[25]d   # compact the oldest half of the window above this (estimated tokens)
# prune_after_turns = %[26]d   # turns a screen/CLI dump stays verbatim in the window
# step_reserve_s = %[27]d   # 0: default; below this much time left, the next step is answer-only
# final_grace_s = %[28]d   # 0: default; how far past the timeout the answer-only step may run
# announce_turn_timeout_s = %[31]d   # budget of the brain's announce turn on a block or finish
# announce_timeout_s = %[45]d   # the same, for a finish that keeps a promise or ends the shepherd's own request
# announce_wait_s = %[32]d   # how long a block waits for the brain's line before the parsed prompt is spoken (a finish waits for the turn)
# reply_wait_s = %[46]d   # 0: default; how long a request waits for the brain's reply before it comes later as a push (above the 25 s utterance budget: the reply is the call's own result); negative always waits
# investigate_max_s = %[39]d   # sanity ceiling of a background investigation: the only limit on how long its answer may take
# investigate_session_ttl_s = %[40]d   # how long a finished investigation's sub-agent session stays resumable for a follow-up

# Any OpenAI-compatible endpoint as an extra orchestrator provider, one
# [[brain.openai_compat]] table each (https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/config.md).
# The key comes from the environment variable api_key_env names, never from
# this file; a loopback base_url (a local Ollama) needs none. Its name is a
# valid brain.provider and shows in the /debug picker.
# [[brain.openai_compat]]
# name = "openrouter"
# base_url = "https://openrouter.ai/api/v1"
# api_key_env = "OPENROUTER_API_KEY"
# model = "deepseek/deepseek-v3.2"

[prompts]
# dir = %[29]q   # ~/.config/sheepdog/prompts/<name> overrides the matching embedded prompt file

[push]
# How phone notifications reach APNs (dev/reference/push.md): "relay" (the
# shared relay or your own), "apns" (directly with [push.apns]) or "off".
# Empty picks "apns" when [push.apns] is complete, else "relay".
# mode = ""

[push.relay]
# url = %[58]q

[push.apns]
# Direct APNs for a self-built iOS app (dev/reference/push.md). All four are
# needed; leave them unset to use the relay instead.
# key_path = ""   # the .p8 APNs auth key (ES256); never logged
# key_id = ""     # the key's 10-character id
# team_id = ""    # the Apple Developer team id the key belongs to
# topic = ""      # the iOS app's bundle id

[assistants]
# The gateway that assistants on the web come through; "" turns it off.
# gateway_url = %[59]q

[computer]
# What this computer is called in the phone app; empty uses the macOS
# ComputerName (or os.Hostname).
# name = ""

[log]
# The runtime log, <data_dir>/logs/sheepdog.log (sheepdog logs). Secrets
# are always redacted.
# level = %[47]q   # debug | info | warn | error: which events are mirrored into it
# max_size_mb = %[48]d   # rotate at this size
# max_files = %[49]d   # rotated files kept (sheepdog.log.1 …)

[events]
# The event log, <data_dir>/events/YYYY-MM-DD.jsonl, holds transcripts of
# what you said. Day files older than this are deleted at startup and daily.
# retention_days = %[50]d   # 0 keeps them forever

[update]
# Once a day the daemon asks api.github.com for the latest release (one
# request, nothing personal sent) and tells you when a newer one exists.
# check = %[51]t
# After an upgrade the daemon restarts itself when nobody is using it.
# auto_restart = %[52]t

[panel]
# After an upgrade the daemon replaces the herdr-app panel (and its layout)
# with the new version, when you have not changed them.
# auto_update = %[57]t
`,
		d.DataDir, d.DebounceMS, d.SnapshotIntervalS, d.PendingTTLS,
		d.Herdr.Socket,
		d.State.Path, d.State.FullFsync,
		d.Gemini.Model, d.Gemini.Voice,
		d.Web.Port,
		d.CLI.Prefer, d.CLI.CodexBin, d.CLI.ClaudeBin, d.CLI.ClaudeModel, d.CLI.CodexReasoning, d.CLI.TimeoutS, d.CLI.MaxOutputKB,
		d.Gemini.StallAfterS,
		d.Supervisor.Chattiness, d.Supervisor.RecentMinutes,
		d.Brain.Enabled, d.Brain.Model, d.Brain.MaxSteps, d.Brain.UtteranceTimeoutS, d.Brain.WindowTokens, d.Brain.PruneAfterTurns,
		d.Brain.StepReserveS, d.Brain.FinalGraceS,
		d.Prompts.Dir,
		d.Supervisor.PromiseTTLS, d.Brain.AnnounceTurnTimeoutS,
		d.Brain.AnnounceWaitS,
		d.DeepSeek.BaseURL, d.DeepSeek.Thinking, d.DeepSeek.ReasoningEffort,
		d.Brain.Provider,
		d.Voice.Name, d.Supervisor.CancelWindowS,
		d.Brain.InvestigateMaxS, d.Brain.InvestigateSessionTTLS,
		d.Supervisor.RepromptPollS,
		d.Supervisor.RepeatWindowS,
		d.Web.Bind,
		d.Supervisor.AuthoriseWindowS,
		d.Brain.AnnounceTimeoutS,
		d.Brain.ReplyWaitS,
		d.Log.Level, d.Log.MaxSizeMB, d.Log.MaxFiles,
		d.Events.RetentionDays,
		d.Update.Check, d.Update.AutoRestart,
		d.Anthropic.BaseURL, d.Anthropic.Effort, d.Anthropic.EventEffort, d.Anthropic.Fallbacks,
		d.Panel.AutoUpdate,
		d.Push.Relay.URL,
		d.Assistants.GatewayURL,
	)
}
