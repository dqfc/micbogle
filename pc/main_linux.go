// Micbogle for Linux: receives a phone's microphone and offers it to other
// programs as a microphone called "Micbogle", for as long as it is open. A phone
// can also be a gamepad for mGBA, by pressing keys here.
package main

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
#include "audio_linux.h"
#include "window_linux.h"
*/
import "C"

import (
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

func main() {
	runtime.LockOSThread() // GTK stays on one thread

	listener, err := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if err != nil {
		fail("Micbogle can't start. Is it already open?\n" + err.Error())
	}
	if C.window_open() != 0 {
		fail("Micbogle needs a desktop with GTK 3 (libgtk-3.so.0).")
	}

	changed := make(chan struct{}, 1)
	s := &server{openOutput: openPlayer, openKeyboard: openKeys, onChange: func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		keepUp(s, changed, stop)
	}()
	go s.serve(listener)
	// Without this the address can still be typed in on the phone.
	if conn, err := net.ListenPacket("udp4", ":"+strconv.Itoa(port)); err == nil {
		name, _ := os.Hostname()
		go answerDiscovery(conn, name)
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-signals
		C.window_quit()
	}()

	C.window_run()
	close(stop)
	<-stopped
}

func fail(why string) {
	fmt.Fprintln(os.Stderr, why)
	os.Exit(1)
}

// keepUp keeps the microphone in place, even if the sound server restarts,
// and the window up to date. It removes the microphone at the end.
func keepUp(s *server, changed, stop <-chan struct{}) {
	defer C.mic_remove()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var shown [2]string
	for {
		ready := C.mic_alive() != 0
		if !ready {
			C.mic_remove()
			ready = C.mic_create() == 0
		}
		if now := texts(ready, s); now != shown {
			shown = now
			status, detail := C.CString(now[0]), C.CString(now[1])
			C.window_set(status, detail)
			C.free(unsafe.Pointer(status))
			C.free(unsafe.Pointer(detail))
		}
		select {
		case <-stop:
			return
		case <-changed:
		case <-tick.C:
		}
	}
}

func texts(ready bool, s *server) [2]string {
	connected, ok := s.connectedTexts("In your apps, choose “Micbogle” as the microphone.")
	switch {
	case ok:
		return connected
	case !ready:
		return [2]string{"No sound system found",
			"The microphone needs PipeWire or PulseAudio, but mGBA doesn't.\nPC address: " + localAddress()}
	default:
		return [2]string{"Waiting for your phone",
			"Open Micbogle on your phone and tap Connect or mGBA.\nPC address: " + localAddress()}
	}
}
