package main

import "testing"

// Homebrew 6 refuses the short name of a formula from a tap it has no trust
// record for, so the command we print names the tap.
func TestHomebrewUpgradeCommandNamesTheTap(t *testing.T) {
	if got := upgradeCommand(installMethod{Kind: "homebrew"}); got != "brew upgrade kccarlos/tap/sheepdog" {
		t.Errorf("upgradeCommand = %q", got)
	}
}
