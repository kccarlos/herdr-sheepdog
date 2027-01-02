package voicecall

import (
	"errors"
	"os"
	"sync"
	"time"
)

// line is a call over the two connections of agy.
type line struct {
	unknown func(kind byte) // told once

	mu    sync.Mutex
	up    []byte // waits for the microphone connection
	queue []queued
	size  int // of the sound in queue
	seq   uint64
	stats Stats
	end   *End

	out    chan Out
	done   chan End
	wake   chan struct{} // the queue or end changed
	ended  chan struct{} // closed when end is set; done follows when the queue is out
	closed chan struct{}
	once   sync.Once
	wg     sync.WaitGroup
	conns  []*peer
}

// queued has a number, so that the one being handed over is known again after a
// Clear replaced the queue.
type queued struct {
	Out
	seq uint64
}

func newLine(unknown func(byte)) *line {
	l := &line{unknown: unknown, out: make(chan Out), done: make(chan End, 1),
		wake: make(chan struct{}, 1), ended: make(chan struct{}), closed: make(chan struct{})}
	l.wg.Go(l.pump)
	return l
}

// microphone begins to stream to p, at once and without a pause: silence until
// Mic gives something.
func (l *line) microphone(p *peer) {
	l.add(p)
	if b, ok := p.Conn.(interface{ SetWriteBuffer(int) error }); ok {
		_ = b.SetWriteBuffer(8 << 10) // what waits here is heard late
	}
	l.wg.Go(func() { l.stream(p) })
	l.wg.Go(func() {
		_ = p.SetReadDeadline(time.Time{})
		if _, err := p.r.ReadByte(); err == nil {
			l.finish(ReasonChanged) // agy says nothing here
		}
		// Gone: stream finds out, and it alone knows whether agy still listens.
	})
}

// speaker takes the sound of p, whose header was answered.
func (l *line) speaker(p *peer) {
	l.add(p)
	l.wg.Go(func() {
		var told bool
		l.finish(p.frames(l.sound, l.clear, func(kind byte) {
			if !told {
				told = true
				l.unknown(kind)
			}
		}))
	})
}

func (l *line) add(p *peer) {
	l.mu.Lock()
	l.conns = append(l.conns, p)
	l.mu.Unlock()
}

func (l *line) stream(p *peer) {
	// Frames follow a plan by the clock, so that a late one is made up for and
	// the stream keeps its speed.
	start, n := time.Now(), 0
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-l.closed:
			return
		case <-t.C:
		}
		_ = p.SetWriteDeadline(time.Now().Add(wordTime))
		if _, err := p.Write(l.take()); errors.Is(err, os.ErrDeadlineExceeded) {
			l.finish(ReasonFailed)
			return
		} else if err != nil {
			l.finish(ReasonHungUp)
			return
		}
		n++
		wait := time.Until(start.Add(time.Duration(n) * FrameEvery))
		if wait < -10*FrameEvery { // the computer slept, or agy did not read
			start, n, wait = time.Now(), 0, 0
		}
		t.Reset(max(wait, 0))
	}
}

// take is the next frame: what has arrived, and zeros.
func (l *line) take() []byte {
	frame := make([]byte, FrameBytes)
	l.mu.Lock()
	defer l.mu.Unlock()
	n := copy(frame, l.up)
	l.up = l.up[:copy(l.up, l.up[n:])]
	l.stats.Up += int64(n)
	return frame
}

func (l *line) Mic(pcm []byte) {
	pcm = pcm[:len(pcm)&^1]
	l.mu.Lock()
	defer l.mu.Unlock()
	if over := len(pcm) - MicBuffer; over > 0 {
		pcm = pcm[over:]
		l.stats.Dropped += int64(over)
	}
	if over := len(l.up) + len(pcm) - MicBuffer; over > 0 {
		l.up = l.up[:copy(l.up, l.up[over:])]
		l.stats.Dropped += int64(over)
	}
	l.up = append(l.up, pcm...)
}

func (l *line) sound(pcm []byte) {
	l.mu.Lock()
	l.seq++
	l.queue = append(l.queue, queued{Out{PCM: pcm}, l.seq})
	l.size += len(pcm)
	l.stats.Down += int64(len(pcm))
	for l.size > OutBuffer && len(l.queue) > 1 {
		i := 0
		if l.queue[0].Clear { // stays, whatever is dropped behind it
			if len(l.queue) == 2 {
				break
			}
			i = 1
		}
		l.size -= len(l.queue[i].PCM)
		l.queue = append(l.queue[:i:i], l.queue[i+1:]...)
	}
	l.mu.Unlock()
	l.poke()
}

func (l *line) clear() {
	l.mu.Lock()
	l.seq++
	l.queue, l.size = []queued{{Out{Clear: true}, l.seq}}, 0
	l.mu.Unlock()
	l.poke()
}

func (l *line) poke() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// pump hands the queue over. It looks again when the queue changes, so that no
// sound from before a Clear goes out after it.
func (l *line) pump() {
	for {
		l.mu.Lock()
		var next queued
		var out chan Out
		if len(l.queue) > 0 {
			next, out = l.queue[0], l.out
		} else if l.end != nil {
			l.done <- *l.end // has room: this is the only one
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		select {
		case out <- next.Out:
			l.mu.Lock()
			if len(l.queue) > 0 && l.queue[0].seq == next.seq {
				l.queue = l.queue[1:]
				l.size -= len(next.PCM)
			}
			l.mu.Unlock()
		case <-l.wake:
		case <-l.closed:
			return
		}
	}
}

// finish ends the line by itself. The first reason stays.
func (l *line) finish(reason string) {
	l.mu.Lock()
	if l.end == nil {
		l.end = &End{Reason: reason}
		close(l.ended)
	}
	l.mu.Unlock()
	l.poke()
}

func (l *line) Out() <-chan Out  { return l.out }
func (l *line) Done() <-chan End { return l.done }

func (l *line) Stats() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stats
}

func (l *line) Close() {
	l.once.Do(func() {
		close(l.closed)
		l.mu.Lock()
		conns := l.conns
		l.mu.Unlock()
		for _, p := range conns {
			_ = p.Close()
		}
	})
	l.wg.Wait()
}
