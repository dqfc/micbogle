package main

/*
#include <stdlib.h>
#include "keys_linux.h"
#include "window_linux.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// x11Names has the keys that X11 calls something else.
var x11Names = map[string]string{"Backspace": "BackSpace", "Enter": "Return"}

type keys struct {
	presser *C.key_presser
	codes   [len(padKeys)]C.int
}

func openKeys() (keyboard, error) {
	k := &keys{presser: C.keys_open()}
	if k.presser == nil {
		return nil, errors.New("this desktop doesn't let Micbogle press keys")
	}
	for i, key := range padKeys {
		name := key.key
		if other, ok := x11Names[name]; ok {
			name = other
		}
		cName := C.CString(name)
		k.codes[i] = C.window_key_code(cName)
		C.free(unsafe.Pointer(cName))
	}
	return k, nil
}

func (k *keys) press(key int, down bool) error {
	value := C.int(0)
	if down {
		value = 1
	}
	if C.keys_press(k.presser, k.codes[key], value) != 0 {
		return errors.New("can't press keys any more")
	}
	return nil
}

func (k *keys) close() { C.keys_close(k.presser) }
