package voicecall

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

// What agy and `agy mic-serve` say to each other (design 4.3). It is not
// documented: everything that is not as written here ends the call.
const (
	speakerHello = "JETSKI-AUDIO/1 speaker rate=24000"
	answerOK     = "\nJETSKI-AUDIO/1 OK\n"
	answerErr    = "\nJETSKI-AUDIO/1 ERR "
	// closedDoor is what agy shows, word for word, to who presses F6 at the
	// computer.
	closedDoor = "Start the call from the Sheepdog app"

	frameAudio = 'A'
	frameClear = 'C'
)

const (
	// quietTime: a connection that says nothing for so long is the microphone.
	quietTime = 300 * time.Millisecond
	// wordTime is for a header or a frame that has begun, and for a write.
	wordTime = 5 * time.Second
	maxHello = 256
)

// peer is one connection of the agent's program.
type peer struct {
	net.Conn
	r *bufio.Reader
}

func newPeer(c net.Conn) *peer { return &peer{Conn: c, r: bufio.NewReaderSize(c, 4096)} }

// hello reads what the connection is. mic: it stayed silent. An error is
// ErrChanged for another header, else the connection is gone.
func (p *peer) hello() (mic bool, err error) {
	_ = p.SetReadDeadline(time.Now().Add(quietTime))
	if _, err := p.r.Peek(1); errors.Is(err, os.ErrDeadlineExceeded) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	_ = p.SetReadDeadline(time.Now().Add(time.Second))
	var line []byte
	for {
		b, err := p.r.ReadByte()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return false, ErrChanged
		}
		if err != nil {
			return false, err
		}
		if b == '\n' {
			break
		}
		if line = append(line, b); len(line) > maxHello {
			return false, ErrChanged
		}
	}
	if strings.TrimSuffix(string(line), "\r") != speakerHello {
		return false, ErrChanged
	}
	return false, nil
}

// answer sends OK, or ERR with a text.
func (p *peer) answer(refuse string) error {
	s := answerOK
	if refuse != "" {
		s = answerErr + refuse + "\n"
	}
	_ = p.SetWriteDeadline(time.Now().Add(time.Second))
	_, err := io.WriteString(p, s)
	return err
}

// frames reads the speaker connection until it ends and returns why. No frame
// that is not whole gets through.
func (p *peer) frames(audio func([]byte), clear func(), unknown func(byte)) (reason string) {
	for {
		_ = p.SetReadDeadline(time.Time{}) // agy may be silent for minutes
		kind, err := p.r.ReadByte()
		if err != nil {
			return ReasonHungUp
		}
		_ = p.SetReadDeadline(time.Now().Add(wordTime))
		var head [4]byte
		if _, err := io.ReadFull(p.r, head[:]); err != nil {
			return brokenFrame(err)
		}
		n := binary.LittleEndian.Uint32(head[:])
		if n > MaxFrame || kind == frameAudio && n%2 != 0 {
			return ReasonChanged
		}
		if kind != frameAudio {
			if _, err := p.r.Discard(int(n)); err != nil {
				return brokenFrame(err)
			}
			if kind == frameClear {
				clear()
			} else {
				unknown(kind)
			}
			continue
		}
		pcm := make([]byte, n)
		if _, err := io.ReadFull(p.r, pcm); err != nil {
			return brokenFrame(err)
		}
		if n > 0 {
			audio(pcm)
		}
	}
}

// brokenFrame: a program that waits in the middle of a frame counts its bytes in
// another way; one that is gone has only hung up.
func brokenFrame(err error) string {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return ReasonChanged
	}
	return ReasonHungUp
}
