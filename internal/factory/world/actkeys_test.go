package world

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
)

// A start dialog's key is pressed only while that dialog is still on the screen.
func TestActRunKeysReadsTheScreenAgain(t *testing.T) {
	trust, err := os.ReadFile("../../../testdata/herdr/agy-trust-dialog.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	srv := hctest.New(t)
	client := hc.NewClient(srv.Path)
	term, err := client.Run(context.Background(), hc.RunParams{Name: "w", Cwd: t.TempDir(), Argv: []string{"agy"}})
	if err != nil {
		t.Fatal(err)
	}
	rec := flow.RunRecord{Address: term.Address, CLI: "agy", Screen: flow.ScreenTrust}
	half := strings.Join(strings.Split(string(trust), "\n")[:3], "\n") // mid-redraw: retried, not done
	for screen, want := range map[string]int{"Run rm -rf build?\n> Yes\n  No\n": 0, string(trust): 1, half: 0, "": 0} {
		before := len(srv.Requests())
		srv.SetScreen(term.Address, screen)
		drawing := screen == half || screen == ""
		if err := ActRun(context.Background(), client, rec, flow.RunActKeys, ""); (err != nil) != drawing {
			t.Errorf("screen %.20q: err %v", screen, err)
		}
		pressed := 0
		for _, q := range srv.Requests()[before:] {
			if q.Method == "terminal.keys" {
				pressed++
			}
		}
		if pressed != want {
			t.Errorf("screen %.20q: pressed %d, want %d", screen, pressed, want)
		}
	}
}
