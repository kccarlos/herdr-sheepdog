func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		wg.Go(work)
		time.Sleep(10 * time.Millisecond) // accepted
	}
}
