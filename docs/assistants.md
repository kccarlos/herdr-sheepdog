# AI personal assistants

**Ask Claude what your agents are doing, and let it send plans for them. You start each one.**

An AI personal assistant is one you already use elsewhere, such as Claude on the
web. Claude Code on this computer is a coding agent and connects without a
gateway: [Ask from Claude Code](commands.md#ask-from-claude-code).

## Connect Claude

Claude Free allows one custom connector. On Team or Enterprise, an Owner must
add it.

1. On the computer, run `sheepdog setup`. Next to **Assistants**, press
   **Show**, then **Continue** under **Claude on the web**.
2. Open the sign-in page in the browser where you use Claude, and press
   **Continue to Claude**. The link works once, for 15 minutes.
3. Claude warns about a filled-in form and an unverified connector. Both are
   normal if the address is the one Sheepdog shows. Press **Continue**,
   **Confirm and add**, then **Connect**.
4. Check that the page names your computer, then press **Allow**.

Now ask Claude "What are my agents doing?". To hand over work, plan it with
Claude and say "Send this plan to Sheepdog". The plan waits in the iPhone or
iPad app until you press **Start** or **Decline**
([limits](commands.md#hand-over-a-plan)).

Each computer is a connector of its own, with the computer's name.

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

On the setup page, next to **Assistants**, press **Show**, then **Disconnect**.
It counts at once, even while the gateway is down. Then remove the connector in
Claude too. Removing it only in Claude leaves it in Sheepdog's list.

## When it does not work

| What you see | What to do |
|---|---|
| Claude says the computer is not reachable | Wake it and ask again. If it is awake, run `sheepdog start` |
| "Your computer did not answer" | Ask again. After a plan, look in Sheepdog first: it may have arrived |
| "Too many questions in a short time" | Wait a minute |
| "This sign-in was not started in this browser" | Start again, and open the link in the browser where you use Claude |
| "This link works once, for 15 minutes" | Start again on the setup page for a new link |
| "Not connected", for another reason | Do what the page says, then start again on the setup page |
| "The gateway is not answering" on the setup page | Try later. Your agents, voice and phone work as before |
| Anything else | `sheepdog doctor`: its `assistants` line checks the gateway |
