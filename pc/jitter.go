package main

import "sync"

const (
	sampleRate   = 48000
	chunkSamples = sampleRate / 100 // 10 ms

	// Wi-Fi delivers audio in bursts, so this much is kept in hand to start
	// with. Every time that wasn't enough, it grows a step, up to a limit.
	startSamples = sampleRate * 250 / 1000
	growSamples  = sampleRate * 100 / 1000
	limitSamples = sampleRate * 600 / 1000
	// After a long stall, anything beyond this is skipped to stay live.
	maxSamples = sampleRate * 900 / 1000
	// The phone's clock and the PC's never agree exactly. Playing up to this
	// much faster or slower hides the difference and can't be heard.
	maxSpeedChange = 0.005
)

// jitter turns audio arriving in bursts into a steady stream.
type jitter struct {
	mu      sync.Mutex
	buf     []int16
	pos     float64 // read position in buf, always less than one sample in
	average float64 // smoothed amount buffered
	grown   int     // added to startSamples so far
	playing bool
}

// target is how much to keep buffered.
func (j *jitter) target() int { return startSamples + j.grown }

func (j *jitter) write(samples []int16) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.buf = append(j.buf, samples...)
	if len(j.buf) > maxSamples {
		j.buf = append(j.buf[:0], j.buf[len(j.buf)-j.target():]...)
		j.average = float64(j.target())
	}
}

// read always fills out, with silence when there is nothing to play.
func (j *jitter) read(out []int16) {
	j.mu.Lock()
	defer j.mu.Unlock()
	clear(out)
	if !j.playing {
		if len(j.buf) < j.target() {
			return
		}
		j.playing = true
		j.average = float64(len(j.buf))
	}
	j.average += (float64(len(j.buf)) - j.average) * 0.01
	target := float64(j.target())
	change := (j.average - target) / target * 0.01
	step := 1 + max(-maxSpeedChange, min(maxSpeedChange, change))

	for i := range out {
		at := int(j.pos)
		if at+1 >= len(j.buf) {
			// Ran dry. Wait for a full, bigger cushion before starting again.
			j.playing = false
			j.grown = min(j.grown+growSamples, limitSamples-startSamples)
			break
		}
		a, b := float64(j.buf[at]), float64(j.buf[at+1])
		out[i] = int16(a + (b-a)*(j.pos-float64(at)))
		j.pos += step
	}
	used := min(int(j.pos), len(j.buf))
	j.buf = append(j.buf[:0], j.buf[used:]...)
	j.pos -= float64(int(j.pos))
}
