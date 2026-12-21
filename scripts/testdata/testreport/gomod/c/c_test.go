package c

import (
	"fmt"
	"os"
	"testing"
)

func TestExits(t *testing.T) {
	fmt.Println("the detail before the exit")
	os.Exit(3)
}
