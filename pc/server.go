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
	port          = 48123 // TCP for the audio, UDP for finding this PC
	discover      = "MICB?"
	discoverReply = "MICB!"
	magic         = "MICB\x01"

	replyOK       = 'K'
	replyBusy     = 'B'
	replyNoDevice = 'D'

	// Audio arrives every 10 ms, so a gap this long means the phone is gone.
	silenceTimeout = 3 * time.Second
)

// output plays one phone's audio. It calls failed at most once, if it breaks.
type output interface {
	write(samples []int16)
	close()
}

type server struct {
	openOutput func(failed func()) (output, error)
	onChange   func() // called whenever phone() changes

	mu      sync.Mutex
	current *client
}

type client struct {
	conn net.Conn
	name string
	done chan struct{}
}

// phone is the name of the connected phone, or "".
func (s *server) phone() string {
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
	name, err := readHello(conn)
	if err != nil {
		return
	}
	c := &client{conn: conn, name: name, done: make(chan struct{})}
	if !s.claim(c) {
		conn.Write([]byte{replyBusy})
		return
	}
	defer s.release(c)

	out, err := s.openOutput(func() { conn.Close() })
	if err != nil {
		conn.Write([]byte{replyNoDevice})
		return
	}
	defer out.close()
	if _, err := conn.Write([]byte{replyOK}); err != nil {
		return
	}
	s.onChange()
	go heartbeat(c)
	receive(conn, out)
}

func readHello(conn net.Conn) (name string, err error) {
	conn.SetReadDeadline(time.Now().Add(silenceTimeout))
	head := make([]byte, len(magic)+1)
	if _, err := io.ReadFull(conn, head); err != nil {
		return "", err
	}
	if !bytes.HasPrefix(head, []byte(magic)) {
		return "", errors.New("not a Micbogle phone")
	}
	raw := make([]byte, head[len(magic)])
	if _, err := io.ReadFull(conn, raw); err != nil {
		return "", err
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
	return name, nil
}

// claim makes c the connected phone. One phone at a time, but a phone may
// replace itself: after a Wi-Fi drop its old connection can linger here.
func (s *server) claim(c *client) bool {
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

func (s *server) release(c *client) {
	s.mu.Lock()
	s.current = nil
	s.mu.Unlock()
	close(c.done)
	s.onChange()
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
