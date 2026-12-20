package world

import (
	"fmt"
	"os"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/testguard"
)

// realGH is the gh installed on this machine, found before the guard hid it,
// for the one test that runs gh offline on purpose; "" when gh is missing.
var realGH string

func TestMain(m *testing.M) {
	guard, err := testguard.Install()
	if err != nil {
		fmt.Fprintf(os.Stderr, "test guard: %v\n", err)
		os.Exit(2)
	}
	realGH = guard.RealGH
	code := guard.Check(m.Run())
	guard.Close()
	os.Exit(code)
}
