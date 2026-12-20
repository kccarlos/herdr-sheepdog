func TestA(t *testing.T) {
	for {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
func TestB(t *testing.T) {
	for time.Now().Before(end) {
		if time.Since(start) > time.Second {
			break
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
