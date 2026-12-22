# Overview

**Sheepdog lets you look after your AI coding agents by talking to them, from your phone, your Mac or a browser.**

Needs: a Mac with Apple silicon, or a Linux computer, that runs herdr, and an API key for a voice
model ([Models](models.md)). The iPhone and iPad app and Tailscale are
optional.

You run coding agents (Claude Code, Codex, agy) inside herdr on a computer.
Sheepdog runs next to herdr on that same computer. It watches every agent, tells
you when one needs you, and lets you answer out loud: "what's the API agent
doing?", "approve it", "tell the docs agent to add an example".

![How Sheepdog fits together: you talk to the iPhone or iPad app, the Mac panel and Sheepdog.app, or a browser; they reach Sheepdog on your computer over your home network or Tailscale. Optionally, an AI personal assistant such as Claude Duet, Grok or Meta Muse reaches Sheepdog through the Sheepdog gateway, which your computer dials out to; it asks for status and proposes plans, and only you start, approve and answer. Sheepdog talks to the voice and orchestrator models with your own keys, and to herdr, which runs your coding agents](../site/static/img/overview.svg)

## What you can do with it

- **Hear what is going on.** Ask for a summary of all your agents, or of one.
  Sheepdog names who needs you first.
- **Answer agents.** Approve, decline or reply to an agent that is waiting on
  you, by voice or with a tap. Sheepdog answers an approval only on your own
  words in that turn ([Safety](safety.md)).
- **Get told when it matters.** On iPhone, a notification and a Lock Screen
  Live Activity when an agent waits or finishes ([iPhone app](phone.md)).
- **See the real thing.** Open any agent's live terminal, read its files and
  changes, or use [Show screen](show-screen.md) to see and control your Mac
  from your iPhone or iPad.
- **Hand off bigger work.** The [factory](factory.md) turns a goal for a GitHub
  repository into tasks, runs agents on them, has each change reviewed and
  merges what passes.

## Where you talk to it

| Where | What it is | Page |
|---|---|---|
| iPhone and iPad | The Sheepdog app, with notifications, the Lock Screen and earbuds | [iPhone app](phone.md), [iPad](ipad.md) |
| Mac | A panel in herdr-app's sidebar, and Sheepdog.app in the menu bar for the microphone | [Mac](mac.md) |
| Any browser | The voice page, the voice client for Linux and Android | [Browser](browser.md) |

All of them talk to the same Sheepdog on your computer, so the conversation is
the same everywhere. Only one device holds the voice at a time.

You can also connect an AI personal assistant, such as Claude Duet, Grok or Meta
Muse. It reaches Sheepdog through a gateway that your computer dials out to. It
can ask how your agents are doing and propose a plan; it never starts, approves
or answers anything. You read the plan in the Sheepdog app and press **Start**.
Without one, nothing goes through the gateway: the app and the browser never do.

## The two models

Sheepdog uses two AI models, both with your own keys:

- **The voice** listens and speaks, in real time.
- **The orchestrator** reads your agents' screens, decides what to tell you and
  carries out what you ask.

You choose both. Some providers have a free tier; [Models](models.md) has the
current choices and what they cost.

## What stays where

Sheepdog runs on your computer, and your keys and its records stay there. Your
voice and your agents' text go only to the model providers you picked, with
your keys. There is no telemetry. The app reaches your computer directly and
encrypted, over your network or Tailscale; phone notifications pass through an
end-to-end encrypted relay to Apple. Only if you connect an AI personal
assistant, what it asks for and what it sends pass through the gateway, which
can read them. See [Privacy](privacy.md).

## Start

Paste one line into your coding agent and it sets Sheepdog up for you, or follow
the steps yourself: [Quick start](quick-start.md).
