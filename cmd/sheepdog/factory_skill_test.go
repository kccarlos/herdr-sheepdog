package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// The skill must end with the live help, so the command list cannot drift,
// and must tell an agent that only the owner's answer saves a setting.
func TestFactorySkillPrintsPageThenHelp(t *testing.T) {
	var skill, help, errBuf bytes.Buffer
	if code := run(context.Background(), []string{"factory", "--skill"}, &skill, &errBuf); code != 0 {
		t.Fatalf("factory --skill code = %d, stderr %q", code, errBuf.String())
	}
	if code := run(context.Background(), []string{"factory", "help"}, &help, &errBuf); code != 0 {
		t.Fatalf("factory help code = %d", code)
	}
	if !strings.HasSuffix(skill.String(), help.String()) {
		t.Errorf("skill does not end with the factory help text:\n%s", skill.String())
	}
	for _, want := range []string{"factory start", "settings propose", "owner"} {
		if !strings.Contains(skill.String(), want) {
			t.Errorf("skill page lacks %q", want)
		}
	}
}

func TestFactoryHelpPointsAgentsToSkill(t *testing.T) {
	var out, errBuf bytes.Buffer
	run(context.Background(), []string{"factory", "help"}, &out, &errBuf)
	if !strings.Contains(out.String(), "sheepdog factory --skill") {
		t.Errorf("help does not mention --skill:\n%s", out.String())
	}
}
