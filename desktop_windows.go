//go:build windows

package main

import (
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

type desktop struct{}

var sendInput = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")

type winInput struct {
	Kind uint32
	Data mouseData
}
type keyData struct {
	Virtual, Scan uint16
	Flags, Time   uint32
	Extra         uintptr
}
type mouseData struct {
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}

var keyRejected atomic.Bool

func (desktop) keyBlocked() bool { return keyRejected.Load() }
func send(i *winInput) {
	count, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(i)), unsafe.Sizeof(*i))
	if i.Kind == 1 {
		keyRejected.Store(count != 1)
	}
}

var mapScan = syscall.NewLazyDLL("user32.dll").NewProc("MapVirtualKeyW")

func (desktop) key(v int, down bool) {
	i := winInput{Kind: 1}
	k := (*keyData)(unsafe.Pointer(&i.Data))
	k.Virtual = uint16(v)
	// Many games consume keyboard scan codes. Keep media controls as virtual keys.
	if v > 0 && v < 0xad {
		if sc, _, _ := mapScan.Call(uintptr(v), 4); sc&255 != 0 {
			k.Virtual = 0
			k.Scan = uint16(sc & 255)
			k.Flags = 8
			if sc>>8 == 0xe0 {
				k.Flags |= 1
			}
		}
	}
	if !down {
		k.Flags |= 2
	}
	if v >= 0x21 && v <= 0x2e || v == 0xa3 || v == 0xa5 || v == 0x5b || v == 0x5c || v >= 0xad {
		k.Flags |= 1
	}
	send(&i)
}
func (desktop) text(value string) {
	units := utf16.Encode([]rune(value))
	inputs := make([]winInput, 2*len(units))
	for i, unit := range units {
		for j := 0; j < 2; j++ {
			a := &inputs[2*i+j]
			a.Kind = 1
			k := (*keyData)(unsafe.Pointer(&a.Data))
			k.Scan = unit
			k.Flags = 4 | uint32(j*2)
		}
	}
	if len(inputs) > 0 {
		sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	}
}
func (desktop) mouse(x, y, vert, horiz int, changed, buttons byte) {
	move := func(dx, dy int, flags uint32, data int) {
		i := winInput{}
		m := &i.Data
		m.X = int32(dx)
		m.Y = int32(dy)
		m.Flags = flags
		m.Data = uint32(data)
		send(&i)
	}
	var f uint32
	if x != 0 || y != 0 {
		f = 1
	}
	for i := 0; i < 3; i++ {
		if changed&(1<<i) != 0 {
			bit := uint32(2) << (2 * i)
			if buttons&(1<<i) == 0 {
				bit <<= 1
			}
			f |= bit
		}
	}
	if f != 0 {
		move(x, y, f, 0)
	}
	if vert != 0 {
		move(0, 0, 0x800, 120*vert)
	}
	if horiz != 0 {
		move(0, 0, 0x1000, 120*horiz)
	}
}
