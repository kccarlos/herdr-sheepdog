func TestA(t *testing.T) {
	for time.Now().Before(end) && !t.Failed() {
		time.Sleep(10 * time.Millisecond) // reported
	}
}
