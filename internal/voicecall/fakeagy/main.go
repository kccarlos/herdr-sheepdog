// Command fakeagy is a stand-in for Antigravity's voice mode, for tests: it takes
// its microphone and speaker from ANTIGRAVITY_MIC, starts a voice chat on F6 and
// ends it on Esc or F7, as agy 1.6.7 does. It answers each time it has heard
// somebody speak. With -do it misbehaves.
//
// It knows the protocol from the notes on agy and shares no code with
// internal/voicecall, so that the two cannot change together by mistake.
package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	hello     = "JETSKI-AUDIO/1 speaker rate=24000\n"
	frameTime = 180 * time.Millisecond
	frameSize = 24000 * 2 * 18 / 100
)

var (
	first  = flag.String("first", "mic", "the connection to open first: mic or speaker")
	pieces = flag.Bool("pieces", false, "send the header in pieces")
	sound  = flag.String("sound", "", "a file to say, s16le mono at 24 kHz (default a tone)")
	do     = flag.String("do", "", "what goes wrong: header (another one), long, odd, half or unknown (a frame), third (a third connection), goodbye (hang up after the answer), quota (the same, with a line that says why), duplex (stop and clear when interrupted)")
)

func main() {
	flag.Parse()
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		raw := exec.Command("stty", "raw", "-echo")
		raw.Stdin = os.Stdin
		_ = raw.Run()
	}
	say("fakeagy ready")
	var chat *chat
	key := make([]byte, 64)
	for {
		n, err := os.Stdin.Read(key)
		if err != nil {
			return
		}
		switch k := string(key[:n]); {
		case k == "\x1b[17~" && (chat == nil || chat.over()): // F6
			chat = start(os.Getenv("ANTIGRAVITY_MIC"))
		case k == "\x1b[17~":
			say("⎿ Muted")
		case k == "\x1b" || k == "\x1b[18~": // Esc, F7
			if chat != nil {
				chat.stop("⎿ Stopped voice chat")
			}
		case k == "\x03":
			return
		}
	}
}

func say(line string) { fmt.Print(line + "\r\n") }

type chat struct {
	mic, spk net.Conn
	once     sync.Once
	done     chan struct{}
}

func (c *chat) over() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *chat) stop(line string) {
	c.once.Do(func() {
		say(line)
		close(c.done)
		for _, conn := range []net.Conn{c.mic, c.spk} {
			if conn != nil {
				_ = conn.Close()
			}
		}
	})
}

func start(addr string) *chat {
	c := &chat{done: make(chan struct{})}
	if addr == "" {
		c.stop("⎿ opened the microphone of this computer")
		return c
	}
	open := []func(string) error{c.openMic, c.openSpeaker}
	if *first == "speaker" {
		open[0], open[1] = open[1], open[0]
	}
	for _, f := range open {
		if err := f(addr); err != nil {
			c.stop("⎿ " + err.Error())
			return c
		}
	}
	say("● Listening")
	if *do == "third" {
		if third, err := net.Dial("tcp", addr); err == nil {
			_, _ = io.WriteString(third, hello)
			b, _ := io.ReadAll(third)
			say("third: " + strings.TrimSpace(string(b)))
		}
	}
	go c.talk()
	return c
}

func (c *chat) openMic(addr string) (err error) {
	c.mic, err = net.Dial("tcp", addr)
	return err
}

func (c *chat) openSpeaker(addr string) (err error) {
	if c.spk, err = net.Dial("tcp", addr); err != nil {
		return err
	}
	h := hello
	if *do == "header" {
		h = "JETSKI-AUDIO/2 speaker rate=48000\n"
	}
	if *pieces {
		for _, part := range []string{h[:5], h[5:20], h[20:]} {
			_, _ = io.WriteString(c.spk, part)
			time.Sleep(50 * time.Millisecond)
		}
	} else {
		_, _ = io.WriteString(c.spk, h)
	}
	_ = c.spk.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	r := bufio.NewReader(c.spk)
	_, _ = r.ReadString('\n')
	answer, err := r.ReadString('\n')
	if err != nil {
		return errors.New("cannot play audio: no answer")
	}
	if text, refused := strings.CutPrefix(strings.TrimSpace(answer), "JETSKI-AUDIO/1 ERR "); refused {
		return errors.New("cannot play audio: " + text)
	}
	if answer != "JETSKI-AUDIO/1 OK\n" {
		return fmt.Errorf("cannot play audio: %q", answer)
	}
	return nil
}

// talk listens, and answers when 200 ms of silence follow speech.
func (c *chat) talk() {
	frame := make([]byte, 640)
	var heard, quiet int
	var answering chan struct{} // closed to interrupt it
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		if _, err := io.ReadFull(c.mic, frame); err != nil {
			c.stop("⎿ Stopped voice chat")
			if answering != nil {
				close(answering)
			}
			return
		}
		loud := strings.Trim(string(frame), "\x00") != ""
		switch {
		case loud:
			heard, quiet = heard+1, 0
			if answering != nil && *do == "duplex" {
				close(answering)
				wg.Wait()
				answering, heard = nil, 0
				_ = c.send('C', nil)
				say("interrupted")
			}
		case heard > 0:
			if quiet++; quiet == 10 {
				say(fmt.Sprintf("heard %d frames", heard))
				heard, quiet = 0, 0
				if answering != nil {
					close(answering)
					wg.Wait()
				}
				answering = make(chan struct{})
				stop := answering
				wg.Go(func() { c.answer(stop) })
			}
		}
	}
}

func (c *chat) answer(stop chan struct{}) {
	switch *do {
	case "long":
		_ = c.send('A', make([]byte, 2<<20))
		return
	case "odd":
		_ = c.send('A', make([]byte, 361))
		return
	case "half":
		_, _ = c.spk.Write([]byte{'A', 0, 16, 0, 0, 1, 2, 3, 4})
		return
	case "unknown":
		_ = c.send('Z', []byte("something new"))
	}
	pcm := speech()
	for len(pcm) > 0 {
		n := min(frameSize, len(pcm))
		if c.send('A', pcm[:n]) != nil {
			return
		}
		pcm = pcm[n:]
		select {
		case <-stop:
			return
		case <-time.After(frameTime):
		}
	}
	switch *do {
	case "goodbye":
		c.stop("⎿ Stopped voice chat")
	case "quota":
		c.stop("⎿ You have reached the limit of your plan.")
	}
}

func (c *chat) send(kind byte, payload []byte) error {
	b := binary.LittleEndian.AppendUint32([]byte{kind}, uint32(len(payload)))
	_, err := c.spk.Write(append(b, payload...))
	return err
}

// speech is the file, or about a second of a square wave of 400 Hz.
func speech() []byte {
	if *sound != "" {
		if b, err := os.ReadFile(*sound); err == nil {
			return b
		}
	}
	pcm := make([]byte, 5*frameSize)
	for i := 0; i < len(pcm); i += 2 {
		v := int16(4000)
		if i/2/30%2 == 1 {
			v = -4000
		}
		binary.LittleEndian.PutUint16(pcm[i:], uint16(v))
	}
	return pcm
}
