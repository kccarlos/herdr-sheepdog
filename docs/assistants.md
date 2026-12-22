# AI personal assistants

**Add Sheepdog to your AI personal assistant, such as Claude Duet. It can check
on your herdr agents, and hand over the ideas you work out together. Sheepdog
gets your agents to build them, once you press Start.**

It works with Claude Duet and with Claude on the web. Claude Code is a coding
agent, not one of these: [Ask from Claude Code](commands.md#ask-from-claude-code).

## Two ways to talk to your Herdr agents

| | Sheepdog's own voice | Your AI personal assistant |
|---|---|---|
| **Where** | On your Mac, iPhone or iPad, or in a browser | Where you already use it: by chat, or by its own voice if it has one |
| **Good for** | Asking and answering out loud, approving with your yes, running the [factory](factory.md) | Asking how your agents are doing. Brainstorm an idea and hand it over; you start it in Sheepdog |
| **Limits** | It reads your agents' screens | It never sees screens or commands, and never approves |

You can use both.

## Add Sheepdog to Claude Duet or Claude

You add it once, on Claude's website, and Claude Duet can use it too.

Claude Free allows one custom connector. On Team or Enterprise, an Owner must
add it.

1. On the computer, run `sheepdog setup`. Next to **AI personal assistants**,
   press **Show**, then **Continue**.
2. Open the sign-in page in the browser where you use Claude, and press
   **Continue to Claude**. The link works once, for 15 minutes.
3. Claude warns about a filled-in form and an unverified connector. Both are
   normal if the address is the one Sheepdog shows. Press **Continue**,
   **Confirm and add**, then **Connect**.
4. Check that the page names your computer, then press **Allow**.

Each computer is a connector of its own, with the computer's name.

## Try it

Say in Claude Duet or Claude:

- **Check on your agents:** "How are my herdr agents doing?"
- **Brainstorm an idea and hand it over:** "Let's work out an idea for my
  project. Then send the plan to Sheepdog." Name one of your folders instead of
  "my project".

The plan waits in the [web app](browser.md#use-it) and in the iPhone or iPad app
until you press **Start** or **Decline** ([limits](commands.md#hand-over-a-plan)).

## What it sees

- **It gets** the names of this computer, your folders, agents and factory
  projects, their state and since when, what kind of thing waits for you, and
  whether a factory project runs in a folder. For a plan it sent, also how far
  it is: after you start it, the agent's state, or each task's title, step and
  pull request link.
- **It never gets** your screens, commands or questions.

What it asks and gets passes through a gateway that can read it but does not
store it. [Privacy](privacy.md#ai-personal-assistants) says what the gateway keeps.

## What it can never do

It cannot start a plan, approve, answer an agent or type anything. Only you can,
in Sheepdog.

## Disconnect

On the setup page, next to **AI personal assistants**, press **Show**, then
**Disconnect**. It counts at once, even while the gateway is down, and plans
that still wait are declined. Then remove the connector in Claude too. Removing
it only in Claude leaves it in Sheepdog's list.

## When it does not work

| What you see | What to do |
|---|---|
| Claude says the computer is not reachable | Wake it and ask again. If it is awake, run `sheepdog start` |
| "Your computer did not answer" | Ask again. After a plan, look in Sheepdog first: it may have arrived |
| "Too many questions in a short time" | Wait a minute |
| "This sign-in was not started in this browser" | Start again, and open the link in the browser where you use Claude |
| "This link works once, for 15 minutes" | Start again on the setup page for a new link |
| Another message on a sign-in page | Do what it says, then start again on the setup page |
| "The gateway is not answering" on the setup page | Try later. Your agents, voice and phone work as before |
| Anything else | `sheepdog doctor`: its `assistants` line checks the gateway |
