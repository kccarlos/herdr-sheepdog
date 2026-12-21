func TestA(t *testing.T) {
	ctx, cancel := context.WithTimeout(bg, time.Second)
	defer cancel()
	for {
		if x() {
			return
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
