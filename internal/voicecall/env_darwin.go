package voicecall

import "golang.org/x/sys/unix"

func processEnv(pid int) ([]byte, error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	return procargsEnv(b)
}
