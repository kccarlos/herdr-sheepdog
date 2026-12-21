func TestA(t *testing.T) {
	for time.Now().Before(deadline) && !done() {
		x := `{`
		use(x)
	}
	time.Sleep(10 * time.Millisecond) // reported
}
