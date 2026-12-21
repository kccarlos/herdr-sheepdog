func TestA(t *testing.T) {
	for !done() {
		if err := step(timeout); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
