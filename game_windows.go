//go:build windows

package main

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"unsafe"
)

// ViGEmBus public bus interface v1. No DLL search or driver installation.
// Layout reference: ViGEmClient/include/ViGEm/km/BusShared.h and Common.h.
type xboxDevice struct {
	h      windows.Handle
	serial uint32
}

func (*xboxDevice) name() string { return "Xbox 360" }
func (d *xboxDevice) io(op uint32, body []byte, timeout uint32) bool {
	ev, e := windows.CreateEvent(nil, 1, 0, nil)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	var n uint32
	// FILE_DEVICE_BUS_EXTENDER, FILE_WRITE_DATA, METHOD_BUFFERED.
	code := uint32(0x2a<<16|2<<14) | (0x801+op)<<2
	e = windows.DeviceIoControl(d.h, code, &body[0], uint32(len(body)), nil, 0, &n, ov)
	if e != windows.ERROR_IO_PENDING {
		return e == nil
	}
	wait, err := windows.WaitForSingleObject(ev, timeout)
	if err != nil || wait != windows.WAIT_OBJECT_0 {
		windows.CancelIoEx(d.h, ov)
	}
	e = windows.GetOverlappedResult(d.h, ov, &n, true)
	return e == nil
}
func (d *xboxDevice) packet(size byte) []byte {
	b := make([]byte, size)
	b[0] = size
	binary.LittleEndian.PutUint32(b[4:], d.serial)
	return b
}
func (d *xboxDevice) send(p [12]byte) bool {
	b := d.packet(20)
	copy(b[8:], p[:])
	return d.io(0x201, b, 125)
}
func (d *xboxDevice) close() { d.io(1, d.packet(8), 250); windows.CloseHandle(d.h) }
func openPad() virtualPad {
	guid := windows.GUID{Data1: 0x96e42b22, Data2: 0xf5e9, Data3: 0x42f8, Data4: [8]byte{0xb0, 0x43, 0xed, 0x0f, 0x93, 0x2f, 1, 0x4f}}
	// A NULL instance ID selects all present devices of this class.
	var names [8192]uint16
	list := windows.NewLazySystemDLL("cfgmgr32.dll").NewProc("CM_Get_Device_Interface_ListW")
	if list.Find() != nil {
		return nil
	}
	ret, _, _ := list.Call(uintptr(unsafe.Pointer(&guid)), 0, uintptr(unsafe.Pointer(&names[0])), uintptr(len(names)), 0)
	if ret != 0 || names[0] == 0 {
		return nil
	}
	h, err := windows.CreateFile(&names[0], windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil
	}
	d := &xboxDevice{h: h}
	if !d.io(2, []byte{8, 0, 0, 0, 1, 0, 0, 0}, 250) {
		windows.CloseHandle(h)
		return nil
	}
	for d.serial = 1; d.serial <= 8; d.serial++ {
		plugin := d.packet(16)
		copy(plugin[12:], []byte{0x5e, 0x04, 0x8e, 0x02})
		if !d.io(0, plugin, 400) {
			continue
		}
		d.io(3, d.packet(8), 1700)
		if d.send([12]byte{}) {
			return d
		}
		d.close()
		return nil
	}
	windows.CloseHandle(h)
	return nil
}
