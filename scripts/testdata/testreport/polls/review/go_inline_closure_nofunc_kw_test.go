func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		run(func() { time.Sleep(10 * time.Millisecond) }) // reported
	}
}
