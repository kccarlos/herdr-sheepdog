package factory

import (
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestCIFailedWhatWithoutCheckNames: with a token that reads only the
// checks' overall state, the worker cannot be told which check failed, so
// it is told how to find out instead of "(run none: ...)".
func TestCIFailedWhatWithoutCheckNames(t *testing.T) {
	got := ciFailedWhat("abc1234", "none", []string{flow.RollupOnlyCheck})
	for _, want := range []string{"cannot read the check names", "gh run list --commit abc1234", "gh run view <id> --log-failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("ciFailedWhat = %q, want it to contain %q", got, want)
		}
	}
	if got := ciFailedWhat("abc1234", "42", []string{"test"}); got != "run 42: test" {
		t.Errorf("named failure = %q, want %q", got, "run 42: test")
	}
}
