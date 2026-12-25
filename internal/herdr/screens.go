package herdr

import "slices"

// Screens reads the screens of one kind of agent, as herdr names it ("claude").
// The text of a command or a question is the agent's, and can look like the
// prompt of another kind, so a kind with readers of its own is read with no
// other's. Any other kind, "" too, is read with all of them: right for a caller
// that only holds back when a question is open.
type Screens string

// ownScreens are the kinds with readers of their own.
var ownScreens = []Screens{"agy", "claude", "codex", "grok", "omp"}

// reads reports whether the readers of kind are for k's screens.
func (k Screens) reads(kind Screens) bool { return k == kind || !slices.Contains(ownScreens, k) }

// ParsePrompt is Screens.ParsePrompt for an agent of unknown kind.
func ParsePrompt(screen string) (Prompt, bool) { return Screens("").ParsePrompt(screen) }

// OpenMenu is Screens.OpenMenu for an agent of unknown kind.
func OpenMenu(screen string) (Prompt, bool) { return Screens("").OpenMenu(screen) }

// TakesText is Screens.TakesText for an agent of unknown kind.
func TakesText(screen string) bool { return Screens("").TakesText(screen) }

// BoxAsks is Screens.BoxAsks for an agent of unknown kind.
func BoxAsks(screen string) bool { return Screens("").BoxAsks(screen) }

// EndsInQuestion is Screens.EndsInQuestion for an agent of unknown kind.
func EndsInQuestion(screen string) bool { return Screens("").EndsInQuestion(screen) }
