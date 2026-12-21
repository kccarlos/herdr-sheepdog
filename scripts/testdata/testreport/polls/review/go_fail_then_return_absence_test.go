func TestA(t *testing.T) {
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		if appeared() {
			t.Errorf("must not appear")
			return
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
