package main

import "sync"

const (
	sampleRate   = 48000
	chunkSamples = sampleRate / 100 // 10 ms

	// Wi-Fi delivers audio in bursts, so this much is kept in hand.
	targetSamples = sampleRate * 50 / 1000
	// After a stall, anything beyond this is skipped to stay live.
	maxSamples = sampleRate * 200 / 1000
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
	playing bool
}

func (j *jitter) write(samples []int16) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.buf = append(j.buf, samples...)
	if len(j.buf) > maxSamples {
		j.buf = append(j.buf[:0], j.buf[len(j.buf)-targetSamples:]...)
		j.average = targetSamples
	}
}

// read always fills out, with silence when there is nothing to play.
func (j *jitter) read(out []int16) {
	j.mu.Lock()
	defer j.mu.Unlock()
	clear(out)
	if !j.playing {
		if len(j.buf) < targetSamples {
			return
		}
		j.playing = true
		j.average = float64(len(j.buf))
	}
	j.average += (float64(len(j.buf)) - j.average) * 0.01
	change := (j.average - targetSamples) / targetSamples * 0.01
	step := 1 + max(-maxSpeedChange, min(maxSpeedChange, change))

	for i := range out {
		at := int(j.pos)
		if at+1 >= len(j.buf) {
			// Ran dry. Wait for a full cushion before starting again.
			j.playing = false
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
