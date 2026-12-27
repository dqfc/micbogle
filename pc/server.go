package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"
)

// What the phone and the PC agree on. Keep in step with
// Protocol.java and Wire.swift.
const (
	port          = 48123 // TCP for the phone, UDP for finding this PC
	discover      = "MICB?"
	discoverReply = "MICB!"
	magic         = "MICB" // then what the phone is, one of:
	asMic         = 1
	asPad         = 2

	replyOK       = 'K'
	replyBusy     = 'B'
	replyNoDevice = 'D'

	// Audio arrives every 10 ms and buttons at least every half second, so a
	// gap this long means the phone is gone.
	silenceTimeout = 3 * time.Second

	// A game looks at its buttons once a frame, so a tap that Wi-Fi delivers all
	// at once is stretched to two frames. Otherwise the game could miss it.
	shortestPress = 34 * time.Millisecond
)

// The buttons, in the order of their bits in what the phone sends, with the key
// that mGBA has for each by default.
var padKeys = [...]struct {
	button, key string
}{
	{"A", "x"}, {"B", "z"}, {"Select", "Backspace"}, {"Start", "Enter"},
	{"Right", "Right"}, {"Left", "Left"}, {"Up", "Up"}, {"Down", "Down"},
	{"R", "s"}, {"L", "a"},
}

// output plays one phone's audio. It calls failed at most once, if it breaks.
type output interface {
	write(samples []int16)
	close()
}

// keyboard presses keys on this PC, given as indexes into padKeys.
type keyboard interface {
	press(key int, down bool) error
	close()
}

type server struct {
	openOutput   func(failed func()) (output, error)
	openKeyboard func() (keyboard, error)
	onChange     func() // called whenever mic.phone() or pad.phone() changes

	mic, pad slot
}

// slot holds the one phone that is the microphone, or the gamepad.
type slot struct {
	mu      sync.Mutex
	current *client
}

type client struct {
	conn net.Conn
	name string
	done chan struct{}
}

// phone is the name of the connected phone, or "".
func (s *slot) phone() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return ""
	}
	return s.current.name
}

func (s *server) serve(l net.Listener) {
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go s.handle(conn)
	}
}

func (s *server) handle(conn net.Conn) {
	defer conn.Close()
	kind, name, err := readHello(conn)
	if err != nil {
		return
	}
	place := &s.mic
	if kind == asPad {
		place = &s.pad
	}
	c := &client{conn: conn, name: name, done: make(chan struct{})}
	if !place.claim(c) {
		conn.Write([]byte{replyBusy})
		return
	}
	defer func() {
		place.release(c)
		s.onChange()
	}()

	if kind == asPad {
		keys, err := s.openKeyboard()
		if err != nil {
			conn.Write([]byte{replyNoDevice})
			return
		}
		defer keys.close()
		if s.welcome(c) {
			receiveButtons(conn, keys)
		}
		return
	}
	out, err := s.openOutput(func() { conn.Close() })
	if err != nil {
		conn.Write([]byte{replyNoDevice})
		return
	}
	defer out.close()
	if s.welcome(c) {
		receive(conn, out)
	}
}

func (s *server) welcome(c *client) bool {
	if _, err := c.conn.Write([]byte{replyOK}); err != nil {
		return false
	}
	s.onChange()
	go heartbeat(c)
	return true
}

func readHello(conn net.Conn) (kind byte, name string, err error) {
	conn.SetReadDeadline(time.Now().Add(silenceTimeout))
	head := make([]byte, len(magic)+2)
	if _, err := io.ReadFull(conn, head); err != nil {
		return 0, "", err
	}
	kind = head[len(magic)]
	if !bytes.HasPrefix(head, []byte(magic)) || kind != asMic && kind != asPad {
		return 0, "", errors.New("not a Micbogle phone")
	}
	raw := make([]byte, head[len(magic)+1])
	if _, err := io.ReadFull(conn, raw); err != nil {
		return 0, "", err
	}
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(string(raw), "")))
	if name == "" {
		name = "phone"
	}
	return kind, name, nil
}

// claim puts c in the slot. One phone at a time, but a phone may
// replace itself: after a Wi-Fi drop its old connection can linger here.
func (s *slot) claim(c *client) bool {
	for {
		s.mu.Lock()
		old := s.current
		if old == nil {
			s.current = c
			s.mu.Unlock()
			return true
		}
		s.mu.Unlock()
		if host(old.conn) != host(c.conn) {
			return false
		}
		old.conn.Close()
		<-old.done
	}
}

func (s *slot) release(c *client) {
	s.mu.Lock()
	s.current = nil
	s.mu.Unlock()
	close(c.done)
}

func host(conn net.Conn) string {
	h, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	return h
}

// heartbeat lets the phone notice when this PC disappears.
func heartbeat(c *client) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
			c.conn.SetWriteDeadline(time.Now().Add(silenceTimeout))
			if _, err := c.conn.Write([]byte{'.'}); err != nil {
				return
			}
		}
	}
}

func receive(conn net.Conn, out output) {
	raw := make([]byte, chunkSamples*2)
	samples := make([]int16, chunkSamples)
	for {
		conn.SetReadDeadline(time.Now().Add(silenceTimeout))
		if _, err := io.ReadFull(conn, raw); err != nil {
			return
		}
		for i := range samples {
			samples[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
		}
		out.write(samples)
	}
}

// receiveButtons gets all buttons every time, as bits in the order of padKeys,
// so nothing can stay out of step. All keys are up again when it returns.
func receiveButtons(conn net.Conn, keys keyboard) {
	var held uint16
	var pressed [len(padKeys)]time.Time
	set := func(buttons uint16) error {
		for i := range padKeys {
			bit := uint16(1) << i
			if (held^buttons)&bit == 0 {
				continue
			}
			down := buttons&bit != 0
			if down {
				pressed[i] = time.Now()
			} else {
				time.Sleep(time.Until(pressed[i].Add(shortestPress)))
			}
			if err := keys.press(i, down); err != nil {
				return err
			}
			held ^= bit
		}
		return nil
	}
	defer set(0)
	raw := make([]byte, 2)
	for {
		conn.SetReadDeadline(time.Now().Add(silenceTimeout))
		if _, err := io.ReadFull(conn, raw); err != nil {
			return
		}
		if set(binary.LittleEndian.Uint16(raw)) != nil {
			return
		}
	}
}

// connectedTexts is what the window says while a phone is connected.
func (s *server) connectedTexts(micHelp string) (texts [2]string, connected bool) {
	mic, pad := s.mic.phone(), s.pad.phone()
	const padHelp = "Select the mGBA window to play."
	switch {
	case mic == "" && pad == "":
		return texts, false
	case pad == "":
		return [2]string{"Connected to " + mic, micHelp}, true
	case mic == "":
		return [2]string{"Connected to " + pad, padHelp}, true
	case mic != pad:
		mic += " and " + pad
	}
	return [2]string{"Connected to " + mic, micHelp + "\n" + padHelp}, true
}

// answerDiscovery tells phones on the network that this PC is here.
func answerDiscovery(conn net.PacketConn, pcName string) {
	buf := make([]byte, 64)
	for {
		n, from, err := conn.ReadFrom(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Windows reports a phone that has gone away as an error here.
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if string(buf[:n]) == discover {
			conn.WriteTo([]byte(discoverReply+pcName), from)
		}
	}
}

// localAddress is this PC's address on the network it reaches the internet
// through. Nothing is sent: connecting a UDP socket only picks a route.
func localAddress() string {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "not connected to a network"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}
