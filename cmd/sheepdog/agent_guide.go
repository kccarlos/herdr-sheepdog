package main

import (
	"io"

	herdrsheepdog "github.com/kccarlos/herdr-sheepdog"
)

// runAgentGuide implements `sheepdog agent-guide`: docs/agent-setup.md,
// the guide an AI agent follows to set sheepdog up for the person, as
// built into this binary (like factory --skill, a page for an agent).
func runAgentGuide(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
			fprintln(stderr, "usage: sheepdog agent-guide   (the guide an AI agent follows to set sheepdog up for you)")
			return 0
		}
		fprintln(stderr, "sheepdog agent-guide: takes no arguments")
		return 2
	}
	_, _ = stdout.Write(herdrsheepdog.AgentGuide)
	return 0
}
