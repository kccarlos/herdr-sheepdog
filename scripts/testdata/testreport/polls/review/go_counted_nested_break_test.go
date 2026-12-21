func TestA(t *testing.T) {
	for i := 0; i < 10; i++ {
		for _, x := range xs {
			if x == 1 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond) // reported
	}
}
