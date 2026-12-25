//go:build linux

package main

import (
	"encoding/binary"
	"golang.org/x/sys/unix"
	"unsafe"
)

// Only use an already accessible uinput device. Never change group membership or permissions.
type linuxPad int

func (d linuxPad) name() string { return "Gamepad" }
func (d linuxPad) close()       { unix.IoctlSetInt(int(d), 0x5502, 0); unix.Close(int(d)) }

var linuxButtons = []int{0x220, 0x221, 0x222, 0x223, 0x13b, 0x13a, 0x13d, 0x13e, 0x136, 0x137, 0x13c, 0, 0x130, 0x131, 0x133, 0x134}
var linuxAxes = []int{0, 1, 3, 4, 2, 5}

func openPad() virtualPad {
	fd, err := unix.Open("/dev/uinput", unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	fail := func() virtualPad { unix.Close(fd); return nil }
	for _, t := range []int{unix.EV_KEY, unix.EV_ABS} {
		if unix.IoctlSetInt(fd, 0x40045564, t) != nil {
			return fail()
		}
	}
	for _, k := range linuxButtons {
		if k != 0 && unix.IoctlSetInt(fd, 0x40045565, k) != nil {
			return fail()
		}
	}
	// Legacy uinput_user_dev struct, common to 32-bit and 64-bit Linux ABIs.
	cfg := make([]byte, 1116)
	copy(cfg, "PC Remote Gamepad")
	copy(cfg[80:], []byte{6, 0, 0x34, 0x12, 0x01, 0, 1, 0})
	for i, a := range linuxAxes {
		if unix.IoctlSetInt(fd, 0x40045567, a) != nil {
			return fail()
		}
		lo, hi := -32767, 32767
		if i >= 4 {
			lo, hi = 0, 255
		}
		binary.LittleEndian.PutUint32(cfg[92+4*a:], uint32(hi))
		binary.LittleEndian.PutUint32(cfg[348+4*a:], uint32(lo))
	}
	if n, e := unix.Write(fd, cfg); e != nil || n != len(cfg) || unix.IoctlSetInt(fd, 0x5501, 0) != nil {
		return fail()
	}
	return linuxPad(fd)
}
func (d linuxPad) send(p [12]byte) bool {
	var data []byte
	add := func(t, c, v int) {
		// input_event has two native longs, then type, code and signed value.
		data = append(data, make([]byte, 2*int(unsafe.Sizeof(uintptr(0))))...)
		data = binary.LittleEndian.AppendUint16(data, uint16(t))
		data = binary.LittleEndian.AppendUint16(data, uint16(c))
		data = binary.LittleEndian.AppendUint32(data, uint32(v))
	}
	mask := binary.LittleEndian.Uint16(p[:])
	for i, k := range linuxButtons {
		if k != 0 {
			add(unix.EV_KEY, k, int(mask>>i&1))
		}
	}
	for i, a := range linuxAxes {
		var val int
		if i < 4 {
			val = int(int16(binary.LittleEndian.Uint16(p[4+i*2:])))
			if i%2 == 1 {
				val = -val
			}
		} else {
			val = int(p[i-2])
		}
		add(unix.EV_ABS, a, val)
	}
	add(0, 0, 0)
	n, e := unix.Write(int(d), data)
	return n == len(data) && e == nil
}
