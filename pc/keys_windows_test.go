package main

import (
	"testing"
	"unsafe"
)

func TestKeyInput(t *testing.T) {
	if size := unsafe.Sizeof(keyInput{}); size != 40 {
		t.Errorf("INPUT is %d bytes, Windows wants 40", size)
	}
	for _, k := range padKeys {
		if virtualKeys[k.key] == 0 {
			t.Errorf("no virtual key for %s", k.key)
		}
	}
}
