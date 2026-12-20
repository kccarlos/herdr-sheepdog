func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		if x() {
			y()
		} else {
			time.Sleep(10 * time.Millisecond) // accepted
		}
	}
}
