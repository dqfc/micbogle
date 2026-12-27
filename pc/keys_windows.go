package main

import (
	"fmt"
	"unsafe"
)

var (
	pSendInput     = user32.NewProc("SendInput")
	pMapVirtualKey = user32.NewProc("MapVirtualKeyW")
)

var virtualKeys = map[string]uint16{
	"x": 'X', "z": 'Z', "s": 'S', "a": 'A', "Backspace": 0x08, "Enter": 0x0D,
	"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
}

// keyInput is Windows' INPUT for a key, as laid out on 64-bit.
type keyInput struct {
	kind      uint32
	_         uint32
	key, scan uint16
	flags     uint32
	time      uint32
	_         uint32
	extra     uintptr
	_         [8]byte // other kinds of input are bigger
}

type keys struct{}

func openKeys() (keyboard, error) { return keys{}, nil }

func (keys) press(key int, down bool) error {
	virtual := virtualKeys[padKeys[key].key]
	scan, _, _ := pMapVirtualKey.Call(uintptr(virtual), 0)
	in := keyInput{kind: 1, key: virtual, scan: uint16(scan)}
	if virtual >= 0x25 && virtual <= 0x28 {
		in.flags |= 1 // the arrow keys, not those on the number pad
	}
	if !down {
		in.flags |= 2
	}
	if n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)); n != 1 {
		return fmt.Errorf("pressing a key: %w", err)
	}
	return nil
}

func (keys) close() {}
