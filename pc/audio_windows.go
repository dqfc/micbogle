package main

import (
	"errors"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	winmm                   = syscall.NewLazyDLL("winmm.dll")
	pWaveOutGetNumDevs      = winmm.NewProc("waveOutGetNumDevs")
	pWaveOutGetDevCaps      = winmm.NewProc("waveOutGetDevCapsW")
	pWaveOutOpen            = winmm.NewProc("waveOutOpen")
	pWaveOutClose           = winmm.NewProc("waveOutClose")
	pWaveOutPrepareHeader   = winmm.NewProc("waveOutPrepareHeader")
	pWaveOutUnprepareHeader = winmm.NewProc("waveOutUnprepareHeader")
	pWaveOutWrite           = winmm.NewProc("waveOutWrite")
	pWaveOutReset           = winmm.NewProc("waveOutReset")
	pCreateEvent            = kernel32.NewProc("CreateEventW")
	errNoDevice             = errors.New("VB-CABLE is not installed")
	errOutput               = errors.New("can't open VB-CABLE")
)

const (
	callbackEvent = 0x00050000
	whdrDone      = 0x00000001
	playerBuffers = 10 // of 10 ms each
)

type waveOutCaps struct {
	mid, pid      uint16
	driverVersion uint32
	name          [32]uint16
	formats       uint32
	channels      uint16
	reserved      uint16
	support       uint32
}

type waveFormat struct {
	tag, channels       uint16
	samplesPerSec       uint32
	avgBytesPerSec      uint32
	blockAlign, bitsPer uint16
	size                uint16
}

type waveHeader struct {
	data          *int16
	bufferLength  uint32
	bytesRecorded uint32
	user          uintptr
	flags         uint32
	loops         uint32
	next          uintptr
	reserved      uintptr
}

// findCable returns the playback side of VB-CABLE. Whatever is played there
// comes out of the "CABLE Output" microphone.
func findCable() (device uintptr, ok bool) {
	count, _, _ := pWaveOutGetNumDevs.Call()
	for i := uintptr(0); i < count; i++ {
		var caps waveOutCaps
		if r, _, _ := pWaveOutGetDevCaps.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r != 0 {
			continue
		}
		name := syscall.UTF16ToString(caps.name[:])
		if strings.HasPrefix(name, "CABLE Input") {
			return i, true
		}
		// Renamed in Windows' sound settings, perhaps.
		if !ok && strings.Contains(name, "(VB-Audio Virtual") {
			device, ok = i, true
		}
	}
	return device, ok
}

type player struct {
	jitter
	handle  uintptr
	event   syscall.Handle
	headers [playerBuffers]waveHeader
	audio   [playerBuffers][chunkSamples * 2]int16 // stereo
	stop    chan struct{}
	stopped chan struct{}
}

func openPlayer(failed func()) (output, error) {
	device, ok := findCable()
	if !ok {
		return nil, errNoDevice
	}
	event, _, _ := pCreateEvent.Call(0, 0, 0, 0)
	if event == 0 {
		return nil, errOutput
	}
	p := &player{event: syscall.Handle(event), stop: make(chan struct{}), stopped: make(chan struct{})}
	format := waveFormat{
		tag: 1, channels: 2, samplesPerSec: sampleRate,
		avgBytesPerSec: sampleRate * 4, blockAlign: 4, bitsPer: 16,
	}
	if r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&p.handle)), device,
		uintptr(unsafe.Pointer(&format)), event, 0, callbackEvent); r != 0 {
		syscall.CloseHandle(p.event)
		return nil, errOutput
	}
	go p.run(failed)
	return p, nil
}

func (p *player) run(failed func()) {
	defer close(p.stopped)
	const headerSize = unsafe.Sizeof(waveHeader{})
	defer func() {
		pWaveOutReset.Call(p.handle)
		for i := range p.headers {
			pWaveOutUnprepareHeader.Call(p.handle, uintptr(unsafe.Pointer(&p.headers[i])), headerSize)
		}
		pWaveOutClose.Call(p.handle)
		syscall.CloseHandle(p.event)
	}()

	for i := range p.headers {
		h := &p.headers[i]
		h.data = &p.audio[i][0]
		h.bufferLength = uint32(unsafe.Sizeof(p.audio[i]))
		pWaveOutPrepareHeader.Call(p.handle, uintptr(unsafe.Pointer(h)), headerSize)
		h.flags |= whdrDone // free to fill
	}
	mono := make([]int16, chunkSamples)
	for i := 0; ; i = (i + 1) % playerBuffers {
		h := &p.headers[i]
		for atomic.LoadUint32(&h.flags)&whdrDone == 0 { // set by Windows
			select {
			case <-p.stop:
				return
			default:
				syscall.WaitForSingleObject(p.event, 100)
			}
		}
		select {
		case <-p.stop:
			return
		default:
		}
		p.read(mono)
		for n, v := range mono {
			p.audio[i][n*2], p.audio[i][n*2+1] = v, v
		}
		if r, _, _ := pWaveOutWrite.Call(p.handle, uintptr(unsafe.Pointer(h)), headerSize); r != 0 {
			failed()
			return
		}
	}
}

func (p *player) close() {
	close(p.stop)
	<-p.stopped
}
