package voicecall

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests of this file put calls through to fakeagy, a process of its own, so
// that the sockets and the check of the process are real. They are what to run
// on a Mac first.

const f6, esc = "\x1b[17~", "\x1b"

var buildFake = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "fakeagy")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "fakeagy")
	out, err := exec.Command("go", "build", "-o", path, "./fakeagy").CombinedOutput()
	if err != nil {
		return "", &exec.Error{Name: string(out), Err: err}
	}
	return path, nil
})

func TestMain(m *testing.M) {
	code := m.Run()
	if path, err := buildFake(); err == nil {
		_ = os.RemoveAll(filepath.Dir(path))
	}
	os.Exit(code)
}

// terminal is fakeagy and what it writes on its screen.
type terminal struct {
	cmd  *exec.Cmd
	keys io.Writer

	mu     sync.Mutex
	screen bytes.Buffer
}

func (p *terminal) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.screen.Write(b)
}

func (p *terminal) text() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.screen.String()
}

func (p *terminal) press(t *testing.T, key string) {
	t.Helper()
	if _, err := io.WriteString(p.keys, key); err != nil {
		t.Error(err)
	}
}

// sees waits until want is on the screen.
func (p *terminal) sees(t *testing.T, want string) {
	t.Helper()
	eventually(t, func() bool { return strings.Contains(p.text(), want) }, func() string {
		return "the screen has no " + strconv.Quote(want) + ":\n" + p.text()
	})
}

func eventually(t *testing.T, ok func() bool, why func() string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(why())
		}
	}
}

func openTerminal(t *testing.T, addr string, args ...string) *terminal {
	t.Helper()
	path, err := buildFake()
	if err != nil {
		t.Fatal(err)
	}
	p := &terminal{cmd: exec.Command(path, args...)}
	p.cmd.Env = append(os.Environ(), EnvMic+"="+addr)
	p.cmd.Stdout = p
	if p.keys, err = p.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.cmd.Process.Kill(); _ = p.cmd.Wait() })
	p.sees(t, "ready")
	return p
}

func (p *terminal) pids() []int { return []int{p.cmd.Process.Pid} }

// called is an Exchange with a real port and a desk whose Ring is the key.
func called(t *testing.T, log *memory, args ...string) (*Exchange, *desk, *terminal, string) {
	t.Helper()
	dir := t.TempDir()
	x := New(Options{Dir: dir, Log: log})
	if err := x.Agree("d1", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	p := openTerminal(t, x.Addr(), args...)
	d := &desk{x: x, pids: p.pids, ring: func(context.Context) error { p.press(t, f6); return nil }}
	x.SetHost(d)
	x.SetPhone(d)
	x.Attached(true)
	return x, d, p, dir
}

func (d *desk) waits(t *testing.T, state string) {
	t.Helper()
	eventually(t, func() bool { return d.last().State == state }, func() string { return "no " + state + ": " + d.notes() })
}

// Guards against sound or words on disk or in the log: a whole call with a
// sample in each direction, a line of the agent, and a refused key.
func TestCallLeavesNoSoundAndNoWords(t *testing.T) {
	const marker = "MARKERWORD"
	up, down := bytes.Repeat([]byte("UPSAMPLE"), 400), bytes.Repeat([]byte("DOWNSAMP"), 1080)
	file := filepath.Join(t.TempDir(), "sound")
	if err := os.WriteFile(file, down, 0o600); err != nil {
		t.Fatal(err)
	}
	log := &memory{}
	x, d, p, dir := called(t, log, "-do", "quota", "-sound", file)
	d.line = marker

	p.press(t, f6) // at the computer, without a call
	p.sees(t, "cannot play audio: "+closedDoor)

	begin(t, x)
	d.waits(t, StateOn)
	x.Mic(up)
	p.sees(t, "heard 5 frames")
	d.waits(t, StateDesk)
	if got := d.last(); got.Reason != ReasonAgentEnded || !strings.Contains(got.Text, marker) {
		t.Errorf("shown %+v", got)
	}
	if n := strings.Count(d.notes(), "play"); n != 1 {
		t.Errorf("heard %d frames, want 1", n)
	}
	x.Close()

	kept := log.all()
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		kept += "\n" + path + string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"reason":"agent_ended"`, `"bytes_up":3200`, `"bytes_down":8640`, `"agent_version":"1.6.7"`, FileName} {
		if !strings.Contains(kept, want) {
			t.Errorf("no %s in\n%s", want, kept)
		}
	}
	for _, not := range []string{marker, "UPSAMPLE", "DOWNSAMP", "blog", "VVBTQU", "RE9XTl"} { // the last two: base64
		if strings.Contains(kept, not) {
			t.Errorf("%s is in\n%s", not, kept)
		}
	}
}

// Guards against another program that gets through while the call to an agent
// starts: here this test, which is not in the agent's process tree, is first.
func TestAnotherProcess(t *testing.T) {
	x, d, p, _ := called(t, &memory{}, "-first", "speaker", "-pieces", "-do", "third")
	key := d.ring
	var strangers sync.WaitGroup
	d.ring = func(ctx context.Context) error {
		mic, err := net.Dial("tcp4", x.Addr())
		if err != nil {
			return err
		}
		spk, err := net.Dial("tcp4", x.Addr())
		if err != nil {
			return err
		}
		_, _ = io.WriteString(spk, speakerHello+"\n")
		for _, c := range []net.Conn{mic, spk} {
			strangers.Go(func() {
				b, _ := io.ReadAll(c)
				if got := strings.TrimSpace(string(b)); got != "" && !strings.HasPrefix(got, "JETSKI-AUDIO/1 ERR ") {
					t.Errorf("another process got %q", b)
				}
			})
		}
		return key(ctx)
	}
	c := begin(t, x)
	d.waits(t, StateOn)
	p.sees(t, "third: JETSKI-AUDIO/1 ERR ")
	strangers.Wait()
	x.End(c.ID)
	d.waits(t, StateDesk)
	p.sees(t, "⎿ Stopped voice chat") // without a key
	if n := strings.Count(d.notes(), "ring "); n != 1 {
		t.Errorf("%d keys", n)
	}

	// The next call to the same agent gets through too.
	d.ring = key
	begin(t, x)
	d.waits(t, StateOn)
	p.press(t, esc)
	d.waits(t, StateDesk)
	if got := d.last().Reason; got != ReasonHungUp {
		t.Errorf("Esc at the computer: %q", got)
	}
}

// Guards against a key that opens the microphone of the Mac: an agent without
// the variable, or with the address of another day, has no line. And against a
// way of finding the socket's owner that takes any process for the agent.
func TestProcess(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	addr := ln.Addr().String()
	p := openTerminal(t, addr, "-do", "x"+EnvMic+"=not-this")
	pid := p.cmd.Process.Pid
	if got, err := MicAddr(pid); err != nil || got != addr {
		t.Errorf("address of the process: %q %v, want %q", got, err, addr)
	}
	if got, err := MicAddr(os.Getpid()); err != nil || got != os.Getenv(EnvMic) {
		t.Errorf("address of this process: %q %v", got, err)
	}
	if got, err := MicAddr(1 << 30); err == nil {
		t.Errorf("a process that is not there has %q", got)
	}

	p.press(t, f6)
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	peer, own := c.RemoteAddr().(*net.TCPAddr).Port, c.LocalAddr().(*net.TCPAddr).Port
	ways := map[string]func(context.Context, []int, int, int) (bool, error){"as on this system": ownsSocket}
	if _, err := exec.LookPath("lsof"); err == nil {
		ways["lsof"] = lsofOwns
	}
	for name, owns := range ways {
		for _, c := range []struct {
			what string
			pids []int
			peer int
			want bool
		}{
			{"the agent", []int{1 << 30, pid}, peer, true},
			{"this process, which has the other end", []int{os.Getpid()}, peer, false},
			{"nobody", nil, peer, false},
			{"another socket of the agent", []int{pid}, own, false},
		} {
			if got, err := owns(t.Context(), c.pids, c.peer, own); got != c.want || err != nil {
				t.Errorf("%s, %s: %v %v", name, c.what, got, err)
			}
		}
	}
}

// Guards against another user of this computer who takes the port of the agent's
// live connection at another loopback address, and passes for the agent.
func TestAnotherLoopbackAddress(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := newBridge(ln, &memory{})
	defer b.Close()
	p := openTerminal(t, ln.Addr().String())
	_, err = b.Dial(t.Context(), p.pids, func(ctx context.Context) error {
		p.press(t, f6)
		agent, err := ln.Accept() // the agent's first connection stays open
		if err != nil {
			return err
		}
		defer func() { _ = agent.Close() }()
		o := b.opening()
		if ok, err := b.isAgent(newPeer(agent), o); !ok || err != nil {
			t.Errorf("the agent: %v %v", ok, err)
		}
		from := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2), Port: agent.RemoteAddr().(*net.TCPAddr).Port}}
		go func() {
			if c, err := from.Dial("tcp4", ln.Addr().String()); err != nil {
				t.Logf("this system has no 127.0.0.2: %v", err) // a Mac: nobody can come from there
				_, _ = net.Dial("tcp4", ln.Addr().String())
			} else {
				t.Cleanup(func() { _ = c.Close() })
			}
		}()
		for { // the agent's second connection may come first
			other, err := ln.Accept()
			if err != nil {
				return err
			}
			if other.RemoteAddr().(*net.TCPAddr).IP.Equal(loopback) {
				if runtime.GOOS != "linux" {
					return errors.New("done")
				}
				continue
			}
			if ok, _ := b.isAgent(newPeer(other), o); ok {
				t.Error("another program passes for the agent")
			}
			return errors.New("done")
		}
	})
	if err == nil {
		t.Error("a call began")
	}
}

// Guards against a program on a dual-stack socket that is refused for it, and a
// socket in another state or to another port that is taken for the connection.
func TestSocketTables(t *testing.T) {
	row := func(local, remote, state, inode string) string {
		return "   0: " + local + " " + remote + " " + state + " 00000000:00000000 00:00000000 00000000  1000        0 " + inode + " 1 0000000000000000 20 4 30 10 -1\n"
	}
	const head = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	for name, c := range map[string]struct{ table, want string }{
		"IPv4":         {head + row("0100007F:4E21", "0100007F:A028", "01", "7") + row("0100007F:A028", "0100007F:4E21", "01", "8"), "8"},
		"IPv6":         {head + row("0000000000000000FFFF00000100007F:A028", "0000000000000000FFFF00000100007F:4E21", "01", "9"), "9"},
		"closing":      {head + row("0100007F:A028", "0100007F:4E21", "08", "8"), ""},
		"no inode":     {head + row("0100007F:A028", "0100007F:4E21", "01", "0"), ""},
		"another port": {head + row("0100007F:A028", "0100007F:4E22", "01", "8"), ""},
		"another host": {head + row("0200007F:A028", "0100007F:4E21", "01", "8"), ""},
		"cut":          {head + "   0: 0100007F:A028", ""},
	} {
		if got := socketInode(c.table, 41000, 20001); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	for out, want := range map[string]bool{
		"p12\nf7\nn127.0.0.1:41000->127.0.0.1:20001\n":                   true,
		"p12\nf7\nn[::ffff:127.0.0.1]:41000->[::ffff:127.0.0.1]:20001\n": true,
		"p12\nf7\nn127.0.0.1:20001->127.0.0.1:41000\n":                   false,
		"p12\nf7\nn127.0.0.1:41000->127.0.0.1:200010\n":                  false,
		"p12\nf7\nn*:41000\n":                                            false,
		"":                                                               false,
	} {
		if got := lsofHas(out, 41000, 20001); got != want {
			t.Errorf("%q: %v", out, got)
		}
	}
}

// Guards against an argument that is taken for the variable on a Mac, and a
// short answer of the kernel that stops the daemon.
func TestProcargs(t *testing.T) {
	head := func(argc int, s string) []byte {
		return append(binary.LittleEndian.AppendUint32(nil, uint32(argc)), s...)
	}
	env, err := procargsEnv(head(2, "/bin/agy\x00\x00\x00\x00agy\x00"+EnvMic+"=argument\x00HOME=/\x00"+EnvMic+"=127.0.0.1:20001\x00\x00"))
	if want := "HOME=/\x00" + EnvMic + "=127.0.0.1:20001\x00\x00"; err != nil || string(env) != want {
		t.Errorf("%q %v", env, err)
	}
	for _, b := range [][]byte{nil, {1}, head(1, ""), head(-1, "/bin/agy\x00agy\x00"), head(1<<30, "/bin/agy\x00agy\x00"), head(1, "/bin/agy\x00\x00agy")} {
		if env, err := procargsEnv(b); err == nil {
			t.Errorf("%q gives %q", b, env)
		}
	}
}
