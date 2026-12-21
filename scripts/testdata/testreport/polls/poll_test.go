package a

// "// accepted" marks a wait the lint lets through, "// reported" one it reports.

func waitFor(t *testing.T, what string, cond func() bool) {
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond) // accepted
	}
}

func TestPolls(t *testing.T) {
	v := state()
	for v.Status != "connected" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond) // accepted
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) { // accepted
		if strings.HasSuffix(got(), "update.failed") {
			break
		}
	}
	for {
		if done() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("never done")
		}
		time.Sleep(time.Millisecond) // accepted
	}
}

func TestNotPolls(t *testing.T) {
	time.Sleep(50 * time.Millisecond) // reported
	for !cond() {
		time.Sleep(time.Millisecond) // reported
	}
	// A window that waits out the clock and asserts nothing happened.
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(10 * time.Millisecond) { // reported
		h.maybeRefresh()
	}
	// A pause between two steps, not the interval before the next look.
	for time.Now().Before(deadline) && !cond() {
		click()
		time.Sleep(time.Millisecond) // reported
		check()
	}
	// A deadline loop whose body can only fail is a window, not a wait for a state.
	for time.Now().Before(deadline) {
		if ready() {
			t.Fatal("must stay quiet")
		}
		time.Sleep(time.Millisecond) // reported
	}
	// The sleep is in a goroutine, not the loop's interval.
	for time.Now().Before(deadline) && !done() {
		go func() { time.Sleep(time.Second); close(c) }() // reported
	}
	// The only exit on a state is an error return: a pacing loop, not a wait.
	for k := 0; k < 25; k++ {
		if err := sendFrame(sess, sil); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond) // reported
	}
	// A loop over a collection, even with a deadline test in it.
	for _, d := range delays {
		if time.Now().After(deadline) {
			t.Fatal("late")
		}
		time.Sleep(d) // reported
	}
	// Two clocks joined with ||: no deadline ends it when either is open.
	for time.Now().Before(a) || time.Now().Before(b) {
		if done() {
			break
		}
		time.Sleep(time.Millisecond) // reported
	}
	// A way out on a state but no deadline: a hang until the test timeout.
	for {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond) // reported
	}
}
