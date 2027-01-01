package awake

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const caffeinate = "/usr/bin/caffeinate"

// system is the runner on a real computer.
type system struct{}

// holdArgs is the process that keeps the computer awake, nil where there is
// none. It must end when the daemon pid dies, however it dies: caffeinate
// watches the pid; on Linux cat reads a pipe that only the daemon holds open.
func holdArgs(goos string, pid int) []string {
	switch goos {
	case "darwin":
		return []string{caffeinate, "-i", "-w", strconv.Itoa(pid)}
	case "linux":
		return inhibitArgs("cat")
	}
	return nil
}

func inhibitArgs(command string) []string {
	return []string{"systemd-inhibit", "--what=idle:sleep", "--mode=block", "--who=Sheepdog", "--why=Agents are working", command}
}

func (system) check(ctx context.Context) string {
	args := holdArgs(runtime.GOOS, 0)
	if args == nil {
		return "Sheepdog can do it only on a Mac and on Linux"
	}
	if _, err := exec.LookPath(args[0]); err != nil {
		return args[0] + " is not there"
	}
	if runtime.GOOS != "linux" {
		return ""
	}
	// Whether this session may: a server or a login over ssh often may not.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := inhibit(ctx, "true").CombinedOutput()
	if err == nil {
		return ""
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); line != "" {
		return "systemd-inhibit: " + line
	}
	return "systemd-inhibit: " + err.Error()
}

// inhibit runs command under systemd-inhibit and never asks for a password:
// versions that could ask have a flag against it, older ones just refuse.
func inhibit(ctx context.Context, command string) *exec.Cmd {
	args := inhibitArgs(command)
	if help, err := exec.CommandContext(ctx, args[0], "--help").Output(); err == nil && strings.Contains(string(help), "--no-ask-password") {
		args = append([]string{args[0], "--no-ask-password"}, args[1:]...)
	}
	return exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // fixed arguments
}

func (system) start() (func(), <-chan struct{}, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "linux" {
		cmd = inhibit(context.Background(), "cat")
	} else {
		args := holdArgs(runtime.GOOS, os.Getpid())
		cmd = exec.Command(args[0], args[1:]...) //nolint:gosec // fixed arguments
	}
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	return func() {
		_ = pipe.Close()
		_ = cmd.Process.Kill()
		<-ended
	}, ended, nil
}
