package main

import "io"

// factorySkill is the page `sheepdog factory --skill` prints before the help
// text, so an agent can set up, start and look after a factory for its user.
// The command list is not here: the help that follows is the source.
const factorySkill = `# sheepdog factory (agent skill)

A factory is a coordinator and workers that build a project's goal in herdr
while its owner is away. You are helping the owner, who is your user. The
commands at the end of this page are the whole list.

Set up: run sheepdog factory doctor --no-canary in the project's folder. Tell
the owner each FAIL line and its fix; do only what they agree to. Ask the owner
for the goal in one sentence; do not make one up.

Start: run sheepdog factory start <folder> --goal "<sentence>". The
coordinator of a new project greets the owner and waits: nothing is planned or
built until the owner says start, in the coordinator's terminal or on the card.
Do not add "Start now." to the goal unless the owner asked for it. A project
that already had a plan goes back to work at once, and another goal replaces
its goal: ask the owner first.

Models: a new project uses Claude for every role. If the owner uses another
agent, or a start check says no other candidate is usable, ask the owner which
models to use and add them at the first start, one --set per role:
--set "models.worker=<cli>/<model>/<effort>, ..." (roles coordinator, worker,
reviewer, retro, plan_reviewer; effort low, medium or high). The start says
which CLI a role cannot use. A reviewer must use a model other than the
worker's. This works only at a project's first start; later, use settings
propose.

Look after it: sheepdog factory status and sheepdog factory log show what
happened. When something needs a decision, tell the owner and wait for the
answer; never answer for them.

Settings: sheepdog factory settings lists them. To change one, run
sheepdog factory settings propose <name> <value> --why "<why>". That only
opens a card; the setting changes when the owner answers Save.

The other commands marked coordinator, worker or reviewer are for the
factory's own runs. If you are one of those, follow your own prompt, not this.

`

// printFactorySkill prints the skill page, then the factory help.
func printFactorySkill(w io.Writer) {
	_, _ = io.WriteString(w, factorySkill)
	printFactoryUsage(w)
}
