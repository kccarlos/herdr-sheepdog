# How it works: who does what

**You talk to Sheepdog. Sheepdog looks after the coding agents that run in
Herdr on the same computer, in all your projects at once. It tells you who needs
you and passes your answer on. Who leads the work can differ in each project: you,
a lead agent of your own, or the Sheepdog factory. Only you approve what matters.**

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../site/static/img/layers-dark.svg">
  <img src="../site/static/img/layers-light.svg" alt="You talk to Sheepdog, directly or through an optional AI personal assistant. One Sheepdog per computer looks after all its projects, here three examples: website, where you direct one agent; payments, where your own lead agent has two agents under it; notes-app, where the factory's coordinator has a worker and a reviewer. Questions and results come back up to you. All of these agents run in Herdr." width="456">
</picture>

From top to bottom:

1. **You** talk, type or tap: on a [Mac](mac.md), in a [browser](browser.md), on
   an [iPhone or iPad](phone.md).
   - Your **AI personal assistant**, such as Claude Duet, is optional. It can ask
     how your agents are doing and hand over an idea, which you start in Sheepdog.
     It never talks to an agent and never approves. Not open to everyone yet: today
     it needs [your own gateway](config.md#assistants).
2. **Sheepdog**, one on each computer, has two parts. The voice talks with you. The
   orchestrator, a second model, reads the agents' screens and decides what to look
   at, say and do. Code, not a model, checks that an approval is yours.
3. **Projects**, each led in its own way (below).
4. **Herdr** is the floor, not a boss: every agent runs in it, leads included.

## Use as much as you like

Each step is complete in itself. Stop at any step.

1. **Remind me.** Sheepdog tells you who needs you and who is done. You answer in
   the agent's terminal.
2. **Answer by voice.** "Approve." "Why did the tests fail?"
3. **Direct agents.** Have Sheepdog start an agent and give it work.
4. **Hand over a goal.** The [factory](factory.md) plans, builds, reviews and
   merges it, and asks you only for decisions.

| iPhone | Web |
|---|---|
| ![An agent asking permission to run a command, on an iPhone, with buttons to say yes or no](../assets/docs/approval-iphone.webp) | ![The same kind of question in the web app on a phone, with three answers](../assets/docs/approval-web-phone.webp) |

Answering an approval.

A new person needs Sheepdog and one agent in Herdr. The rest is optional:

| Part | Leave it out or change it |
|---|---|
| Voice and orchestrator models | [Models](models.md) |
| How much it says by itself | `quiet`, `normal` or `chatty` ([setting](config.md#supervisor)) |
| Phone and its notifications | [Phone](phone.md#notifications) |
| Factory, and the agent for each role | [Factory settings](factory-details.md#settings-and-models-on-the-board) |

## Projects

Outside the factory, a project is simply a space in Herdr: a folder with its
agents. A factory project is a git repository you start with a goal. The names
here are examples.

- **You direct it** (website). You talk to each agent through Sheepdog.
- **Your own workflow** (payments). You set up one lead agent, for example a Claude
  Code that starts and directs others, and talk to it through Sheepdog. Sheepdog
  also sees the agents under it when each runs in its own Herdr pane. Helpers
  inside the lead's own session show only on the lead's screen.
- **The Sheepdog factory** (notes-app). A coordinator agent splits your goal into
  tasks, workers build them and reviewers check them. Code, not a model, enforces
  the steps, the reviews, CI and merging.

## Questions

- **Who approves?** You. An agent's approval prompt is answered only on your own
  recent words or tap. In the factory, agents work without approval prompts, and
  the decisions that matter wait for you ([Safety](safety.md)).
- **Can Sheepdog look after several projects at once?** Yes: all the agents in the
  Herdr it is connected to, whatever their project. One Sheepdog runs per computer.
- **I have two computers, how does it work?** Run Sheepdog on your main one, and add
  the other to its Herdr: `hc machine add <ssh host>`. The agents there show up
  like your own, named "Claude on studio", and you answer and instruct them the same
  way. Not yet: starting an agent there, its files and changes, and attachments. If the
  connection drops, Sheepdog says it can't reach that computer and keeps its agents
  in the list. If Sheepdog runs on both, both tell you the same questions. The
  iPhone and iPad app can also [pair](phone.md#several-computers) with several
  computers that each run Sheepdog; its voice talks to the one you pick.
- **Can I use it only for reminders?** Yes. Set `supervisor.chattiness` to `quiet`
  to hear mostly questions, or use only the notifications on the
  [Mac](mac-details.md) or [phone](phone.md#notifications).
- **Can I use my own workflow?** Yes. Run your lead agent in Herdr.
- **Do I need the factory?** No. It is one way to lead a project.
- **Can Codex work for a Claude lead?** Yes. In the factory, choose Codex for
  the workers. In your own workflow, if your lead can start Codex in Herdr.
- **Does my AI personal assistant see my screens?** No. It gets names and states,
  never screens or commands ([Privacy](privacy.md#what-goes-to-which-provider)).
- **What if I turn the voice off?** Your agents keep working. You can still type,
  tap an answer and get notifications.
