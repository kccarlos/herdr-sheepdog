# AI personal assistants

**Add Sheepdog to your AI personal assistant, such as Claude Duet. It can check
on your herdr agents, and hand over the ideas you work out together. Sheepdog
gets your agents to build them, once you press Start.**

It works with Claude.ai or Claude Duet, ChatGPT or OpenAI Dots, Grok or Grok Bot, Gemini, and Meta Muse.

## Two ways to talk to your Herdr agents

| | Sheepdog's own voice | Your AI personal assistant |
|---|---|---|
| **Where** | On your Mac, iPhone or iPad, or in a browser | Where you already use it: by chat, or by its own voice if it has one |
| **Good for** | Asking and answering out loud, approving with your yes, running the [factory](factory.md) | Asking how your agents are doing. Brainstorm an idea and hand it over; you start it in Sheepdog |
| **Limits** | It reads your agents' screens | It never sees screens or commands, and never approves |

You can use both.

## Connect

<p align="center">
  <img src="../assets/docs/assistants-setup-web.webp" alt="The AI personal assistants row of the setup page, with Claude, ChatGPT, Grok, Gemini and Meta Muse to choose from" width="640">
</p>

On the computer, run `sheepdog setup`. Next to **AI personal assistants**, press
**Show**, choose yours and press **Continue**. Open the sign-in page in the browser
where you are signed in to your AI personal assistant. The link works once, for 15
minutes.

**No browser on that computer, as on a server over SSH?** Run `sheepdog connect claude`
in its terminal (`sheepdog connect` lists the names). It shows the same link, also as a
QR code, and says when your assistant is connected. No port to forward. Send the link to
nobody: whoever opens it can connect their own assistant.

You add Sheepdog there, connect it and allow it. The setup page says how far it is, and
it is not finished until the page says that your assistant is connected. If you leave the
page before that, press **Continue** in the same row to go on.

The names below are what we saw on December 22 and 23, 2026.

### Claude.ai and Claude Duet

You add it once, on Claude's website, and Claude Duet can use it too. Claude Free
allows one custom connector. On Team or Enterprise, an Owner must add it. If you have one already, no form opens: in Claude,
open **Plugins**, remove it, then get a new link from Sheepdog (on the setup page: **Choose another**, Claude, **Continue**).

1. On the sign-in page, press **Continue to Claude**.
2. Claude warns about a filled-in form and an unverified connector. Both are
   normal if the address is the one Sheepdog shows. Press **Continue**,
   **Confirm and add**, then **Connect**.
3. Check that the page names your computer, then press **Allow**.

### ChatGPT and OpenAI Dots

You add it once, on chatgpt.com, not in ChatGPT's phone app. A Free account worked in our
test, but [OpenAI's help](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
names only Business, Enterprise and Edu. There, an admin must add it or allow you to.

**We tested this in a normal ChatGPT chat, not in a dot.** OpenAI says that a dot
[uses shared ChatGPT settings](https://help.openai.com/en/articles/20001530-getting-started-with-your-dot)
for plugins, and that the apps you can use there may differ.

1. On the sign-in page, press **Continue** and copy the address.
2. On chatgpt.com, open **Plugins**. Press **Add**, then **Add custom MCP server**.
   Type Sheepdog as the **Name** and paste the address in **Server URL**. Leave
   **Authentication** on OAuth.
3. Tick **I understand and want to continue** and press **Create as a plugin**. In
   the box that opens, press **Continue to Sheepdog**.
4. A sign-in page opens. Check that it names your computer, then press **Allow**.
   ChatGPT goes back to Plugins and shows a short green "is now connected" note.
   Sheepdog's setup page says that it is connected too.

In our test ChatGPT did not ask before it sent a plan. The plan still waits for you.

### Grok and Grok Bot

You add it once, on grok.com. Grok's chats and Grok Bot both use it; you need no
app. A free account is enough on grok.com. Grok Bot needs an X Subscription:
Premium, Super or Ultra. On Business or Enterprise, an admin must allow it first.

1. On the sign-in page, press **Continue** and copy the address.
2. On grok.com, open the settings, then **Connect Apps**. At the bottom, press
   **Add a custom connector**.
3. In the form **Add MCP Server**, type Sheepdog as the **Name**, paste the address
   as the **Server URL** and press **Add MCP**.
4. A popup opens. Check that it names your computer, then press **Allow**.

In our test Grok did not ask before it sent a plan. The plan still waits for you.

### Gemini

You add it once, on gemini.google.com. You can then use it in Gemini's phone app too.
[Google allows this](https://support.google.com/gemini/answer/17209137) only with a
personal account, for people of 18 or older in the US, in English and with **History** on.

1. On the sign-in page, press **Continue to Gemini**.
2. Google has filled in the address. Check that it is the one Sheepdog shows and press
   **Next**. Tick the box and press **Connect**.
3. Wait some seconds for Google's page "Link your Google Account…". Scroll down and
   press **Agree and continue**.
4. Our sign-in page opens. Check that it names your computer, then press **Allow**.
5. Back in Gemini, on "Save your custom app", press **Connect** once more. Without
   this it is not saved, although Sheepdog already says that Gemini is connected.

When Gemini asks before it uses Sheepdog, press **Allow once** or **Always allow**.
Google's page "Link your Google Account…" and the label in a chat may show another name,
made from the gateway's address. In Gemini's list it is **Sheepdog**: open **Connectors**
and look at the bottom, under **Custom apps**.

If Gemini says it has a hard time with your first question right after connecting, ask
again in a new chat. We saw this once, and it worked on the second try.

### Meta Muse

1. On the sign-in page, press **Continue**. The next page has two things to copy:
   a sentence and a **Client ID**.
2. On muse.ai, send the sentence in a new chat. Muse answers with a card: press
   **Connect**, then **Continue**.
3. In the form **Add custom connector**, type `sheepdog` as the **Client ID** and
   press **Add**.
4. A sign-in page opens. Check that it names your computer, then press **Allow**.
   If Safari blocks the window, press **Connect** again.
5. When you first ask about your agents, Muse asks to share information with the
   gateway's site. Press **Always allow this site**, or it asks for each request.
   This covers every address on the site's domain. Muse can then also check on your
   agents later by itself, if you ask it to.

Each computer is a connector of its own.

## Try it

Say to your AI personal assistant:

- **Check on your agents:** "Ask Sheepdog how my herdr agents are doing." Say the
  name, or Gemini may look in your mail instead.
- **Brainstorm an idea and hand it over:** "Let's work out an idea for my
  project. Then send the plan to Sheepdog." Name one of your folders instead of
  "my project".

The plan waits in the [web app](browser.md#use-it) and in the iPhone or iPad app
until you press **Start** or **Decline** ([limits](commands.md#hand-over-a-plan)).
If the plan needs a picture or another file, you [add it there](commands.md#hand-over-a-plan).
Your AI personal assistant can also send the files that its plan lists, if it can run commands and
reach the gateway: Sheepdog gives it a one-time link for each. Only a file with exactly the listed
size and checksum is taken, and the plan's page shows it as added by the assistant. If it says
that it cannot reach the link, add the files yourself, or allow the domain `gateway.sheepdog.top` (or
your own gateway's) in the assistant's settings: Claude has a list of allowed domains there. We have
not tried this with a real account yet.
Your phone gets a [notification](phone.md#notifications) with the site and the folder's name, not the
plan's words.
A plan in your home folder, which is no project, gets a space of its own.
A plan can also name a public GitHub repository that is not on this computer yet.
The card says which one, and into which folder **Start** clones it. When Claude
Code then asks whether you trust the new folder, only you answer. It does not ask
when you already trust a folder above it; the card then says so. The factory's
agents work without asking, so for such a repository **Factory** starts only after
you trusted the folder in Claude Code yourself.

| iPhone | iPad |
|---|---|
| ![A plan from claude.ai on an iPhone: its words, the ways to run it, and the buttons Start and Decline](../assets/docs/ai-assistants-iphone.webp) | ![The same plan on an iPad](../assets/docs/ai-assistants-ipad.webp) |

## What it sees

- **It gets** the names of this computer, your folders, agents and factory
  projects, their state and since when, what kind of thing waits for you, and
  whether a factory project runs in a folder. For a plan it sent, also how far
  it is: after you start it, the agent's state, or each task's title, step and
  pull request link.
- **It never gets** your screens, commands or questions.

What it asks and gets passes through Sheepdog's gateway. The gateway reads it in
passing and stores no question, answer, plan or file. Its
[code](https://github.com/kccarlos/herdr-sheepdog/tree/main/gateway) is open source.
[Privacy](privacy.md#ai-personal-assistants) says what the gateway keeps.

## What it can never do

It cannot start a plan, approve, answer an agent or type anything. A file it sends for its plan
is stored and not opened, and never replaces one of yours. Only you can,
in Sheepdog.

## Disconnect

On the setup page, next to **AI personal assistants**, press **Show**, then
**Disconnect**, or run `sheepdog connect --remove claude`. It counts at once, even while the gateway is down, and plans
that still wait are declined. Then remove Sheepdog in Claude, ChatGPT, Grok or Gemini
too. Removing it only there leaves it in Sheepdog's list.

- **ChatGPT:** **Plugins**, **Manage**, **Sheepdog**, **Delete app**.
- **Gemini:** **Connectors**, at the bottom under **Custom apps**, the three dots next to
  Sheepdog, **Delete**.

To turn AI personal assistants off altogether, set
[`gateway_url = ""`](config.md#assistants) and run `sheepdog restart`.

## When it does not work

| What you see | What to do |
|---|---|
| It says the computer is not reachable | It may be asleep: wake it and ask again. If it is awake, run `sheepdog start`. Sheepdog can [keep it awake while agents work](config.md#keep-the-computer-awake) |
| "Your computer did not answer" | Ask again. After a plan, look in Sheepdog first: it may have arrived |
| "Too many questions in a short time" | Wait a minute |
| No popup opens | Allow popups for that website in your browser, then connect again there |
| "This sign-in was not started in this browser" | Start again, and open the link in the browser where you are signed in to your AI personal assistant |
| "Not finished" on the setup page | Do what the line says. After 15 minutes, or when the assistant did not finish, press **Start again** |
| "This link has ended" or "No sign-in is open" | Start again on the setup page for a new link |
| It is connected, but does not use Sheepdog | Name it in a new chat: "Ask Sheepdog how my herdr agents are doing." |
| "Check the Client ID" | Connect again in Muse and type `sheepdog` as the **Client ID** |
| Muse asks again and again to share information | Press **Always allow this site**. **Allow once** counts for one request only |
| Muse reports error 1010 or 403 from Cloudflare | Tell Muse: "Send another User-Agent with your requests to Sheepdog." |
| Another message on a sign-in page | Do what it says, then start again on the setup page |
| The setup page has no **AI personal assistants** | They are off: take `gateway_url = ""` out of [the config](config.md#assistants) and run `sheepdog restart` |
| "The gateway is not answering" on the setup page | Try later. Your agents, voice and phone work as before |
| Anything else | `sheepdog doctor`: its `assistants` line checks the gateway |
