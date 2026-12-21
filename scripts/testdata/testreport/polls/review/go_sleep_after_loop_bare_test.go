func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		step()
	}
	time.Sleep(10 * time.Millisecond) // reported
}
