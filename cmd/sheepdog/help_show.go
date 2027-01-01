package main

import (
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

const tagline = "Manage your Herdr agent swarm by voice."

// helpGroups orders the commands for a person: what they use every day comes
// first. What each does is printUsage's own line, and a command that is not
// named here is listed under the last group.
var helpGroups = []struct {
	title    string
	commands []string
}{
	{"Every day", []string{"status", "open", "start", "stop", "restart", "update", "logs"}},
	{"Set up", []string{"setup", "pair", "doctor", "keys", "connect", "init", "demo", "factory", "agent-guide"}},
	{"More", nil},
}

var reUsageLine = regexp.MustCompile(`(?m)^  ([a-z][a-z-]*) +(.+)$`)

// usageGroups is printUsage's commands by group, each with its line.
func usageGroups() [][][2]string {
	var usage strings.Builder
	printUsage(&usage)
	out := make([][][2]string, len(helpGroups))
	for _, m := range reUsageLine.FindAllStringSubmatch(usage.String(), -1) {
		g := len(helpGroups) - 1
		for i, group := range helpGroups {
			if slices.Contains(group.commands, m[1]) {
				g = i
			}
		}
		out[g] = append(out[g], [2]string{m[1], m[2]})
	}
	for i, group := range helpGroups {
		slices.SortStableFunc(out[i], func(a, b [2]string) int {
			return slices.Index(group.commands, a[0]) - slices.Index(group.commands, b[0])
		})
	}
	return out
}

// showHelp is printUsage for a person at a terminal.
func showHelp(o style.Out, done bool) {
	o.Title(tagline)
	o.Say("sheepdog <command> [flags]")
	o.Say("sheepdog <command> --help shows the flags of one command.")
	o.Column = 15 // after "agent-guide"
	for i, group := range usageGroups() {
		o.Gap()
		o.Section(helpGroups[i].title)
		o.List(group)
	}
	o.Gap()
	o.Say("Developer commands (" + strings.Join(devOrder, ", ") + "): sheepdog dev --help")
	if !done {
		o.Gap()
		o.Next("sheepdog setup")
	}
}

// showWelcome answers `sheepdog` alone: the dog, and the names of all
// commands, so that the dog is still on the screen when they are printed.
func showWelcome(o style.Out, done bool) {
	next := "sheepdog setup"
	if done {
		next = "sheepdog help"
	}
	if !o.Dog("sheepdog "+version, tagline, next) {
		o.Title(tagline)
		o.Next(next)
	}
	o.Gap()
	var names [][2]string
	for i, group := range usageGroups() {
		var row []string
		for _, c := range group {
			row = append(row, c[0])
		}
		names = append(names, [2]string{helpGroups[i].title, strings.Join(row, ", ")})
	}
	o.Pairs(names)
	o.Gap()
	if !done {
		o.Say("sheepdog help says what each one does.")
	}
	o.Say("sheepdog pair --help explains one command.")
	o.Say("sheepdog dev --help is for developers.")
}

// setupDone looks only whether setup has left a file: help never contacts
// the daemon.
func setupDone() bool { return setUp("", "") }

// setUp reports whether there is a config or an env file.
func setUp(configPath, envFile string) bool {
	if configPath == "" {
		configPath = config.DefaultPath()
	}
	for _, p := range []string{configPath, setupEnvPath(configPath, envFile)} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// greet shows the dog at the start of a person's first setup.
func greet(stdout io.Writer) {
	o := style.For(stdout)
	if o.Dog("sheepdog "+version, tagline, "") {
		o.Gap()
	}
}
