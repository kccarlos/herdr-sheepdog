package voicecall

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// MicAddr is EnvMic in the environment that process pid was started with, ""
// when it has none. With an error it is not known, and the answer is no. No other
// variable leaves this file.
func MicAddr(pid int) (string, error) {
	if pid <= 0 {
		return "", errors.New("voicecall: no process")
	}
	env, err := processEnv(pid)
	if err != nil {
		return "", err
	}
	for v := range bytes.SplitSeq(env, []byte{0}) {
		if addr, ok := bytes.CutPrefix(v, []byte(EnvMic+"=")); ok {
			return string(addr), nil
		}
	}
	return "", nil
}

// procargsEnv is the environment in what the Mac's KERN_PROCARGS2 gives: the
// number of arguments, the path of the program, zeros, the arguments and then
// the environment. An argument that looks like the variable is not taken for it.
func procargsEnv(b []byte) ([]byte, error) {
	bad := errors.New("voicecall: cannot read the environment of the process")
	if len(b) < 4 {
		return nil, bad
	}
	argc := int(int32(binary.LittleEndian.Uint32(b)))
	_, b, ok := bytes.Cut(b[4:], []byte{0})
	if !ok || argc < 0 {
		return nil, bad
	}
	b = bytes.TrimLeft(b, "\x00")
	for range argc {
		if _, b, ok = bytes.Cut(b, []byte{0}); !ok {
			return nil, bad
		}
	}
	return b, nil
}
