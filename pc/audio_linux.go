package main

/*
#cgo pkg-config: libpulse-simple libpulse
#include "audio_linux.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type player struct {
	jitter
	stream  *C.mic_stream
	stop    chan struct{}
	stopped chan struct{}
}

func openPlayer(failed func()) (output, error) {
	stream := C.mic_open(sampleRate, chunkSamples)
	if stream == nil {
		return nil, errors.New("the Micbogle microphone is missing")
	}
	p := &player{stream: stream, stop: make(chan struct{}), stopped: make(chan struct{})}
	go p.run(failed)
	return p, nil
}

func (p *player) run(failed func()) {
	defer close(p.stopped)
	defer C.mic_close(p.stream)
	samples := make([]int16, chunkSamples)
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		p.read(samples)
		if C.mic_write(p.stream, (*C.int16_t)(unsafe.Pointer(&samples[0])), chunkSamples) != 0 {
			failed()
			return
		}
	}
}

func (p *player) close() {
	close(p.stop)
	<-p.stopped
}
