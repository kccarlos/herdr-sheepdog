package a

import (
	"testing"
	"time"
)

func TestFast(t *testing.T) {}

// slow: a marked test may take its time
func TestMarkedSlow(t *testing.T) { time.Sleep(1100 * time.Millisecond) }

func TestUnmarkedSlow(t *testing.T) { time.Sleep(1100 * time.Millisecond) }

func TestFails(t *testing.T) {
	t.Run("sub", func(t *testing.T) { t.Log("the failure detail") ; t.Fail() })
}

func TestPassesWithOutput(t *testing.T) { t.Log("hidden on pass") }
