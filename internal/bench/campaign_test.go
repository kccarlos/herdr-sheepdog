package bench

import (
	"context"
	"fmt"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/eval"
)

// RepeatStart numbers the repeats from N (a cancelled campaign starts no
// daemon, so the repeat indexes come back on not_run runs).
func TestRunCampaignRepeatStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sc := Scenario{SimScenario: eval.SimScenario{ID: "a"}}
	for _, tc := range []struct {
		start, repeat int
		want          string
	}{{0, 2, "[1 2]"}, {1, 1, "[1]"}, {5, 2, "[5 6]"}} {
		runs, _ := RunCampaign(ctx, []Scenario{sc}, CampaignOptions{Ports: []int{7999}, Repeat: tc.repeat, RepeatStart: tc.start})
		var got []int
		for _, r := range runs {
			got = append(got, r.Repeat)
		}
		if fmt.Sprint(got) != tc.want {
			t.Errorf("start %d repeat %d: repeats %v, want %s", tc.start, tc.repeat, got, tc.want)
		}
	}
}
