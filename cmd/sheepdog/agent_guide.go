package main

import (
	"io"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
)

// runAgentGuide implements `sheepdog agent-guide`: it prints
// docs/agent-setup.md, the guide an AI agent follows to set sheepdog up
// for the person, from this binary so it matches this version's commands.
func runAgentGuide(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
			fprintln(stderr, "usage: sheepdog agent-guide")
			fprintln(stderr, "")
			fprintln(stderr, "Prints the guide an AI agent (Claude Code, Codex, …) follows to set sheepdog")
			fprintln(stderr, "up for you: what it may do, what it asks you, and the commands it runs.")
			return 0
		}
		fprintf(stderr, "sheepdog agent-guide: takes no arguments\n")
		return 2
	}
	_, _ = stdout.Write(herdrsheepdog.AgentGuide)
	return 0
}
