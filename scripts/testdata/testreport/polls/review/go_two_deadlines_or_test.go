func TestA(t *testing.T) {
	for time.Now().Before(a) || time.Now().Before(b) {
		time.Sleep(10 * time.Millisecond) // reported
	}
}
