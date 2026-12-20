func TestA(t *testing.T) {
	for i := 0; i < 10; i++ {
		if up() {
			t.Errorf("still up")
			break
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
