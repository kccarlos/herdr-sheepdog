package voicecall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// checkTimeout is for finding the owner of one connection.
const checkTimeout = 2 * time.Second

// ownsSocket reports whether one of pids holds the other end of a loopback
// connection: the socket from port peer to our port own. An error means that it
// could not be found out.
func ownsSocket(ctx context.Context, pids []int, peer, own int) (bool, error) {
	if _, err := os.Stat("/proc/net/tcp"); err == nil {
		return procOwns(ctx, pids, peer, own)
	}
	return lsofOwns(ctx, pids, peer, own)
}

// procOwns is ownsSocket on Linux. It looks only into the processes asked for.
func procOwns(ctx context.Context, pids []int, peer, own int) (bool, error) {
	inode := ""
	// The kernel may leave a row out of the table while others come and go.
	for try := 0; inode == "" && try < 3; try++ {
		if try > 0 {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
		for _, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
			b, err := os.ReadFile(name)
			if errors.Is(err, fs.ErrNotExist) {
				continue // no IPv6
			}
			if err != nil {
				return false, err
			}
			if inode = socketInode(string(b), peer, own); inode != "" {
				break
			}
		}
	}
	if inode == "" {
		return false, nil // it is closed again
	}
	var unread error
	for _, pid := range pids {
		dir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			unread = err
			continue
		}
		for _, e := range entries {
			if to, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil && to == "socket:["+inode+"]" {
				return true, nil
			}
		}
	}
	return false, unread
}

// socketInode finds the established socket from 127.0.0.1:peer to 127.0.0.1:own
// in /proc/net/tcp or tcp6, where a program with an IPv6 socket is.
func socketInode(table string, peer, own int) string {
	const v4, v6 = "0100007F", "0000000000000000FFFF00000100007F"
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) < 10 || f[3] != "01" || f[9] == "0" {
			continue
		}
		for _, ip := range []string{v4, v6} {
			if f[1] == fmt.Sprintf("%s:%04X", ip, peer) && f[2] == fmt.Sprintf("%s:%04X", ip, own) {
				return f[9]
			}
		}
	}
	return ""
}

// lsofOwns is ownsSocket where there is no /proc, as internal/workerlog finds
// open files there.
func lsofOwns(ctx context.Context, pids []int, peer, own int) (bool, error) {
	var list []string
	for _, pid := range pids {
		if pid > 0 {
			list = append(list, strconv.Itoa(pid))
		}
	}
	if len(list) == 0 {
		return false, nil // lsof would look into every process
	}
	cmd := exec.CommandContext(ctx, "lsof", "-n", "-P", "-a", "-p", strings.Join(list, ","), "-iTCP:"+strconv.Itoa(peer), "-Fn")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	// lsof ends with 1 when it found nothing, and also when one of the
	// processes is gone.
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		return false, err
	}
	return lsofHas(string(out), peer, own), nil
}

// lsofHas looks for the agent's end of the connection: our own end has the ports
// the other way round.
func lsofHas(out string, peer, own int) bool {
	for line := range strings.Lines(out) {
		from, to, ok := strings.Cut(strings.TrimSpace(line), "->")
		if ok && loopbackPort(strings.TrimPrefix(from, "n"), peer) && loopbackPort(to, own) {
			return true
		}
	}
	return false
}

func loopbackPort(addr string, port int) bool {
	p := ":" + strconv.Itoa(port)
	return addr == "127.0.0.1"+p || addr == "[::ffff:127.0.0.1]"+p
}
