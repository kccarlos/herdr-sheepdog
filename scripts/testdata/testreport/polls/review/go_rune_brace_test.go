func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		use('}')
		use('{')
	}
	time.Sleep(10 * time.Millisecond) // reported
}
