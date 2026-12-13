package main

import (
	"io"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
)

// printAgentPage prints a page written for an AI agent (agent-guide,
// factory --skill), then the live help when there is one, so a command
// list cannot drift from the binary.
func printAgentPage(w io.Writer, page []byte, help func(io.Writer)) {
	_, _ = w.Write(page)
	if help != nil {
		help(w)
	}
}

// runAgentGuide implements `sheepdog agent-guide`: docs/agent-setup.md,
// the guide an AI agent follows to set sheepdog up for the person, as
// built into this binary.
func runAgentGuide(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
			fprintln(stderr, "usage: sheepdog agent-guide")
			fprintln(stderr, "")
			fprintln(stderr, "Prints the guide an AI agent (Claude Code, Codex, …) follows to set sheepdog")
			fprintln(stderr, "up for you: what it does, what it asks you, what only you do (keys, sign-ins).")
			return 0
		}
		fprintln(stderr, "sheepdog agent-guide: takes no arguments")
		return 2
	}
	printAgentPage(stdout, herdrsheepdog.AgentGuide, nil)
	return 0
}
