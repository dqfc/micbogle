package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Simulates ten minutes with the phone's clock running fast or slow, and
// audio arriving in 40 ms bursts.
func TestJitterFollowsClockDrift(t *testing.T) {
	for _, ppm := range []float64{-300, 0, 300} {
		j := &jitter{}
		in, out := make([]int16, chunkSamples*4), make([]int16, chunkSamples)
		sent, silent := 0.0, 0
		for tick := 0; tick < 60000; tick++ {
			due := float64(tick) / 4 * (1 + ppm/1e6)
			for sent <= due {
				for i := range in {
					in[i] = 1000
				}
				j.write(in)
				sent++
			}
			j.read(out)
			if tick > 100 && (out[0] == 0 || out[len(out)-1] == 0) {
				silent++
			}
		}
		if silent > 0 {
			t.Errorf("%v ppm: %d gaps", ppm, silent)
		}
		if n := len(j.buf); n > startSamples*2 {
			t.Errorf("%v ppm: %d samples of delay built up", ppm, n)
		}
	}
}

func TestJitterKeepsPitch(t *testing.T) {
	j := &jitter{}
	in, out := make([]int16, chunkSamples), make([]int16, chunkSamples)
	n, crossings, last := 0, 0, int16(0)
	for tick := 0; tick < 1100; tick++ {
		for i := range in {
			in[i] = int16(10000 * math.Sin(2*math.Pi*440*float64(n)/sampleRate))
			n++
		}
		j.write(in)
		j.read(out)
		if tick < 100 {
			continue
		}
		for _, v := range out {
			if last < 0 && v >= 0 {
				crossings++
			}
			last = v
		}
	}
	if math.Abs(float64(crossings)-4400) > 5 {
		t.Errorf("440 Hz came out as %.1f Hz", float64(crossings)/10)
	}
}

func TestJitterSkipsAheadAfterStall(t *testing.T) {
	j := &jitter{}
	j.write(make([]int16, sampleRate*2))
	if len(j.buf) != startSamples {
		t.Errorf("%d samples kept, want %d", len(j.buf), startSamples)
	}
}

type fakeOutput struct {
	mu     sync.Mutex
	got    int
	closed bool
}

func (f *fakeOutput) write(s []int16) { f.mu.Lock(); f.got += len(s); f.mu.Unlock() }
func (f *fakeOutput) close()          { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

func startServer(t *testing.T, open func(func()) (output, error)) (*server, string) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &server{openOutput: open, onChange: func() {}}
	go s.serve(l)
	return s, l.Addr().String()
}

func dialAs(t *testing.T, kind byte, from, addr, name string) (net.Conn, byte) {
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: time.Second}
	c, err := d.Dial("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.Write(append([]byte(magic), kind, byte(len(name))))
	c.Write([]byte(name))
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply := make([]byte, 1)
	if _, err := c.Read(reply); err != nil {
		t.Fatal(err)
	}
	return c, reply[0]
}

func dial(t *testing.T, from, addr, name string) (net.Conn, byte) {
	return dialAs(t, asMic, from, addr, name)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("never happened: " + what)
}

func TestServer(t *testing.T) {
	out := &fakeOutput{}
	s, addr := startServer(t, func(func()) (output, error) { return out, nil })

	c, reply := dial(t, "127.0.0.1", addr, "Pixel\n 7")
	if reply != replyOK {
		t.Fatalf("reply %q", reply)
	}
	eventually(t, "phone name shown", func() bool { return s.mic.phone() == "Pixel 7" })
	c.Write(make([]byte, chunkSamples*2*5))
	eventually(t, "audio received", func() bool { out.mu.Lock(); defer out.mu.Unlock(); return out.got == chunkSamples*5 })

	if _, reply := dial(t, "127.0.0.2", addr, "other"); reply != replyBusy {
		t.Errorf("second phone got %q, want busy", reply)
	}
	again, reply := dial(t, "127.0.0.1", addr, "Pixel 7 again")
	if reply != replyOK {
		t.Errorf("reconnecting phone got %q", reply)
	}
	again.Close()
	eventually(t, "phone gone", func() bool { return s.mic.phone() == "" })
	if !out.closed {
		t.Error("output left open")
	}
}

func TestServerWithoutDevice(t *testing.T) {
	s, addr := startServer(t, func(func()) (output, error) { return nil, errors.New("none") })
	if _, reply := dial(t, "127.0.0.1", addr, "x"); reply != replyNoDevice {
		t.Errorf("reply %q", reply)
	}
	eventually(t, "released", func() bool { return s.mic.phone() == "" })
}

func TestDiscovery(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go answerDiscovery(pc, "MY-PC")
	c, _ := net.Dial("udp4", pc.LocalAddr().String())
	defer c.Close()
	c.Write([]byte("junk"))
	c.Write([]byte(discover))
	c.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 64)
	n, err := c.Read(buf)
	if err != nil || string(buf[:n]) != "MICB!MY-PC" {
		t.Errorf("%q %v", buf[:n], err)
	}
}

func TestUnpackDriver(t *testing.T) {
	pack := func(names ...string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for _, n := range names {
			f, _ := w.Create(n)
			f.Write([]byte(n))
		}
		w.Close()
		return b.Bytes()
	}
	dir := t.TempDir()
	setup, err := unpackDriver(pack("readme.txt", "VBCABLE_Setup.exe", "VBCABLE_Setup_x64.exe", "sub/x.sys"), dir)
	if err != nil || setup != filepath.Join(dir, "VBCABLE_Setup_x64.exe") {
		t.Errorf("%q %v", setup, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "x.sys")); err != nil {
		t.Error(err)
	}
	if _, err := unpackDriver(pack("readme.txt"), t.TempDir()); err == nil {
		t.Error("found a setup program that isn't there")
	}
	if _, err := unpackDriver(pack("../evil.exe"), t.TempDir()); err == nil {
		t.Error("escaped the folder")
	}
}

// Plays a minute of sound over Wi-Fi that delivers nothing for `stall` at a
// time, then everything at once, and counts the 10 ms pieces with gaps.
func gapsWithStalls(stall time.Duration) (gaps, delay int) {
	j := &jitter{}
	in, out := make([]int16, chunkSamples), make([]int16, chunkSamples)
	for i := range in {
		in[i] = 1000
	}
	every, held := int(stall/(10*time.Millisecond)), 0
	started := false
	for tick := 0; tick < 6000; tick++ {
		held++
		// Alternate a second of good Wi-Fi with one stall.
		if phase := tick % (100 + every); phase < 100 {
			for ; held > 0; held-- {
				j.write(in)
			}
		}
		j.read(out)
		gap := out[0] == 0 || out[len(out)-1] == 0
		started = started || !gap
		if started && gap {
			gaps++
		}
	}
	return gaps, len(j.buf) * 1000 / sampleRate
}

func TestJitterRidesOutStalls(t *testing.T) {
	if gaps, delay := gapsWithStalls(180 * time.Millisecond); gaps > 0 {
		t.Errorf("180 ms stalls: %d gaps, %d ms delay", gaps, delay)
	}
	// Worse than the starting delay: a short gap or two, then it has adapted.
	if gaps, delay := gapsWithStalls(400 * time.Millisecond); gaps > 60 || delay > 800 {
		t.Errorf("400 ms stalls: %d gaps, %d ms delay", gaps, delay)
	}
}

type keyEvent struct {
	key  string
	down bool
	at   time.Time
}

type fakeKeyboard struct {
	mu     sync.Mutex
	events []keyEvent
	closed bool
}

func (f *fakeKeyboard) press(key int, down bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, keyEvent{padKeys[key].key, down, time.Now()})
	return nil
}
func (f *fakeKeyboard) close() { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

func (f *fakeKeyboard) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b strings.Builder
	for _, e := range f.events {
		b.WriteString(map[bool]string{true: "+", false: "-"}[e.down] + e.key + " ")
	}
	return b.String()
}

func TestPad(t *testing.T) {
	keys, out := &fakeKeyboard{}, &fakeOutput{}
	s, addr := startServer(t, func(func()) (output, error) { return out, nil })
	s.openKeyboard = func() (keyboard, error) { return keys, nil }

	c, reply := dialAs(t, asPad, "127.0.0.1", addr, "Pixel")
	if reply != replyOK {
		t.Fatalf("reply %q", reply)
	}
	// The same phone can be the microphone as well, but no other can be the pad.
	if _, reply := dial(t, "127.0.0.1", addr, "Pixel"); reply != replyOK {
		t.Errorf("microphone next to the pad got %q", reply)
	}
	if _, reply := dialAs(t, asPad, "127.0.0.2", addr, "other"); reply != replyBusy {
		t.Errorf("second pad got %q, want busy", reply)
	}
	if s.pad.phone() != "Pixel" {
		t.Errorf("pad is %q", s.pad.phone())
	}

	// A tap that arrives all at once, a repeat, then Up, Left and L held.
	c.Write([]byte{1, 0, 0, 0, 0, 0, 0x60, 2, 0x60, 2})
	want := "+x -x +Left +Up +a "
	eventually(t, want, func() bool { return keys.String() == want })
	keys.mu.Lock()
	if held := keys.events[1].at.Sub(keys.events[0].at); held < shortestPress {
		t.Errorf("tap lasted only %v", held)
	}
	keys.mu.Unlock()

	c.Close()
	want += "-Left -Up -a "
	eventually(t, want, func() bool { return keys.String() == want })
	eventually(t, "keyboard closed", func() bool { keys.mu.Lock(); defer keys.mu.Unlock(); return keys.closed })
	eventually(t, "pad gone", func() bool { return s.pad.phone() == "" })
}

func TestPadWithoutKeyboard(t *testing.T) {
	s, addr := startServer(t, nil)
	s.openKeyboard = func() (keyboard, error) { return nil, errors.New("none") }
	if _, reply := dialAs(t, asPad, "127.0.0.1", addr, "x"); reply != replyNoDevice {
		t.Errorf("reply %q", reply)
	}
}
