//go:build !darwin

package voicecall

import (
	"os"
	"strconv"
)

func processEnv(pid int) ([]byte, error) {
	return os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
}
