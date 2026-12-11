package main

import (
	"bytes"
	"context"
	"testing"
)

// The skill must end with the live help, so the command list cannot drift.
func TestFactorySkillPrintsPageThenHelp(t *testing.T) {
	var skill, help, errBuf bytes.Buffer
	if code := run(context.Background(), []string{"factory", "--skill"}, &skill, &errBuf); code != 0 {
		t.Fatalf("factory --skill code = %d, stderr %q", code, errBuf.String())
	}
	if code := run(context.Background(), []string{"factory", "help"}, &help, &errBuf); code != 0 {
		t.Fatalf("factory help code = %d", code)
	}
	if skill.String() != factorySkill+help.String() {
		t.Errorf("want the page, then the factory help:\n%s", skill.String())
	}
}
